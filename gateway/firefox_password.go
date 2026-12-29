package main

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"strings"
)

// Deze map deelt het poortje met de Firefox-container.
const firefoxPasswordFile = "/shared/firefox-password"

// openFirefoxPassword geeft het interne wachtwoord tussen het poortje en
// Firefox. Het poortje maakt het zelf, zodat de Firefox-container jouw eigen
// wachtwoord nooit te zien krijgt.
func openFirefoxPassword(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err == nil && len(content) > 0 {
		return strings.TrimSpace(string(content)), nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	password := rand.Text() + rand.Text()
	return password, writeFileSafely(path, []byte(password))
}

// writeFileSafely schrijft eerst een tijdelijk bestand. Zo raakt bij een
// stroomstoring nooit het echte bestand beschadigd.
func writeFileSafely(path string, content []byte) error {
	temporary := path + ".new"
	if err := os.WriteFile(temporary, content, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}
