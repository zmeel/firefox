package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

const passkeyFile = "/data/passkeys.json"

// Passkey is een sleutel, met de dag waarop je hem maakte.
type Passkey struct {
	webauthn.Credential
	Created time.Time `json:"created,omitzero"`
}

// Owner is de enige gebruiker: jij. Hij bevat jouw passkeys.
type Owner struct {
	ID       []byte    `json:"id"`
	Passkeys []Passkey `json:"passkeys"`
}

// Deze vier functies heeft de bibliotheek go-webauthn nodig.
func (owner Owner) WebAuthnID() []byte          { return owner.ID }
func (owner Owner) WebAuthnName() string        { return "Firefox" }
func (owner Owner) WebAuthnDisplayName() string { return "Mijn Firefox" }
func (owner Owner) WebAuthnCredentials() []webauthn.Credential {
	var credentials []webauthn.Credential
	for _, passkey := range owner.Passkeys {
		credentials = append(credentials, passkey.Credential)
	}
	return credentials
}

// PasskeyStore bewaart de passkeys in een bestand.
type PasskeyStore struct {
	mutex sync.Mutex
	path  string
	owner Owner
}

func openPasskeyStore(path string) (*PasskeyStore, error) {
	store := &PasskeyStore{path: path}
	content, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		store.owner.ID = make([]byte, 64)
		rand.Read(store.owner.ID)
		return store, nil
	}
	if err != nil {
		return nil, err
	}
	return store, json.Unmarshal(content, &store.owner)
}

func (store *PasskeyStore) currentOwner() Owner {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return Owner{store.owner.ID, slices.Clone(store.owner.Passkeys)}
}

func (store *PasskeyStore) count() int {
	return len(store.currentOwner().Passkeys)
}

func (store *PasskeyStore) add(credential webauthn.Credential) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	passkey := Passkey{credential, time.Now()}
	return store.replaceAll(append(slices.Clone(store.owner.Passkeys), passkey))
}

// remove laat altijd één passkey over. Anders zou het wachtwoord weer werken.
func (store *PasskeyStore) remove(id []byte) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	remaining := slices.DeleteFunc(slices.Clone(store.owner.Passkeys), func(passkey Passkey) bool {
		return bytes.Equal(passkey.ID, id)
	})
	if len(remaining) == 0 {
		return errors.New("je laatste passkey kun je niet verwijderen")
	}
	return store.replaceAll(remaining)
}

// update bewaart de nieuwe gebruiksteller van een passkey na het inloggen.
func (store *PasskeyStore) update(used webauthn.Credential) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	passkeys := slices.Clone(store.owner.Passkeys)
	for i := range passkeys {
		if bytes.Equal(passkeys[i].ID, used.ID) {
			passkeys[i].Credential = used
		}
	}
	return store.replaceAll(passkeys)
}

func (store *PasskeyStore) replaceAll(passkeys []Passkey) error {
	owner := Owner{store.owner.ID, passkeys}
	content, err := json.MarshalIndent(owner, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileSafely(store.path, content); err != nil {
		return err
	}
	store.owner = owner
	return nil
}
