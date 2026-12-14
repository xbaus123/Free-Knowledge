package grader

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"freeknowledge/engine/internal/course"
	"freeknowledge/engine/internal/runner"
)

var store = course.NewStore([]course.Root{{Path: filepath.Join("..", "..", "..", "courses"), Source: "bundled"}})

func lesson(t *testing.T, id string) *course.Lesson {
	t.Helper()
	return courseLesson(t, "getting-started", id)
}

func courseLesson(t *testing.T, courseID, id string) *course.Lesson {
	t.Helper()
	l, err := store.Lesson(courseID, id)
	if err != nil {
		t.Fatal(err)
	}
	if !l.Valid() {
		t.Fatalf("lesson problems: %v", l.Problems)
	}
	lang, _ := runner.Lookup(l.Language)
	if missing, _ := lang.Unavailable(); missing != "" {
		t.Skipf("%s not installed", missing)
	}
	return l
}

// Every sample lesson: the reference passes and the starter fails.
func TestSampleCourse(t *testing.T) { testCodeLessons(t, "getting-started") }

func TestAssemblyCourse(t *testing.T) { testCodeLessons(t, "assembly") }

// The reference without its push rbx / pop rbx still returns the right
// sums, but its caller's rbx is lost.
func TestAssemblyRegisterCheck(t *testing.T) {
	l := courseLesson(t, "assembly", "04-stack-operations")
	ref, err := os.ReadFile(l.ReferenceFile)
	if err != nil {
		t.Fatal(err)
	}
	code := strings.NewReplacer("    push rbx", "", "    pop rbx", "").Replace(string(ref))
	res, err := Grade(context.Background(), l, code, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range res.Tests {
		want := StatusPass
		if tr.Name == "sum_of_squares_preserves_registers" {
			want = StatusFail
			if !strings.Contains(tr.Message, "sum_of_squares(3, 4) changed rbx without restoring it") {
				t.Errorf("unexpected message: %q", tr.Message)
			}
		}
		if tr.Status != want {
			t.Errorf("%s: got %s, want %s (%s)", tr.Name, tr.Status, want, tr.Message)
		}
	}
}

func testCodeLessons(t *testing.T, courseID string) {
	c, err := store.Course(courseID)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Problems) > 0 {
		t.Fatalf("course problems: %v", c.Problems)
	}
	for _, s := range c.Lessons {
		if s.Kind != course.KindCode {
			continue // articles and quizzes have their own tests below
		}
		t.Run(s.ID, func(t *testing.T) {
			t.Parallel()
			l := courseLesson(t, courseID, s.ID)

			ref, err := Validate(context.Background(), l, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !ref.Passed {
				t.Fatalf("reference should pass: %+v", ref)
			}

			starter, err := GradeStarter(context.Background(), l, nil)
			if err != nil {
				t.Fatal(err)
			}
			if starter.Passed {
				t.Fatalf("starter should fail: %+v", starter)
			}
			if starter.Phase == runner.PhaseRun {
				var failed int
				for _, tr := range starter.Tests {
					if tr.Status == StatusFail && tr.Message == "" {
						t.Errorf("failed test %q has no message", tr.Name)
					}
					if tr.Status == StatusFail {
						failed++
					}
				}
				if failed == 0 {
					t.Errorf("expected failing tests: %+v", starter.Tests)
				}
			}
		})
	}
}

func TestPythonPrintsStayInStdout(t *testing.T) {
	l := lesson(t, "01-python-greet")
	res, err := Grade(context.Background(), l, "print('debugging')\ndef greet(name):\n    return f'Hello, {name or \"world\"}!'\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Passed || strings.TrimSpace(res.Stdout) != "debugging" {
		t.Fatalf("got passed=%v stdout=%q", res.Passed, res.Stdout)
	}
	if res.Tests[0].Name != "greets someone by name" {
		t.Errorf("expected docstring as test name, got %q", res.Tests[0].Name)
	}
}

func TestPythonSyntaxErrorReportsTraceback(t *testing.T) {
	l := lesson(t, "01-python-greet")
	res, err := Grade(context.Background(), l, "def greet(name)\n    return 1\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Passed || len(res.Tests) != 0 || !strings.Contains(res.Stderr, "SyntaxError") {
		t.Fatalf("got %+v", res)
	}
}

func TestInfiniteLoopTimesOut(t *testing.T) {
	l := lesson(t, "01-python-greet")
	l.TimeoutMs = 500
	res, err := Grade(context.Background(), l, "def greet(name):\n    while True: pass\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Passed || !res.TimedOut {
		t.Fatalf("got %+v", res)
	}
}

func TestCCrashIsAttributedToTest(t *testing.T) {
	l := lesson(t, "04-c-max")
	res, err := Grade(context.Background(), l, "int max_of(const int *xs, int n) { return *(volatile int *)0; }\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Passed || len(res.Tests) == 0 || res.Tests[0].Status != StatusError || !strings.Contains(res.Tests[0].Message, "crashed") {
		t.Fatalf("got %+v", res)
	}
}

func TestCCompileError(t *testing.T) {
	l := lesson(t, "04-c-max")
	res, err := Grade(context.Background(), l, "int max_of(const int *xs, int n) { return }\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Phase != runner.PhaseCompile || res.Passed || res.Stderr == "" {
		t.Fatalf("got %+v", res)
	}
}

func TestGoStreamsReadableOutput(t *testing.T) {
	l := lesson(t, "03-go-reverse")
	code := "package lesson\n\nimport \"fmt\"\n\nfunc Reverse(s string) string {\n\tfmt.Println(\"reversing\", s)\n\treturn s\n}\n"
	var streamed strings.Builder
	res, err := Grade(context.Background(), l, code, func(_ runner.Phase, stream, chunk string) {
		if stream == "stdout" {
			streamed.WriteString(chunk)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(streamed.String(), `"Action"`) || !strings.Contains(streamed.String(), "reversing hello") {
		t.Fatalf("streamed output not filtered: %q", streamed.String())
	}
	if res.Stdout != streamed.String() {
		t.Errorf("final stdout %q != streamed %q", res.Stdout, streamed.String())
	}
	var names []string
	for _, tr := range res.Tests {
		names = append(names, tr.Name)
	}
	if strings.Join(names, ",") != "TestReverse/ascii,TestReverse/empty,TestReverse/unicode" {
		t.Errorf("want leaf subtests, got %v", names)
	}
}

func TestRustFailureMessage(t *testing.T) {
	l := lesson(t, "05-rust-fizzbuzz")
	res, err := Grade(context.Background(), l, l.Starter, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tr := range res.Tests {
		if tr.Name == "fizz" {
			if tr.Status != StatusFail || !strings.Contains(tr.Message, "left") {
				t.Fatalf("got %+v", tr)
			}
			return
		}
	}
	t.Fatalf("no fizz test in %+v", res.Tests)
}

func TestArticlePassesOnSubmit(t *testing.T) {
	l, err := store.Lesson("getting-started", "06-theory-article")
	if err != nil || !l.Valid() || l.Kind != course.KindArticle {
		t.Fatalf("lesson: %+v %v", l, err)
	}
	res, err := Grade(context.Background(), l, "", nil)
	if err != nil || !res.Passed {
		t.Fatalf("got %+v %v", res, err)
	}
}

func TestQuizAnswers(t *testing.T) {
	l, err := store.Lesson("getting-started", "07-knowledge-check")
	if err != nil || !l.Valid() || len(l.Questions) != 1 || len(l.Questions[0].Options) != 4 {
		t.Fatalf("lesson: %+v %v", l, err)
	}
	res, err := GradeAnswers(l, []QuizResponse{Choice(0)})
	if err != nil || !res.Passed || res.Tests[0].Name != "Question 1" || !strings.Contains(res.Tests[0].Message, "garbage collector") {
		t.Fatalf("correct answer should pass and explain: %+v %v", res, err)
	}
	res, err = GradeAnswers(l, []QuizResponse{Choice(2)})
	if err != nil || res.Passed || res.Tests[0].Status != StatusFail {
		t.Fatalf("wrong answer: %+v %v", res, err)
	}
	if strings.Contains(res.Tests[0].Message, "garbage") {
		t.Fatal("a wrong answer must not reveal the explanation")
	}
	for _, bad := range [][]QuizResponse{{Choice(-1)}, {Choice(4)}, {}, {Choice(0), Choice(1)}, {Written("Garbage Collection")}} {
		if _, err := GradeAnswers(l, bad); err == nil {
			t.Errorf("answers %v should be rejected", bad)
		}
	}
	if _, err := Grade(context.Background(), l, "0", nil); err == nil {
		t.Error("Grade should refuse quizzes")
	}
}

func TestCheckAnswerImmediately(t *testing.T) {
	l, err := store.Lesson("system-design", "46-back-of-the-envelope")
	if err != nil || !l.ImmediateFeedback {
		t.Fatalf("lesson: immediate=%v %v", l != nil && l.ImmediateFeedback, err)
	}
	res, err := CheckAnswer(l, 0, Choice(1))
	if err != nil || res.Status != StatusPass || !strings.Contains(res.Message, "86,400") {
		t.Fatalf("correct answer should pass and explain: %+v %v", res, err)
	}
	res, err = CheckAnswer(l, 0, Choice(2))
	if err != nil || res.Status != StatusFail || strings.Contains(res.Message, "86,400") {
		t.Fatalf("a wrong answer fails without revealing the explanation: %+v %v", res, err)
	}
	for _, bad := range [][2]int{{-1, 0}, {99, 0}, {0, -1}, {0, 4}} {
		if _, err := CheckAnswer(l, bad[0], Choice(bad[1])); err == nil {
			t.Errorf("%v should be rejected", bad)
		}
	}
	// Quizzes without immediate feedback only grade on submit.
	other, _ := store.Lesson("getting-started", "07-knowledge-check")
	if _, err := CheckAnswer(other, 0, Choice(0)); err == nil {
		t.Error("a quiz without immediate feedback should refuse single checks")
	}
}

func TestWrittenAndTrueFalseQuestions(t *testing.T) {
	dir := t.TempDir()
	lesson := filepath.Join(dir, "c", "q")
	if err := os.MkdirAll(lesson, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(lesson, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "c", "course.json"), []byte(`{"title": "C"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	write("lesson.md", "# Q\n")
	write("config.json", `{"type": "quiz", "immediate_feedback": true, "questions": [
		{"type": "true_false", "prompt": "Go is compiled."},
		{"type": "written", "prompt": "What does HTTP stand for?"}]}`)
	write("solution.json", `{"answers": [{"correct_index": 0},
		{"accepted_answers": ["HyperText Transfer Protocol"], "explanation": "Yes."}]}`)
	l, err := course.NewStore([]course.Root{{Path: dir, Source: "test"}}).Lesson("c", "q")
	if err != nil || !l.Valid() {
		t.Fatalf("lesson: %+v %v", l, err)
	}
	if got := l.Questions[0].Options; len(got) != 2 || got[0] != "True" {
		t.Fatalf("true/false options default to True/False: %v", got)
	}
	res, err := GradeAnswers(l, []QuizResponse{Choice(0), Written("  hypertext   transfer PROTOCOL ")})
	if err != nil || !res.Passed || res.Tests[1].Message != "Yes." {
		t.Fatalf("right answers (any case and spacing) pass: %+v %v", res, err)
	}
	res, err = GradeAnswers(l, []QuizResponse{Choice(1), Written("HTTPS")})
	if err != nil || res.Passed || res.Tests[0].Status != StatusFail || res.Tests[1].Status != StatusFail {
		t.Fatalf("wrong answers fail: %+v %v", res, err)
	}
	if r, err := CheckAnswer(l, 1, Written("")); err != nil || r.Status != StatusFail {
		t.Fatalf("an empty written answer fails: %+v %v", r, err)
	}
	if _, err := CheckAnswer(l, 1, Choice(0)); err == nil {
		t.Error("a written question needs text, not an option")
	}
	if _, err := CheckAnswer(l, 0, Written("True")); err == nil {
		t.Error("a true/false question needs an option, not text")
	}

	write("solution.json", `{"answers": [{"correct_index": 0}, {"correct_index": 0}]}`)
	if l, _ := course.NewStore([]course.Root{{Path: dir, Source: "test"}}).Lesson("c", "q"); l.Valid() {
		t.Error("a written question without accepted_answers is a problem")
	}
}

func TestClickQuestions(t *testing.T) {
	dir := t.TempDir()
	lesson := filepath.Join(dir, "c", "q")
	if err := os.MkdirAll(lesson, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(path, body string) {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	load := func(config, solution string) *course.Lesson {
		t.Helper()
		write(filepath.Join(lesson, "config.json"), `{"type": "quiz", "immediate_feedback": true, "questions": [`+config+`]}`)
		write(filepath.Join(lesson, "solution.json"), `{"answers": [`+solution+`]}`)
		l, err := course.NewStore([]course.Root{{Path: dir, Source: "test"}}).Lesson("c", "q")
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	write(filepath.Join(dir, "c", "course.json"), `{"title": "C"}`)
	write(filepath.Join(lesson, "lesson.md"), "# Q\n")

	l := load(`{"type": "click", "content": "«aa bb» «cc» dd"},
		{"type": "click", "multiple": true, "language": "c", "content": "one\n\nthree\nfour\n"}`,
		`{"correct_parts": [1], "explanation": "Yes."}, {"correct_parts": [0, 3]}`)
	if !l.Valid() {
		t.Fatalf("problems: %v", l.Problems)
	}
	res, err := GradeAnswers(l, []QuizResponse{Clicked(1), Clicked(3, 0)})
	if err != nil || !res.Passed || res.Tests[0].Message != "Yes." {
		t.Fatalf("right parts pass, in any order: %+v %v", res, err)
	}
	for _, tc := range []struct {
		question int
		answer   QuizResponse
		message  string
	}{
		{0, Clicked(0), "Try again"},
		{0, Clicked(), "Try again"},
		{1, Clicked(0), "more to find"},
		{1, Clicked(0, 0), "more to find"}, // a repeat doesn't count twice
		{1, Clicked(0, 2), "doesn't belong"},
		{1, Clicked(0, 2, 3), "doesn't belong"},
	} {
		r, err := CheckAnswer(l, tc.question, tc.answer)
		if err != nil || r.Status != StatusFail || !strings.Contains(r.Message, tc.message) {
			t.Errorf("question %d, %v: %+v %v", tc.question, tc.answer.Parts, r, err)
		}
	}
	for _, bad := range []struct {
		question int
		answer   QuizResponse
	}{{0, Clicked(0, 1)}, {0, Clicked(2)}, {0, Choice(1)}, {0, Written("cc")}, {1, Clicked(1)}, {1, Clicked(-1)}} {
		if _, err := CheckAnswer(l, bad.question, bad.answer); err == nil {
			t.Errorf("question %d should refuse %+v", bad.question, bad.answer)
		}
	}

	// Questions answered on the quiz's diagram.
	write(filepath.Join(lesson, "config.json"), `{"type": "quiz",
		"diagram": {"nodes": [{"id": "a", "label": "Laptop", "x": 0, "y": 0}, {"id": "b", "label": "Router", "x": 50, "y": 0}], "links": [["a", "b"]]},
		"questions": [{"type": "click", "on_diagram": true, "scene": {"at": "a"}}]}`)
	write(filepath.Join(lesson, "solution.json"), `{"answers": [{"correct_parts": [1]}]}`)
	j, err := course.NewStore([]course.Root{{Path: dir, Source: "test"}}).Lesson("c", "q")
	if err != nil || !j.Valid() || !j.ImmediateFeedback {
		t.Fatalf("journey: %+v %v", j, err)
	}
	if r, err := CheckAnswer(j, 0, Clicked(1)); err != nil || r.Status != StatusPass {
		t.Errorf("right device: %+v %v", r, err)
	}
	if r, err := CheckAnswer(j, 0, Clicked(0)); err != nil || r.Status != StatusFail {
		t.Errorf("wrong device: %+v %v", r, err)
	}
	if _, err := CheckAnswer(j, 0, Clicked(2)); err == nil {
		t.Error("a device that isn't there should be refused")
	}
	for name, c := range map[string]string{
		"on_diagram without one": `{"type": "click", "on_diagram": true}`,
		"scene without diagram":  `{"type": "click", "content": "a\nb", "scene": {"at": "a"}}`,
	} {
		if load(c, `{"correct_parts": [0]}`).Valid() {
			t.Errorf("%s: expected a problem", name)
		}
	}

	// Answers survive the trip to the client and back.
	var back []QuizResponse
	b, _ := json.Marshal([]QuizResponse{Clicked(3, 0), Clicked(), Choice(2), Written("x")})
	if err := json.Unmarshal(b, &back); err != nil || string(b) != `[[3,0],[],2,"x"]` || len(back[0].Parts) != 2 || back[1].Parts == nil {
		t.Errorf("round trip: %s %+v %v", b, back, err)
	}

	for name, c := range map[string][2]string{
		"no content":         {`{"type": "click"}`, `{"correct_parts": [0]}`},
		"one part":           {`{"type": "click", "content": "«a» b"}`, `{"correct_parts": [0]}`},
		"unclosed":           {`{"type": "click", "content": "«a» «b"}`, `{"correct_parts": [0]}`},
		"unopened":           {`{"type": "click", "content": "«a» b» «c»"}`, `{"correct_parts": [0]}`},
		"nested":             {`{"type": "click", "content": "«a «b»» «c»"}`, `{"correct_parts": [0]}`},
		"empty part":         {`{"type": "click", "content": "«a» «» «c»"}`, `{"correct_parts": [0]}`},
		"out of range":       {`{"type": "click", "content": "«a» «b»"}`, `{"correct_parts": [2]}`},
		"blank line":         {`{"type": "click", "content": "a\n\nb"}`, `{"correct_parts": [1]}`},
		"repeated":           {`{"type": "click", "multiple": true, "content": "a\nb"}`, `{"correct_parts": [1, 1]}`},
		"several, unflagged": {`{"type": "click", "content": "a\nb\nc"}`, `{"correct_parts": [0, 1]}`},
		"none correct":       {`{"type": "click", "content": "a\nb"}`, `{"correct_parts": []}`},
		"wrong key":          {`{"type": "click", "content": "a\nb"}`, `{"correct_index": 0}`},
		"parts for a choice": {`{"options": ["a", "b"]}`, `{"correct_parts": [0]}`},
	} {
		if load(c[0], c[1]).Valid() {
			t.Errorf("%s: expected a problem", name)
		}
	}
}

func testNamed(t *testing.T, res Result, name string) TestResult {
	t.Helper()
	for _, tr := range res.Tests {
		if tr.Name == name {
			return tr
		}
	}
	t.Fatalf("no test %q in %+v", name, res.Tests)
	return TestResult{}
}

func TestPythonFailureDetails(t *testing.T) {
	l := lesson(t, "01-python-greet")
	res, err := Grade(context.Background(), l, "def greet(name):\n    return 'Hi'\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	tr := testNamed(t, res, "greets someone by name")
	want := TestResult{Input: "greet('Ada')", Expected: "'Hello, Ada!'", Actual: "'Hi'"}
	if tr.Status != StatusFail || tr.Input != want.Input || tr.Expected != want.Expected || tr.Actual != want.Actual {
		t.Fatalf("got %+v, want details %+v", tr, want)
	}
	if !strings.Contains(tr.Message, "'Hi' != 'Hello, Ada!'") {
		t.Errorf("the assertion message should be kept: %q", tr.Message)
	}

	// An exception isn't an assertion: no details, just the traceback.
	res, err = Grade(context.Background(), l, "def greet(name):\n    raise ValueError('nope')\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	tr = testNamed(t, res, "greets someone by name")
	if tr.Status != StatusError || tr.Input != "" || tr.Expected != "" || tr.Actual != "" || !strings.Contains(tr.Message, "ValueError: nope") {
		t.Fatalf("got %+v", tr)
	}
}

func TestJavaScriptFailureDetails(t *testing.T) {
	l := lesson(t, "02-javascript-sum")
	res, err := Grade(context.Background(), l, "export function sum(numbers) { return 0; }\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	tr := testNamed(t, res, "sums a few numbers")
	if tr.Status != StatusFail || tr.Input != "sum([1, 2, 3])" || tr.Expected != "6" || tr.Actual != "0" || tr.Message == "" {
		t.Fatalf("got %+v", tr)
	}

	res, err = Grade(context.Background(), l, "export function sum(numbers) { throw new Error('nope'); }\n", nil)
	if err != nil {
		t.Fatal(err)
	}
	tr = testNamed(t, res, "sums a few numbers")
	if tr.Status != StatusFail || tr.Input != "" || tr.Expected != "" || tr.Actual != "" || tr.Message != "nope" {
		t.Fatalf("got %+v", tr)
	}
}

func TestReadResultsDetails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "results.jsonl")
	records := `{"name":"a","status":"fail","message":"5 != 6","durationMs":1,"input":"f(1)","expected":"6","actual":"5"}
{"name":"b","status":"fail","message":"boom","durationMs":2}
`
	if err := os.WriteFile(path, []byte(records), 0o644); err != nil {
		t.Fatal(err)
	}
	got := readResults(path)
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if got[0].Input != "f(1)" || got[0].Expected != "6" || got[0].Actual != "5" || got[0].Message != "5 != 6" {
		t.Errorf("details not parsed: %+v", got[0])
	}
	b, _ := json.Marshal(got[1])
	for _, field := range []string{"input", "expected", "actual"} {
		if strings.Contains(string(b), `"`+field+`"`) {
			t.Errorf("missing details should be omitted from %s", b)
		}
	}
}
