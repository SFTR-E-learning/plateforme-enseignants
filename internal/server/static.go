package server

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// serveSPA serves the built frontend (web/dist) with an SPA fallback to
// index.html. The same process serves the API, so there is no CORS setup.
func (a *App) serveSPA(w http.ResponseWriter, r *http.Request) {
	dist := a.distDir()
	upath := strings.TrimPrefix(r.URL.Path, "/")
	if upath == "" {
		upath = "index.html"
	}
	clean := filepath.Clean("/" + upath)
	file := filepath.Join(dist, clean)
	if st, err := os.Stat(file); err == nil && !st.IsDir() {
		http.ServeFile(w, r, file)
		return
	}
	// fallback index.html (routes are handled client side)
	if strings.HasPrefix(r.URL.Path, "/assets/") {
		http.NotFound(w, r)
		return
	}
	index := filepath.Join(dist, "index.html")
	if _, err := os.Stat(index); err != nil {
		http.Error(w, "Frontend non construit: lancer `npm run build` dans web/. Voir README.", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, index)
}

func (a *App) distDir() string {
	if d := strings.TrimSpace(os.Getenv("DIST_DIR")); d != "" {
		return d
	}
	for _, cand := range []string{"./web/dist", "../web/dist", filepath.Join(execDir(), "web", "dist")} {
		if st, err := os.Stat(filepath.Join(cand, "index.html")); err == nil && !st.IsDir() {
			return cand
		}
	}
	return "./web/dist"
}

func execDir() string {
	ex, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(ex)
}
