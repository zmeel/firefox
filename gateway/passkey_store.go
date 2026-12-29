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

	"github.com/go-webauthn/webauthn/webauthn"
)

const passkeyFile = "/data/passkeys.json"

// Owner is de enige gebruiker: jij. Hij bevat jouw passkeys.
type Owner struct {
	ID       []byte                `json:"id"`
	Passkeys []webauthn.Credential `json:"passkeys"`
}

// Deze vier functies heeft de bibliotheek go-webauthn nodig.
func (owner Owner) WebAuthnID() []byte                         { return owner.ID }
func (owner Owner) WebAuthnName() string                       { return "Firefox" }
func (owner Owner) WebAuthnDisplayName() string                { return "Mijn Firefox" }
func (owner Owner) WebAuthnCredentials() []webauthn.Credential { return owner.Passkeys }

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

func (store *PasskeyStore) add(passkey webauthn.Credential) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	return store.replaceAll(append(slices.Clone(store.owner.Passkeys), passkey))
}

// update bewaart de nieuwe gebruiksteller van een passkey na het inloggen.
func (store *PasskeyStore) update(used webauthn.Credential) error {
	store.mutex.Lock()
	defer store.mutex.Unlock()
	passkeys := slices.Clone(store.owner.Passkeys)
	for i := range passkeys {
		if bytes.Equal(passkeys[i].ID, used.ID) {
			passkeys[i] = used
		}
	}
	return store.replaceAll(passkeys)
}

// replaceAll schrijft eerst een tijdelijk bestand. Zo raakt bij een
// stroomstoring nooit het echte bestand beschadigd.
func (store *PasskeyStore) replaceAll(passkeys []webauthn.Credential) error {
	owner := Owner{store.owner.ID, passkeys}
	content, err := json.MarshalIndent(owner, "", "  ")
	if err != nil {
		return err
	}
	temporary := store.path + ".new"
	if err := os.WriteFile(temporary, content, 0o600); err != nil {
		return err
	}
	if err := os.Rename(temporary, store.path); err != nil {
		return err
	}
	store.owner = owner
	return nil
}
