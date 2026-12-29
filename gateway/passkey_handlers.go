package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

const maximumRequestSize = 64 * 1024

func newPasskeyChecker(config Config) (*webauthn.WebAuthn, error) {
	return webauthn.New(&webauthn.Config{
		RPID:          config.Domain,
		RPDisplayName: "Firefox",
		RPOrigins:     []string{config.origin()},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired, // Vingerafdruk, gezicht of pincode
		},
	})
}

func (gateway *Gateway) beginPasskeyLogin(w http.ResponseWriter, r *http.Request) {
	question, data, err := gateway.webauthn.BeginDiscoverableLogin(
		webauthn.WithUserVerification(protocol.VerificationRequired))
	gateway.sendQuestion(w, question, data, err)
}

func (gateway *Gateway) finishPasskeyLogin(w http.ResponseWriter, r *http.Request) {
	limitRequestSize(w, r)
	passkey, err := gateway.checkPasskey(r)
	if err != nil {
		refuse(w, "Inloggen is niet gelukt, probeer het opnieuw", err)
		return
	}
	if err := gateway.passkeys.update(*passkey); err != nil {
		log.Print("Passkey bijwerken mislukt: ", err)
	}
	gateway.sessions.start(w, r, accessFirefox, passkey.ID)
}

func (gateway *Gateway) checkPasskey(r *http.Request) (*webauthn.Credential, error) {
	challenge, err := gateway.challenges.open(r)
	if err != nil {
		return nil, err
	}
	_, passkey, err := gateway.webauthn.FinishPasskeyLogin(gateway.findOwner, challenge.Data, r)
	if err != nil {
		return nil, err
	}
	if passkey.Authenticator.CloneWarning {
		return nil, errors.New("deze passkey lijkt gekopieerd")
	}
	return passkey, gateway.challenges.spend(challenge)
}

func (gateway *Gateway) findOwner(_, userID []byte) (webauthn.User, error) {
	owner := gateway.passkeys.currentOwner()
	if !bytes.Equal(owner.ID, userID) {
		return nil, errors.New("onbekende gebruiker")
	}
	return owner, nil
}

func (gateway *Gateway) beginRegistration(w http.ResponseWriter, r *http.Request) {
	owner := gateway.passkeys.currentOwner()
	existing := webauthn.Credentials(owner.WebAuthnCredentials()).CredentialDescriptors()
	question, data, err := gateway.webauthn.BeginRegistration(owner, webauthn.WithExclusions(existing))
	gateway.sendQuestion(w, question, data, err)
}

func (gateway *Gateway) finishRegistration(w http.ResponseWriter, r *http.Request) {
	limitRequestSize(w, r)
	passkey, err := gateway.createPasskey(r)
	if err != nil {
		refuse(w, "Passkey aanmaken mislukt, probeer het opnieuw", err)
		return
	}
	gateway.sessions.start(w, r, accessFirefox, passkey.ID)
}

func (gateway *Gateway) createPasskey(r *http.Request) (*webauthn.Credential, error) {
	challenge, err := gateway.challenges.open(r)
	if err != nil {
		return nil, err
	}
	passkey, err := gateway.webauthn.FinishRegistration(gateway.passkeys.currentOwner(), challenge.Data, r)
	if err != nil {
		return nil, err
	}
	if err := gateway.challenges.spend(challenge); err != nil {
		return nil, err
	}
	return passkey, gateway.passkeys.add(*passkey)
}

// removePasskey logt ook alle andere apparaten uit.
func (gateway *Gateway) removePasskey(w http.ResponseWriter, r *http.Request) {
	limitRequestSize(w, r)
	id, err := base64.RawURLEncoding.DecodeString(r.PostFormValue("id"))
	if err != nil || gateway.sessions.usesPasskey(r, id) {
		http.Error(w, "Deze passkey kun je nu niet verwijderen", http.StatusBadRequest)
		return
	}
	if err := gateway.passkeys.remove(id); err != nil {
		refuse(w, "Verwijderen is niet gelukt", err)
		return
	}
	gateway.sessions.stopOthers(r)
	http.Redirect(w, r, pathPasskeys, http.StatusSeeOther)
}

// mayChangePasskeys: met alleen een gestolen cookie kun je geen passkeys
// wijzigen, want daarvoor moet je kort geleden zelf zijn ingelogd.
func (gateway *Gateway) mayChangePasskeys(r *http.Request) bool {
	return gateway.passkeys.count() == 0 || gateway.sessions.startedRecently(r)
}

func (gateway *Gateway) requireRecentLogin(next http.HandlerFunc) http.HandlerFunc {
	return gateway.requireLogin(accessSetup, func(w http.ResponseWriter, r *http.Request) {
		if !gateway.mayChangePasskeys(r) {
			http.Error(w, "Ververs de pagina en bevestig eerst met je passkey", http.StatusForbidden)
			return
		}
		next(w, r)
	})
}

func (gateway *Gateway) sendQuestion(w http.ResponseWriter, question any, data *webauthn.SessionData, err error) {
	if err == nil {
		err = gateway.challenges.send(w, data)
	}
	if err != nil {
		refuse(w, "Het lukt nu niet, probeer het later opnieuw", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(question)
}

func limitRequestSize(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maximumRequestSize)
}

// refuse toont een begrijpelijke melding. De details staan alleen in het logboek.
func refuse(w http.ResponseWriter, message string, reason error) {
	log.Printf("%s: %v", message, reason)
	http.Error(w, message, http.StatusBadRequest)
}
