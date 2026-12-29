// Het inlogpoortje van Firefox: je komt er alleen door met een passkey.
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"time"
)

const listenAddress = ":8080"

func main() {
	command := "start"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	if err := run(command); err != nil {
		log.Fatal("FOUT: ", err)
	}
}

func run(command string) error {
	switch command {
	case "start":
		return startGateway()
	case "reset-passkeys":
		return resetPasskeys()
	case "check-health":
		return checkHealth()
	default:
		return fmt.Errorf("onbekende opdracht %q", command)
	}
}

func startGateway() error {
	gateway, err := loadGateway()
	if err != nil {
		return err
	}

	// Geen totale tijdslimiet: de videoverbinding blijft uren open.
	server := &http.Server{
		Addr:              listenAddress,
		Handler:           gateway.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	log.Printf("Inlogpoortje staat klaar voor %s", gateway.config.origin())
	return server.ListenAndServe()
}

func loadGateway() (*Gateway, error) {
	config, err := loadConfig()
	if err != nil {
		return nil, err
	}
	passkeys, err := openPasskeyStore(passkeyFile)
	if err != nil {
		return nil, err
	}
	firefoxPassword, err := openFirefoxPassword(firefoxPasswordFile)
	if err != nil {
		return nil, err
	}
	return newGateway(config, passkeys, firefoxPassword)
}

// resetPasskeys is de nooduitgang als je je passkey kwijt bent.
func resetPasskeys() error {
	if err := os.Remove(passkeyFile); err != nil && !os.IsNotExist(err) {
		return err
	}
	fmt.Println("Alle passkeys zijn verwijderd. Herstart nu het poortje.")
	return nil
}

func checkHealth() error {
	client := http.Client{Timeout: 3 * time.Second}
	response, err := client.Get("http://127.0.0.1" + listenAddress + pathHealth)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("poortje antwoordt met %s", response.Status)
	}
	return nil
}
