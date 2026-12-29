package main

import (
	"crypto/rand"
	"net/http"
	"sync"
	"time"
)

const (
	sessionCookie   = "__Host-firefox-session"
	sessionLifetime = 7 * 24 * time.Hour
)

// Access geeft aan wat een bezoeker mag. Hoger is meer.
type Access int

const (
	accessNone    Access = iota
	accessSetup          // Met wachtwoord: alleen een eerste passkey maken
	accessFirefox        // Met passkey: volledige toegang
)

type session struct {
	access  Access
	expires time.Time
}

// SessionStore onthoudt in het geheugen wie er is ingelogd.
type SessionStore struct {
	mutex    sync.Mutex
	sessions map[string]session
}

func newSessionStore() *SessionStore {
	return &SessionStore{sessions: map[string]session{}}
}

// start maakt altijd een nieuwe sessie, zodat een oude niet te misbruiken is.
func (store *SessionStore) start(w http.ResponseWriter, r *http.Request, access Access) {
	store.stop(w, r)
	token := rand.Text()

	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.removeExpired()
	store.sessions[token] = session{access, time.Now().Add(sessionLifetime)}
	http.SetCookie(w, secureCookie(sessionCookie, token, sessionLifetime))
}

func (store *SessionStore) stop(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	delete(store.sessions, cookie.Value)
	http.SetCookie(w, secureCookie(sessionCookie, "", -time.Second))
}

func (store *SessionStore) accessOf(r *http.Request) Access {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return accessNone
	}
	store.mutex.Lock()
	defer store.mutex.Unlock()
	found, exists := store.sessions[cookie.Value]
	if !exists || time.Now().After(found.expires) {
		return accessNone
	}
	return found.access
}

func (store *SessionStore) removeExpired() {
	for token, found := range store.sessions {
		if time.Now().After(found.expires) {
			delete(store.sessions, token)
		}
	}
}

func secureCookie(name, value string, lifetime time.Duration) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   int(lifetime.Seconds()),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
}
