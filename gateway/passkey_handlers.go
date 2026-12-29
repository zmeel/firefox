package main

import (
	"bytes"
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
	data, err := gateway.challenges.take(r)
	if err != nil {
		refuse(w, "Inloggen verlopen, probeer het opnieuw", err)
		return
	}
	limitRequestSize(w, r)
	_, passkey, err := gateway.webauthn.FinishPasskeyLogin(gateway.findOwner, data, r)
	if err == nil && passkey.Authenticator.CloneWarning {
		err = errors.New("deze passkey lijkt gekopieerd")
	}
	if err != nil {
		refuse(w, "Deze passkey werkt hier niet", err)
		return
	}
	if err := gateway.passkeys.update(*passkey); err != nil {
		log.Print("Passkey bijwerken mislukt: ", err)
	}
	gateway.sessions.start(w, r, accessFirefox)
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
	existing := webauthn.Credentials(owner.Passkeys).CredentialDescriptors()
	question, data, err := gateway.webauthn.BeginRegistration(owner, webauthn.WithExclusions(existing))
	gateway.sendQuestion(w, question, data, err)
}

func (gateway *Gateway) finishRegistration(w http.ResponseWriter, r *http.Request) {
	data, err := gateway.challenges.take(r)
	if err != nil {
		refuse(w, "Aanmaken verlopen, probeer het opnieuw", err)
		return
	}
	if gateway.setupIsOver(r) {
		refuse(w, "Log in met je bestaande passkey", errors.New("er is al een passkey"))
		return
	}
	limitRequestSize(w, r)
	if err := gateway.savePasskey(data, r); err != nil {
		refuse(w, "Passkey aanmaken mislukt", err)
		return
	}
	gateway.sessions.start(w, r, accessFirefox)
}

func (gateway *Gateway) savePasskey(data webauthn.SessionData, r *http.Request) error {
	passkey, err := gateway.webauthn.FinishRegistration(gateway.passkeys.currentOwner(), data, r)
	if err != nil {
		return err
	}
	return gateway.passkeys.add(*passkey)
}

// setupIsOver: met alleen het wachtwoord mag je geen tweede passkey maken.
func (gateway *Gateway) setupIsOver(r *http.Request) bool {
	return gateway.passkeys.count() > 0 && gateway.sessions.accessOf(r) < accessFirefox
}

func (gateway *Gateway) sendQuestion(w http.ResponseWriter, question any, data *webauthn.SessionData, err error) {
	if err == nil {
		err = gateway.challenges.save(w, data)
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
