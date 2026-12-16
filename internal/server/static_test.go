package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Le binaire Go doit servir le SPA construit (web/dist) sur le meme port que
// l'API: verifiable ici avec DIST_DIR, sans reseau ni curl.
func TestSPAServing(t *testing.T) {
	ta := newTestApp(t)
	dist := t.TempDir()
	index := "<!doctype html><html lang=\"fr\"><head><meta charset=\"utf-8\">" +
		"<title>Plateforme</title></head><body><div id=\"root\"></div>" +
		"<script type=\"module\" src=\"/assets/app.js\"></script></body></html>"
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte(index), 0o644); err != nil {
		t.Fatalf("ecriture index: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dist, "assets"), 0o755); err != nil {
		t.Fatalf("dossier assets: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dist, "assets", "app.js"),
		[]byte("console.log('plateforme');"), 0o644); err != nil {
		t.Fatalf("ecriture asset: %v", err)
	}
	t.Setenv("DIST_DIR", dist)

	t.Run("racine sert le HTML", func(t *testing.T) {
		code, body, ct := ta.raw(http.MethodGet, "/", "", "")
		if code != http.StatusOK {
			t.Fatalf("GET / = %d, attendu 200", code)
		}
		if !strings.Contains(body, "<div id=\"root\"></div>") {
			t.Fatalf("index.html non servi: %q", body)
		}
		if !strings.Contains(ct, "text/html") {
			t.Fatalf("content-type = %q, attendu text/html", ct)
		}
	})

	t.Run("route SPA inconnue revient a index.html", func(t *testing.T) {
		code, body, _ := ta.raw(http.MethodGet, "/mes-fiches/atelier-1", "", "")
		if code != http.StatusOK {
			t.Fatalf("GET /mes-fiches = %d, attendu 200", code)
		}
		if !strings.Contains(body, "<div id=\"root\"></div>") {
			t.Fatalf("fallback index absent: %q", body)
		}
	})

	t.Run("asset statique sert le fichier", func(t *testing.T) {
		code, body, ct := ta.raw(http.MethodGet, "/assets/app.js", "", "")
		if code != http.StatusOK {
			t.Fatalf("GET /assets/app.js = %d, attendu 200", code)
		}
		if !strings.Contains(body, "plateforme") {
			t.Fatalf("contenu asset inattendu: %q", body)
		}
		if !strings.Contains(ct, "javascript") {
			t.Fatalf("content-type = %q, attendu javascript", ct)
		}
	})

	t.Run("asset manquant renvoie 404 et non le SPA", func(t *testing.T) {
		code, body, _ := ta.raw(http.MethodGet, "/assets/inexistant.js", "", "")
		if code != http.StatusNotFound {
			t.Fatalf("GET asset manquant = %d, attendu 404", code)
		}
		if strings.Contains(body, "id=\"root\"") {
			t.Fatal("un asset manquant ne doit pas renvoyer index.html")
		}
	})

	t.Run("api reste separate du SPA", func(t *testing.T) {
		code, _, _ := ta.raw(http.MethodGet, "/api/plans", "", "")
		if code != http.StatusOK {
			t.Fatalf("GET /api/plans = %d, attendu 200", code)
		}
	})

	t.Run("dist absent: message d'erreur explicite", func(t *testing.T) {
		t.Setenv("DIST_DIR", filepath.Join(t.TempDir(), "vide"))
		code, body, _ := ta.raw(http.MethodGet, "/", "", "")
		if code != http.StatusServiceUnavailable {
			t.Fatalf("GET / sans dist = %d, attendu 503", code)
		}
		if !strings.Contains(body, "npm run build") {
			t.Fatalf("message sans dist peu parlant: %q", body)
		}
	})
}
