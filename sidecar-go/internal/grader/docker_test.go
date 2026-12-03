package grader

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"freeknowledge/engine/internal/course"
	"freeknowledge/engine/internal/docker"
	"freeknowledge/engine/internal/runner"
)

// dockerLesson writes a docker lesson (config.json's docker block plus
// files) to a temp course and loads it.
func dockerLesson(t *testing.T, spec string, files map[string]string) *course.Lesson {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "c", "l")
	files["config.json"] = `{"type": "docker", "docker": ` + spec + `}`
	files["lesson.md"] = "# Docker"
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(root, "c", "course.json"), []byte(`{}`), 0o644)
	l, err := course.NewStore([]course.Root{{Path: root}}).Lesson("c", "l")
	if err != nil {
		t.Fatal(err)
	}
	if !l.Valid() {
		t.Fatalf("problems: %v", l.Problems)
	}
	return l
}

func needDocker(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("docker integration test (-short)")
	}
	e, err := docker.Connect(t.Context())
	if err != nil {
		t.Skipf("docker isn't available: %v", err)
	}
	e.Close()
}

func TestDockerLintLessonGrades(t *testing.T) {
	l := dockerLesson(t, `{"mode": "dockerfile_lint", "lint_rules": {"require_non_root_user": true, "forbid_latest_tag": true, "require_dockerignore": true}}`, map[string]string{
		"starter/Dockerfile":      "FROM node\nCMD [\"node\"]\n",
		"starter/.dockerignore":   "",
		"reference/Dockerfile":    "FROM node:22-alpine\nUSER node\nCMD [\"node\"]\n",
		"reference/.dockerignore": ".git\n",
	})
	ctx := context.Background()
	starter, err := GradeStarter(ctx, l, nil)
	if err != nil {
		t.Fatal(err)
	}
	if starter.Passed || len(starter.Tests) != 3 || starter.Docker == nil || starter.Docker.Mode != docker.ModeLint {
		t.Fatalf("starter: %+v", starter)
	}
	if !strings.HasPrefix(starter.Tests[0].Name, "Lint · ") || starter.ExitCode != 1 {
		t.Errorf("tests should be labelled by group: %+v", starter.Tests)
	}
	ref, err := Validate(ctx, l, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !ref.Passed {
		t.Errorf("reference should pass: %+v", ref.Tests)
	}
	// A learner's edit of the starter file is graded.
	res, err := GradeFiles(ctx, l, map[string]string{"Dockerfile": "FROM node:22\nUSER 1000\n"}, nil)
	if err != nil || !res.Passed {
		t.Errorf("fixed submission: %v %+v", err, res.Tests)
	}
}

func TestDockerLearnersCanAddFiles(t *testing.T) {
	// No .dockerignore in the starter: the learner has to create one.
	l := dockerLesson(t, `{"mode": "dockerfile_lint", "lint_rules": {"require_dockerignore": true, "dockerignore_entries": [".git"]}}`, map[string]string{
		"starter/Dockerfile":      "FROM node:22\n",
		"reference/Dockerfile":    "FROM node:22\n",
		"reference/.dockerignore": ".git\n",
	})
	ctx := context.Background()
	res, err := GradeFiles(ctx, l, map[string]string{"Dockerfile": "FROM node:22\n", ".dockerignore": ".git\n", "scripts/entry.sh": "#!/bin/sh\n"}, nil)
	if err != nil || !res.Passed {
		t.Errorf("added .dockerignore: %v %+v", err, res.Tests)
	}
	for name, files := range map[string]map[string]string{
		"dot segment":   {"../escape": "x"},
		"grader's file": {".fk-compose-x.yml": "x"},
		"too big":       {"big.txt": strings.Repeat("x", MaxAddedFileBytes+1)},
	} {
		if _, err := GradeFiles(ctx, l, files, nil); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	many := map[string]string{}
	for i := range MaxAddedFiles + 1 {
		many[fmt.Sprintf("f%d.txt", i)] = "x"
	}
	if _, err := GradeFiles(ctx, l, many, nil); err == nil {
		t.Error("too many added files: expected an error")
	}

	// Code lessons still only take their own files.
	code := &course.Lesson{LessonSummary: course.LessonSummary{Kind: course.KindCode}, Capabilities: course.Capabilities{MultiFile: true}, Files: []course.LessonFile{{Path: "solution.py"}}}
	if _, err := workspaceFiles(code, runner.Language{}, map[string]string{"secret.txt": "x"}); !errors.Is(err, ErrUnknownFile) {
		t.Errorf("code lesson, unknown file: %v", err)
	}
}

func TestDockerBuildLessonGrades(t *testing.T) {
	needDocker(t)
	l := dockerLesson(t, `{"mode": "docker_build", "lint_rules": {"require_multistage": true}, "build_assertions": {"max_size_mb": 15, "expected_user": "app"}}`, map[string]string{
		"starter/Dockerfile":   "FROM alpine:3.20\nRUN dd if=/dev/zero of=/big bs=1M count=12\n",
		"reference/Dockerfile": "FROM alpine:3.20 AS build\nRUN dd if=/dev/zero of=/big bs=1M count=12 && echo ok > /out\nFROM alpine:3.20\nRUN adduser -D app\nCOPY --from=build /out /out\nUSER app\n",
	})
	ref, err := Validate(t.Context(), l, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !ref.Passed || ref.Docker.Image == nil || ref.Docker.Image.BudgetBytes != 15*docker.MB {
		t.Fatalf("reference: %+v", ref.Tests)
	}
	starter, err := GradeStarter(t.Context(), l, nil)
	if err != nil {
		t.Fatal(err)
	}
	if starter.Passed {
		t.Errorf("starter should fail: %+v", starter.Tests)
	}
	failed := map[string]bool{}
	for _, tr := range starter.Tests {
		if tr.Status != StatusPass {
			failed[tr.Name] = true
		}
	}
	for _, name := range []string{"Lint · Uses a multi-stage build", "Build · Image is at most 15 MB", "Build · Runs as user app"} {
		if !failed[name] {
			t.Errorf("expected %q to fail; got %+v", name, starter.Tests)
		}
	}
}

func TestDockerLabLessonChecks(t *testing.T) {
	needDocker(t)
	l := dockerLesson(t, `{"mode": "daemon_verify", "daemon_verify": {
		"setup": {"networks": [{"name": "fk-gtest-back"}], "containers": [{"name": "fk-gtest-api", "image": "busybox:1.36", "command": ["sleep", "600"]}]},
		"assertions": [{"type": "container_running", "container": "fk-gtest-api"}, {"type": "network_attached", "container": "fk-gtest-api", "network": "fk-gtest-back"}],
		"solution": [["docker", "network", "connect", "fk-gtest-back", "fk-gtest-api"]]}}`, map[string]string{})
	ref, err := Validate(t.Context(), l, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !ref.Passed || len(ref.Tests) != 2 || !strings.HasPrefix(ref.Tests[0].Name, "Lab · ") {
		t.Fatalf("lab with solution: %+v", ref)
	}
	starter, err := GradeStarter(t.Context(), l, nil)
	if err != nil {
		t.Fatal(err)
	}
	if starter.Passed || starter.Tests[1].Status != StatusFail {
		t.Errorf("reset lab should fail: %+v", starter.Tests)
	}
	// Both checks clean the lab up afterwards.
	res, _ := GradeFiles(t.Context(), l, nil, nil)
	if res.Tests[0].Status != StatusFail || !strings.Contains(res.Tests[0].Message, "no container named") {
		t.Errorf("lab left behind after checks: %+v", res.Tests)
	}
}
