package docker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"freeknowledge/engine/internal/runner"
)

// Job is one grading run of a docker lesson.
type Job struct {
	Spec Spec
	// Files are the learner's (or reference) files, path → content,
	// relative to the lesson files root.
	Files map[string]string
	// Lab is "<course>/<lesson>", for daemon_verify lessons.
	Lab      string
	Timeout  time.Duration
	OnOutput runner.OutputFunc
}

// Report is everything the UI shows beside the checks.
type Report struct {
	Mode     string            `json:"mode"`
	Session  string            `json:"session,omitempty"`
	Image    *ImageReport      `json:"image,omitempty"`
	Topology *Compose          `json:"topology,omitempty"`
	Logs     map[string]string `json:"logs,omitempty"`
}

// Result is a graded docker lesson.
type Result struct {
	Passed bool    `json:"passed"`
	Checks []Check `json:"checks"`
	Report Report  `json:"report"`
	// Stdout and Stderr are the build and Compose output.
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	TimedOut bool   `json:"timedOut"`
	// Error is a problem with the engine or the daemon, not the lesson.
	Error string `json:"error,omitempty"`
}

// output collects streamed output (bounded) while forwarding it.
type output struct {
	mu             sync.Mutex
	stdout, stderr strings.Builder
	forward        runner.OutputFunc
}

func (o *output) write(phase runner.Phase, stream, chunk string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	b := &o.stdout
	if stream == "stderr" {
		b = &o.stderr
	}
	if b.Len() < runner.MaxOutputBytes {
		b.WriteString(chunk[:min(len(chunk), runner.MaxOutputBytes-b.Len())])
	}
	if o.forward != nil {
		o.forward(phase, stream, chunk)
	}
}

func (o *output) info(format string, a ...any) {
	o.write(runner.PhaseRun, "stdout", fmt.Sprintf(format, a...)+"\n")
}

// Grade runs a docker lesson's checks: lint (offline), then for higher
// modes a build with layer inspection, then a runtime stack. Everything it
// creates is labelled with a fresh session id and removed before it returns,
// pass or fail.
func Grade(ctx context.Context, job Job) Result {
	spec := job.Spec.WithDefaults()
	out := &output{forward: job.OnOutput}
	res := Result{Checks: []Check{}, Report: Report{Mode: spec.Mode}}
	finish := func() Result {
		res.Stdout, res.Stderr = out.stdout.String(), out.stderr.String()
		res.Passed = res.Error == "" && len(res.Checks) > 0
		for _, c := range res.Checks {
			if c.Status != StatusPass && c.Status != StatusSkip {
				res.Passed = false
			}
		}
		return res
	}
	if err := spec.Validate(); err != nil {
		res.Error = "config.json docker: " + err.Error()
		return finish()
	}
	timeout := job.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeoutMs * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	defer func() {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			res.TimedOut = true
		}
	}()

	if spec.Mode == ModeDaemon {
		e, err := Connect(ctx)
		if err != nil {
			res.Error = err.Error()
			return finish()
		}
		defer e.Close()
		out.info("── Checking your lab ──")
		res.Checks = e.VerifyLab(ctx, spec.DaemonVerify)
		return finish()
	}

	// Lint needs no daemon.
	if spec.LintRules != nil {
		out.info("── Linting ──")
		res.Checks = append(res.Checks, Lint(spec, job.Files)...)
	}
	var compose *Compose
	if spec.HasCompose() {
		var err error
		if compose, err = ParseCompose([]byte(job.Files[spec.ComposeFile])); err != nil {
			res.Checks = append(res.Checks, fail("lint", "Compose file parses", "%v", err))
			return finish()
		}
		res.Report.Topology = compose
		if err := compose.CheckSafety(path.Dir(spec.ComposeFile)); err != nil {
			res.Checks = append(res.Checks, fail("lint", "Compose file only uses lesson-safe settings", "%s", strings.ReplaceAll(err.Error(), "\n", "\n")))
			return finish()
		}
	}
	if spec.Mode == ModeLint {
		if len(res.Checks) == 0 {
			res.Error = "this lesson has no lint_rules to check"
		}
		return finish()
	}

	e, err := Connect(ctx)
	if err != nil {
		res.Error = err.Error()
		return finish()
	}
	defer e.Close()

	session := NewSessionID()
	res.Report.Session = session
	tmp, err := os.MkdirTemp("", "fk-docker-*")
	if err != nil {
		res.Error = err.Error()
		return finish()
	}
	workdir := filepath.Join(tmp, "files")
	// Cleanup order: the Compose project first (in run, via st.down), then
	// the label sweep for anything left, then the files.
	defer func() {
		if err := e.Reap(ctx, session); err != nil {
			slog.Warn("docker: cleanup", "session", session, "err", err)
		}
		os.RemoveAll(tmp)
	}()
	if err := writeFiles(workdir, job.Files); err != nil {
		res.Error = err.Error()
		return finish()
	}

	var image string
	if src, ok := job.Files[spec.DockerfilePath()]; ok {
		df, err := ParseDockerfile(spec.DockerfilePath(), []byte(src))
		if err != nil {
			res.Checks = append(res.Checks, fail("build", "Image builds", "%v", err))
			return finish()
		}
		out.info("── Building image ──")
		start := time.Now()
		ref, br := e.BuildImage(ctx, workdir, spec, session, timeout, out.write)
		check := pass("build", "Image builds")
		check.DurationMs = time.Since(start).Milliseconds()
		if ref == "" {
			check.Status = StatusFail
			check.Message = "docker build failed:\n" + tail(br.Stderr+br.Stdout+br.Error, 1500)
			if br.TimedOut {
				check.Message = "the build ran out of time"
			}
			res.Checks = append(res.Checks, check)
			return finish()
		}
		res.Checks = append(res.Checks, check)
		image = ref
		report, err := e.InspectImage(ctx, ref, df)
		if err != nil {
			res.Error = err.Error()
			return finish()
		}
		res.Report.Image = report
		res.Checks = append(res.Checks, CheckBuild(spec.BuildAssertions, report)...)
	} else if spec.Mode == ModeBuild {
		res.Checks = append(res.Checks, fail("build", "Image builds", "%s is missing", spec.DockerfilePath()))
		return finish()
	}

	if spec.Mode == ModeRuntime {
		run(ctx, e, spec, compose, image, workdir, session, timeout, out, &res)
	}
	return finish()
}

// run starts the stack, runs the runtime checks, and tears the stack down.
func run(ctx context.Context, e *Engine, spec Spec, compose *Compose, image, workdir, session string, timeout time.Duration, out *output, res *Result) {
	a := spec.RuntimeAssertions
	if a == nil {
		a = &RuntimeAssertions{}
	}
	var st stack
	start := time.Now()
	startCheck := pass("runtime", "Containers start")
	if compose != nil {
		out.info("── Starting the Compose stack ──")
		cs, err := newComposeStack(e, workdir, spec, compose, session, timeout, out.write)
		if err != nil {
			res.Error = err.Error()
			return
		}
		st = cs
		defer cs.down(ctx)
		if err := cs.up(ctx); err != nil {
			startCheck = fail("runtime", "Containers start", "%v", err)
		}
	} else {
		if image == "" {
			res.Checks = append(res.Checks, fail("runtime", "Containers start", "there's no image to run"))
			return
		}
		out.info("── Starting the container ──")
		run := ContainerRun{}
		if a.Container != nil {
			run = *a.Container
		}
		ss := &singleStack{e: e, session: session, image: image, run: run}
		st = ss
		if err := ss.setup(ctx); err != nil {
			startCheck = fail("runtime", "Containers start", "%v", err)
		}
	}
	startCheck.DurationMs = time.Since(start).Milliseconds()
	res.Checks = append(res.Checks, startCheck)
	if startCheck.Status == StatusPass {
		rc := &runtimeChecks{e: e, st: st, a: a, session: session, onOutput: out.write}
		res.Checks = append(res.Checks, rc.runAll(ctx)...)
	}
	// Logs for the Logs tab; always useful after a failure, cheap otherwise.
	res.Report.Logs = e.serviceLogs(context.WithoutCancel(ctx), st)
}

// writeFiles writes the lesson files under dir. Paths were validated by the
// course loader and grader; this refuses anything that escapes dir anyway.
//
// The files end up in Linux containers, so Windows line endings (from a
// Windows checkout of a course, or a .dojo made there) become \n, which
// shell scripts and many config parsers need. Scripts (#!) are executable,
// as COPY keeps the mode they have here.
func writeFiles(dir string, files map[string]string) error {
	for name, content := range files {
		if !relPath(name) || path.Clean(name) == "." {
			return fmt.Errorf("invalid file name %q", name)
		}
		content = strings.ReplaceAll(content, "\r\n", "\n")
		mode := os.FileMode(0o644)
		if strings.HasPrefix(content, "#!") {
			mode = 0o755
		}
		if err := writeFileMode(filepath.Join(dir, filepath.FromSlash(name)), []byte(content), mode); err != nil {
			return err
		}
	}
	return nil
}

func writeFile(p string, data []byte) error { return writeFileMode(p, data, 0o644) }

func writeFileMode(p string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, data, mode)
}
