package studio

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"freeknowledge/engine/internal/course"
)

func TestAssetName(t *testing.T) {
	for in, want := range map[string]string{
		"Screen Shot 2026.PNG": "screen-shot-2026.png",
		`C:\Users\me\clip.MP4`: "clip.mp4",
		"../../etc/photo.jpeg": "photo.jpg",
		"图.webp":               "media.webp",
		"diagram.svg":          "diagram.svg",
	} {
		if got := must(AssetName(in)); got != want {
			t.Errorf("AssetName(%q) = %q, want %q", in, got, want)
		}
	}
	for _, bad := range []string{"notes.txt", "script.html", "noext", "movie.mov"} {
		if _, err := AssetName(bad); err == nil {
			t.Errorf("AssetName(%q) should fail", bad)
		}
	}
}

func TestLessonAssets(t *testing.T) {
	s := newStudio(t)
	cid := must(s.CreateCourse(CourseMeta{Title: "Media"}))
	lid := must(s.CreateLesson(cid, "Pictures", "article", ""))

	a := must(s.SaveAsset(cid, lid, "Diagram.PNG", strings.NewReader("png-bytes")))
	b := must(s.SaveAsset(cid, lid, "diagram.png", strings.NewReader("second")))
	v := must(s.SaveAsset(cid, lid, "demo.mp4", strings.NewReader("video")))
	if a.Path != "diagram.png" || b.Path != "diagram-2.png" || !v.Video || a.Size != 9 {
		t.Fatalf("saved: %+v %+v %+v", a, b, v)
	}
	if _, err := s.SaveAsset(cid, lid, "empty.png", strings.NewReader("")); err == nil {
		t.Fatal("empty upload should fail")
	}
	list := must(s.Assets(cid, lid))
	if len(list.Lesson) != 3 || len(list.Course) != 0 || list.SharedAssets {
		t.Fatalf("list: %+v", list)
	}

	// Saving the lesson keeps its assets folder.
	src := must(s.Lesson(cid, lid))
	src.Markdown = "# Pictures\n\n![d](assets/diagram.png)\n\n![v](./assets/demo.mp4)\n"
	if err := s.SaveLesson(cid, src); err != nil {
		t.Fatal(err)
	}
	if len(must(s.Assets(cid, lid)).Lesson) != 3 {
		t.Fatal("saving the lesson dropped its assets")
	}
	if d := must(s.CheckLesson(context.Background(), cid, lid)); !d.OK {
		t.Fatalf("check: %+v", d.LessonCheck)
	}

	// A missing file blocks the check (and so export).
	if err := s.DeleteAsset(cid, lid, "demo.mp4"); err != nil {
		t.Fatal(err)
	}
	d := must(s.CheckLesson(context.Background(), cid, lid))
	if d.OK || !strings.Contains(d.Problem, "assets/demo.mp4") {
		t.Fatalf("missing media should fail the check: %+v", d.LessonCheck)
	}
	if err := s.DeleteAsset(cid, lid, "../config.json"); !errors.Is(err, course.ErrNotFound) {
		t.Fatalf("delete outside assets: %v", err)
	}
}

func TestSharedAssetsToggle(t *testing.T) {
	s := newStudio(t)
	cid := must(s.CreateCourse(CourseMeta{Title: "Shared"}))
	lid := must(s.CreateLesson(cid, "One", "article", ""))
	if _, err := s.SaveAsset(cid, "", "logo.png", strings.NewReader("x")); !errors.Is(err, course.ErrSharedAssetsOff) {
		t.Fatalf("shared upload while off: %v", err)
	}
	src := must(s.Lesson(cid, lid))
	src.Markdown = "# One\n\n![logo](../assets/logo.png)\n"
	must(0, s.SaveLesson(cid, src))
	if d := must(s.CheckLesson(context.Background(), cid, lid)); d.OK || !strings.Contains(d.Problem, "shared assets are off") {
		t.Fatalf("check while off: %+v", d.LessonCheck)
	}

	must(0, s.UpdateCourse(cid, CourseMeta{Title: "Shared", SharedAssets: true}, nil))
	must(s.SaveAsset(cid, "", "logo.png", strings.NewReader("x")))
	if d := must(s.CheckLesson(context.Background(), cid, lid)); !d.OK {
		t.Fatalf("check while on: %+v", d.LessonCheck)
	}
	if list := must(s.Assets(cid, lid)); !list.SharedAssets || len(list.Course) != 1 {
		t.Fatalf("list: %+v", list)
	}
	// The shared folder isn't mistaken for a lesson.
	c := must(s.Courses.Course(cid))
	if len(c.Lessons) != 1 || len(c.Problems) != 0 {
		t.Fatalf("course: %+v", c)
	}
	if p, err := s.Courses.AssetPath(cid, "", "logo.png"); err != nil || filepath.Base(p) != "logo.png" {
		t.Fatalf("AssetPath: %q %v", p, err)
	}
}

func TestExportImportWithMedia(t *testing.T) {
	s := newStudio(t)
	cid := must(s.CreateCourse(CourseMeta{Title: "Movie Night", SharedAssets: true}))
	lid := must(s.CreateLesson(cid, "Watch", "article", ""))
	big := bytes.Repeat([]byte{0xAB}, 12<<20) // bigger than the text-file limit
	must(s.SaveAsset(cid, lid, "clip.mp4", bytes.NewReader(big)))
	must(s.SaveAsset(cid, "", "logo.svg", strings.NewReader("<svg/>")))
	src := must(s.Lesson(cid, lid))
	src.Markdown = "# Watch\n\n![clip](assets/clip.mp4)\n![logo](../assets/logo.svg)\n"
	must(0, s.SaveLesson(cid, src))

	dest := filepath.Join(t.TempDir(), "movie.dojo")
	if _, err := s.Export(context.Background(), cid, dest, "test"); err != nil {
		t.Fatal(err)
	}
	zr := must(zip.OpenReader(dest))
	defer zr.Close()
	m := must(readManifest(&zr.Reader))
	if m.Format != DojoFormatMedia {
		t.Fatalf("format %d", m.Format)
	}
	names := map[string]uint16{}
	for _, f := range zr.File {
		names[f.Name] = f.Method
	}
	if names[lid+"/assets/clip.mp4"] != zip.Store {
		t.Fatalf("video should be stored uncompressed: %v", names)
	}
	if _, ok := names["assets/logo.svg"]; !ok {
		t.Fatalf("shared asset missing: %v", names)
	}

	must(0, s.DeleteCourse(cid))
	res := must(s.Import(dest, false))
	got := must(os.ReadFile(filepath.Join(s.Root, res.ID, lid, "assets", "clip.mp4")))
	if !bytes.Equal(got, big) {
		t.Fatal("video changed in the round trip")
	}
	if d := must(s.CheckLesson(context.Background(), res.ID, lid)); !d.OK {
		t.Fatalf("imported lesson: %+v", d.LessonCheck)
	}
}

func TestExportWithoutMediaStaysFormat1(t *testing.T) {
	s := newStudio(t)
	cid := must(s.CreateCourse(CourseMeta{Title: "Plain"}))
	must(s.CreateLesson(cid, "Read", "article", ""))
	dest := filepath.Join(t.TempDir(), "plain.dojo")
	must(s.Export(context.Background(), cid, dest, "test"))
	zr := must(zip.OpenReader(dest))
	defer zr.Close()
	if m := must(readManifest(&zr.Reader)); m.Format != DojoFormat {
		t.Fatalf("format %d", m.Format)
	}
}

func TestExportImportWithVocab(t *testing.T) {
	s := newStudio(t)
	cid := must(s.CreateCourse(CourseMeta{Title: "Words"}))
	must(s.CreateLesson(cid, "Read", "article", ""))
	vocab := []byte(`[{"term": "FCS", "definition": "A checksum."}]`)
	must(0, os.WriteFile(filepath.Join(s.Root, cid, course.VocabFile), vocab, 0o644))
	dest := filepath.Join(t.TempDir(), "words.dojo")
	must(s.Export(context.Background(), cid, dest, "test"))
	zr := must(zip.OpenReader(dest))
	defer zr.Close()
	if m := must(readManifest(&zr.Reader)); m.Format != DojoFormatVocab {
		t.Fatalf("format %d", m.Format)
	}
	must(0, s.DeleteCourse(cid))
	res := must(s.Import(dest, false))
	if got := must(os.ReadFile(filepath.Join(s.Root, res.ID, course.VocabFile))); !bytes.Equal(got, vocab) {
		t.Fatalf("vocab changed: %s", got)
	}
}

func TestImportRejectsBadMedia(t *testing.T) {
	s := newStudio(t)
	for _, name := range []string{
		"l1/assets/run.sh",
		"l1/assets/../config.json",
		"assets/x.html",
		"l1/other/pic.png",
	} {
		p := zipOf(t, map[string]string{
			"dojo.json":   `{"format":2,"id":"bad-media"}`,
			"course.json": `{"title":"x"}`,
			name:          "data",
		})
		if _, err := s.Import(p, false); err == nil {
			t.Errorf("%s: import should fail", name)
		}
	}
}
