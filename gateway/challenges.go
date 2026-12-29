package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

const (
	challengeCookie   = "__Host-firefox-challenge"
	challengeLifetime = 5 * time.Minute
)

// Challenge is de eenmalige vraag die een passkey moet beantwoorden.
type Challenge struct {
	ID      string               `json:"id"`
	Data    webauthn.SessionData `json:"data"`
	Expires time.Time            `json:"expires"`
}

// ChallengeBox geeft de vraag versleuteld mee aan de browser. Het poortje
// onthoudt zelf niets, dus een vreemde kan het geheugen niet vol laten lopen.
// Alleen vragen die goed zijn beantwoord, staan kort in used.
type ChallengeBox struct {
	cipher cipher.AEAD
	mutex  sync.Mutex
	used   map[string]time.Time
}

func newChallengeBox() (*ChallengeBox, error) {
	key := make([]byte, 32)
	rand.Read(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	sealer, err := cipher.NewGCMWithRandomNonce(block)
	return &ChallengeBox{cipher: sealer, used: map[string]time.Time{}}, err
}

func (box *ChallengeBox) send(w http.ResponseWriter, data *webauthn.SessionData) error {
	content, err := json.Marshal(Challenge{rand.Text(), *data, time.Now().Add(challengeLifetime)})
	if err != nil {
		return err
	}
	sealed := base64.RawURLEncoding.EncodeToString(box.cipher.Seal(nil, nil, content, nil))
	http.SetCookie(w, secureCookie(challengeCookie, sealed, challengeLifetime))
	return nil
}

func (box *ChallengeBox) open(r *http.Request) (Challenge, error) {
	var challenge Challenge
	cookie, err := r.Cookie(challengeCookie)
	if err != nil {
		return challenge, err
	}
	content, err := box.decrypt(cookie.Value)
	if err != nil {
		return challenge, err
	}
	if err := json.Unmarshal(content, &challenge); err != nil {
		return challenge, err
	}
	if time.Now().After(challenge.Expires) {
		return challenge, errors.New("de vraag is verlopen")
	}
	return challenge, nil
}

func (box *ChallengeBox) decrypt(text string) ([]byte, error) {
	sealed, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil {
		return nil, err
	}
	return box.cipher.Open(nil, nil, sealed, nil)
}

// spend zorgt dat een goed antwoord maar één keer werkt.
func (box *ChallengeBox) spend(challenge Challenge) error {
	box.mutex.Lock()
	defer box.mutex.Unlock()
	for id, expires := range box.used {
		if time.Now().After(expires) {
			delete(box.used, id)
		}
	}
	if _, exists := box.used[challenge.ID]; exists {
		return errors.New("deze vraag is al beantwoord")
	}
	box.used[challenge.ID] = challenge.Expires
	return nil
}
