// Package grader runs a lesson's hidden tests against submitted code.
//
// The submission is written as solution.<ext> next to the lesson's
// solution_test.<ext> in a temp workspace, along with a small per-language
// harness. A lesson in several languages has a test file for each; every
// suite runs in its own workspace and the results are merged. Harnesses append one JSON record per test to $FK_RESULTS, keeping
// test results separate from the program's own stdout. Go and Rust use their
// toolchains' own test output instead.
package grader

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"freeknowledge/engine/internal/course"
	"freeknowledge/engine/internal/docker"
	"freeknowledge/engine/internal/runner"
)

//go:embed harness/*
var harnessFS embed.FS

type Status string

const (
	StatusPass  Status = "pass"
	StatusFail  Status = "fail"
	StatusError Status = "error"
	StatusSkip  Status = "skip"
	statusRun   Status = "run" // started but not finished; only seen in records
)

type TestResult struct {
	Name       string `json:"name"`
	Status     Status `json:"status"`
	Message    string `json:"message,omitempty"`
	DurationMs int64  `json:"durationMs"`
	// For failed equality assertions, when the harness can recover them:
	// the call under test with its arguments, and the compared values, each
	// formatted as source-like text in the lesson's language.
	Input    string `json:"input,omitempty"`
	Expected string `json:"expected,omitempty"`
	Actual   string `json:"actual,omitempty"`
}

type Result struct {
	runner.Result
	Passed bool         `json:"passed"`
	Tests  []TestResult `json:"tests"`
	// Docker is a docker lesson's image layers, Compose topology, and
	// container logs.
	Docker *docker.Report `json:"docker,omitempty"`
}

var ErrNoReference = errors.New("lesson has no reference solution")

type harness struct {
	files  map[string]string // workspace file → embedded harness file
	inline map[string]string // workspace file → literal contents
	// generate returns more files given the learner's source files (paths
	// with the language's extension), for harnesses that must list them.
	generate func(sources []string) map[string]string
	env      []string
	// compile may contain "{sources}", expanded to every source file.
	compile []string
	run     []string
	// parse extracts results from stdout instead of the results file.
	parse func(stdout string) []TestResult
	// display turns raw stdout into what the learner sees.
	display func(stdout string) string
}

var harnesses = map[string]harness{
	"python": {
		files: map[string]string{"fk_harness.py": "harness/fk_harness.py"},
		run:   []string{"python3", "-u", "fk_harness.py"},
	},
	"javascript": {
		files:  map[string]string{"fk_reporter.mjs": "harness/fk_reporter.mjs"},
		inline: map[string]string{"package.json": `{"type":"module"}` + "\n"},
		run:    []string{"node", "--test-reporter=./fk_reporter.mjs", "--test-reporter-destination=stderr", "solution_test.js"},
	},
	"c": {
		files:   map[string]string{"fk_test.h": "harness/fk_test.h"},
		compile: []string{"gcc", "-std=c17", "-Wall", "-O0", "-o", "{bin}", "{sources}", "solution_test.c", "-lm"},
		run:     []string{"{bin}"},
	},
	// Assembly is linked with C tests that declare its functions through
	// fk_asm.h, and with fk_check.s, which checks saved registers.
	"assembly": {
		files:   map[string]string{"fk_test.h": "harness/fk_test.h", "fk_asm.h": "harness/fk_asm.h", "fk_check.s": "harness/fk_check.s"},
		compile: slices.Concat([]string{"gcc", "-Wall", "-O0"}, runner.AssemblyFlags(), []string{"-o", "{bin}", "{sources}", "fk_check.s", "solution_test.c"}),
		run:     []string{"{bin}"},
	},
	"go": {
		inline:  map[string]string{"go.mod": "module lesson\n\ngo 1.21\n"},
		env:     []string{"GOTOOLCHAIN=local", "GOFLAGS=-mod=mod", "GOPROXY=off"},
		compile: []string{"go", "test", "-c", "-o", "{bin}", "."},
		run:     []string{"go", "tool", "test2json", "-p", "lesson", "{bin}", "-test.v=test2json"},
		parse:   parseGoTest,
		display: displayGoTest,
	},
	"rust": {
		generate: rustCrateRoot,
		compile:  []string{"rustc", "--edition=2021", "--test", "-o", "{bin}", "fk_lib.rs"},
		run:      []string{"{bin}", "--test-threads=1"},
		parse:    parseRustTest,
	},
}

// rustCrateRoot declares every source file as a module of one crate, so
// multi-file lessons work without the learner writing `mod` lines. Items in
// solution.rs are re-exported at the root for the tests' `use super::*`.
func rustCrateRoot(sources []string) map[string]string {
	var b strings.Builder
	b.WriteString("#![allow(dead_code, unused_imports)]\n")
	for _, src := range sources {
		if src == "solution.rs" {
			b.WriteString("#[path = \"solution.rs\"] mod solution;\npub use solution::*;\n")
			continue
		}
		fmt.Fprintf(&b, "#[path = %q] pub mod %s;\n", src, rustModName(src))
	}
	b.WriteString("#[cfg(test)] #[path = \"solution_test.rs\"] mod solution_test;\n")
	return map[string]string{"fk_lib.rs": b.String()}
}

// rustModName turns "utils/math.rs" into "utils_math".
func rustModName(path string) string {
	name := []byte(strings.TrimSuffix(path, ".rs"))
	for i, c := range name {
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			name[i] = '_'
		}
	}
	if len(name) > 0 && name[0] >= '0' && name[0] <= '9' {
		return "m_" + string(name)
	}
	return string(name)
}

// Grade runs the lesson's tests against code (the learner's solution.<ext>). Article lessons pass as soon
// as they're submitted (the learner marked them read); quizzes are graded
// with GradeAnswer instead.
func Grade(ctx context.Context, l *course.Lesson, code string, onOutput runner.OutputFunc) (Result, error) {
	if l.Kind == course.KindCode {
		lang, _ := runner.Lookup(l.Language)
		return GradeFiles(ctx, l, map[string]string{"solution" + lang.Ext: code}, onOutput)
	}
	return GradeFiles(ctx, l, nil, onOutput)
}

// GradeFiles runs the lesson's tests against the learner's files (path →
// content). Single-file lessons expect solution.<ext>; multi-file lessons
// take edits to their starter files, ignoring read-only ones.
func GradeFiles(ctx context.Context, l *course.Lesson, submitted map[string]string, onOutput runner.OutputFunc) (Result, error) {
	if !l.Valid() {
		return Result{}, fmt.Errorf("lesson %s/%s has problems: %s", l.CourseID, l.ID, strings.Join(l.Problems, "; "))
	}
	switch l.Kind {
	case course.KindCode:
	case course.KindArticle:
		return Result{Result: runner.Result{Phase: runner.PhaseRun}, Passed: true, Tests: []TestResult{{Name: "Read the article", Status: StatusPass}}}, nil
	case course.KindQuiz:
		return Result{}, errors.New("quiz lessons are graded by answer, not code")
	case course.KindDocker:
		files, err := workspaceFiles(l, runner.Language{}, submitted)
		if err != nil {
			return Result{}, err
		}
		return gradeDocker(ctx, l, files, onOutput), nil
	default:
		return Result{}, fmt.Errorf("lesson type %q can't be graded here", l.Kind)
	}
	primary, _ := runner.Lookup(l.Language)
	files, err := workspaceFiles(l, primary, submitted)
	if err != nil {
		return Result{}, err
	}
	if len(l.Tests) == 1 {
		return gradeSuite(ctx, l, l.Tests[0], files, onOutput)
	}
	return gradeSuites(ctx, l, files, onOutput)
}

// gradeSuites runs each language's tests in turn (a lesson in several
// languages) and merges the results, naming each test by its language.
func gradeSuites(ctx context.Context, l *course.Lesson, files map[string]string, onOutput runner.OutputFunc) (Result, error) {
	start := time.Now()
	merged := Result{Result: runner.Result{Phase: runner.PhaseRun}, Passed: true, Tests: []TestResult{}}
	var stdout, stderr, errs []string
	for _, suite := range l.Tests {
		name, _, _ := strings.Cut(suite.Language.Name, " (") // "JavaScript (Node)" → "JavaScript"
		header := fmt.Sprintf("── %s tests ──\n", name)
		if onOutput != nil {
			onOutput(runner.PhaseRun, "stdout", header)
		}
		r, err := gradeSuite(ctx, l, suite, files, onOutput)
		if err != nil {
			return Result{}, err
		}
		stdout = append(stdout, header+r.Stdout)
		if r.Stderr != "" {
			stderr = append(stderr, header+r.Stderr)
		}
		if r.Error != "" {
			errs = append(errs, name+": "+r.Error)
		}
		for _, t := range r.Tests {
			t.Name = name + " · " + t.Name
			merged.Tests = append(merged.Tests, t)
		}
		if !r.Passed {
			merged.Passed = false
			if merged.ExitCode == 0 {
				merged.Phase, merged.ExitCode = r.Phase, r.ExitCode
			}
		}
		merged.TimedOut = merged.TimedOut || r.TimedOut
		merged.Truncated = merged.Truncated || r.Truncated
		if ctx.Err() != nil {
			break
		}
	}
	if !merged.Passed && merged.ExitCode == 0 {
		merged.ExitCode = 1
	}
	merged.Stdout, merged.Stderr, merged.Error = strings.Join(stdout, "\n"), strings.Join(stderr, "\n"), strings.Join(errs, "; ")
	merged.DurationMs = time.Since(start).Milliseconds()
	return merged, nil
}

// gradeSuite runs one language's tests against files in a fresh workspace.
func gradeSuite(ctx context.Context, l *course.Lesson, suite course.TestSuite, files map[string]string, onOutput runner.OutputFunc) (Result, error) {
	lang := suite.Language
	h, ok := harnesses[lang.ID]
	if !ok {
		return Result{}, fmt.Errorf("no test harness for %s", lang.Name)
	}
	start := time.Now()
	finish := func(r Result) (Result, error) {
		r.DurationMs = time.Since(start).Milliseconds()
		return r, nil
	}
	if missing, msg := lang.Unavailable(); missing != "" {
		return finish(Result{Result: runner.Result{Phase: runner.PhaseCompile, ExitCode: -1, Error: msg}})
	}

	dir, err := os.MkdirTemp("", "fk-grade-*")
	if err != nil {
		return Result{}, fmt.Errorf("create workspace: %w", err)
	}
	defer os.RemoveAll(dir)
	sources, err := setupWorkspace(dir, suite, h, files)
	if err != nil {
		return Result{}, err
	}
	resultsPath := filepath.Join(dir, "fk_results.jsonl")
	env := append([]string{"FK_RESULTS=" + resultsPath}, h.env...)

	if len(h.compile) > 0 {
		var argv []string
		for _, a := range runner.ExpandBin(dir, h.compile) {
			if a == "{sources}" {
				for _, src := range sources {
					argv = append(argv, filepath.FromSlash(src))
				}
				continue
			}
			argv = append(argv, a)
		}
		res := runner.Exec(ctx, runner.Command{Dir: dir, Argv: argv, Env: env, Timeout: runner.CompileTimeout, Phase: runner.PhaseCompile}, onOutput)
		if res.ExitCode != 0 || res.TimedOut || ctx.Err() != nil {
			return finish(Result{Result: res, Tests: []TestResult{}})
		}
	}

	streamOut, flush := onOutput, func() {}
	if h.display != nil && onOutput != nil {
		streamOut, flush = lineFilter(onOutput, h.display)
	}
	res := runner.Exec(ctx, runner.Command{Dir: dir, Argv: runner.ExpandBin(dir, h.run), Env: env, Timeout: runner.ClampTimeout(l.TimeoutMs), Phase: runner.PhaseRun}, streamOut)
	flush()

	var tests []TestResult
	if h.parse != nil {
		tests = h.parse(res.Stdout)
	} else {
		tests = readResults(resultsPath)
	}
	if h.display != nil {
		res.Stdout = h.display(res.Stdout)
	}
	tests = finalize(tests, res)

	r := Result{Result: res, Tests: tests}
	r.Passed = res.ExitCode == 0 && !res.TimedOut && res.Error == "" && len(tests) > 0
	for _, t := range tests {
		if t.Status != StatusPass && t.Status != StatusSkip {
			r.Passed = false
		}
	}
	return finish(r)
}

// QuizResponse is a learner's answer to one quiz question: an option index
// (JSON number) for choice and true/false questions, the typed text (JSON
// string) for written ones, or the parts clicked (JSON array of numbers) for
// click ones.
type QuizResponse struct {
	Index  int
	Text   string
	IsText bool
	Parts  []int // nil unless it answers a click question
}

// Choice, Written, and Clicked build responses.
func Choice(i int) QuizResponse     { return QuizResponse{Index: i} }
func Written(s string) QuizResponse { return QuizResponse{Text: s, IsText: true} }
func Clicked(parts ...int) QuizResponse {
	return QuizResponse{Parts: append([]int{}, parts...)}
}

func (r *QuizResponse) UnmarshalJSON(b []byte) error {
	var i int
	if err := json.Unmarshal(b, &i); err == nil {
		*r = Choice(i)
		return nil
	}
	var parts []int
	if err := json.Unmarshal(b, &parts); err == nil {
		*r = Clicked(parts...)
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return errors.New("each answer must be an option number, the written text, or a list of parts")
	}
	*r = Written(s)
	return nil
}

func (r QuizResponse) MarshalJSON() ([]byte, error) {
	if r.IsText {
		return json.Marshal(r.Text)
	}
	if r.Parts != nil {
		return json.Marshal(r.Parts)
	}
	return json.Marshal(r.Index)
}

// maxWrittenAnswer caps a written answer's length.
const maxWrittenAnswer = 2000

// checkResponse grades one answer against its key. A wrong answer doesn't
// reveal the right one, so the learner can try again.
func checkResponse(q course.QuizQuestion, key course.QuizAnswer, i int, a QuizResponse) (TestResult, error) {
	t := TestResult{Name: fmt.Sprintf("Question %d", i+1), Status: StatusPass, Message: key.Explanation}
	var right bool
	if q.IsClick() {
		return checkClick(t, q, key, i, a)
	}
	if a.Parts != nil {
		return TestResult{}, fmt.Errorf("question %d isn't a click question", i+1)
	}
	if q.IsWritten() {
		if !a.IsText {
			return TestResult{}, fmt.Errorf("question %d needs a written answer", i+1)
		}
		if len(a.Text) > maxWrittenAnswer {
			return TestResult{}, fmt.Errorf("the answer to question %d is too long", i+1)
		}
		right = key.Accepts(a.Text)
	} else {
		if a.IsText || a.Index < 0 || a.Index >= len(q.Options) {
			return TestResult{}, fmt.Errorf("answer to question %d must be between 0 and %d", i+1, len(q.Options)-1)
		}
		right = a.Index == key.CorrectIndex
	}
	if !right {
		t.Status, t.Message = StatusFail, "Not quite. Try again."
	}
	return t, nil
}

// checkClick grades a click question: the learner must select exactly the
// right parts. With several to find, a wrong answer says whether anything
// selected is wrong or some are still missing, but not which.
func checkClick(t TestResult, q course.QuizQuestion, key course.QuizAnswer, i int, a QuizResponse) (TestResult, error) {
	if a.Parts == nil {
		return TestResult{}, fmt.Errorf("question %d needs a list of parts", i+1)
	}
	if !q.Multiple && len(a.Parts) > 1 {
		return TestResult{}, fmt.Errorf("question %d takes one part", i+1)
	}
	regions, err := q.Regions()
	if err != nil {
		return TestResult{}, fmt.Errorf("question %d %w", i+1, err)
	}
	selected := map[int]bool{}
	extra := false
	for _, p := range a.Parts {
		if p < 0 || p >= len(regions) || regions[p] == "" {
			return TestResult{}, fmt.Errorf("question %d has no part %d to click", i+1, p)
		}
		selected[p] = true
		extra = extra || !slices.Contains(key.CorrectParts, p)
	}
	switch {
	case !extra && len(selected) == len(key.CorrectParts):
		return t, nil
	case !q.Multiple || len(selected) == 0:
		t.Message = "Not quite. Try again."
	case extra:
		t.Message = "Not quite. Something you selected doesn't belong."
	default:
		t.Message = "Right so far, but there's more to find."
	}
	t.Status = StatusFail
	return t, nil
}

// GradeAnswers checks quiz answers (one per question) against the hidden
// solution.json. Each question gets a result: a correct one shows its
// explanation; a wrong one doesn't reveal the right answer.
func GradeAnswers(l *course.Lesson, answers []QuizResponse) (Result, error) {
	if !l.Valid() {
		return Result{}, fmt.Errorf("lesson %s/%s has problems: %s", l.CourseID, l.ID, strings.Join(l.Problems, "; "))
	}
	if l.Kind != course.KindQuiz {
		return Result{}, fmt.Errorf("lesson %s/%s isn't a quiz", l.CourseID, l.ID)
	}
	if len(answers) != len(l.Questions) {
		return Result{}, fmt.Errorf("expected %d answers, got %d", len(l.Questions), len(answers))
	}
	key, err := course.ReadQuizAnswers(l.ReferenceFile)
	if err != nil {
		return Result{}, err
	}
	r := Result{Result: runner.Result{Phase: runner.PhaseRun}, Passed: true, Tests: make([]TestResult, len(answers))}
	for i, a := range answers {
		t, err := checkResponse(l.Questions[i], key[i], i, a)
		if err != nil {
			return Result{}, err
		}
		if t.Status != StatusPass {
			r.Passed = false
		}
		r.Tests[i] = t
	}
	if !r.Passed {
		r.ExitCode = 1
	}
	return r, nil
}

// CheckAnswer checks one quiz answer, for quizzes with immediate feedback.
// Like GradeAnswers, a wrong answer doesn't reveal the right one.
func CheckAnswer(l *course.Lesson, question int, answer QuizResponse) (TestResult, error) {
	if l.Kind != course.KindQuiz || !l.Valid() {
		return TestResult{}, fmt.Errorf("lesson %s/%s isn't a working quiz", l.CourseID, l.ID)
	}
	if !l.ImmediateFeedback {
		return TestResult{}, errors.New("this quiz checks answers when you submit them all")
	}
	if question < 0 || question >= len(l.Questions) {
		return TestResult{}, fmt.Errorf("no question %d", question+1)
	}
	key, err := course.ReadQuizAnswers(l.ReferenceFile)
	if err != nil {
		return TestResult{}, err
	}
	return checkResponse(l.Questions[question], key[question], question, answer)
}

// Validate grades the lesson's reference solution. Authors use this to prove
// their tests pass before publishing.
func Validate(ctx context.Context, l *course.Lesson, onOutput runner.OutputFunc) (Result, error) {
	if l.Kind == course.KindDocker && l.Valid() {
		return validateDocker(ctx, l, onOutput)
	}
	lang, _ := runner.Lookup(l.Language)
	files := map[string]string{}
	if l.ReferenceFile != "" {
		code, err := os.ReadFile(l.ReferenceFile)
		if err != nil {
			return Result{}, err
		}
		files["solution"+lang.Ext] = string(code)
	}
	if l.Capabilities.MultiFile && l.ReferenceDir != "" {
		ref, err := course.ReadFileTree(l.ReferenceDir)
		if err != nil {
			return Result{}, fmt.Errorf("reference/: %w", err)
		}
		maps.Copy(files, ref)
	}
	if len(files) == 0 {
		return Result{}, ErrNoReference
	}
	return GradeFiles(ctx, l, files, onOutput)
}

// GradeStarter grades the lesson's starting files unchanged. Authors use it
// to confirm the tests don't already pass.
func GradeStarter(ctx context.Context, l *course.Lesson, onOutput runner.OutputFunc) (Result, error) {
	if l.Kind == course.KindDocker && l.Valid() {
		return starterDocker(ctx, l, onOutput)
	}
	if l.Capabilities.MultiFile {
		return GradeFiles(ctx, l, nil, onOutput)
	}
	return Grade(ctx, l, l.Starter, onOutput)
}

// ErrUnknownFile is returned for submitted files that aren't part of a
// multi-file lesson.
var ErrUnknownFile = errors.New("unknown file")

// workspaceFiles returns the learner's files to grade.
func workspaceFiles(l *course.Lesson, lang runner.Language, submitted map[string]string) (map[string]string, error) {
	if !l.Capabilities.MultiFile {
		code, ok := submitted["solution"+lang.Ext]
		if !ok {
			return nil, fmt.Errorf("the submission is missing solution%s", lang.Ext)
		}
		return map[string]string{"solution" + lang.Ext: code}, nil
	}
	files := make(map[string]string, len(l.Files))
	readOnly := map[string]bool{}
	for _, f := range l.Files {
		files[f.Path] = f.Content
		readOnly[f.Path] = f.ReadOnly
	}
	added := 0
	for _, path := range slices.Sorted(maps.Keys(submitted)) {
		content := submitted[path]
		if _, ok := files[path]; !ok {
			// Docker lessons let learners add files (a .dockerignore, an
			// entrypoint script, a compose override). Code lessons' graders
			// expect the lesson's files, so they don't.
			if l.Kind != course.KindDocker {
				return nil, fmt.Errorf("%w %q", ErrUnknownFile, path)
			}
			if !course.ValidFilePath(path) || course.ReservedFor(l.Kind, path) {
				return nil, fmt.Errorf("invalid file name %q", path)
			}
			if added++; added > MaxAddedFiles {
				return nil, fmt.Errorf("you can add at most %d files to a lesson", MaxAddedFiles)
			}
			if len(content) > MaxAddedFileBytes {
				return nil, fmt.Errorf("%s is larger than %d KB", path, MaxAddedFileBytes>>10)
			}
		}
		if !readOnly[path] { // locked files always come from the lesson
			files[path] = content
		}
	}
	return files, nil
}

// Limits on the files a learner adds to a Docker lesson.
const (
	MaxAddedFiles     = 20
	MaxAddedFileBytes = 256 << 10
)

// setupWorkspace writes the learner's files, the tests, and the harness into
// dir. It returns the source files (by extension), sorted.
func setupWorkspace(dir string, suite course.TestSuite, h harness, files map[string]string) ([]string, error) {
	lang := suite.Language
	write := func(name string, data []byte) error {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return err
		}
		return os.WriteFile(p, data, 0o600)
	}
	var sources []string
	for name, content := range files {
		if !course.ValidFilePath(name) || course.ReservedFilePath(name) {
			return nil, fmt.Errorf("invalid file name %q", name)
		}
		if err := write(name, []byte(content)); err != nil {
			return nil, err
		}
		if strings.HasSuffix(name, lang.Ext) {
			sources = append(sources, name)
		}
	}
	slices.Sort(sources)
	tests, err := os.ReadFile(suite.File)
	if err != nil {
		return nil, fmt.Errorf("read tests: %w", err)
	}
	if err := write(lang.TestFile(), tests); err != nil {
		return nil, err
	}
	for name, src := range h.files {
		data, err := harnessFS.ReadFile(src)
		if err != nil {
			return nil, err
		}
		if err := write(name, data); err != nil {
			return nil, err
		}
	}
	generated := maps.Clone(h.inline)
	if h.generate != nil {
		generated = h.generate(sources)
	}
	for name, data := range generated {
		if err := write(name, []byte(data)); err != nil {
			return nil, err
		}
	}
	return sources, nil
}

// readResults reads harness records; a later record for the same test
// replaces an earlier one (e.g. "run" → "pass").
func readResults(path string) []TestResult {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []TestResult
	index := map[string]int{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		var t TestResult
		if json.Unmarshal(sc.Bytes(), &t) != nil || t.Name == "" {
			continue
		}
		if i, ok := index[t.Name]; ok {
			out[i] = t
		} else {
			index[t.Name] = len(out)
			out = append(out, t)
		}
	}
	return out
}

// finalize marks tests that started but never reported as errors.
func finalize(tests []TestResult, res runner.Result) []TestResult {
	if tests == nil {
		tests = []TestResult{}
	}
	for i, t := range tests {
		if t.Status != statusRun {
			continue
		}
		tests[i].Status = StatusError
		switch {
		case res.TimedOut:
			tests[i].Message = "timed out"
		default:
			tests[i].Message = fmt.Sprintf("the program crashed during this test (exit code %d)", res.ExitCode)
		}
	}
	return tests
}
