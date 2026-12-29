package main

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

// changeSessions past alle sessies aan, bijvoorbeeld om ze ouder te maken.
func changeSessions(gateway *Gateway, change func(*session)) {
	for _, found := range gateway.sessions.sessions {
		change(found)
	}
}

func addPasskeys(t *testing.T, gateway *Gateway, ids ...string) {
	t.Helper()
	for _, id := range ids {
		if err := gateway.passkeys.add(webauthn.Credential{ID: []byte(id)}); err != nil {
			t.Fatal(err)
		}
	}
}

func removalForm(id string) string {
	return "id=" + base64.RawURLEncoding.EncodeToString([]byte(id))
}

func TestStrangersCannotBlockTheLogin(t *testing.T) {
	gateway := newTestGateway(t)
	for range 5000 {
		expectStatus(t, send(gateway, "POST", pathLoginBegin, "", nil), http.StatusOK)
	}
	if len(gateway.challenges.used) != 0 {
		t.Fatal("onbeantwoorde vragen nemen geheugen in")
	}
}

func TestChallengeWorksOnlyOnce(t *testing.T) {
	box, _ := newChallengeBox()
	recorder := httptest.NewRecorder()
	box.send(recorder, &webauthn.SessionData{Challenge: "vraag"})
	request := httptest.NewRequest("POST", "/", nil)
	request.AddCookie(recorder.Result().Cookies()[0])

	challenge, err := box.open(request)
	if err != nil || challenge.Data.Challenge != "vraag" {
		t.Fatalf("vraag niet teruggekregen: %v", err)
	}
	if box.spend(challenge) != nil || box.spend(challenge) == nil {
		t.Fatal("een vraag moet precies één keer werken")
	}
}

func TestForgedChallengeIsRefused(t *testing.T) {
	box, _ := newChallengeBox()
	request := httptest.NewRequest("POST", "/", nil)
	request.AddCookie(&http.Cookie{Name: challengeCookie, Value: "bmFnZW1hYWt0ZS12cmFhZy1kaWUtbGFuZy1nZW5vZWctaXM"})
	if _, err := box.open(request); err == nil {
		t.Fatal("nagemaakte vraag geaccepteerd")
	}
}

func TestOldSessionCannotChangePasskeys(t *testing.T) {
	gateway := newTestGateway(t)
	addPasskeys(t, gateway, "sleutel", "andere")
	login := loginAs(gateway, accessFirefox)
	changeSessions(gateway, func(found *session) { found.started = time.Now().Add(-recentLogin) })

	expectStatus(t, send(gateway, "GET", "/", "", login), http.StatusOK)
	for _, path := range []string{pathRegisterBegin, pathRegisterFinish, pathRemove} {
		expectStatus(t, send(gateway, "POST", path, removalForm("andere"), login), http.StatusForbidden)
	}
}

func TestPasswordSessionCannotAddASecondPasskey(t *testing.T) {
	gateway := newTestGateway(t)
	login := loginAs(gateway, accessSetup)
	expectStatus(t, send(gateway, "POST", pathRegisterBegin, "", login), http.StatusOK)
	addPasskeys(t, gateway, "sleutel")
	expectStatus(t, send(gateway, "POST", pathRegisterBegin, "", login), http.StatusForbidden)
}

func TestRemovingAPasskeyLogsOutOtherDevices(t *testing.T) {
	gateway := newTestGateway(t)
	addPasskeys(t, gateway, "sleutel", "andere")
	mine, stolen := loginAs(gateway, accessFirefox), loginAs(gateway, accessFirefox)

	expectStatus(t, send(gateway, "POST", pathRemove, removalForm("andere"), mine), http.StatusSeeOther)
	expectStatus(t, send(gateway, "GET", "/", "", mine), http.StatusOK)
	expectStatus(t, send(gateway, "GET", "/", "", stolen), http.StatusSeeOther)
	if gateway.passkeys.count() != 1 {
		t.Fatal("passkey is niet verwijderd")
	}
}

func TestLastPasskeyCannotBeRemoved(t *testing.T) {
	gateway := newTestGateway(t)
	addPasskeys(t, gateway, "sleutel")
	login := loginAs(gateway, accessFirefox)
	expectStatus(t, send(gateway, "POST", pathRemove, removalForm("sleutel"), login), http.StatusBadRequest)
	if gateway.passkeys.remove([]byte("sleutel")) == nil || gateway.passkeys.count() != 1 {
		t.Fatal("de laatste passkey is verwijderd")
	}
}

func TestLogoutEverywhereEndsAllSessions(t *testing.T) {
	gateway := newTestGateway(t)
	mine, stolen := loginAs(gateway, accessFirefox), loginAs(gateway, accessFirefox)
	expectStatus(t, send(gateway, "POST", pathLogoutAll, "", mine), http.StatusSeeOther)
	expectStatus(t, send(gateway, "GET", "/", "", mine), http.StatusSeeOther)
	expectStatus(t, send(gateway, "GET", "/", "", stolen), http.StatusSeeOther)
}

func TestLogoutEverywhereCutsTheVideo(t *testing.T) {
	gateway := newTestGateway(t)
	login := loginAs(gateway, accessFirefox)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		defer func() { recover() }() // De proxy breekt een half antwoord zo af
		send(gateway, "GET", "/video", "", login)
	}()
	time.Sleep(200 * time.Millisecond)
	send(gateway, "POST", pathLogoutAll, "", login)
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("de videoverbinding bleef open")
	}
}

func TestUnusedSessionExpires(t *testing.T) {
	gateway := newTestGateway(t)
	login := loginAs(gateway, accessFirefox)
	makeIdle := func(found *session) { found.lastUsed = time.Now().Add(-maximumIdleTime) }

	changeSessions(gateway, func(found *session) { makeIdle(found); found.openRequests = 1 })
	expectStatus(t, send(gateway, "GET", "/", "", login), http.StatusOK)
	changeSessions(gateway, func(found *session) { makeIdle(found); found.openRequests = 0 })
	expectStatus(t, send(gateway, "GET", "/", "", login), http.StatusSeeOther)
}

func TestPasskeysFromTheFirstVersionStillWork(t *testing.T) {
	path := filepath.Join(t.TempDir(), "passkeys.json")
	old := `{"id":"aWs=","passkeys":[{"id":"c2xldXRlbA==","publicKey":"cHVibGllaw==",
		"flags":{"userPresent":true,"userVerified":true},"authenticator":{"signCount":7}}]}`
	os.WriteFile(path, []byte(old), 0o600)
	store, err := openPasskeyStore(path)
	if err != nil || store.count() != 1 {
		t.Fatalf("oud bestand niet gelezen: %v", err)
	}
	passkey := store.owner.Passkeys[0]
	if string(passkey.ID) != "sleutel" || string(passkey.PublicKey) != "publiek" || passkey.Authenticator.SignCount != 7 {
		t.Fatalf("passkey verkeerd gelezen: %+v", passkey)
	}
}

func TestFirefoxPasswordIsRandomAndKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "firefox-password")
	first, err := openFirefoxPassword(path)
	if err != nil || len(first) < 40 {
		t.Fatalf("geen goed wachtwoord: %q %v", first, err)
	}
	if second, _ := openFirefoxPassword(path); second != first {
		t.Fatal("wachtwoord veranderde na een herstart")
	}
}
