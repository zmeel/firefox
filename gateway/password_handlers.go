package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
)

// loginWithPassword werkt alleen zolang er nog geen passkey bestaat.
func (gateway *Gateway) loginWithPassword(w http.ResponseWriter, r *http.Request) {
	if gateway.passkeys.count() > 0 {
		http.Error(w, "Log in met je passkey", http.StatusForbidden)
		return
	}
	if !gateway.passwordLimiter.allow() {
		http.Error(w, "Te veel pogingen. Wacht een kwartier.", http.StatusTooManyRequests)
		return
	}
	limitRequestSize(w, r)
	if !samePassword(r.PostFormValue("password"), gateway.config.Password) {
		http.Redirect(w, r, pathLogin+"?fout=1", http.StatusSeeOther)
		return
	}
	gateway.sessions.start(w, r, accessSetup, nil)
	http.Redirect(w, r, pathPasskeys, http.StatusSeeOther)
}

// samePassword duurt altijd even lang, zodat de tijd niets verraadt.
func samePassword(given, expected string) bool {
	givenHash := sha256.Sum256([]byte(given))
	expectedHash := sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(givenHash[:], expectedHash[:]) == 1
}

func (gateway *Gateway) logout(w http.ResponseWriter, r *http.Request) {
	gateway.sessions.stop(w, r)
	http.Redirect(w, r, pathLogin, http.StatusSeeOther)
}

func (gateway *Gateway) logoutEverywhere(w http.ResponseWriter, r *http.Request) {
	gateway.sessions.stopEverywhere()
	http.Redirect(w, r, pathLogin, http.StatusSeeOther)
}
