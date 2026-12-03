package server

import (
	"errors"
	"net/http"
	"os"

	"freeknowledge/engine/internal/course"
)

// Lesson media. <img> and <video> can't send headers, so these routes take
// the token as ?token= (requireToken accepts either).
func (s *Server) assetRoutes(mux *http.ServeMux) {
	mux.Handle("GET /courses/{course}/assets/{path...}", s.requireToken(http.HandlerFunc(s.handleAsset)))
	mux.Handle("GET /courses/{course}/lessons/{lesson}/assets/{path...}", s.requireToken(http.HandlerFunc(s.handleAsset)))

	h := func(pattern string, fn http.HandlerFunc) {
		mux.Handle(pattern, s.requireToken(s.requireStudio(fn)))
	}
	h("GET /studio/courses/{course}/lessons/{lesson}/assets", s.handleListAssets)
	h("POST /studio/courses/{course}/assets", s.handleUploadAsset)
	h("POST /studio/courses/{course}/lessons/{lesson}/assets", s.handleUploadAsset)
	h("DELETE /studio/courses/{course}/assets/{path...}", s.handleDeleteAsset)
	h("DELETE /studio/courses/{course}/lessons/{lesson}/assets/{path...}", s.handleDeleteAsset)
}

// handleAsset serves a media file, with Range support so videos can seek.
func (s *Server) handleAsset(w http.ResponseWriter, r *http.Request) {
	rel := r.PathValue("path")
	p, err := s.cfg.Courses.AssetPath(r.PathValue("course"), r.PathValue("lesson"), rel)
	if err != nil {
		status := http.StatusNotFound
		if errors.Is(err, course.ErrSharedAssetsOff) {
			status = http.StatusForbidden
		}
		http.Error(w, err.Error(), status)
		return
	}
	f, err := os.Open(p)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", course.MediaType(rel))
	h.Set("X-Content-Type-Options", "nosniff")
	// SVGs can carry script. As <img> it never runs, but if one is ever
	// opened directly it gets no privileges.
	h.Set("Content-Security-Policy", "default-src 'none'; img-src data:; style-src 'unsafe-inline'; sandbox")
	// Revalidate every time (cheap 304s via Last-Modified) so a replaced
	// file shows up straight away in the Studio preview.
	h.Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, "", fi.ModTime(), f)
}

func (s *Server) handleListAssets(w http.ResponseWriter, r *http.Request) {
	list, err := s.cfg.Studio.Assets(r.PathValue("course"), r.PathValue("lesson"))
	if err != nil {
		writeStudioError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// handleUploadAsset stores the raw request body as a media file named by
// ?name=. There's no size limit: it streams to disk.
func (s *Server) handleUploadAsset(w http.ResponseWriter, r *http.Request) {
	a, err := s.cfg.Studio.SaveAsset(r.PathValue("course"), r.PathValue("lesson"), r.URL.Query().Get("name"), r.Body)
	if err != nil {
		writeStudioError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) handleDeleteAsset(w http.ResponseWriter, r *http.Request) {
	if err := s.cfg.Studio.DeleteAsset(r.PathValue("course"), r.PathValue("lesson"), r.PathValue("path")); err != nil {
		writeStudioError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
