package grader

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"freeknowledge/engine/internal/course"
	"freeknowledge/engine/internal/docker"
	"freeknowledge/engine/internal/runner"
)

// checkGroups label each docker check in the test list.
var checkGroups = map[string]string{"lint": "Lint", "build": "Build", "runtime": "Runtime", "lab": "Lab"}

// gradeDocker grades a docker lesson's files with the docker grader and
// reports its checks as tests.
func gradeDocker(ctx context.Context, l *course.Lesson, files map[string]string, onOutput runner.OutputFunc) Result {
	start := time.Now()
	dr := docker.Grade(ctx, docker.Job{
		Spec:     *l.Docker,
		Files:    files,
		Lab:      l.CourseID + "/" + l.ID,
		Timeout:  time.Duration(l.TimeoutMs) * time.Millisecond,
		OnOutput: onOutput,
	})
	return dockerResult(dr, time.Since(start))
}

func dockerResult(dr docker.Result, took time.Duration) Result {
	r := Result{
		Result: runner.Result{Phase: runner.PhaseRun, Stdout: dr.Stdout, Stderr: dr.Stderr, TimedOut: dr.TimedOut, Error: dr.Error, DurationMs: took.Milliseconds()},
		Passed: dr.Passed,
		Tests:  []TestResult{},
		Docker: &dr.Report,
	}
	for _, c := range dr.Checks {
		name := c.Name
		if g := checkGroups[c.Group]; g != "" {
			name = g + " · " + name
		}
		r.Tests = append(r.Tests, TestResult{Name: name, Status: Status(c.Status), Message: c.Message, DurationMs: c.DurationMs})
		if c.Group == "build" && c.Status != docker.StatusPass && strings.HasSuffix(c.Name, "Image builds") {
			r.Phase = runner.PhaseCompile // the Dockerfile didn't build: like a compile error
		}
	}
	if !r.Passed {
		r.ExitCode = 1
	}
	return r
}

// validateDocker checks a docker lesson's reference: the reference files
// must pass, or for a lab, the author's solution commands must fix the
// freshly reset lab. The lab is cleaned up afterwards.
func validateDocker(ctx context.Context, l *course.Lesson, onOutput runner.OutputFunc) (Result, error) {
	if l.Docker.Mode != docker.ModeDaemon {
		if l.ReferenceDir == "" {
			return Result{}, ErrNoReference
		}
		ref, err := course.ReadFileTree(l.ReferenceDir)
		if err != nil {
			return Result{}, fmt.Errorf("reference/: %w", err)
		}
		files := lessonFiles(l)
		maps.Copy(files, ref)
		return gradeDocker(ctx, l, files, onOutput), nil
	}
	if len(l.Docker.DaemonVerify.Solution) == 0 {
		return Result{}, errors.New(`add the fix as docker commands in "daemon_verify.solution" so the lab can be checked`)
	}
	return withLab(ctx, l, onOutput, func(e *docker.Engine) error {
		return e.RunSolution(ctx, l.Docker.DaemonVerify, onOutput)
	})
}

// starterDocker grades the lesson as learners start it. For a lab, that's
// the freshly reset (broken) state.
func starterDocker(ctx context.Context, l *course.Lesson, onOutput runner.OutputFunc) (Result, error) {
	if l.Docker.Mode != docker.ModeDaemon {
		return gradeDocker(ctx, l, lessonFiles(l), onOutput), nil
	}
	return withLab(ctx, l, onOutput, func(*docker.Engine) error { return nil })
}

// withLab resets the lab, runs fix, verifies, and removes the lab.
func withLab(ctx context.Context, l *course.Lesson, onOutput runner.OutputFunc, fix func(*docker.Engine) error) (Result, error) {
	start := time.Now()
	e, err := docker.Connect(ctx)
	if err != nil {
		return Result{Result: runner.Result{Phase: runner.PhaseRun, ExitCode: -1, Error: err.Error()}, Tests: []TestResult{}}, nil
	}
	defer e.Close()
	lab := l.CourseID + "/" + l.ID
	defer e.CleanLab(context.WithoutCancel(ctx), lab, l.Docker.DaemonVerify)
	if err := e.ResetLab(ctx, lab, l.Docker.DaemonVerify, onOutput); err != nil {
		return Result{}, fmt.Errorf("reset lab: %w", err)
	}
	if err := fix(e); err != nil {
		return Result{}, err
	}
	checks := e.VerifyLab(ctx, l.Docker.DaemonVerify)
	dr := docker.Result{Checks: checks, Passed: len(checks) > 0, Report: docker.Report{Mode: docker.ModeDaemon}}
	for _, c := range checks {
		if c.Status != docker.StatusPass {
			dr.Passed = false
		}
	}
	return dockerResult(dr, time.Since(start)), nil
}

func lessonFiles(l *course.Lesson) map[string]string {
	files := make(map[string]string, len(l.Files))
	for _, f := range l.Files {
		files[f.Path] = f.Content
	}
	return files
}
