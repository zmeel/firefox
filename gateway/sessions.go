package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"net/http"
	"sync"
	"time"
)

const (
	sessionCookie   = "__Host-firefox-session"
	sessionLifetime = 24 * time.Hour  // Daarna moet je altijd opnieuw inloggen
	maximumIdleTime = 2 * time.Hour   // Zolang mag Firefox gesloten zijn
	recentLogin     = 5 * time.Minute // Zo vers moet je login zijn om passkeys te wijzigen
)

// Access geeft aan wat een bezoeker mag. Hoger is meer.
type Access int

const (
	accessNone    Access = iota
	accessSetup          // Met wachtwoord: alleen een eerste passkey maken
	accessFirefox        // Met passkey: volledige toegang
)

type session struct {
	access       Access
	passkeyID    []byte // Leeg als er met het wachtwoord is ingelogd
	started      time.Time
	lastUsed     time.Time
	openRequests int // Een open Firefox-tabblad telt als gebruik
	context      context.Context
	end          context.CancelFunc // Verbreekt ook de lopende videoverbinding
}

func newSession(access Access, passkeyID []byte) *session {
	now := time.Now()
	ctx, end := context.WithDeadline(context.Background(), now.Add(sessionLifetime))
	return &session{access: access, passkeyID: passkeyID, started: now, lastUsed: now, context: ctx, end: end}
}

func (session *session) isValid() bool {
	inUse := session.openRequests > 0 || time.Since(session.lastUsed) < maximumIdleTime
	return inUse && session.context.Err() == nil
}

// SessionStore onthoudt in het geheugen wie er is ingelogd.
type SessionStore struct {
	mutex    sync.Mutex
	sessions map[string]*session
}

func newSessionStore() *SessionStore {
	return &SessionStore{sessions: map[string]*session{}}
}

// start maakt altijd een nieuwe sessie, zodat een oude niet te misbruiken is.
func (store *SessionStore) start(w http.ResponseWriter, r *http.Request, access Access, passkeyID []byte) {
	token := rand.Text()
	store.mutex.Lock()
	defer store.mutex.Unlock()
	old := store.find(r)
	store.removeWhere(func(found *session) bool { return found == old || !found.isValid() })
	store.sessions[token] = newSession(access, passkeyID)
	http.SetCookie(w, secureCookie(sessionCookie, token, sessionLifetime))
}

func (store *SessionStore) stop(w http.ResponseWriter, r *http.Request) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	current := store.find(r)
	store.removeWhere(func(found *session) bool { return found == current })
	http.SetCookie(w, secureCookie(sessionCookie, "", -time.Second))
}

func (store *SessionStore) stopEverywhere() {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	store.removeWhere(func(*session) bool { return true })
}

// stopOthers logt iedereen uit, behalve de bezoeker die dit vraagt.
func (store *SessionStore) stopOthers(r *http.Request) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	current := store.find(r)
	store.removeWhere(func(found *session) bool { return found != current })
}

func (store *SessionStore) accessOf(r *http.Request) Access {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	found := store.find(r)
	if found == nil {
		return accessNone
	}
	found.lastUsed = time.Now()
	return found.access
}

// startedRecently is waar als je net met je passkey bent ingelogd.
func (store *SessionStore) startedRecently(r *http.Request) bool {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	found := store.find(r)
	return found != nil && found.access == accessFirefox && time.Since(found.started) < recentLogin
}

// usesPasskey is waar als deze bezoeker met de gegeven passkey is ingelogd.
func (store *SessionStore) usesPasskey(r *http.Request, passkeyID []byte) bool {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	found := store.find(r)
	return found != nil && bytes.Equal(found.passkeyID, passkeyID)
}

// follow koppelt een verzoek aan de sessie: eindigt de sessie, dan stopt ook
// het verzoek. Roep de tweede waarde aan zodra het verzoek klaar is.
func (store *SessionStore) follow(r *http.Request) (*http.Request, func()) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	ctx, cancel := context.WithCancel(r.Context())
	found := store.find(r)
	if found == nil {
		cancel()
		return r.WithContext(ctx), cancel
	}
	found.openRequests++
	unfollow := context.AfterFunc(found.context, cancel)
	return r.WithContext(ctx), func() {
		unfollow()
		cancel()
		store.finish(found)
	}
}

func (store *SessionStore) finish(found *session) {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	found.openRequests--
	found.lastUsed = time.Now()
}

// find en removeWhere werken alleen als de mutex al vast zit.
func (store *SessionStore) find(r *http.Request) *session {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return nil
	}
	found := store.sessions[cookie.Value]
	if found == nil || !found.isValid() {
		return nil
	}
	return found
}

func (store *SessionStore) removeWhere(matches func(*session) bool) {
	for token, found := range store.sessions {
		if matches(found) {
			found.end()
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
