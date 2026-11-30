package studio

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// writeDockerCourse writes a lint-mode docker lesson straight to disk (the
// Studio's Docker template comes later).
func writeDockerCourse(t *testing.T, s *Studio, reference bool) (string, string) {
	t.Helper()
	id, lid := "docker-pack", "01-lint"
	files := map[string]string{
		"course.json":                   `{"title": "Docker pack", "precache_images": ["alpine:3.20"], "lessons": ["01-lint"]}`,
		"01-lint/lesson.md":             "# Lint",
		"01-lint/config.json":           `{"type": "docker", "docker": {"mode": "dockerfile_lint", "lint_rules": {"require_non_root_user": true, "require_dockerignore": true, "dockerignore_entries": [".git"]}}}`,
		"01-lint/starter/Dockerfile":    "FROM alpine:3.20\n",
		"01-lint/starter/.dockerignore": "",
		"01-lint/starter/app/.env":      "PORT=8080\n",
	}
	if reference {
		files["01-lint/reference/Dockerfile"] = "FROM alpine:3.20\nUSER nobody\n"
		files["01-lint/reference/.dockerignore"] = ".git\n"
	}
	for name, body := range files {
		p := filepath.Join(s.Root, id, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return id, lid
}

func TestDockerLessonCheck(t *testing.T) {
	s := newStudio(t)
	id, lid := writeDockerCourse(t, s, false)
	d := must(s.CheckLesson(context.Background(), id, lid))
	if d.OK || d.Problem != "add reference/ files so the lesson can be checked" {
		t.Errorf("without reference: %+v", d.LessonCheck)
	}

	id, lid = writeDockerCourse(t, s, true)
	d = must(s.CheckLesson(context.Background(), id, lid))
	if !d.OK || d.Reference == nil || !d.Reference.Passed || d.Starter == nil || d.Starter.Passed || d.Warning != "" {
		t.Errorf("with reference: %+v", d.LessonCheck)
	}

	// A reference that doesn't pass blocks export.
	os.WriteFile(filepath.Join(s.Root, id, lid, "reference", "Dockerfile"), []byte("FROM alpine:3.20\n"), 0o644)
	if d := must(s.CheckLesson(context.Background(), id, lid)); d.OK {
		t.Errorf("failing reference should be a problem: %+v", d.LessonCheck)
	}
}

func TestDockerCourseDojoRoundTrip(t *testing.T) {
	s := newStudio(t)
	id, lid := writeDockerCourse(t, s, true)
	dest := filepath.Join(t.TempDir(), "docker.dojo")
	must(s.Export(context.Background(), id, dest, "test"))

	zr := must(zip.OpenReader(dest))
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	zr.Close()
	slices.Sort(names)
	want := []string{
		"01-lint/config.json", "01-lint/lesson.md",
		"01-lint/reference/.dockerignore", "01-lint/reference/Dockerfile",
		"01-lint/starter/.dockerignore", "01-lint/starter/Dockerfile", "01-lint/starter/app/.env",
		"course.json", "dojo.json",
	}
	if !slices.Equal(names, want) {
		t.Fatalf("archive contents:\n got %v\nwant %v", names, want)
	}

	other := newStudio(t)
	must(other.Import(dest, false))
	l := must(other.Courses.Lesson(id, lid))
	if !l.Valid() || len(l.Files) != 3 || l.Files[0].Path != ".dockerignore" {
		t.Fatalf("imported lesson: problems %v files %+v", l.Problems, l.Files)
	}
	c := must(other.Courses.Course(id))
	if !slices.Equal(c.PrecacheImages, []string{"alpine:3.20"}) {
		t.Errorf("precache_images after import: %v", c.PrecacheImages)
	}
	if d := must(other.CheckLesson(context.Background(), id, lid)); !d.OK {
		t.Errorf("imported lesson should check: %+v", d.LessonCheck)
	}
}

func TestPrecacheImagesSurviveCourseEdits(t *testing.T) {
	s := newStudio(t)
	id, _ := writeDockerCourse(t, s, true)
	// The course editor doesn't send precache_images: keep them.
	if err := s.UpdateCourse(id, CourseMeta{Title: "Renamed"}, nil); err != nil {
		t.Fatal(err)
	}
	c := must(s.Courses.Course(id))
	if c.Title != "Renamed" || !slices.Equal(c.PrecacheImages, []string{"alpine:3.20"}) {
		t.Errorf("after rename: %q %v", c.Title, c.PrecacheImages)
	}
	if err := s.UpdateCourse(id, CourseMeta{Title: "Renamed", PrecacheImages: []string{"busybox:1.36", "python:3.12-slim"}}, nil); err != nil {
		t.Fatal(err)
	}
	if c := must(s.Courses.Course(id)); !slices.Equal(c.PrecacheImages, []string{"busybox:1.36", "python:3.12-slim"}) {
		t.Errorf("after setting: %v", c.PrecacheImages)
	}
	if err := s.UpdateCourse(id, CourseMeta{Title: "Renamed", PrecacheImages: []string{}}, nil); err != nil {
		t.Fatal(err)
	}
	if c := must(s.Courses.Course(id)); len(c.PrecacheImages) != 0 {
		t.Errorf("after clearing: %v", c.PrecacheImages)
	}
	for _, bad := range []string{"", "alpine 3.20", "--privileged", "Alpine:3"} {
		if err := s.UpdateCourse(id, CourseMeta{Title: "x", PrecacheImages: []string{bad}}, nil); err == nil {
			t.Errorf("image %q should be rejected", bad)
		}
	}
}

func TestImportRejectsDotSegments(t *testing.T) {
	s := newStudio(t)
	for _, name := range []string{"l/starter/./Dockerfile", "l/starter/../../x", "l/reference/../config.json", "l/starter/.."} {
		dojo := zipOf(t, map[string]string{
			"dojo.json":   `{"format": 1, "id": "evil"}`,
			"course.json": `{"title": "Evil"}`,
			name:          "x",
		})
		if _, err := s.Import(dojo, false); err == nil {
			t.Errorf("%s: import should fail", name)
		}
	}
}
