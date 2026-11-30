package course

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"freeknowledge/engine/internal/docker"
)

func TestValidFilePathDotfiles(t *testing.T) {
	for _, p := range []string{".dockerignore", ".env", "app/.env.example", "Dockerfile", "web/.npmrc", "a/b/c/.x"} {
		if !ValidFilePath(p) {
			t.Errorf("%q should be valid", p)
		}
	}
	for _, p := range []string{".", "..", "./Dockerfile", "a/./b", "../x", "a/../b", "a/..", "...", "..env", ".a/..b", "/etc/passwd", "a//b", "", "a\\b"} {
		if ValidFilePath(p) {
			t.Errorf("%q should be rejected", p)
		}
	}
}

func TestDockerLessonLoads(t *testing.T) {
	root := t.TempDir()
	c := filepath.Join(root, "dk")
	write(t, filepath.Join(c, "course.json"), `{"title": "Docker", "precache_images": ["alpine:3.20", "golang:1.23-alpine"]}`)
	write(t, filepath.Join(c, "01-build", "lesson.md"), "# Build it")
	write(t, filepath.Join(c, "01-build", "config.json"), `{"type": "docker", "docker": {"mode": "docker_build", "build_assertions": {"max_size_mb": 30}}}`)
	write(t, filepath.Join(c, "01-build", "starter", "Dockerfile"), "FROM alpine:3.20\n")
	write(t, filepath.Join(c, "01-build", "starter", ".dockerignore"), ".git\n")
	write(t, filepath.Join(c, "01-build", "starter", "app", "main.go"), "package main\n")
	write(t, filepath.Join(c, "01-build", "reference", "Dockerfile"), "FROM alpine:3.20\nUSER nobody\n")

	store := NewStore([]Root{{Path: root, Source: "user"}})
	course, err := store.Course("dk")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(course.PrecacheImages, []string{"alpine:3.20", "golang:1.23-alpine"}) {
		t.Errorf("precache images = %v", course.PrecacheImages)
	}
	l, err := store.Lesson("dk", "01-build")
	if err != nil {
		t.Fatal(err)
	}
	if !l.Valid() {
		t.Fatalf("problems: %v", l.Problems)
	}
	if l.Kind != KindDocker || !l.Capabilities.MultiFile || l.Language != "" || l.TimeoutMs != docker.DefaultTimeoutMs {
		t.Errorf("lesson = kind %q multi %v lang %q timeout %d", l.Kind, l.Capabilities.MultiFile, l.Language, l.TimeoutMs)
	}
	var paths []string
	for _, f := range l.Files {
		paths = append(paths, f.Path)
	}
	if !slices.Equal(paths, []string{".dockerignore", "Dockerfile", "app/main.go"}) {
		t.Errorf("files = %v", paths)
	}
	if l.Docker == nil || l.Docker.ContextDir != "." || l.Docker.Dockerfile != "Dockerfile" || l.ReferenceDir == "" {
		t.Errorf("docker spec %+v, reference %q", l.Docker, l.ReferenceDir)
	}
}

func TestDockerLessonProblems(t *testing.T) {
	cases := map[string]struct {
		config string
		files  map[string]string
		want   string
	}{
		"no docker block": {`{"type": "docker"}`, map[string]string{"starter/Dockerfile": "FROM x"}, `needs a "docker" block`},
		"bad mode":        {`{"type": "docker", "docker": {"mode": "nope"}}`, map[string]string{"starter/Dockerfile": "FROM x"}, `unknown mode "nope"`},
		"no starter":      {`{"type": "docker", "docker": {"mode": "docker_build"}}`, nil, "starter/ is missing"},
		"no Dockerfile":   {`{"type": "docker", "docker": {"mode": "docker_build", "context_dir": "app"}}`, map[string]string{"starter/Dockerfile": "FROM x"}, "starter/app/Dockerfile is missing"},
		"no compose":      {`{"type": "docker", "docker": {"mode": "docker_runtime", "compose_file": "compose.yml"}}`, map[string]string{"starter/Dockerfile": "FROM x"}, "starter/compose.yml is missing"},
		"long timeout":    {`{"type": "docker", "timeoutMs": 99999999, "docker": {"mode": "docker_build"}}`, map[string]string{"starter/Dockerfile": "FROM x"}, "timeoutMs can be at most"},
		"lab names": {`{"type": "docker", "docker": {"mode": "daemon_verify", "daemon_verify": {"setup": {"containers": [{"name": "web", "image": "nginx:1.27"}]}, "assertions": [{"type": "container_running", "container": "web"}]}}}`,
			nil, `must be lowercase and start with "fk-"`},
	}
	for name, tc := range cases {
		root := t.TempDir()
		write(t, filepath.Join(root, "c", "course.json"), `{}`)
		write(t, filepath.Join(root, "c", "l", "lesson.md"), "# L")
		write(t, filepath.Join(root, "c", "l", "config.json"), tc.config)
		for p, body := range tc.files {
			write(t, filepath.Join(root, "c", "l", filepath.FromSlash(p)), body)
		}
		l, err := NewStore([]Root{{Path: root}}).Lesson("c", "l")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.ContainsFunc(l.Problems, func(p string) bool { return strings.Contains(p, tc.want) }) {
			t.Errorf("%s: problems %v, want one containing %q", name, l.Problems, tc.want)
		}
	}

	// A lab needs no starter files.
	root := t.TempDir()
	write(t, filepath.Join(root, "c", "course.json"), `{}`)
	write(t, filepath.Join(root, "c", "l", "lesson.md"), "# L")
	write(t, filepath.Join(root, "c", "l", "config.json"), `{"type": "docker", "docker": {"mode": "daemon_verify", "daemon_verify": {"setup": {"containers": [{"name": "fk-web", "image": "nginx:1.27"}]}, "assertions": [{"type": "container_running", "container": "fk-web"}]}}}`)
	l, _ := NewStore([]Root{{Path: root}}).Lesson("c", "l")
	if !l.Valid() {
		t.Errorf("lab lesson problems: %v", l.Problems)
	}
}
