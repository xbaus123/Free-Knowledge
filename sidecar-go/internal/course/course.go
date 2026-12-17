// Package course reads course packs from disk.
//
// Layout:
//
//	<root>/<course-id>/course.json
//	<root>/<course-id>/vocab.json                     (optional; see VocabFile)
//	<root>/<course-id>/<lesson-id>/lesson.md
//	<root>/<course-id>/<lesson-id>/config.json        (optional)
//	<root>/<course-id>/<lesson-id>/starter.<ext>      (optional; loaded into the editor)
//	<root>/<course-id>/<lesson-id>/solution_test.<ext>    (one per language; assembly is tested from C)
//	<root>/<course-id>/<lesson-id>/reference.<ext>    (optional; author's solution, used for validation)
//
// System design lessons ("type": "system-design" in config.json) use
// starter.json (the initial diagram) and solution.json (a reference design
// that must pass the simulator) instead of code and tests. Their
// config.json may describe the scenario in "simulation" (traffic, faults,
// goals, and which node types the canvas offers).
//
// Article lessons ("type": "article") are just lesson.md. Quiz lessons
// ("type": "quiz") list their questions in config.json and the answers in
// solution.json, which stays hidden:
//
//	config.json:   {"type": "quiz", "questions": [{"prompt": "…", "options": ["…", "…"]}]}
//	solution.json: {"answers": [{"correct_index": 0, "explanation": "…"}]}
//
// A question may set "type": "true_false" (options default to True/False;
// correct_index 0 is True) or "type": "written" (no options; the learner
// types an answer, matched against "accepted_answers" in solution.json,
// ignoring case and extra spaces):
//
//	config.json:   {"type": "written", "prompt": "…"}
//	solution.json: {"accepted_answers": ["…", "…"], "explanation": "…"}
//
// With "immediate_feedback": true, the learner's choice for each question is
// checked as soon as it's made, instead of all at once on submit. With
// "save_progress": true, answers are saved as the learner picks them, so
// leaving the quiz part-way through doesn't lose them.
//
// Any lesson may set "optional": true in config.json. Learners can open and
// complete it like any other, but it doesn't count toward finishing the course.
//
// Any lesson may enable optional capabilities in config.json:
//
//	"capabilities": {"scratchpad": true, "multi_file": true, "telemetry": true,
//	                 "read_only_files": ["helpers.py"]}
//
// A multi-file code lesson keeps its starting files in starter/ (any number,
// in subfolders if needed) and may overlay them with reference/ for
// validation. Files in read_only_files are shown locked, and grading always
// uses the lesson's copy of them.
//
// A single question may instead use top-level "options" with the question
// in lesson.md, and solution.json {"correct_index": 0, "explanation": "…"}.
//
// Folder names are the IDs. Lessons are ordered by course.json "lessons" if
// present, otherwise by folder name (use 01-, 02- prefixes).
//
// Packs are re-read on every call so authors see edits immediately.
package course

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"freeknowledge/engine/internal/docker"
	"freeknowledge/engine/internal/runner"
	"freeknowledge/engine/internal/simulator"
)

var (
	ErrNotFound = errors.New("not found")
	idPattern   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

// ValidID reports whether s is safe to use as a course or lesson folder name.
func ValidID(s string) bool { return idPattern.MatchString(s) && !strings.Contains(s, "..") }

// Root is a directory containing course folders.
type Root struct {
	Path   string
	Source string // "user" or "bundled"
}

type Store struct {
	roots []Root
}

// NewStore searches roots in order; an earlier root wins when two contain
// the same course ID, so user courses can override bundled ones.
func NewStore(roots []Root) *Store { return &Store{roots: roots} }

type courseFile struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Author      string `json:"author"`
	Version     string `json:"version"`
	Language    string `json:"language"`
	// Bookmarks lets learners mark a lesson (and how far down it they've
	// read) to come back to, whether or not they've completed it.
	Bookmarks bool     `json:"bookmarks"`
	Lessons   []string `json:"lessons"`
	// PrecacheImages are Docker images the course's lessons use, offered as
	// a one-click pull so lessons run without waiting on the network.
	PrecacheImages []string `json:"precache_images"`
	// SharedAssets turns on the course-level assets/ folder, whose images
	// and videos any lesson can show as ../assets/<file>.
	SharedAssets bool `json:"shared_assets"`
}

type lessonConfig struct {
	Title string `json:"title"`
	// Optional lessons don't count toward finishing the course.
	Optional bool   `json:"optional"`
	Language string `json:"language"`
	// Languages lists every language a code lesson uses, primary first;
	// each has its own solution_test.<ext>. Lessons with more than one
	// must be multi-file.
	Languages    []string `json:"languages"`
	Type         string   `json:"type"` // "code" (default) or "system-design"
	TimeoutMs    int      `json:"timeoutMs"`
	MaxLatencyMs int      `json:"maxLatencyMs"` // system design: p99 latency target
	MaxBudget    int      `json:"max_budget"`   // system design: monthly cost limit in dollars
	// Simulation is a system design lesson's scenario: traffic, faults,
	// goals, and the node types its canvas offers (see simulator.Scenario).
	Simulation json.RawMessage `json:"simulation"`
	Questions  []QuizQuestion  `json:"questions"` // quiz
	// Diagram turns a quiz into a journey across a network map.
	Diagram *Diagram `json:"diagram"`
	// ImmediateFeedback checks each quiz answer as soon as it's chosen.
	ImmediateFeedback bool `json:"immediate_feedback"`
	// SaveProgress keeps a quiz's answers as they're chosen, before submit.
	SaveProgress bool         `json:"save_progress"`
	Options      []string     `json:"options"` // quiz with one question (short form)
	Capabilities Capabilities `json:"capabilities"`
	// Docker configures a docker lesson's grading (see docker.Spec).
	Docker *docker.Spec `json:"docker"`
}

// Capabilities are optional per-lesson features.
type Capabilities struct {
	// Scratchpad offers a free-form code runner beside the lesson.
	Scratchpad bool `json:"scratchpad"`
	// MultiFile gives code lessons a file tree instead of a single file.
	MultiFile bool `json:"multi_file"`
	// Telemetry records local learning metrics (time, attempts, error kinds).
	Telemetry bool `json:"telemetry"`
	// ReadOnlyFiles are starter files learners can see but not edit.
	ReadOnlyFiles []string `json:"read_only_files,omitempty"`
}

// LessonFile is one file of a multi-file lesson's starting workspace.
type LessonFile struct {
	Path     string `json:"path"`
	Content  string `json:"content"`
	ReadOnly bool   `json:"readOnly,omitempty"`
}

// Limits for multi-file lessons.
const (
	MaxLessonFiles     = 100
	MaxLessonFileBytes = 1 << 20
	maxPathDepth       = 4
)

var pathSegment = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9._-]{0,63}$`)

// ValidFilePath reports whether p is a safe relative path for a lesson file:
// slash-separated, no "." or ".." segments, at most a few folders deep.
// Dotfiles such as .dockerignore and .env are allowed.
func ValidFilePath(p string) bool {
	parts := strings.Split(p, "/")
	if len(parts) > maxPathDepth || len(p) > 200 {
		return false
	}
	for _, seg := range parts {
		if seg == "." || !pathSegment.MatchString(seg) || strings.Contains(seg, "..") {
			return false
		}
	}
	return true
}

// ReservedFilePath reports names the grader writes itself (tests and
// harness files), which lesson files must not use.
func ReservedFilePath(p string) bool {
	base := filepath.Base(p)
	return p == "go.mod" || p == "package.json" || strings.HasPrefix(base, "solution_test.") || strings.HasPrefix(base, "fk_")
}

// ReservedFor is ReservedFilePath for a lesson kind. Docker lessons build
// their files as-is, so go.mod and package.json are ordinary app files; only
// the grader's own generated Compose files (.fk-…) are reserved.
func ReservedFor(kind, p string) bool {
	if kind == KindDocker {
		return strings.HasPrefix(filepath.Base(p), ".fk-")
	}
	return ReservedFilePath(p)
}

// ReadFileTree reads every regular file under root as a path→content map.
func ReadFileTree(root string) (map[string]string, error) {
	files := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if !ValidFilePath(rel) {
			return fmt.Errorf("invalid file name %q", rel)
		}
		if len(files) >= MaxLessonFiles {
			return fmt.Errorf("more than %d files", MaxLessonFiles)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() > MaxLessonFileBytes {
			return fmt.Errorf("%s is larger than 1 MB", rel)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files[rel] = string(b)
		return nil
	})
	return files, err
}

// QuizQuestion is the public part of a quiz question; answers live in
// solution.json.
type QuizQuestion struct {
	// Type is "" (multiple choice), QuestionTrueFalse, QuestionWritten, or
	// QuestionClick.
	Type    string   `json:"type,omitempty"`
	Prompt  string   `json:"prompt,omitempty"` // empty: the question is in lesson.md
	Options []string `json:"options,omitempty"`
	// Content is what a click question's learner clicks on; see Regions.
	Content string `json:"content,omitempty"`
	// Language highlights Content as code.
	Language string `json:"language,omitempty"`
	// Multiple: the learner selects every right part, not just one.
	Multiple bool `json:"multiple,omitempty"`
	// OnDiagram: the parts of a click question are the devices on the quiz's
	// diagram, in order, instead of parts of Content.
	OnDiagram bool `json:"on_diagram,omitempty"`
	// Scene is where the packet is during this question; see Diagram.
	Scene *Scene `json:"scene,omitempty"`

	devices []string // the diagram's device names; see Bind
}

// Quiz question types (multiple choice is the default, "").
const (
	QuestionChoice    = "choice"
	QuestionTrueFalse = "true_false"
	QuestionWritten   = "written"
	QuestionClick     = "click"
)

// TrueFalseOptions are a true/false question's options.
var TrueFalseOptions = []string{"True", "False"}

// IsWritten reports whether the learner types the answer.
func (q QuizQuestion) IsWritten() bool { return q.Type == QuestionWritten }

// IsClick reports whether the learner clicks parts of Content.
func (q QuizQuestion) IsClick() bool { return q.Type == QuestionClick }

// QuizAnswer is the hidden part of a quiz question.
type QuizAnswer struct {
	CorrectIndex int `json:"correct_index"`
	// AcceptedAnswers are the right answers to a written question.
	AcceptedAnswers []string `json:"accepted_answers,omitempty"`
	// CorrectParts are the right parts of a click question, from 0.
	CorrectParts []int  `json:"correct_parts,omitempty"`
	Explanation  string `json:"explanation,omitempty"` // shown after a correct answer
}

// MarshalJSON is how solution.json stores one answer: correct_index for
// choice questions, accepted_answers for written ones, correct_parts for
// click ones.
func (a QuizAnswer) MarshalJSON() ([]byte, error) {
	if len(a.CorrectParts) > 0 {
		return json.Marshal(struct {
			CorrectParts []int  `json:"correct_parts"`
			Explanation  string `json:"explanation,omitempty"`
		}{a.CorrectParts, a.Explanation})
	}
	if len(a.AcceptedAnswers) > 0 {
		return json.Marshal(struct {
			AcceptedAnswers []string `json:"accepted_answers"`
			Explanation     string   `json:"explanation,omitempty"`
		}{a.AcceptedAnswers, a.Explanation})
	}
	return json.Marshal(struct {
		CorrectIndex int    `json:"correct_index"`
		Explanation  string `json:"explanation,omitempty"`
	}{a.CorrectIndex, a.Explanation})
}

// NormalizeWritten is how written answers are compared: case and runs of
// whitespace don't matter.
func NormalizeWritten(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// Accepts reports whether text matches one of a written answer's accepted answers.
func (a QuizAnswer) Accepts(text string) bool {
	got := NormalizeWritten(text)
	if got == "" {
		return false
	}
	for _, want := range a.AcceptedAnswers {
		if NormalizeWritten(want) == got {
			return true
		}
	}
	return false
}

// Lesson kinds.
const (
	KindCode         = "code"
	KindSystemDesign = "system-design"
	KindArticle      = "article"
	KindQuiz         = "quiz"
	KindDocker       = "docker"
)

type Course struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Author      string `json:"author,omitempty"`
	Version     string `json:"version,omitempty"`
	Language    string `json:"language,omitempty"`
	// Bookmarks: learners can bookmark where they are in the course.
	Bookmarks bool `json:"bookmarks,omitempty"`
	// PrecacheImages are the Docker images the course needs locally.
	PrecacheImages []string `json:"precacheImages,omitempty"`
	// SharedAssets: lessons can show media from the course's assets/.
	SharedAssets bool            `json:"sharedAssets,omitempty"`
	Source       string          `json:"source"`
	Lessons      []LessonSummary `json:"lessons"`
	Problems     []string        `json:"problems,omitempty"`
	Dir          string          `json:"-"`
}

type LessonSummary struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Language string `json:"language"` // a code lesson's primary language
	// Languages are all of a code lesson's languages, primary first.
	Languages []string `json:"languages,omitempty"`
	Kind      string   `json:"kind"`
	// Optional: the lesson doesn't count toward finishing the course.
	Optional bool     `json:"optional,omitempty"`
	Problems []string `json:"problems,omitempty"`
}

// Lesson is everything the UI needs to show a lesson. Test and reference
// files are paths only and are never sent to the frontend.
type Lesson struct {
	LessonSummary
	CourseID     string `json:"courseId"`
	Markdown     string `json:"markdown"`
	Starter      string `json:"starter"` // code, or diagram JSON for system design
	TimeoutMs    int    `json:"timeoutMs"`
	MaxLatencyMs int    `json:"maxLatencyMs,omitempty"`
	MaxBudget    int    `json:"maxBudget,omitempty"`
	// Simulation is the raw scenario (system design); see DesignOptions.
	Simulation json.RawMessage `json:"simulation,omitempty"`
	Questions  []QuizQuestion  `json:"questions,omitempty"`
	// Diagram: the quiz is a journey, shown one question at a time.
	Diagram *Diagram `json:"diagram,omitempty"`
	// ImmediateFeedback: quiz answers are checked one at a time as they're
	// chosen, instead of all together on submit.
	ImmediateFeedback bool `json:"immediateFeedback,omitempty"`
	// SaveProgress: quiz answers are saved as they're chosen, so a
	// half-finished quiz picks up where the learner left off.
	SaveProgress bool         `json:"saveProgress,omitempty"`
	Capabilities Capabilities `json:"capabilities"`
	// Docker is a docker lesson's grading setup (paths and assertions).
	Docker *docker.Spec `json:"docker,omitempty"`
	// Files is the starting workspace of a multi-file code lesson.
	Files []LessonFile `json:"files,omitempty"`
	Dir   string       `json:"-"`
	// ReferenceDir overlays Files for validation (multi-file lessons).
	ReferenceDir string `json:"-"`
	// Tests has one suite per language, primary first.
	Tests         []TestSuite `json:"-"`
	ReferenceFile string      `json:"-"`
	// sharedAssets is the course's SharedAssets, for MissingMedia.
	sharedAssets bool
}

// TestSuite is a code lesson's tests in one language.
type TestSuite struct {
	Language runner.Language
	File     string
}

// Valid reports whether the lesson can be graded.
func (l *Lesson) Valid() bool { return len(l.Problems) == 0 }

// List returns every course across all roots, without lesson bodies.
func (s *Store) List() []Course {
	var out []Course
	seen := map[string]bool{}
	for _, root := range s.roots {
		entries, err := os.ReadDir(root.Path)
		if err != nil {
			continue // a missing user dir is normal on first launch
		}
		for _, e := range entries {
			if !e.IsDir() || !ValidID(e.Name()) || seen[e.Name()] {
				continue
			}
			c, err := loadCourse(root, e.Name())
			if errors.Is(err, ErrNotFound) {
				continue // not a course folder
			}
			seen[e.Name()] = true
			out = append(out, *c)
		}
	}
	return out
}

func (s *Store) Course(id string) (*Course, error) {
	if !ValidID(id) {
		return nil, ErrNotFound
	}
	for _, root := range s.roots {
		c, err := loadCourse(root, id)
		if err == nil {
			return c, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return nil, err
		}
	}
	return nil, ErrNotFound
}

func (s *Store) Lesson(courseID, lessonID string) (*Lesson, error) {
	c, err := s.Course(courseID)
	if err != nil {
		return nil, err
	}
	if !ValidID(lessonID) || !slices.ContainsFunc(c.Lessons, func(l LessonSummary) bool { return l.ID == lessonID }) {
		return nil, ErrNotFound
	}
	return loadLesson(c, lessonID)
}

func loadCourse(root Root, id string) (*Course, error) {
	dir := filepath.Join(root.Path, id)
	raw, err := os.ReadFile(filepath.Join(dir, "course.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c := &Course{ID: id, Source: root.Source, Dir: dir, Lessons: []LessonSummary{}}
	var cf courseFile
	if err := json.Unmarshal(raw, &cf); err != nil {
		c.Title = id
		c.Problems = append(c.Problems, "course.json: "+err.Error())
		return c, nil
	}
	c.Title, c.Description, c.Author, c.Version, c.Language = cf.Title, cf.Description, cf.Author, cf.Version, cf.Language
	c.Bookmarks, c.PrecacheImages, c.SharedAssets = cf.Bookmarks, cf.PrecacheImages, cf.SharedAssets
	if c.Title == "" {
		c.Title = id
	}

	if _, err := c.Vocab(); err != nil {
		c.Problems = append(c.Problems, err.Error())
	}

	ids := cf.Lessons
	if len(ids) == 0 {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if e.IsDir() && ValidID(e.Name()) && e.Name() != AssetsDir {
				ids = append(ids, e.Name()) // ReadDir is sorted by name
			}
		}
	}
	for _, lid := range ids {
		if !ValidID(lid) || lid == AssetsDir {
			c.Problems = append(c.Problems, fmt.Sprintf("invalid lesson id %q in course.json", lid))
			continue
		}
		l, err := loadLesson(c, lid)
		if err != nil {
			c.Problems = append(c.Problems, fmt.Sprintf("lesson %q: %v", lid, err))
			continue
		}
		c.Lessons = append(c.Lessons, l.LessonSummary)
	}
	return c, nil
}

func loadLesson(c *Course, id string) (*Lesson, error) {
	dir := filepath.Join(c.Dir, id)
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("folder missing")
	}
	l := &Lesson{CourseID: c.ID, Dir: dir, sharedAssets: c.SharedAssets}
	l.ID = id
	l.Kind = KindCode
	l.Language = c.Language

	if raw, err := os.ReadFile(filepath.Join(dir, "config.json")); err == nil {
		var cfg lessonConfig
		if err := json.Unmarshal(raw, &cfg); err != nil {
			l.Problems = append(l.Problems, "config.json: "+err.Error())
		} else {
			l.Title, l.TimeoutMs, l.MaxLatencyMs, l.Questions = cfg.Title, cfg.TimeoutMs, cfg.MaxLatencyMs, cfg.Questions
			l.Capabilities, l.MaxBudget, l.Simulation = cfg.Capabilities, cfg.MaxBudget, cfg.Simulation
			l.ImmediateFeedback, l.SaveProgress = cfg.ImmediateFeedback, cfg.SaveProgress
			l.Diagram = cfg.Diagram
			l.Docker, l.Optional = cfg.Docker, cfg.Optional
			if len(l.Questions) == 0 && len(cfg.Options) > 0 {
				l.Questions = []QuizQuestion{{Options: cfg.Options}}
			}
			if cfg.Language != "" {
				l.Language = cfg.Language
			}
			if len(cfg.Languages) > 0 {
				l.Languages = cfg.Languages
				if cfg.Language == "" {
					l.Language = cfg.Languages[0]
				}
			}
			if cfg.Type != "" {
				l.Kind = cfg.Type
			}
		}
	}

	if md, err := os.ReadFile(filepath.Join(dir, "lesson.md")); err == nil {
		l.Markdown = string(md)
	} else {
		l.Problems = append(l.Problems, "lesson.md is missing")
	}
	if l.Title == "" {
		l.Title = firstHeading(l.Markdown, id)
	}

	switch l.Kind {
	case KindCode:
	case KindSystemDesign:
		l.Language, l.Languages = "", nil
		if b, err := os.ReadFile(filepath.Join(dir, "starter.json")); err == nil {
			if !json.Valid(b) {
				l.Problems = append(l.Problems, "starter.json is not valid JSON")
			}
			l.Starter = string(b)
		}
		if p := filepath.Join(dir, "solution.json"); fileExists(p) {
			l.ReferenceFile = p
		}
		if _, err := ParseScenario(l.Simulation); err != nil {
			l.Problems = append(l.Problems, "config.json simulation: "+err.Error())
		}
		return l, nil
	case KindArticle:
		l.Language, l.Languages = "", nil
		return l, nil
	case KindDocker:
		loadDockerLesson(l, dir)
		return l, nil
	case KindQuiz:
		l.Language, l.Languages = "", nil
		if len(l.Questions) == 0 {
			l.Problems = append(l.Problems, `quiz needs "questions" (or "options") in config.json`)
		}
		if l.Diagram != nil {
			// Steps unlock one at a time, so each answer is checked by itself.
			l.ImmediateFeedback = true
			if err := l.Diagram.Validate(); err != nil {
				l.Problems = append(l.Problems, "config.json: "+err.Error())
			}
		}
		for i := range l.Questions {
			q := &l.Questions[i]
			if err := q.Bind(l.Diagram); err != nil {
				l.Problems = append(l.Problems, fmt.Sprintf("question %d %v", i+1, err))
			}
			switch q.Type {
			case "", QuestionChoice:
				q.Type = ""
				if len(q.Options) < 2 {
					l.Problems = append(l.Problems, fmt.Sprintf("question %d needs at least two options", i+1))
				}
			case QuestionTrueFalse:
				if len(q.Options) == 0 {
					q.Options = slices.Clone(TrueFalseOptions)
				} else if len(q.Options) != 2 {
					l.Problems = append(l.Problems, fmt.Sprintf("true/false question %d needs exactly two options", i+1))
				}
			case QuestionWritten:
				q.Options = nil
			case QuestionClick:
				q.Options = nil
				q.Content = strings.TrimRight(strings.ReplaceAll(q.Content, "\r\n", "\n"), "\n")
			default:
				l.Problems = append(l.Problems, fmt.Sprintf("question %d has unknown type %q", i+1, q.Type))
			}
		}
		p := filepath.Join(dir, "solution.json")
		if !fileExists(p) {
			l.Problems = append(l.Problems, "solution.json is missing")
			return l, nil
		}
		l.ReferenceFile = p
		answers, err := ReadQuizAnswers(p)
		switch {
		case err != nil:
			l.Problems = append(l.Problems, "solution.json: "+err.Error())
		case len(answers) != len(l.Questions):
			l.Problems = append(l.Problems, fmt.Sprintf("solution.json has %d answers for %d questions", len(answers), len(l.Questions)))
		default:
			for i, a := range answers {
				q := l.Questions[i]
				switch {
				case q.IsClick():
					if a.CorrectParts == nil {
						l.Problems = append(l.Problems, fmt.Sprintf(`solution.json: click question %d needs "correct_parts"`, i+1))
					} else if err := q.CheckClick(a.CorrectParts); err != nil {
						l.Problems = append(l.Problems, fmt.Sprintf("question %d %v", i+1, err))
					}
				case a.CorrectParts != nil:
					l.Problems = append(l.Problems, fmt.Sprintf(`solution.json: question %d isn't a click question, so it can't use "correct_parts"`, i+1))
				case q.IsWritten() && len(a.AcceptedAnswers) == 0:
					l.Problems = append(l.Problems, fmt.Sprintf(`solution.json: written question %d needs "accepted_answers"`, i+1))
				case !q.IsWritten() && a.AcceptedAnswers != nil:
					l.Problems = append(l.Problems, fmt.Sprintf(`solution.json: question %d has options, so it needs "correct_index", not "accepted_answers"`, i+1))
				case !q.IsWritten() && a.CorrectIndex >= len(q.Options):
					l.Problems = append(l.Problems, fmt.Sprintf("solution.json: question %d's correct_index %d is out of range", i+1, a.CorrectIndex))
				}
			}
		}
		return l, nil
	default:
		l.Problems = append(l.Problems, fmt.Sprintf("unknown lesson type %q", l.Kind))
		return l, nil
	}
	lang, ok := runner.Lookup(l.Language)
	if !ok {
		l.Problems = append(l.Problems, fmt.Sprintf("unknown language %q (set it in config.json)", l.Language))
		return l, nil
	}
	if len(l.Languages) == 0 {
		l.Languages = []string{l.Language}
	}
	if l.Languages[0] != l.Language {
		l.Problems = append(l.Problems, `config.json: "language" must be the first of "languages"`)
	}
	if len(l.Languages) > 1 && !l.Capabilities.MultiFile {
		l.Problems = append(l.Problems, `a lesson with more than one language needs "multi_file" in its capabilities`)
	}
	seen, testFiles := map[string]bool{}, map[string]bool{}
	for _, id := range l.Languages {
		tl, ok := runner.Lookup(id)
		switch {
		case !ok:
			l.Problems = append(l.Problems, fmt.Sprintf("unknown language %q", id))
			continue
		case seen[tl.ID]:
			l.Problems = append(l.Problems, fmt.Sprintf("%s is listed twice", tl.Name))
			continue
		case testFiles[tl.TestFile()]:
			l.Problems = append(l.Problems, fmt.Sprintf("%s would share %s with another language", tl.Name, tl.TestFile()))
			continue
		}
		seen[tl.ID], testFiles[tl.TestFile()] = true, true
		if p := filepath.Join(dir, tl.TestFile()); fileExists(p) {
			l.Tests = append(l.Tests, TestSuite{Language: tl, File: p})
		} else {
			l.Problems = append(l.Problems, tl.TestFile()+" is missing")
		}
	}
	if b, err := os.ReadFile(filepath.Join(dir, "starter"+lang.Ext)); err == nil {
		l.Starter = string(b)
	}
	if l.Capabilities.MultiFile {
		loadLessonFiles(l, dir, lang)
	}
	if p := filepath.Join(dir, "reference"+lang.Ext); fileExists(p) {
		l.ReferenceFile = p
	}
	return l, nil
}

// loadLessonFiles fills Files for a multi-file lesson from starter/, or
// from the single starter file if there's no starter/ folder yet.
func loadLessonFiles(l *Lesson, dir string, lang runner.Language) {
	files := map[string]string{}
	if st, err := os.Stat(filepath.Join(dir, "starter")); err == nil && st.IsDir() {
		var err error
		if files, err = ReadFileTree(filepath.Join(dir, "starter")); err != nil {
			l.Problems = append(l.Problems, "starter/: "+err.Error())
			return
		}
	} else {
		files["solution"+lang.Ext] = l.Starter
	}
	if len(files) == 0 {
		l.Problems = append(l.Problems, "starter/ has no files")
	}
	for _, ro := range l.Capabilities.ReadOnlyFiles {
		if _, ok := files[ro]; !ok {
			l.Problems = append(l.Problems, fmt.Sprintf("read-only file %q isn't in the starter files", ro))
		}
	}
	paths := make([]string, 0, len(files))
	for p := range files {
		if ReservedFor(l.Kind, p) {
			l.Problems = append(l.Problems, fmt.Sprintf("starter file name %q is reserved for the grader", p))
		}
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		l.Files = append(l.Files, LessonFile{Path: p, Content: files[p], ReadOnly: slices.Contains(l.Capabilities.ReadOnlyFiles, p)})
	}
	if st, err := os.Stat(filepath.Join(dir, "reference")); err == nil && st.IsDir() {
		l.ReferenceDir = filepath.Join(dir, "reference")
	}
}

// loadDockerLesson reads a docker lesson: its files live in starter/ (the
// Dockerfile, .dockerignore, Compose file, app source) with the author's
// versions in reference/, like a multi-file code lesson.
func loadDockerLesson(l *Lesson, dir string) {
	l.Language, l.Languages = "", nil
	l.Capabilities.MultiFile = true
	if l.TimeoutMs <= 0 {
		l.TimeoutMs = docker.DefaultTimeoutMs
	} else if l.TimeoutMs > docker.MaxTimeoutMs {
		l.Problems = append(l.Problems, fmt.Sprintf("timeoutMs can be at most %d for docker lessons", docker.MaxTimeoutMs))
	}
	if l.Docker == nil {
		l.Problems = append(l.Problems, `docker lesson needs a "docker" block in config.json`)
		return
	}
	spec := l.Docker.WithDefaults()
	l.Docker = &spec
	if err := spec.Validate(); err != nil {
		l.Problems = append(l.Problems, "config.json docker: "+strings.ReplaceAll(err.Error(), "\n", "; "))
	}
	if st, err := os.Stat(filepath.Join(dir, "starter")); err != nil || !st.IsDir() {
		if spec.Mode != docker.ModeDaemon {
			l.Problems = append(l.Problems, "starter/ is missing")
		}
		return
	}
	loadLessonFiles(l, dir, runner.Language{})
	have := map[string]bool{}
	for _, f := range l.Files {
		have[f.Path] = true
	}
	if spec.Mode != docker.ModeDaemon && !spec.HasCompose() && !have[spec.DockerfilePath()] {
		l.Problems = append(l.Problems, fmt.Sprintf("starter/%s is missing", spec.DockerfilePath()))
	}
	if spec.HasCompose() && !have[spec.ComposeFile] {
		l.Problems = append(l.Problems, fmt.Sprintf("starter/%s is missing", spec.ComposeFile))
	}
}

// ParseScenario decodes and validates a lesson's "simulation" object; an
// empty one is the default scenario.
func ParseScenario(raw json.RawMessage) (simulator.Scenario, error) {
	var sc simulator.Scenario
	if len(raw) == 0 || string(raw) == "null" {
		return sc, nil
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&sc); err != nil {
		return sc, err
	}
	return sc, sc.Validate()
}

// DesignOptions are the simulator settings for a system design lesson.
func (l *Lesson) DesignOptions() simulator.Options {
	sc, _ := ParseScenario(l.Simulation) // problems are reported at load
	return simulator.Options{MaxLatencyMs: float64(l.MaxLatencyMs), MaxBudget: l.MaxBudget, Scenario: sc}
}

// ReadQuizAnswers reads a quiz's solution.json, in either form:
// {"answers": [...]} or a single {"correct_index": 0}.
func ReadQuizAnswers(path string) ([]QuizAnswer, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	type answer struct {
		CorrectIndex    *int     `json:"correct_index"`
		AcceptedAnswers []string `json:"accepted_answers"`
		CorrectParts    []int    `json:"correct_parts"`
		Explanation     string   `json:"explanation"`
	}
	var sol struct {
		answer
		Answers []answer `json:"answers"`
	}
	if err := json.Unmarshal(raw, &sol); err != nil {
		return nil, err
	}
	list := sol.Answers
	if list == nil {
		list = []answer{sol.answer}
	}
	out := make([]QuizAnswer, len(list))
	for i, a := range list {
		if a.CorrectParts != nil {
			if len(a.CorrectParts) == 0 {
				return nil, fmt.Errorf(`answer %d's "correct_parts" is empty`, i+1)
			}
			out[i] = QuizAnswer{CorrectParts: a.CorrectParts, Explanation: a.Explanation}
			continue
		}
		if a.AcceptedAnswers != nil {
			var accepted []string
			for _, s := range a.AcceptedAnswers {
				if s = strings.TrimSpace(s); s != "" {
					accepted = append(accepted, s)
				}
			}
			if len(accepted) == 0 {
				return nil, fmt.Errorf(`answer %d's "accepted_answers" is empty`, i+1)
			}
			out[i] = QuizAnswer{AcceptedAnswers: accepted, Explanation: a.Explanation}
			continue
		}
		if a.CorrectIndex == nil || *a.CorrectIndex < 0 {
			return nil, fmt.Errorf(`answer %d needs a non-negative "correct_index" (or "accepted_answers" or "correct_parts")`, i+1)
		}
		out[i] = QuizAnswer{CorrectIndex: *a.CorrectIndex, Explanation: a.Explanation}
	}
	return out, nil
}

func firstHeading(md, fallback string) string {
	for line := range strings.Lines(md) {
		if t, ok := strings.CutPrefix(strings.TrimSpace(line), "# "); ok {
			return strings.TrimSpace(t)
		}
	}
	return fallback
}

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}
