package httpapi

import (
	"embed"
	"io/fs"
	"net/http"
)

// adminAssetsFS embeds the admin web UI (index.html, admin.css, admin.js).
// The files live in admin_assets/ and are maintained separately from the Go
// code.
//
//go:embed admin_assets
var adminAssetsFS embed.FS

// handleAdminIndex serves the embedded admin single-page application for the
// exact path /admin/ (registered as "GET /admin/{$}"). Other paths below
// /admin/ fall through to the root JSON 404 handler.
func (s *Server) handleAdminIndex(w http.ResponseWriter, r *http.Request) {
	data, err := adminAssetsFS.ReadFile("admin_assets/index.html")
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// adminAssetsHandler serves /admin/assets/* from the embedded assets. It is
// registered as "GET /admin/assets/{path...}".
func (s *Server) adminAssetsHandler() http.Handler {
	sub, err := fs.Sub(adminAssetsFS, "admin_assets")
	if err != nil {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			s.internalError(w, r, err)
		})
	}
	fileServer := http.FileServer(http.FS(sub))
	return http.StripPrefix("/admin/assets", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		fileServer.ServeHTTP(w, r)
	}))
}
