package course

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestMediaRefs(t *testing.T) {
	md := "# Title\n\n" +
		"![a](assets/a.png) and ![b](./assets/sub/b.mp4 \"title\")\n" +
		"![c](<assets/c.webp>) ![shared](../assets/logo.svg)\n" +
		"![remote](https://example.com/x.png) ![other](images/x.png) ![doc](assets/notes.txt)\n" +
		"`![inline](assets/inline.png)`\n\n" +
		"```md\n![fenced](assets/fenced.png)\n```\n\n" +
		"![ref][r]\n\n[r]: assets/ref.gif\n" +
		"![a again](assets/a.png)\n"
	want := []AssetRef{
		{Path: "a.png"}, {Path: "sub/b.mp4"}, {Path: "c.webp"}, {Shared: true, Path: "logo.svg"}, {Path: "ref.gif"},
	}
	if got := MediaRefs(md); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestAssetPathRefusesEscapes(t *testing.T) {
	root := t.TempDir()
	c := filepath.Join(root, "c")
	os.MkdirAll(filepath.Join(c, "l1", "assets"), 0o755)
	os.WriteFile(filepath.Join(c, "course.json"), []byte(`{"title":"c","lessons":["l1"]}`), 0o644)
	os.WriteFile(filepath.Join(c, "l1", "lesson.md"), []byte("# l1"), 0o644)
	os.WriteFile(filepath.Join(c, "l1", "assets", "ok.png"), []byte("x"), 0o644)
	secret := filepath.Join(root, "secret.png")
	os.WriteFile(secret, []byte("s"), 0o644)
	os.Symlink(secret, filepath.Join(c, "l1", "assets", "link.png"))
	os.Symlink(root, filepath.Join(c, "l1", "assets", "dir"))
	s := NewStore([]Root{{Path: root, Source: "user"}})

	if _, err := s.AssetPath("c", "l1", "ok.png"); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"link.png", "dir/secret.png", "../lesson.md", "../../c/l1/assets/ok.png", "missing.png"} {
		if p, err := s.AssetPath("c", "l1", rel); err == nil {
			t.Errorf("%s: served %s", rel, p)
		}
	}
	if _, err := s.AssetPath("c", "", "ok.png"); err != ErrSharedAssetsOff {
		t.Errorf("shared while off: %v", err)
	}
	if _, err := s.AssetPath("c", "nope", "ok.png"); err != ErrNotFound {
		t.Errorf("unknown lesson: %v", err)
	}
}
