package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-webauthn/webauthn/webauthn"
)

const testPassword = "een-goed-wachtwoord"

const internalPassword = "intern-wachtwoord"

// newTestGateway maakt een poortje met een nagebootste Firefox erachter.
func newTestGateway(t *testing.T) *Gateway {
	t.Helper()
	firefox := httptest.NewServer(http.HandlerFunc(fakeFirefox))
	t.Cleanup(firefox.Close)
	firefoxURL, _ := url.Parse(firefox.URL)
	config := Config{Domain: "firefox.test", Password: testPassword, FirefoxURL: firefoxURL}
	passkeys, _ := openPasskeyStore(filepath.Join(t.TempDir(), "passkeys.json"))
	gateway, err := newGateway(config, passkeys, internalPassword)
	if err != nil {
		t.Fatal(err)
	}
	return gateway
}

// fakeFirefox vertelt wat hij kreeg. Op /video blijft de verbinding open.
func fakeFirefox(w http.ResponseWriter, r *http.Request) {
	_, password, _ := r.BasicAuth()
	w.Write([]byte("firefox:" + password + ":" + r.Header.Get("Cookie")))
	if r.URL.Path == "/video" {
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}
}

func send(gateway *Gateway, method, path, body string, change func(*http.Request)) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if change != nil {
		change(request)
	}
	recorder := httptest.NewRecorder()
	gateway.routes().ServeHTTP(recorder, request)
	return recorder
}

// loginAs geeft een aanpassing die een verzoek als ingelogd laat gelden.
func loginAs(gateway *Gateway, access Access) func(*http.Request) {
	recorder := httptest.NewRecorder()
	gateway.sessions.start(recorder, httptest.NewRequest("GET", "/", nil), access, []byte("sleutel"))
	cookie := recorder.Result().Cookies()[0]
	return func(request *http.Request) { request.AddCookie(cookie) }
}

func expectStatus(t *testing.T, response *httptest.ResponseRecorder, expected int) {
	t.Helper()
	if response.Code != expected {
		t.Fatalf("kreeg status %d, verwachtte %d: %s", response.Code, expected, response.Body)
	}
}

func TestVisitorsAreSentToLogin(t *testing.T) {
	response := send(newTestGateway(t), "GET", "/", "", nil)
	expectStatus(t, response, http.StatusSeeOther)
	if location := response.Header().Get("Location"); location != pathLogin {
		t.Fatalf("doorgestuurd naar %q", location)
	}
}

func TestVideoConnectionNeedsLogin(t *testing.T) {
	response := send(newTestGateway(t), "GET", "/ws", "", func(r *http.Request) {
		r.Header.Set("Upgrade", "websocket")
	})
	expectStatus(t, response, http.StatusUnauthorized)
}

func TestPasswordAloneDoesNotOpenFirefox(t *testing.T) {
	gateway := newTestGateway(t)
	response := send(gateway, "GET", "/", "", loginAs(gateway, accessSetup))
	expectStatus(t, response, http.StatusSeeOther)
}

func TestPasskeyLoginOpensFirefoxWithoutLeakingTheCookie(t *testing.T) {
	gateway := newTestGateway(t)
	response := send(gateway, "GET", "/", "", loginAs(gateway, accessFirefox))
	expectStatus(t, response, http.StatusOK)
	if body := response.Body.String(); body != "firefox:"+internalPassword+":" {
		t.Fatalf("Firefox kreeg %q", body)
	}
}

func TestPasswordStopsWorkingOnceAPasskeyExists(t *testing.T) {
	gateway := newTestGateway(t)
	form := "password=" + testPassword
	response := send(gateway, "POST", pathPassword, form, nil)
	if location := response.Header().Get("Location"); location != pathPasskeys {
		t.Fatalf("doorgestuurd naar %q", location)
	}
	gateway.passkeys.add(webauthn.Credential{ID: []byte("sleutel")})
	expectStatus(t, send(gateway, "POST", pathPassword, form, nil), http.StatusForbidden)
}

func TestGuessingThePasswordIsLimited(t *testing.T) {
	gateway := newTestGateway(t)
	for range maximumAttempts {
		expectStatus(t, send(gateway, "POST", pathPassword, "password=fout", nil), http.StatusSeeOther)
	}
	response := send(gateway, "POST", pathPassword, "password="+testPassword, nil)
	expectStatus(t, response, http.StatusTooManyRequests)
}

func TestOtherWebsitesAreRejected(t *testing.T) {
	gateway := newTestGateway(t)
	login := loginAs(gateway, accessFirefox)
	response := send(gateway, "GET", "/", "", func(r *http.Request) {
		login(r)
		r.Header.Set("Origin", "https://kwaadaardig.test")
	})
	expectStatus(t, response, http.StatusForbidden)
}

func TestLogoutEndsTheSession(t *testing.T) {
	gateway := newTestGateway(t)
	login := loginAs(gateway, accessFirefox)
	send(gateway, "POST", pathLogout, "", login)
	expectStatus(t, send(gateway, "GET", "/", "", login), http.StatusSeeOther)
}

func TestPasskeysSurviveARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "passkeys.json")
	before, _ := openPasskeyStore(path)
	if err := before.add(webauthn.Credential{ID: []byte("sleutel")}); err != nil {
		t.Fatal(err)
	}
	after, err := openPasskeyStore(path)
	if err != nil || after.count() != 1 || string(after.owner.ID) != string(before.owner.ID) {
		t.Fatalf("passkey niet teruggevonden: %v", err)
	}
}

func TestConfigRefusesMistakes(t *testing.T) {
	good := Config{Domain: "firefox.test", Password: testPassword}
	if err := good.validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Config{
		{Domain: "", Password: testPassword},
		{Domain: "https://firefox.test", Password: testPassword},
		{Domain: "firefox.test", Password: "te-kort"},
	} {
		if bad.validate() == nil {
			t.Errorf("foute instelling geaccepteerd: %+v", bad)
		}
	}
}
