# Firefox op je NAS

Een kleine, snelle en afgeschermde Firefox die je in je eigen browser opent.
Je logt in met een passkey: je vingerafdruk, gezicht of pincode.

```
jouw browser ──https──> tunnel ──> inlogpoortje ──> Firefox ──> internet
                                   (passkey)        (niet van buiten bereikbaar)
```

## Installeren

Je hebt een eigen domein nodig dat via https naar je NAS leidt, bijvoorbeeld met
een Cloudflare Tunnel. Passkeys werken alleen op een echt domein, niet op een
IP-adres.

1. Haal de code op je NAS, in een eigen map:

   ```bash
   sudo mkdir -p /volume1/docker/firefox-passkey && cd /volume1/docker/firefox-passkey && curl -fL https://github.com/zmeel/firefox/archive/refs/heads/main.tar.gz | sudo tar xz --strip-components=1
   ```

2. Maak het bestand `.env` en scherm het meteen af. Anders kunnen andere
   accounts op je NAS je wachtwoord lezen:

   ```bash
   sudo cp .env.example .env && sudo chmod 600 .env
   ```

   Vul daarna je domein en een wachtwoord in. Controleer op een Synology-NAS of
   het afschermen is gelukt. Je hoort `It's Linux mode` te zien:

   ```bash
   sudo /usr/syno/bin/synoacltool -get .env
   ```

3. Bouw en start alles vanuit die map. De eerste keer duurt het bouwen even:

   ```bash
   sudo docker compose up -d --build
   ```

4. Laat je tunnel verwijzen naar `http://localhost:3340`.
5. Open je domein, vul één keer je wachtwoord in en maak je passkey.

Zodra je passkey bestaat, werkt het wachtwoord niet meer op de inlogpagina.

## Dagelijks gebruik

| Ik wil… | Zo doe je dat |
|---|---|
| Een tweede apparaat toevoegen | Log in en open `/gateway/passkeys` op je domein |
| Een passkey verwijderen | Open `/gateway/passkeys` en kies *Verwijderen*. Andere apparaten worden dan uitgelogd |
| Uitloggen | Open `/gateway/passkeys` en kies *Uitloggen* of *Overal uitloggen* |
| Firefox bijwerken | `sudo docker compose build --pull && sudo docker compose up -d` |
| Terug naar een oudere Firefox | Vul `FIREFOX_VERSION` in `.env` in en werk daarna bij zoals hierboven |

Je moet opnieuw inloggen als Firefox 2 uur gesloten is geweest, en in elk geval
na 24 uur. Passkeys wijzigen kan alleen tot 5 minuten na het inloggen. Daarna
vraagt de pagina eerst om een bevestiging met je passkey.

### Passkey kwijt?

Verwijder alle passkeys en maak daarna een nieuwe met je wachtwoord:

```bash
sudo docker compose exec gateway /gateway reset-passkeys
sudo docker compose restart gateway
```

## Als er iets niet werkt

Bekijk de laatste meldingen:

```bash
sudo docker compose logs --tail 50
```

| Probleem | Oplossing |
|---|---|
| "Verzoek van een andere website geweigerd" | `FIREFOX_DOMAIN` is niet precies het adres in je browser |
| Lang laden en dan "Bad gateway" | De firewall van je NAS houdt de containers uit elkaar. Sta verkeer vanaf `172.16.0.0/12` toe |
| Haperend beeld via het internet | Open de zijbalk links en verhoog bij *Video* de CRF, bijvoorbeeld naar 30 |
| Firefox start steeds opnieuw op een oude NAS | Zie *Oude kernels* hieronder |

**Oude kernels.** Sommige NAS-systemen blokkeren functies die Firefox nodig heeft.
Voeg dan bij de service `firefox` onder `<<: *security` dit toe. Dit maakt de
afscherming zwakker, dus doe het alleen als het nodig is.

```yaml
    security_opt:
      - no-new-privileges:true
      - seccomp:unconfined
```

## Hoe het in elkaar zit

| Map | Inhoud |
|---|---|
| `firefox/` | De image met Firefox (van Mozilla) en Selkies, dat het beeld verstuurt |
| `gateway/` | Het inlogpoortje, geschreven in Go |
| `tests/` | Een test die alles doorloopt zoals een bezoeker |

**Snelheid.** Het beeld wordt op normale resolutie verstuurd in plaats van op
Retina-resolutie. Dat scheelt een NAS zonder videokaart het meeste werk.

**Veiligheid.** Beide containers draaien zonder rootrechten op een alleen-lezen
systeem. Je wachtwoord komt nooit in de Firefox-container: het poortje en Firefox
gebruiken onderling een eigen, willekeurig wachtwoord.

**Thuisnetwerk.** Je kunt in Firefox apparaten in je thuisnetwerk openen, zoals je
NAS. Websites mogen dat niet zomaar: Firefox houdt ze tegen of vraagt eerst om
toestemming. Die beveiliging staat vast in `firefox/policies.json`.

**Huisregel.** Functies zijn hooguit 20 regels lang. `tests/check-function-length.py`
controleert dat.
