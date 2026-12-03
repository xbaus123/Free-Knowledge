package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"freeknowledge/engine/internal/course"
	"freeknowledge/engine/internal/docker"
	"freeknowledge/engine/internal/progress"
)

const labConfig = `{"type": "docker", "docker": {"mode": "daemon_verify", "daemon_verify": {
  "setup": {"networks": [{"name": "fk-stest-back"}], "containers": [{"name": "fk-stest-api", "image": "busybox:1.36", "command": ["sleep", "600"]}]},
  "assertions": [{"type": "network_attached", "container": "fk-stest-api", "network": "fk-stest-back"}]}}}`

// dockerTestServer serves a course with a docker lab lesson.
func dockerTestServer(t *testing.T) (*httptest.Server, string, *progress.Store) {
	t.Helper()
	root := t.TempDir()
	for name, body := range map[string]string{
		"dk/course.json":     `{"title": "Docker", "precache_images": ["busybox:1.36"]}`,
		"dk/lab/lesson.md":   "# Lab",
		"dk/lab/config.json": labConfig,
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	store, err := progress.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	ts := httptest.NewUnstartedServer(nil)
	ts.Start()
	addr := ts.Listener.Addr().String()
	ts.Config.Handler = New(Config{Addr: addr, Token: testToken, Version: "test", Progress: store,
		Courses: course.NewStore([]course.Root{{Path: root, Source: "user"}})}).Handler()
	t.Cleanup(ts.Close)
	return ts, addr, store
}

var authHdr = map[string]string{"Authorization": "Bearer " + testToken}

func TestDockerStatusEndpoint(t *testing.T) {
	ts, _, _ := dockerTestServer(t)
	if res := do(t, ts, "GET", "/docker/status", "", nil); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("no token: %d", res.StatusCode)
	}
	res := do(t, ts, "GET", "/docker/status?course=dk", "", authHdr)
	var st docker.Status
	if err := json.NewDecoder(res.Body).Decode(&st); err != nil || res.StatusCode != 200 {
		t.Fatalf("status %d: %v", res.StatusCode, err)
	}
	if st.MissingImages == nil {
		t.Error("missingImages should be a list")
	}
	if !st.Available && (st.Error == "" || len(st.MissingImages) != 1) {
		t.Errorf("unavailable status should explain and list images: %+v", st)
	}
	if st.Available && st.Version == "" {
		t.Errorf("available status needs a version: %+v", st)
	}
	if res := do(t, ts, "GET", "/docker/status?course=nope", "", authHdr); res.StatusCode != http.StatusNotFound {
		t.Errorf("unknown course: %d", res.StatusCode)
	}
}

func TestTopologyEndpoint(t *testing.T) {
	ts, _, _ := dockerTestServer(t)
	body, _ := json.Marshal(map[string]string{"content": "services:\n  web: {build: ., networks: [a]}\n  db: {image: postgres:16, networks: [a]}\nnetworks: {a: {}}\n"})
	res := do(t, ts, "POST", "/docker/compose/topology", string(body), authHdr)
	var top struct {
		Services []struct{ Name string } `json:"services"`
		Networks []string                `json:"networks"`
	}
	if err := json.NewDecoder(res.Body).Decode(&top); err != nil || res.StatusCode != 200 {
		t.Fatalf("status %d: %v", res.StatusCode, err)
	}
	if len(top.Services) != 2 || top.Services[0].Name != "db" || len(top.Networks) != 1 {
		t.Errorf("topology: %+v", top)
	}
	if res := do(t, ts, "POST", "/docker/compose/topology", `{"content": "services: ["}`, authHdr); res.StatusCode != http.StatusUnprocessableEntity {
		t.Errorf("bad yaml: %d", res.StatusCode)
	}
}

// wsJob runs one WebSocket job and returns every message it got.
func wsJob(t *testing.T, addr string, job map[string]string) []map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, "ws://"+addr+"/ws/run?token="+testToken,
		&websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"tauri://localhost"}}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if err := wsjson.Write(ctx, conn, job); err != nil {
		t.Fatal(err)
	}
	var msgs []map[string]any
	for {
		var msg map[string]any
		if err := wsjson.Read(ctx, conn, &msg); err != nil {
			if websocket.CloseStatus(err) == websocket.StatusNormalClosure {
				return msgs
			}
			t.Fatalf("read: %v (after %v)", err, msgs)
		}
		msgs = append(msgs, msg)
	}
}

func last(msgs []map[string]any) map[string]any { return msgs[len(msgs)-1] }

func TestWebSocketDockerLab(t *testing.T) {
	if testing.Short() {
		t.Skip("docker integration test (-short)")
	}
	if _, err := docker.Connect(t.Context()); err != nil {
		t.Skipf("docker isn't available: %v", err)
	}
	ts, addr, store := dockerTestServer(t)
	t.Cleanup(func() { wsJob(t, addr, map[string]string{"type": "lab_clean", "course": "dk", "lesson": "lab"}) })
	labStatus := func() docker.LabStatus {
		t.Helper()
		res := do(t, ts, "GET", "/docker/lab?course=dk&lesson=lab", "", authHdr)
		var st docker.LabStatus
		if err := json.NewDecoder(res.Body).Decode(&st); err != nil || res.StatusCode != 200 {
			t.Fatalf("lab status %d: %v", res.StatusCode, err)
		}
		return st
	}
	wsJob(t, addr, map[string]string{"type": "lab_clean", "course": "dk", "lesson": "lab"})
	if st := labStatus(); st.Exists || len(st.Containers) != 1 || st.Containers[0].Exists {
		t.Errorf("before reset: %+v", st)
	}

	// Pull: busybox is present (the lab image), so it's done at once.
	msgs := wsJob(t, addr, map[string]string{"type": "docker_pull", "course": "dk"})
	if m := last(msgs); m["type"] != "pull_done" || len(m["missingImages"].([]any)) != 0 {
		t.Errorf("pull: %v", msgs)
	}

	msgs = wsJob(t, addr, map[string]string{"type": "lab_reset", "course": "dk", "lesson": "lab"})
	if last(msgs)["type"] != "lab_ready" || msgs[0]["type"] != "output" || !strings.Contains(msgs[0]["data"].(string), "fk-stest-back") {
		t.Fatalf("reset: %v", msgs)
	}
	if st := labStatus(); !st.Exists || st.Containers[0].State != "running" || len(st.Containers[0].Networks) == 0 {
		t.Errorf("after reset: %+v", st)
	}

	submit := map[string]string{"type": "submit", "course": "dk", "lesson": "lab"}
	if g := last(wsJob(t, addr, submit)); g["type"] != "grade" || g["passed"] != false {
		t.Fatalf("verify before fixing: %v", g)
	}
	// The learner's fix, in their own terminal.
	e, _ := docker.Connect(t.Context())
	defer e.Close()
	if err := e.RunSolution(t.Context(), &docker.DaemonVerify{Solution: [][]string{{"docker", "network", "connect", "fk-stest-back", "fk-stest-api"}}}, nil); err != nil {
		t.Fatal(err)
	}
	g := last(wsJob(t, addr, submit))
	if g["type"] != "grade" || g["passed"] != true || !strings.HasPrefix(g["tests"].([]any)[0].(map[string]any)["name"].(string), "Lab · ") {
		t.Fatalf("verify after fixing: %v", g)
	}
	if p, err := store.Lesson("dk", "lab"); err != nil || !p.Completed || p.Attempts != 2 {
		t.Errorf("progress: %+v %v", p, err)
	}

	if m := last(wsJob(t, addr, map[string]string{"type": "lab_clean", "course": "dk", "lesson": "lab"})); m["type"] != "lab_cleaned" {
		t.Errorf("clean: %v", m)
	}
	if st := labStatus(); st.Exists {
		t.Errorf("after clean: %+v", st)
	}
	if res := do(t, ts, "GET", "/docker/lab?course=dk&lesson=nope", "", authHdr); res.StatusCode != http.StatusBadRequest {
		t.Errorf("not a lab: %d", res.StatusCode)
	}
}

func TestWebSocketLabJobsNeedALab(t *testing.T) {
	if _, err := docker.Connect(t.Context()); err != nil {
		t.Skipf("docker isn't available: %v", err)
	}
	_, addr, _ := dockerTestServer(t)
	m := last(wsJob(t, addr, map[string]string{"type": "lab_reset", "course": "dk", "lesson": "nope"}))
	if m["type"] != "error" {
		t.Errorf("unknown lesson: %v", m)
	}
}

func TestBuildCacheEndpoint(t *testing.T) {
	if _, err := docker.Connect(t.Context()); err != nil {
		t.Skipf("docker isn't available: %v", err)
	}
	ts, _, _ := dockerTestServer(t)
	res := do(t, ts, "GET", "/docker/build-cache", "", authHdr)
	var bc struct{ TotalBytes, ReclaimableBytes, FreedBytes int64 }
	if err := json.NewDecoder(res.Body).Decode(&bc); err != nil || res.StatusCode != 200 {
		t.Fatalf("build cache %d: %v", res.StatusCode, err)
	}
	if bc.TotalBytes < 0 || bc.ReclaimableBytes > bc.TotalBytes || bc.FreedBytes != 0 {
		t.Errorf("build cache: %+v", bc)
	}
	// Clearing it isn't tested here: it's shared with the machine's other builds.
	if res := do(t, ts, "DELETE", "/docker/build-cache", "", nil); res.StatusCode != http.StatusUnauthorized {
		t.Errorf("clearing without a token: %d", res.StatusCode)
	}
}
