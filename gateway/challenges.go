package main

import (
	"crypto/rand"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

const (
	challengeCookie   = "__Host-firefox-challenge"
	challengeLifetime = 5 * time.Minute
	maximumChallenges = 1000
)

type challenge struct {
	data    webauthn.SessionData
	expires time.Time
}

// ChallengeStore bewaart de eenmalige vraag die een passkey moet beantwoorden.
type ChallengeStore struct {
	mutex      sync.Mutex
	challenges map[string]challenge
}

func newChallengeStore() *ChallengeStore {
	return &ChallengeStore{challenges: map[string]challenge{}}
}

func (store *ChallengeStore) save(w http.ResponseWriter, data *webauthn.SessionData) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.removeExpired()
	if len(store.challenges) >= maximumChallenges {
		return errors.New("te veel inlogpogingen tegelijk")
	}

	token := rand.Text()
	store.challenges[token] = challenge{*data, time.Now().Add(challengeLifetime)}
	http.SetCookie(w, secureCookie(challengeCookie, token, challengeLifetime))
	return nil
}

// take geeft de vraag terug en gooit hem weg: elke vraag werkt maar één keer.
func (store *ChallengeStore) take(r *http.Request) (webauthn.SessionData, error) {
	cookie, err := r.Cookie(challengeCookie)
	if err != nil {
		return webauthn.SessionData{}, err
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	found, exists := store.challenges[cookie.Value]
	delete(store.challenges, cookie.Value)
	if !exists || time.Now().After(found.expires) {
		return webauthn.SessionData{}, errors.New("de inlogpoging is verlopen")
	}
	return found.data, nil
}

func (store *ChallengeStore) removeExpired() {
	for token, found := range store.challenges {
		if time.Now().After(found.expires) {
			delete(store.challenges, token)
		}
	}
}
