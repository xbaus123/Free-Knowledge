package server

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"freeknowledge/engine/internal/course"
	"freeknowledge/engine/internal/progress"
)

// Vocab: the words a course comes with, plus the ones a learner saved. A
// learner can write their own definition of a course's word; deleting it
// brings the course's back.
func (s *Server) vocabRoutes(mux *http.ServeMux) {
	mux.Handle("GET /courses/{course}/vocab", s.requireToken(http.HandlerFunc(s.handleVocab)))
	mux.Handle("POST /courses/{course}/vocab", s.requireToken(http.HandlerFunc(s.handleAddVocab)))
	mux.Handle("PUT /courses/{course}/vocab/{id}", s.requireToken(http.HandlerFunc(s.handleUpdateVocab)))
	mux.Handle("DELETE /courses/{course}/vocab/{id}", s.requireToken(http.HandlerFunc(s.handleDeleteVocab)))
}

type vocabBody struct {
	Term       string `json:"term"`
	Definition string `json:"definition"`
	// Override confirms the learner means to replace the course's definition.
	Override bool `json:"override"`
}

type vocabEntry struct {
	// ID is negative for the course's own words, which can't be changed,
	// only overridden.
	ID         int64    `json:"id"`
	Term       string   `json:"term"`
	Aliases    []string `json:"aliases,omitempty"`
	Exact      []string `json:"exact,omitempty"`
	Definition string   `json:"definition"`
	// FromCourse: the course has this word. With a positive ID, the
	// definition is the learner's own version.
	FromCourse bool `json:"fromCourse,omitempty"`
}

// mergeVocab overlays a learner's words on the course's, alphabetically.
func mergeVocab(terms []course.VocabTerm, saved []progress.VocabEntry) []vocabEntry {
	out := make([]vocabEntry, 0, len(terms)+len(saved))
	owner := map[string]int{} // every name of a course word → its index
	for i, t := range terms {
		out = append(out, vocabEntry{ID: -int64(i) - 1, Term: t.Term, Aliases: t.Aliases, Exact: t.Exact, Definition: t.Definition, FromCourse: true})
		for _, name := range t.Names() {
			owner[course.VocabKey(name)] = i
		}
	}
	for _, e := range saved {
		if i, ok := owner[course.VocabKey(e.Term)]; ok && out[i].ID < 0 {
			out[i].ID, out[i].Definition = e.ID, e.Definition
			continue
		}
		out = append(out, vocabEntry{ID: e.ID, Term: e.Term, Definition: e.Definition})
	}
	slices.SortStableFunc(out, func(a, b vocabEntry) int { return cmp.Compare(course.VocabKey(a.Term), course.VocabKey(b.Term)) })
	return out
}

func (s *Server) handleVocab(w http.ResponseWriter, r *http.Request) {
	c, err := s.cfg.Courses.Course(r.PathValue("course"))
	if err != nil {
		writeCourseError(w, err)
		return
	}
	saved, err := s.cfg.Progress.Vocab(c.ID)
	if err != nil {
		writeVocabError(w, err)
		return
	}
	// A broken vocab.json is listed in the course's problems; the learner's
	// own words still work.
	terms, _ := c.Vocab()
	writeJSON(w, http.StatusOK, mergeVocab(terms, saved))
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
	if !body.Override {
		terms, _ := c.Vocab()
		key := course.VocabKey(body.Term)
		if slices.ContainsFunc(terms, func(t course.VocabTerm) bool {
			return slices.ContainsFunc(t.Names(), func(n string) bool { return course.VocabKey(n) == key })
		}) {
			writeVocabError(w, progress.ErrVocabExists)
			return
		}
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
