package server

import (
	"errors"
	"net/http"
	"strconv"

	"freeknowledge/engine/internal/progress"
)

// Vocab: words a learner saved, each with its meaning in one course.
func (s *Server) vocabRoutes(mux *http.ServeMux) {
	mux.Handle("GET /courses/{course}/vocab", s.requireToken(http.HandlerFunc(s.handleVocab)))
	mux.Handle("POST /courses/{course}/vocab", s.requireToken(http.HandlerFunc(s.handleAddVocab)))
	mux.Handle("PUT /courses/{course}/vocab/{id}", s.requireToken(http.HandlerFunc(s.handleUpdateVocab)))
	mux.Handle("DELETE /courses/{course}/vocab/{id}", s.requireToken(http.HandlerFunc(s.handleDeleteVocab)))
}

type vocabBody struct {
	Term       string `json:"term"`
	Definition string `json:"definition"`
}

func (s *Server) handleVocab(w http.ResponseWriter, r *http.Request) {
	entries, err := s.cfg.Progress.Vocab(r.PathValue("course"))
	if err != nil {
		writeVocabError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entries)
}

func (s *Server) handleAddVocab(w http.ResponseWriter, r *http.Request) {
	// Check the course exists so words can't pile up for arbitrary IDs.
	c, err := s.cfg.Courses.Course(r.PathValue("course"))
	if err != nil {
		writeCourseError(w, err)
		return
	}
	var body vocabBody
	if !decodeBody(w, r, &body) {
		return
	}
	e, err := s.cfg.Progress.AddVocab(c.ID, body.Term, body.Definition)
	if err != nil {
		writeVocabError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

func (s *Server) handleUpdateVocab(w http.ResponseWriter, r *http.Request) {
	id, ok := vocabID(w, r)
	if !ok {
		return
	}
	var body vocabBody
	if !decodeBody(w, r, &body) {
		return
	}
	e, err := s.cfg.Progress.UpdateVocab(r.PathValue("course"), id, body.Term, body.Definition)
	if err != nil {
		writeVocabError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (s *Server) handleDeleteVocab(w http.ResponseWriter, r *http.Request) {
	id, ok := vocabID(w, r)
	if !ok {
		return
	}
	if err := s.cfg.Progress.DeleteVocab(r.PathValue("course"), id); err != nil {
		writeVocabError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func vocabID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeVocabError(w, progress.ErrVocabNotFound)
		return 0, false
	}
	return id, true
}

func writeVocabError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	var invalid progress.VocabError
	switch {
	case errors.As(err, &invalid):
		status = http.StatusBadRequest
	case errors.Is(err, progress.ErrVocabExists):
		status = http.StatusConflict
	case errors.Is(err, progress.ErrVocabNotFound):
		status = http.StatusNotFound
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
