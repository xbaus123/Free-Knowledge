package progress

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxTermLen       = 100
	maxDefinitionLen = 5000
)

var (
	ErrVocabExists   = errors.New("that word is already in this course's vocab")
	ErrVocabNotFound = errors.New("no such vocab word in this course")
)

// VocabError is an entry the learner needs to fix.
type VocabError struct{ msg string }

func (e VocabError) Error() string { return e.msg }

// VocabEntry is a word a learner saved, with the meaning it has in one course.
type VocabEntry struct {
	ID         int64     `json:"id"`
	Term       string    `json:"term"`
	Definition string    `json:"definition"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// cleanVocab tidies an entry and returns the key that makes a term unique:
// terms differing only in case or spacing are the same word.
func cleanVocab(term, definition string) (string, string, string, error) {
	term = strings.Join(strings.Fields(term), " ")
	definition = strings.TrimSpace(definition)
	switch {
	case !strings.ContainsFunc(term, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }):
		return "", "", "", VocabError{"enter a word or phrase"}
	case utf8.RuneCountInString(term) > maxTermLen:
		return "", "", "", VocabError{fmt.Sprintf("a word or phrase can be at most %d characters", maxTermLen)}
	case definition == "":
		return "", "", "", VocabError{"enter a definition"}
	case utf8.RuneCountInString(definition) > maxDefinitionLen:
		return "", "", "", VocabError{fmt.Sprintf("a definition can be at most %d characters", maxDefinitionLen)}
	}
	return term, strings.ToLower(term), definition, nil
}

// Vocab returns a course's words in alphabetical order.
func (s *Store) Vocab(courseID string) ([]VocabEntry, error) {
	rows, err := s.db.Query(`SELECT id, term, definition, updated_at FROM vocab WHERE course_id = ? ORDER BY term_key`, courseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VocabEntry{}
	for rows.Next() {
		var e VocabEntry
		var at int64
		if err := rows.Scan(&e.ID, &e.Term, &e.Definition, &at); err != nil {
			return nil, err
		}
		e.UpdatedAt = time.UnixMilli(at)
		out = append(out, e)
	}
	return out, rows.Err()
}

// AddVocab saves a new word. It returns ErrVocabExists rather than replace a
// definition the learner already wrote.
func (s *Store) AddVocab(courseID, term, definition string) (VocabEntry, error) {
	term, key, definition, err := cleanVocab(term, definition)
	if err != nil {
		return VocabEntry{}, err
	}
	now := s.now().UnixMilli()
	e := VocabEntry{Term: term, Definition: definition, UpdatedAt: time.UnixMilli(now)}
	err = s.db.QueryRow(`INSERT INTO vocab (course_id, term, term_key, definition, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (course_id, term_key) DO NOTHING RETURNING id`, courseID, term, key, definition, now).Scan(&e.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return VocabEntry{}, ErrVocabExists
	}
	return e, err
}

// UpdateVocab changes a word, its definition, or both.
func (s *Store) UpdateVocab(courseID string, id int64, term, definition string) (VocabEntry, error) {
	term, key, definition, err := cleanVocab(term, definition)
	if err != nil {
		return VocabEntry{}, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return VocabEntry{}, err
	}
	defer tx.Rollback()
	var taken bool
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM vocab WHERE course_id = ? AND term_key = ? AND id != ?)`, courseID, key, id).Scan(&taken); err != nil {
		return VocabEntry{}, err
	}
	if taken {
		return VocabEntry{}, ErrVocabExists
	}
	now := s.now().UnixMilli()
	res, err := tx.Exec(`UPDATE vocab SET term = ?, term_key = ?, definition = ?, updated_at = ? WHERE course_id = ? AND id = ?`,
		term, key, definition, now, courseID, id)
	if err != nil {
		return VocabEntry{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return VocabEntry{}, ErrVocabNotFound
	}
	return VocabEntry{ID: id, Term: term, Definition: definition, UpdatedAt: time.UnixMilli(now)}, tx.Commit()
}

// DeleteVocab removes a word, if the course has it.
func (s *Store) DeleteVocab(courseID string, id int64) error {
	_, err := s.db.Exec(`DELETE FROM vocab WHERE course_id = ? AND id = ?`, courseID, id)
	return err
}
