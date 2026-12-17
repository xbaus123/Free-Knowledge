package course

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// VocabFile is a course's optional word list, beside course.json:
//
//	[{"term": "Frame Check Sequence", "aliases": ["FCS"], "definition": "…"},
//	 {"term": "Autonomous system", "exact": ["AS"], "definition": "…"}]
//
// Learners click these words in the course's lessons to see what they mean.
const VocabFile = "vocab.json"

type VocabTerm struct {
	Term string `json:"term"`
	// Aliases are other names for the same thing, marked in lessons too.
	Aliases []string `json:"aliases,omitempty"`
	// Exact are names marked only when written in exactly this case, for
	// ones that are also ordinary words (AS, GET). May include the term.
	Exact      []string `json:"exact,omitempty"`
	Definition string   `json:"definition"`
}

// Names returns everything the term is called.
func (t VocabTerm) Names() []string {
	return append(append([]string{t.Term}, t.Aliases...), t.Exact...)
}

// VocabKey is what makes a word unique: case and spacing don't matter.
func VocabKey(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// Vocab reads the course's word list; a course without one has none.
func (c *Course) Vocab() ([]VocabTerm, error) {
	raw, err := os.ReadFile(filepath.Join(c.Dir, VocabFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var terms []VocabTerm
	if err := json.Unmarshal(raw, &terms); err != nil {
		return nil, fmt.Errorf("%s: %w", VocabFile, err)
	}
	owner := map[string]int{}
	for i, t := range terms {
		if VocabKey(t.Term) == "" || strings.TrimSpace(t.Definition) == "" {
			return nil, fmt.Errorf("%s: entry %d needs a term and a definition", VocabFile, i+1)
		}
		for _, name := range t.Names() {
			key := VocabKey(name)
			if key == "" {
				return nil, fmt.Errorf("%s: %q has an empty name", VocabFile, t.Term)
			}
			if j, ok := owner[key]; ok && j != i {
				return nil, fmt.Errorf("%s: %q is listed under both %q and %q", VocabFile, name, terms[j].Term, t.Term)
			}
			owner[key] = i
		}
	}
	return terms, nil
}
