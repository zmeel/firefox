package main

import (
	"net/http"
	"net/http/httputil"

	"github.com/go-webauthn/webauthn/webauthn"
)

// Alle adressen van het poortje zelf. De rest gaat door naar Firefox.
const (
	pathLogin          = "/gateway/login"
	pathLogout         = "/gateway/logout"
	pathPassword       = "/gateway/password"
	pathPasskeys       = "/gateway/passkeys"
	pathLoginBegin     = "/gateway/passkey/login/begin"
	pathLoginFinish    = "/gateway/passkey/login/finish"
	pathRegisterBegin  = "/gateway/passkey/register/begin"
	pathRegisterFinish = "/gateway/passkey/register/finish"
	pathHealth         = "/gateway/health"
	pathFiles          = "/gateway/files/"
)

type Gateway struct {
	config          Config
	passkeys        *PasskeyStore
	sessions        *SessionStore
	challenges      *ChallengeStore
	passwordLimiter *AttemptLimiter
	webauthn        *webauthn.WebAuthn
	firefox         *httputil.ReverseProxy
}

func newGateway(config Config) (*Gateway, error) {
	passkeys, err := openPasskeyStore(passkeyFile)
	if err != nil {
		return nil, err
	}
	checker, err := newPasskeyChecker(config)
	if err != nil {
		return nil, err
	}
	return &Gateway{
		config:          config,
		passkeys:        passkeys,
		sessions:        newSessionStore(),
		challenges:      newChallengeStore(),
		passwordLimiter: newAttemptLimiter(),
		webauthn:        checker,
		firefox:         newFirefoxProxy(config),
	}, nil
}

func (gateway *Gateway) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+pathHealth, func(http.ResponseWriter, *http.Request) {})
	mux.Handle("GET "+pathFiles, webFiles())
	mux.HandleFunc("GET "+pathLogin, gateway.showLogin)
	mux.HandleFunc("POST "+pathPassword, gateway.loginWithPassword)
	mux.HandleFunc("POST "+pathLoginBegin, gateway.beginPasskeyLogin)
	mux.HandleFunc("POST "+pathLoginFinish, gateway.finishPasskeyLogin)

	mux.HandleFunc("GET "+pathPasskeys, gateway.requireLogin(accessSetup, gateway.showPasskeys))
	mux.HandleFunc("POST "+pathRegisterBegin, gateway.requireLogin(accessSetup, gateway.beginRegistration))
	mux.HandleFunc("POST "+pathRegisterFinish, gateway.requireLogin(accessSetup, gateway.finishRegistration))
	mux.HandleFunc("POST "+pathLogout, gateway.requireLogin(accessSetup, gateway.logout))
	mux.HandleFunc("/", gateway.requireLogin(accessFirefox, gateway.firefox.ServeHTTP))
	return gateway.rejectOtherWebsites(mux)
}

// rejectOtherWebsites voorkomt dat een andere website jouw login misbruikt.
func (gateway *Gateway) rejectOtherWebsites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && origin != gateway.config.origin() {
			http.Error(w, "Verzoek van een andere website geweigerd", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireLogin laat alleen bezoekers door die genoeg toegang hebben.
func (gateway *Gateway) requireLogin(needed Access, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if gateway.sessions.accessOf(r) >= needed {
			next(w, r)
			return
		}
		if r.Method == http.MethodGet && r.Header.Get("Upgrade") == "" {
			http.Redirect(w, r, pathLogin, http.StatusSeeOther)
			return
		}
		http.Error(w, "Log eerst in", http.StatusUnauthorized)
	}
}
