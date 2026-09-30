// Package webui serves the embedded browser interface for the file platform.
package webui

import (
	"embed"
	"net/http"
	"strconv"
)

const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'; object-src 'none'"

//go:embed assets/*
var assetFiles embed.FS

var (
	indexHTML = mustReadAsset("assets/index.html")
	appCSS    = mustReadAsset("assets/app.css")
	appJS     = mustReadAsset("assets/app.js")
	vueCSS    = mustReadAsset("assets/vue.css")
	vueJS     = mustReadAsset("assets/vue.js")
)

// Handler returns a concurrency-safe handler for the exact web UI routes.
func Handler() http.Handler {
	return http.HandlerFunc(serveHTTP)
}

func mustReadAsset(name string) []byte {
	contents, err := assetFiles.ReadFile(name)
	if err != nil {
		panic("webui: read embedded asset " + name + ": " + err.Error())
	}
	return contents
}

func serveHTTP(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w.Header())

	var contents []byte
	var contentType string
	var cacheControl string
	switch r.URL.Path {
	case "/":
		contents = indexHTML
		contentType = "text/html; charset=utf-8"
		cacheControl = "no-store"
	case "/assets/app.css":
		contents = appCSS
		contentType = "text/css; charset=utf-8"
		cacheControl = "public, max-age=300, must-revalidate"
	case "/assets/app.js":
		contents = appJS
		contentType = "text/javascript; charset=utf-8"
		cacheControl = "public, max-age=300, must-revalidate"
	case "/assets/vue.css":
		contents = vueCSS
		contentType = "text/css; charset=utf-8"
		cacheControl = "public, max-age=300, must-revalidate"
	case "/assets/vue.js":
		contents = vueJS
		contentType = "text/javascript; charset=utf-8"
		cacheControl = "public, max-age=300, must-revalidate"
	default:
		w.Header().Set("Cache-Control", "no-store")
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Cache-Control", cacheControl)
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(contents)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(contents)
}

func setSecurityHeaders(header http.Header) {
	header.Set("Content-Security-Policy", contentSecurityPolicy)
	header.Set("Cross-Origin-Opener-Policy", "same-origin")
	header.Set("Cross-Origin-Resource-Policy", "same-origin")
	header.Set("Permissions-Policy", "camera=(), geolocation=(), microphone=()")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "DENY")
}
