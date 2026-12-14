package studio

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"freeknowledge/engine/internal/course"
	"freeknowledge/engine/internal/runner"
)

func newStudio(t *testing.T) *Studio {
	t.Helper()
	root := t.TempDir()
	store := course.NewStore([]course.Root{
		{Path: root, Source: "user"},
		{Path: filepath.Join("..", "..", "..", "courses"), Source: "bundled"},
	})
	return &Studio{Root: root, Courses: store}
}

// must unwraps (value, error); a panic fails the test with the error.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestTemplatesAreValidLessons(t *testing.T) {
	s := newStudio(t)
	id := must(s.CreateCourse(CourseMeta{Title: "Template Check"}))
	for _, lang := range []string{"python", "javascript", "go", "c", "rust"} {
		t.Run(lang, func(t *testing.T) {
			l, _ := runner.Lookup(lang)
			if _, err := exec.LookPath(l.Requires); err != nil {
				t.Skipf("%s not installed", l.Requires)
			}
			lid := must(s.CreateLesson(id, "Hello "+lang, "", lang))
			d := must(s.CheckLesson(context.Background(), id, lid))
			if !d.OK || d.Warning != "" {
				t.Fatalf("template should validate cleanly: %+v ref=%+v starter=%+v", d.LessonCheck, d.Reference, d.Starter)
			}
		})
	}
}

func TestCourseAndLessonEditing(t *testing.T) {
	s := newStudio(t)
	id := must(s.CreateCourse(CourseMeta{Title: "My First Course!"}))
	if id != "my-first-course" {
		t.Fatalf("slug: %q", id)
	}
	if id2 := must(s.CreateCourse(CourseMeta{Title: "My First Course"})); id2 != "my-first-course-2" {
		t.Fatalf("unique id: %q", id2)
	}

	a := must(s.CreateLesson(id, "Variables", "", "python"))
	b := must(s.CreateLesson(id, "Loops", "", "python"))
	if a != "01-variables" || b != "02-loops" {
		t.Fatalf("lesson ids: %s %s", a, b)
	}

	// Switching language replaces the files.
	src := must(s.Lesson(id, a))
	src.Language = "javascript"
	src.Starter, src.Tests, src.Reference = templates["javascript"].starter, templates["javascript"].tests, templates["javascript"].reference
	if err := s.SaveLesson(id, src); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(s.Root, id, a)
	if _, err := os.Stat(filepath.Join(dir, "starter.py")); !errors.Is(err, os.ErrNotExist) {
		t.Error("old starter.py should be removed")
	}
	if got := must(s.Lesson(id, a)); got.Language != "javascript" || !strings.Contains(got.Tests, "node:test") {
		t.Fatalf("reloaded: %+v", got)
	}

	// Reordering must list every lesson exactly once.
	if err := s.UpdateCourse(id, CourseMeta{Title: "Renamed"}, []string{b}); err == nil {
		t.Error("partial reorder should fail")
	}
	if err := s.UpdateCourse(id, CourseMeta{Title: "Renamed"}, []string{b, a}); err != nil {
		t.Fatal(err)
	}
	c := must(s.Courses.Course(id))
	if c.Title != "Renamed" || c.Lessons[0].ID != b {
		t.Fatalf("after update: %+v", c)
	}
	if c.Bookmarks {
		t.Error("bookmarks should be off unless the author turns them on")
	}
	if err := s.UpdateCourse(id, CourseMeta{Title: "Renamed", Bookmarks: true}, nil); err != nil {
		t.Fatal(err)
	}
	if c = must(s.Courses.Course(id)); !c.Bookmarks || c.Lessons[0].ID != b {
		t.Fatalf("turning bookmarks on: %+v", c)
	}

	if err := s.DeleteLesson(id, b); err != nil {
		t.Fatal(err)
	}
	c = must(s.Courses.Course(id))
	if len(c.Lessons) != 1 || c.Lessons[0].ID != a {
		t.Fatalf("after delete: %+v", c.Lessons)
	}
}

func TestBundledCoursesAreReadOnly(t *testing.T) {
	s := newStudio(t)
	if _, err := s.CreateLesson("getting-started", "x", "", "python"); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("want ErrReadOnly, got %v", err)
	}
	if err := s.DeleteCourse("getting-started"); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("want ErrReadOnly, got %v", err)
	}
	copyID := must(s.CopyCourse("getting-started"))
	c := must(s.Courses.Course(copyID))
	if c.Source != "user" || !strings.HasSuffix(c.Title, "(copy)") || len(c.Lessons) != 8 {
		t.Fatalf("copy: %+v", c)
	}
	if _, err := s.CreateLesson(copyID, "Extra", "", "python"); err != nil {
		t.Fatalf("copy should be editable: %v", err)
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not installed")
	}
	s := newStudio(t)
	id := must(s.CreateCourse(CourseMeta{Title: "Shareable", Author: "Ada"}))
	lid := must(s.CreateLesson(id, "Answer", "", "python"))
	// A stray file that must not be exported.
	os.WriteFile(filepath.Join(s.Root, id, lid, "notes.txt"), []byte("private"), 0o644)

	dest := filepath.Join(t.TempDir(), "shareable.dojo")
	must(s.Export(context.Background(), id, dest, "test"))

	zr := must(zip.OpenReader(dest))
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	zr.Close()
	slices.Sort(names)
	want := []string{"01-answer/config.json", "01-answer/lesson.md", "01-answer/reference.py", "01-answer/solution_test.py", "01-answer/starter.py", "course.json", "dojo.json"}
	if !slices.Equal(names, want) {
		t.Fatalf("archive contents:\n got %v\nwant %v", names, want)
	}

	other := newStudio(t)
	res := must(other.Import(dest, false))
	if res.ID != id || res.Title != "Shareable" || res.Lessons != 1 || res.Replaced {
		t.Fatalf("import: %+v", res)
	}
	var conflict *ErrConflict
	if _, err := other.Import(dest, false); !errors.As(err, &conflict) {
		t.Fatalf("second import should conflict, got %v", err)
	}
	if res := must(other.Import(dest, true)); !res.Replaced {
		t.Fatal("replace should report Replaced")
	}
	if d := must(other.CheckLesson(context.Background(), id, lid)); !d.OK {
		t.Fatalf("imported lesson should still validate: %+v", d.LessonCheck)
	}
}

func TestExportRequiresPassingReference(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not installed")
	}
	s := newStudio(t)
	id := must(s.CreateCourse(CourseMeta{Title: "Broken"}))
	lid := must(s.CreateLesson(id, "Bad", "", "python"))
	src := must(s.Lesson(id, lid))
	src.Reference = "def answer():\n    return 41\n"
	if err := s.SaveLesson(id, src); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "broken.dojo")
	checks, err := s.Export(context.Background(), id, dest, "test")
	if !errors.Is(err, ErrValidation) || len(checks) != 1 || checks[0].OK || checks[0].Problem == "" {
		t.Fatalf("got %v %+v", err, checks)
	}
	if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Error("no file should be written when validation fails")
	}
}

func zipOf(t *testing.T, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w := must(zw.Create(name))
		w.Write([]byte(body))
	}
	zw.Close()
	p := filepath.Join(t.TempDir(), "x.dojo")
	os.WriteFile(p, buf.Bytes(), 0o644)
	return p
}

func TestImportRejectsMaliciousArchives(t *testing.T) {
	manifest := `{"format":1,"id":"evil"}`
	cases := map[string]map[string]string{
		"zip slip":         {"dojo.json": manifest, "course.json": "{}", "../escape.txt": "x"},
		"absolute path":    {"dojo.json": manifest, "course.json": "{}", "/etc/evil": "x"},
		"nested too deep":  {"dojo.json": manifest, "course.json": "{}", "l/sub/starter.py": "x"},
		"unexpected file":  {"dojo.json": manifest, "course.json": "{}", "l/run.sh": "x"},
		"no manifest":      {"course.json": "{}"},
		"future format":    {"dojo.json": `{"format":99,"id":"evil"}`, "course.json": "{}"},
		"bad id":           {"dojo.json": `{"format":1,"id":"../evil"}`, "course.json": "{}"},
		"backslash":        {"dojo.json": manifest, "course.json": "{}", `l\..\..\x`: "x"},
		"no course.json":   {"dojo.json": manifest},
		"oversized lesson": {"dojo.json": manifest, "course.json": "{}", "l/lesson.md": strings.Repeat("x", maxFileBytes+1)},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			s := newStudio(t)
			if _, err := s.Import(zipOf(t, files), true); err == nil {
				t.Fatal("expected import to fail")
			}
			entries, _ := os.ReadDir(s.Root)
			for _, e := range entries {
				t.Errorf("left behind %q", e.Name())
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(s.Root), "escape.txt")); err == nil {
				t.Error("file escaped the course folder")
			}
		})
	}
}

func TestBundledDesignLessonValidates(t *testing.T) {
	s := newStudio(t)
	d := must(s.CheckLesson(context.Background(), "system-design", "48-scaling-out"))
	if !d.OK || d.Warning != "" || d.ReferenceSim == nil || !d.ReferenceSim.Passed || d.StarterSim == nil || d.StarterSim.Passed {
		t.Fatalf("got %+v", d)
	}
}

func TestDesignCourseExports(t *testing.T) {
	s := newStudio(t)
	id := must(s.CopyCourse("system-design"))
	dest := filepath.Join(t.TempDir(), "sd.dojo")
	must(s.Export(context.Background(), id, dest, "test"))
	zr := must(zip.OpenReader(dest))
	defer zr.Close()
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if !slices.Contains(names, "48-scaling-out/starter.json") || !slices.Contains(names, "48-scaling-out/solution.json") {
		t.Fatalf("archive: %v", names)
	}
}

func TestNonCodeLessonTemplatesValidate(t *testing.T) {
	s := newStudio(t)
	id := must(s.CreateCourse(CourseMeta{Title: "Mixed"}))
	for _, kind := range []string{course.KindArticle, course.KindQuiz, course.KindSystemDesign} {
		t.Run(kind, func(t *testing.T) {
			lid := must(s.CreateLesson(id, "New "+kind, kind, ""))
			d := must(s.CheckLesson(context.Background(), id, lid))
			if !d.OK || d.Warning != "" {
				t.Fatalf("template should validate cleanly: %+v", d.LessonCheck)
			}
			src := must(s.Lesson(id, lid))
			if src.Type != kind || !strings.Contains(src.Markdown, "New "+kind) {
				t.Fatalf("source: %+v", src)
			}
			// Saving the unchanged source works and keeps the lesson valid.
			if err := s.SaveLesson(id, src); err != nil {
				t.Fatal(err)
			}
			if d := must(s.CheckLesson(context.Background(), id, lid)); !d.OK {
				t.Fatalf("after save: %+v", d.LessonCheck)
			}
		})
	}
}

func TestQuizEditing(t *testing.T) {
	s := newStudio(t)
	id := must(s.CreateCourse(CourseMeta{Title: "Quizzes"}))
	lid := must(s.CreateLesson(id, "Check", course.KindQuiz, ""))
	src := must(s.Lesson(id, lid))
	if !src.SaveProgress {
		t.Error("new quizzes should save progress by default")
	}
	src.Questions = []QuestionSource{
		{Prompt: "2 + 2?", Options: []string{"3", "4"}, CorrectIndex: 1, Explanation: "Basic arithmetic."},
		{Type: course.QuestionTrueFalse, Prompt: "Is Go compiled?", Options: []string{"True", "False"}, CorrectIndex: 0},
		{Type: course.QuestionWritten, Prompt: "Name Go's mascot.", Options: []string{"stale"}, AcceptedAnswers: []string{" gopher ", "", "the gopher"}},
	}
	src.ImmediateFeedback = true
	src.SaveProgress = false
	if err := s.SaveLesson(id, src); err != nil {
		t.Fatal(err)
	}
	got := must(s.Lesson(id, lid))
	if len(got.Questions) != 3 || got.Questions[0].Explanation != "Basic arithmetic." || got.Questions[1].Prompt != "Is Go compiled?" || !got.ImmediateFeedback {
		t.Fatalf("round trip: %+v immediate=%v", got.Questions, got.ImmediateFeedback)
	}
	if got.SaveProgress {
		t.Error("turning save progress off should stick")
	}
	got.SaveProgress = true
	if err := s.SaveLesson(id, got); err != nil {
		t.Fatal(err)
	}
	if l := must(s.Courses.Lesson(id, lid)); !l.SaveProgress {
		t.Error("save_progress should reach the learner's lesson")
	}
	if q := got.Questions[0]; q.Type != course.QuestionChoice {
		t.Errorf("choice question type: %q", q.Type)
	}
	if q := got.Questions[1]; q.Type != course.QuestionTrueFalse || len(q.Options) != 2 || q.CorrectIndex != 0 {
		t.Errorf("true/false round trip: %+v", q)
	}
	if q := got.Questions[2]; q.Type != course.QuestionWritten || len(q.Options) != 0 || !slices.Equal(q.AcceptedAnswers, []string{"gopher", "the gopher"}) {
		t.Errorf("written round trip: %+v", q)
	}
	l := must(s.Courses.Lesson(id, lid))
	if !l.Valid() || len(l.Questions) != 3 || !l.ImmediateFeedback {
		t.Fatalf("learner view: %+v", l)
	}

	click := QuestionSource{Type: course.QuestionClick, Prompt: "Which?", Options: []string{"stale"}, Content: "a = 1\nb = 2\nc = 3\n", Language: "python", Multiple: true, CorrectParts: []int{2, 0}, Explanation: "Odd."}
	got.Questions = append(got.Questions, click)
	if err := s.SaveLesson(id, got); err != nil {
		t.Fatal(err)
	}
	if q := must(s.Lesson(id, lid)).Questions[3]; q.Type != course.QuestionClick || q.Content != "a = 1\nb = 2\nc = 3" || q.Language != "python" || !q.Multiple ||
		!slices.Equal(q.CorrectParts, []int{0, 2}) || len(q.Options) != 0 || q.Explanation != "Odd." {
		t.Errorf("click round trip: %+v", q)
	}
	if d := must(s.CheckLesson(context.Background(), id, lid)); !d.OK {
		t.Errorf("check with a click question: %+v", d.LessonCheck)
	}

	bad := map[string][]QuestionSource{
		"click, none correct": {{Type: course.QuestionClick, Content: "a\nb"}},
		"click, bad marks":    {{Type: course.QuestionClick, Content: "«a» «b", CorrectParts: []int{0}}},
		"no questions":        nil,
		"one option":          {{Options: []string{"only"}}},
		"empty option":        {{Options: []string{"a", " "}}},
		"bad index":           {{Options: []string{"a", "b"}, CorrectIndex: 2}},
		"no accepted":         {{Type: course.QuestionWritten, AcceptedAnswers: []string{" "}}},
		"bad type":            {{Type: "essay", Options: []string{"a", "b"}}},
	}
	for name, qs := range bad {
		src.Questions = qs
		if err := s.SaveLesson(id, src); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}

	src = must(s.Lesson(id, lid))
	src.Type = course.KindArticle
	if err := s.SaveLesson(id, src); err == nil {
		t.Error("changing a lesson's type should be refused")
	}
}

func TestJourneyEditing(t *testing.T) {
	s := newStudio(t)
	id := must(s.CreateCourse(CourseMeta{Title: "Journeys"}))
	lid := must(s.CreateLesson(id, "Trip", course.KindQuiz, ""))
	src := must(s.Lesson(id, lid))
	src.Diagram = &course.Diagram{
		Nodes: []course.DiagramNode{{ID: "a", Label: "Laptop", Kind: "laptop", X: 10, Y: 50}, {ID: "b", Label: "Router", X: 90, Y: 50, Detail: "10.0.0.1"}},
		Links: [][2]string{{"a", "b"}},
	}
	src.Questions = []QuestionSource{
		{Type: course.QuestionClick, Prompt: "Where next?", OnDiagram: true, Content: "stale", CorrectParts: []int{1},
			Scene: &course.Scene{At: "a", NewPacket: true, Note: "Leaving", Packet: []course.PacketField{{Name: "TTL", Value: "64"}},
				Tables: []course.SceneTable{{Name: "MAC table", Columns: []string{"MAC", "Port"}, Rows: [][]string{{"Laptop", "1"}}}}}},
		{Prompt: "TTL now?", Options: []string{"63", "64"}},
	}
	if err := s.SaveLesson(id, src); err != nil {
		t.Fatal(err)
	}
	got := must(s.Lesson(id, lid))
	q := got.Questions[0]
	if got.Diagram == nil || len(got.Diagram.Links) != 1 || got.Diagram.Nodes[1].Detail != "10.0.0.1" || !q.OnDiagram || q.Content != "" ||
		q.Scene == nil || !q.Scene.NewPacket || q.Scene.Tables[0].Rows[0][1] != "1" || q.Scene.Packet[0].Value != "64" || got.Questions[1].Scene != nil || !got.ImmediateFeedback {
		t.Fatalf("round trip: %+v %+v", got.Diagram, got.Questions)
	}
	if d := must(s.CheckLesson(context.Background(), id, lid)); !d.OK {
		t.Errorf("check: %+v", d.LessonCheck)
	}

	for name, breakIt := range map[string]func(*LessonSource){
		"no diagram":     func(l *LessonSource) { l.Diagram = nil },
		"one device":     func(l *LessonSource) { l.Diagram.Nodes, l.Diagram.Links = l.Diagram.Nodes[:1], nil },
		"same id twice":  func(l *LessonSource) { l.Diagram.Nodes[1].ID = "a" },
		"unnamed device": func(l *LessonSource) { l.Diagram.Nodes[1].Label = " " },
		"off the map":    func(l *LessonSource) { l.Diagram.Nodes[1].X = 101 },
		"dangling link":  func(l *LessonSource) { l.Diagram.Links[0][1] = "gone" },
		"packet nowhere": func(l *LessonSource) { l.Questions[0].Scene.At = "gone" },
		"unnamed field":  func(l *LessonSource) { l.Questions[0].Scene.Packet[0].Name = "" },
		"unnamed table":  func(l *LessonSource) { l.Questions[0].Scene.Tables[0].Name = "" },
		"uneven table":   func(l *LessonSource) { l.Questions[0].Scene.Tables[0].Rows[0] = []string{"Laptop"} },
		"repeated table": func(l *LessonSource) {
			s := l.Questions[0].Scene
			s.Tables = append(s.Tables, s.Tables[0])
		},
		"no such device": func(l *LessonSource) { l.Questions[0].CorrectParts = []int{2} },
	} {
		bad := must(s.Lesson(id, lid))
		breakIt(&bad)
		if err := s.SaveLesson(id, bad); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestMultiFileAuthoringAndExport(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not installed")
	}
	s := newStudio(t)
	id := must(s.CreateCourse(CourseMeta{Title: "Multi"}))
	lid := must(s.CreateLesson(id, "Helpers", "", "python"))

	// Turn on multi-file: the single file becomes solution.py.
	src := must(s.Lesson(id, lid))
	src.Capabilities = course.Capabilities{MultiFile: true, Scratchpad: true, Telemetry: true}
	if err := s.SaveLesson(id, src); err != nil {
		t.Fatal(err)
	}
	src = must(s.Lesson(id, lid))
	if len(src.StarterFiles) != 1 || src.StarterFiles["solution.py"] == "" || src.ReferenceFiles["solution.py"] == "" {
		t.Fatalf("after enabling multi-file: %+v / %+v", src.StarterFiles, src.ReferenceFiles)
	}

	// Add a locked helper the solution uses.
	src.StarterFiles["lib/consts.py"] = "ANSWER = 42\n"
	src.StarterFiles["solution.py"] = "from lib.consts import ANSWER\n\ndef answer():\n    pass\n"
	src.ReferenceFiles["solution.py"] = "from lib.consts import ANSWER\n\ndef answer():\n    return ANSWER\n"
	src.ReferenceFiles["lib/consts.py"] = "ANSWER = 0\n" // dropped: read-only files come from the starter
	src.Capabilities.ReadOnlyFiles = []string{"lib/consts.py"}
	if err := s.SaveLesson(id, src); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.Root, id, lid, "reference", "lib", "consts.py")); !errors.Is(err, os.ErrNotExist) {
		t.Error("read-only files shouldn't be saved in reference/")
	}
	d := must(s.CheckLesson(context.Background(), id, lid))
	if !d.OK || d.Warning != "" {
		t.Fatalf("check: %+v ref=%+v", d.LessonCheck, d.Reference)
	}
	l := must(s.Courses.Lesson(id, lid))
	if !l.Capabilities.Scratchpad || !l.Capabilities.Telemetry || len(l.Files) != 2 || !l.Files[0].ReadOnly {
		t.Fatalf("learner view: caps=%+v files=%+v", l.Capabilities, l.Files)
	}

	// Bad edits are refused.
	for name, mutate := range map[string]func(*LessonSource){
		"reserved name":     func(s *LessonSource) { s.StarterFiles["solution_test.py"] = "" },
		"traversal":         func(s *LessonSource) { s.StarterFiles["../x.py"] = "" },
		"unknown read-only": func(s *LessonSource) { s.Capabilities.ReadOnlyFiles = []string{"nope.py"} },
	} {
		bad := must(s.Lesson(id, lid))
		mutate(&bad)
		if err := s.SaveLesson(id, bad); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}

	quizID := must(s.CreateLesson(id, "Quiz", course.KindQuiz, ""))
	quiz := must(s.Lesson(id, quizID))
	quiz.Capabilities.MultiFile = true
	if err := s.SaveLesson(id, quiz); err == nil {
		t.Error("quizzes can't be multi-file")
	}

	// The archive carries the folders, and the import still validates.
	dest := filepath.Join(t.TempDir(), "multi.dojo")
	must(s.Export(context.Background(), id, dest, "test"))
	other := newStudio(t)
	must(other.Import(dest, false))
	if d := must(other.CheckLesson(context.Background(), id, lid)); !d.OK {
		t.Fatalf("imported lesson: %+v", d.LessonCheck)
	}

	// Turning multi-file off goes back to single files.
	src = must(s.Lesson(id, lid))
	src.Capabilities.MultiFile = false
	if err := s.SaveLesson(id, src); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.Root, id, lid, "starter")); !errors.Is(err, os.ErrNotExist) {
		t.Error("starter/ should be removed when multi-file is off")
	}
	if l := must(s.Courses.Lesson(id, lid)); l.Capabilities.ReadOnlyFiles != nil || len(l.Files) != 0 {
		t.Fatalf("single-file again: %+v", l.Capabilities)
	}
}

func TestDesignBudgetRoundTrip(t *testing.T) {
	s := newStudio(t)
	id := must(s.CreateCourse(CourseMeta{Title: "Budgets"}))
	lid := must(s.CreateLesson(id, "Cheap", course.KindSystemDesign, ""))
	src := must(s.Lesson(id, lid))
	src.MaxBudget = 80 // the template solution costs $90
	if err := s.SaveLesson(id, src); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(s.Root, id, lid, "config.json"))
	if !strings.Contains(string(raw), `"max_budget": 80`) {
		t.Fatalf("config.json: %s", raw)
	}
	d := must(s.CheckLesson(context.Background(), id, lid))
	if d.OK || !strings.Contains(d.Problem, "budget") {
		t.Fatalf("a solution over budget should fail the check: %+v", d.LessonCheck)
	}
}

func TestAddingALanguageToALesson(t *testing.T) {
	for _, tool := range []string{"python3", "node"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed", tool)
		}
	}
	s := newStudio(t)
	id := must(s.CreateCourse(CourseMeta{Title: "Full Stack"})) // no default language
	lid := must(s.CreateLesson(id, "Prices", "", "python"))
	src := must(s.Lesson(id, lid))
	if src.Language != "python" || len(src.Languages) != 1 {
		t.Fatalf("new lesson: %+v", src)
	}

	js := must(Template("javascript"))
	src.Languages = append(src.Languages, js.Language)
	src.LanguageTests = map[string]string{js.Language: js.Tests}
	if err := s.SaveLesson(id, src); err == nil {
		t.Fatal("two languages in a single-file lesson should be refused")
	}
	src.Capabilities.MultiFile = true
	src.StarterFiles = map[string]string{"solution.py": src.Starter, js.File: js.Starter}
	src.ReferenceFiles = map[string]string{"solution.py": src.Reference, js.File: js.Reference}
	if err := s.SaveLesson(id, src); err != nil {
		t.Fatal(err)
	}
	got := must(s.Lesson(id, lid))
	if !slices.Equal(got.Languages, []string{"python", "javascript"}) || !strings.Contains(got.LanguageTests["javascript"], "node:test") {
		t.Fatalf("reloaded: languages %v tests %v", got.Languages, got.LanguageTests)
	}
	check := must(s.CheckLesson(context.Background(), id, lid))
	if !check.OK || len(check.Reference.Tests) != 2 || check.Warning != "" {
		t.Fatalf("check: %+v", check)
	}

	// Dropping the language removes its tests.
	got.Languages = got.Languages[:1]
	got.ReferenceFiles = map[string]string{"solution.py": got.ReferenceFiles["solution.py"]}
	got.StarterFiles = map[string]string{"solution.py": got.StarterFiles["solution.py"]}
	if err := s.SaveLesson(id, got); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.Root, id, lid, "solution_test.js")); !errors.Is(err, os.ErrNotExist) {
		t.Error("solution_test.js should be removed with the language")
	}
	if l := must(s.Courses.Lesson(id, lid)); !l.Valid() || len(l.Languages) != 1 {
		t.Fatalf("after removing: %+v", l)
	}
	if _, err := Template("cobol"); err == nil {
		t.Error("unknown language template should fail")
	}
}

func TestOptionalLessons(t *testing.T) {
	s := newStudio(t)
	id := must(s.CreateCourse(CourseMeta{Title: "Optional"}))
	a := must(s.CreateLesson(id, "Core", course.KindArticle, ""))
	b := must(s.CreateLesson(id, "Challenge", course.KindArticle, ""))

	src := must(s.Lesson(id, b))
	if src.Optional {
		t.Error("new lessons should count toward the course")
	}
	src.Optional = true
	if err := s.SaveLesson(id, src); err != nil {
		t.Fatal(err)
	}
	if !must(s.Lesson(id, b)).Optional {
		t.Error("optional was lost on reload")
	}
	c := must(s.Courses.Course(id))
	if c.Lessons[0].ID != a || c.Lessons[0].Optional || !c.Lessons[1].Optional {
		t.Fatalf("course list: %+v", c.Lessons)
	}

	// Turning it off removes it from config.json.
	src.Optional = false
	if err := s.SaveLesson(id, src); err != nil {
		t.Fatal(err)
	}
	if b := must(os.ReadFile(filepath.Join(s.Root, id, b, "config.json"))); strings.Contains(string(b), "optional") {
		t.Errorf("config.json still mentions optional: %s", b)
	}
}
