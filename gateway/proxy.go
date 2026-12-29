package main

import (
	"log"
	"net/http"
	"net/http/httputil"
	"slices"
	"strings"
)

const firefoxUser = "firefox"

// newFirefoxProxy stuurt ingelogde bezoekers door naar de Firefox-container.
func newFirefoxProxy(config Config) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			request.SetURL(config.FirefoxURL)
			request.Out.Host = request.In.Host
			request.Out.SetBasicAuth(firefoxUser, config.Password)
			removeGatewayCookies(request.Out)
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			log.Print("Firefox is niet bereikbaar: ", err)
			http.Error(w, "Firefox start nog op. Ververs de pagina over een halve minuut.", http.StatusBadGateway)
		},
	}
}

// removeGatewayCookies houdt jouw login geheim voor de Firefox-container.
func removeGatewayCookies(r *http.Request) {
	cookies := slices.DeleteFunc(r.Cookies(), func(cookie *http.Cookie) bool {
		return strings.HasPrefix(cookie.Name, "__Host-firefox-")
	})
	r.Header.Del("Cookie")
	for _, cookie := range cookies {
		r.AddCookie(cookie)
	}
}
