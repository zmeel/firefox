package main

import (
	"errors"
	"net/url"
	"os"
	"strings"
)

const minimumPasswordLength = 12

// Config bevat alles wat je in het bestand .env instelt.
type Config struct {
	Domain     string   // Bijvoorbeeld firefox.voorbeeld.nl
	Password   string   // Alleen nodig om je eerste passkey te maken
	FirefoxURL *url.URL // Intern adres van de Firefox-container
}

func loadConfig() (Config, error) {
	firefoxURL, err := url.Parse(os.Getenv("FIREFOX_URL"))
	if err != nil || firefoxURL.Host == "" {
		return Config{}, errors.New("FIREFOX_URL ontbreekt of klopt niet")
	}

	config := Config{
		Domain:     strings.ToLower(strings.TrimSpace(os.Getenv("FIREFOX_DOMAIN"))),
		Password:   strings.TrimRight(os.Getenv("FIREFOX_PASSWORD"), "\r\n"),
		FirefoxURL: firefoxURL,
	}
	return config, config.validate()
}

func (config Config) validate() error {
	if config.Domain == "" || strings.ContainsAny(config.Domain, "/: ") {
		return errors.New("FIREFOX_DOMAIN moet alleen de domeinnaam zijn, zoals firefox.voorbeeld.nl")
	}
	if len(config.Password) < minimumPasswordLength {
		return errors.New("FIREFOX_PASSWORD moet minstens 12 tekens hebben")
	}
	return nil
}

// origin is het adres zoals je browser het ziet. Een passkey werkt alleen daar.
func (config Config) origin() string {
	return "https://" + config.Domain
}
