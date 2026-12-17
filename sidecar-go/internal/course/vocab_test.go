package course

import (
	"os"
	"path/filepath"
	"testing"
)

func TestVocab(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "c")
	os.Mkdir(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "course.json"), []byte(`{}`), 0o644)
	store := NewStore([]Root{{Path: root}})
	problems := func() int {
		c, err := store.Course("c")
		if err != nil {
			t.Fatal(err)
		}
		return len(c.Problems)
	}
	if problems() != 0 {
		t.Fatal("vocab.json is optional")
	}
	for body, want := range map[string]int{
		`[{"term": "FCS", "definition": "d"}, {"term": "AS", "exact": ["AS"], "definition": "d"}]`: 0,
		`[{"term": "FCS", "definition": ""}]`:                                                      1,
		`[{"term": "", "definition": "d"}]`:                                                        1,
		`[{"term": "a", "aliases": ["b"], "definition": "d"}, {"term": "B", "definition": "d"}]`:   1,
		`[{"term": "a", "aliases": [" "], "definition": "d"}]`:                                     1,
		`{`: 1,
	} {
		os.WriteFile(filepath.Join(dir, VocabFile), []byte(body), 0o644)
		if got := problems(); got != want {
			t.Errorf("%s: %d problems, want %d", body, got, want)
		}
	}
}
