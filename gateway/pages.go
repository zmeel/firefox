package main

import (
	"embed"
	"html/template"
	"log"
	"net/http"
)

//go:embed web
var webFolder embed.FS

var pages = template.Must(template.ParseFS(webFolder, "web/*.html"))

const contentPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; " +
	"connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"

func (gateway *Gateway) showLogin(w http.ResponseWriter, r *http.Request) {
	showPage(w, "login.html", map[string]bool{
		"HasPasskey":    gateway.passkeys.count() > 0,
		"WrongPassword": r.URL.Query().Has("fout"),
	})
}

func (gateway *Gateway) showPasskeys(w http.ResponseWriter, _ *http.Request) {
	showPage(w, "passkeys.html", map[string]int{"Count": gateway.passkeys.count()})
}

func showPage(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Security-Policy", contentPolicy)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := pages.ExecuteTemplate(w, name, data); err != nil {
		log.Print("Pagina tonen mislukt: ", err)
	}
}

// webFiles levert het script en de opmaak van de inlogpagina.
func webFiles() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Path[len(pathFiles):]
		if name != "passkey.js" && name != "style.css" {
			http.NotFound(w, r)
			return
		}
		http.ServeFileFS(w, r, webFolder, "web/"+name)
	})
}
