package docker

// Integration tests against the local Docker daemon. They're skipped with
// -short or when Docker isn't running, and use only small public images
// (alpine, busybox).

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"freeknowledge/engine/internal/runner"
)

func dockerEngine(t *testing.T) *Engine {
	t.Helper()
	if testing.Short() {
		t.Skip("docker integration test (-short)")
	}
	e, err := Connect(t.Context())
	if err != nil {
		t.Skipf("docker isn't available: %v", err)
	}
	t.Cleanup(func() { e.Close() })
	return e
}

// assertNoLeftovers checks that a session's resources are all gone.
func assertNoLeftovers(t *testing.T, e *Engine, session string) {
	t.Helper()
	if session == "" {
		t.Fatal("no session id in the report")
	}
	ctx := context.Background()
	f := client.Filters{}.Add("label", LabelSession+"="+session)
	cs, _ := e.Client.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: f.Clone()})
	ns, _ := e.Client.NetworkList(ctx, client.NetworkListOptions{Filters: f.Clone()})
	vs, _ := e.Client.VolumeList(ctx, client.VolumeListOptions{Filters: f.Clone()})
	is, _ := e.Client.ImageList(ctx, client.ImageListOptions{Filters: f.Clone()})
	if n := len(cs.Items) + len(ns.Items) + len(vs.Items) + len(is.Items); n > 0 {
		t.Errorf("session %s left %d containers, %d networks, %d volumes, %d images", session, len(cs.Items), len(ns.Items), len(vs.Items), len(is.Items))
	}
}

// streamed records streamed output, to check it arrives while grading.
type streamed struct {
	mu   sync.Mutex
	text strings.Builder
}

func (s *streamed) fn(_ runner.Phase, _ string, chunk string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.text.WriteString(chunk)
}

func (s *streamed) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.text.String()
}

func requirePassed(t *testing.T, res Result) {
	t.Helper()
	if res.Passed {
		return
	}
	for _, c := range res.Checks {
		t.Logf("%-7s %-5s %s: %s", c.Group, c.Status, c.Name, c.Message)
	}
	t.Fatalf("expected a pass (error %q)\nstderr: %s", res.Error, tail(res.Stderr, 3000))
}

func checkByName(res Result, name string) (Check, bool) {
	for _, c := range res.Checks {
		if c.Name == name {
			return c, true
		}
	}
	return Check{}, false
}

const multiStage = `FROM alpine:3.20 AS build
RUN dd if=/dev/zero of=/big bs=1M count=8 && echo built > /out

FROM alpine:3.20
RUN adduser -D -u 10001 app
COPY --from=build /out /app/out
USER app
ENV PORT=8080
EXPOSE 8080
CMD ["cat", "/app/out"]
`

func TestIntegrationBuildAndLayers(t *testing.T) {
	e := dockerEngine(t)
	out := &streamed{}
	res := Grade(t.Context(), Job{
		Spec: Spec{Mode: ModeBuild,
			LintRules:       &LintRules{RequireMultistage: true, RequireNonRootUser: true, ForbidLatestTag: true},
			BuildAssertions: &BuildAssertions{MaxSizeMB: 20, MaxLayers: 4, ExpectedExposedPorts: []string{"8080"}, ExpectedEnv: map[string]string{"PORT": "8080"}, ExpectedUser: "app"},
		},
		Files:    map[string]string{"Dockerfile": multiStage, ".dockerignore": ".git\n"},
		Timeout:  4 * time.Minute,
		OnOutput: out.fn,
	})
	requirePassed(t, res)
	assertNoLeftovers(t, e, res.Report.Session)
	if !strings.Contains(out.String(), "Building image") || !strings.Contains(out.String(), "#") {
		t.Errorf("build output wasn't streamed: %q", tail(out.String(), 500))
	}

	img := res.Report.Image
	if img == nil {
		t.Fatal("no image report")
	}
	// The 8 MB file stays in the build stage: the final image is alpine
	// plus a few kB.
	if img.SizeBytes > 15*MB || img.BaseBytes < 3*MB || img.BudgetBytes != 20*MB {
		t.Errorf("size %d base %d budget %d", img.SizeBytes, img.BaseBytes, img.BudgetBytes)
	}
	var own []string
	var sum int64
	for _, l := range img.Layers {
		sum += l.SizeBytes
		if !l.Base {
			own = append(own, l.Instruction)
		}
		if strings.Contains(l.CreatedBy, "dd if=/dev/zero") {
			t.Errorf("a build-stage step appears in the final image: %+v", l)
		}
	}
	if want := "RUN COPY USER ENV EXPOSE CMD"; strings.Join(own, " ") != want {
		t.Errorf("own layers %v, want %s", own, want)
	}
	if sum != img.SizeBytes {
		t.Errorf("layers add up to %d, image size %d", sum, img.SizeBytes)
	}
	if img.BaseImage != "alpine:3.20" || img.Stages != 2 {
		t.Errorf("base %q stages %d", img.BaseImage, img.Stages)
	}

	// Over budget: a clear failure naming the biggest layer.
	res = Grade(t.Context(), Job{
		Spec:    Spec{Mode: ModeBuild, BuildAssertions: &BuildAssertions{MaxSizeMB: 1}},
		Files:   map[string]string{"Dockerfile": multiStage},
		Timeout: 4 * time.Minute,
	})
	if c, _ := checkByName(res, "Image is at most 1 MB"); res.Passed || c.Status != StatusFail || !strings.Contains(c.Message, "over budget") {
		t.Errorf("over-budget build: passed=%v check=%+v", res.Passed, c)
	}
	assertNoLeftovers(t, e, res.Report.Session)
}

func TestIntegrationBuildFailure(t *testing.T) {
	e := dockerEngine(t)
	res := Grade(t.Context(), Job{
		Spec:    Spec{Mode: ModeRuntime},
		Files:   map[string]string{"Dockerfile": "FROM alpine:3.20\nRUN exit 3\n"},
		Timeout: 3 * time.Minute,
	})
	c, _ := checkByName(res, "Image builds")
	if res.Passed || c.Status != StatusFail || !strings.Contains(c.Message, "exit") {
		t.Errorf("failed build: passed=%v check=%+v", res.Passed, c)
	}
	if len(res.Checks) != 1 {
		t.Errorf("a failed build should stop grading: %+v", res.Checks)
	}
	assertNoLeftovers(t, e, res.Report.Session)
}

const webDockerfile = `FROM busybox:1.36
RUN mkdir -p /www /data && echo ok > /www/health && adduser -D -u 10001 web && chown web /data
USER web
EXPOSE 8080
CMD ["httpd", "-f", "-p", "8080", "-h", "/www"]
`

func TestIntegrationRuntimeContainer(t *testing.T) {
	e := dockerEngine(t)
	out := &streamed{}
	res := Grade(t.Context(), Job{
		Spec: Spec{Mode: ModeRuntime, RuntimeAssertions: &RuntimeAssertions{
			Container:    &ContainerRun{Env: map[string]string{"GREETING": "hi"}, Volumes: map[string]string{"data": "/data"}},
			HTTPChecks:   []HTTPCheck{{Port: 8080, Path: "/health", BodyContains: "ok"}},
			ExecChecks:   []ExecCheck{{Command: []string{"id", "-u"}, StdoutMatches: `^10001`}, {Command: []string{"sh", "-c", "echo $GREETING"}, StdoutContains: "hi"}},
			VolumeChecks: []VolumeCheck{{Write: []string{"sh", "-c", "echo keep > /data/x"}, Read: []string{"cat", "/data/x"}, ExpectStdout: "keep"}},
		}},
		Files:    map[string]string{"Dockerfile": webDockerfile},
		Timeout:  4 * time.Minute,
		OnOutput: out.fn,
	})
	requirePassed(t, res)
	if !strings.Contains(out.String(), "Recreating containers") {
		t.Errorf("volume check didn't recreate the container: %q", tail(out.String(), 400))
	}
	if _, ok := res.Report.Logs[SingleService]; !ok {
		t.Errorf("no logs for %s: %v", SingleService, res.Report.Logs)
	}
	assertNoLeftovers(t, e, res.Report.Session)

	// Failures: wrong status, a port that isn't published, data without a
	// volume, an exited container.
	res = Grade(t.Context(), Job{
		Spec: Spec{Mode: ModeRuntime, RuntimeAssertions: &RuntimeAssertions{
			HTTPChecks:   []HTTPCheck{{Port: 8080, Path: "/missing", TimeoutMs: 1500}, {Port: 9999, TimeoutMs: 500}},
			VolumeChecks: []VolumeCheck{{Write: []string{"sh", "-c", "echo keep > /tmp/x"}, Read: []string{"cat", "/tmp/x"}, ExpectStdout: "keep"}},
		}},
		Files:   map[string]string{"Dockerfile": webDockerfile},
		Timeout: 4 * time.Minute,
	})
	if res.Passed {
		t.Fatal("expected failures")
	}
	for name, msg := range map[string]string{
		"GET /missing on port 8080 returns 200":                  "got status 404",
		"GET / on port 9999 returns 200":                         "isn't published",
		"Data in the service survives recreating the containers": "named volume",
	} {
		if c, ok := checkByName(res, name); !ok || c.Status != StatusFail || !strings.Contains(c.Message, msg) {
			t.Errorf("%s: %+v (want %q)", name, c, msg)
		}
	}
	assertNoLeftovers(t, e, res.Report.Session)
}

const composeStack3 = `services:
  web:
    build: .
    ports: ["8080:8080"]
    networks: [front, back]
    container_name: should-be-dropped
  db:
    image: busybox:1.36
    command: ["sh", "-c", "mkdir -p /www && httpd -f -p 5432 -h /www"]
    networks: [back]
    volumes: [dbdata:/data]
  outsider:
    image: busybox:1.36
    command: ["sleep", "600"]
    networks: [front]
networks:
  front: {}
  back: {}
volumes:
  dbdata: {}
`

func TestIntegrationCompose(t *testing.T) {
	e := dockerEngine(t)
	out := &streamed{}
	res := Grade(t.Context(), Job{
		Spec: Spec{Mode: ModeRuntime, ComposeFile: "docker-compose.yml", Service: "web",
			LintRules: &LintRules{RequiredServices: []string{"web", "db"}, RequireNamedVolumes: true},
			RuntimeAssertions: &RuntimeAssertions{
				HTTPChecks: []HTTPCheck{{Service: "web", Port: 8080, Path: "/health", BodyContains: "ok"}},
				NetworkChecks: []NetworkCheck{
					{From: "web", To: "db", Port: 5432, Expect: ExpectReachable},
					{From: "web", To: "db", Expect: ExpectResolves},
					{From: "outsider", To: "db", Port: 5432, Expect: ExpectUnreachable},
					{From: "outsider", To: "db", Expect: ExpectNoResolve},
				},
				VolumeChecks: []VolumeCheck{{Service: "db", Write: []string{"sh", "-c", "echo rows > /data/table"}, Read: []string{"cat", "/data/table"}, ExpectStdout: "rows"}},
				// Every service gets the single-container limits (cgroup v2).
				ExecChecks: []ExecCheck{
					{Name: "memory capped", Service: "db", Command: []string{"cat", "/sys/fs/cgroup/memory.max"}, StdoutContains: "536870912"},
					{Name: "processes capped", Service: "outsider", Command: []string{"cat", "/sys/fs/cgroup/pids.max"}, StdoutContains: "512"},
				},
			},
		},
		Files:    map[string]string{"Dockerfile": webDockerfile, "docker-compose.yml": composeStack3},
		Timeout:  5 * time.Minute,
		OnOutput: out.fn,
	})
	requirePassed(t, res)
	if top := res.Report.Topology; top == nil || len(top.Services) != 3 {
		t.Errorf("topology: %+v", top)
	}
	if len(res.Report.Logs) != 3 {
		t.Errorf("logs for %d services", len(res.Report.Logs))
	}
	// Compose's own output (container lifecycle) is streamed too.
	if s := out.String(); !strings.Contains(s, "Starting the Compose stack") || !strings.Contains(s, "Container") {
		t.Errorf("compose output wasn't streamed: %q", tail(s, 600))
	}
	assertNoLeftovers(t, e, res.Report.Session)
	// Compose's own project label: nothing left for fk-<session> either.
	f := client.Filters{}.Add("label", "com.docker.compose.project=fk-"+res.Report.Session)
	if cs, _ := e.Client.ContainerList(context.Background(), client.ContainerListOptions{All: true, Filters: f}); len(cs.Items) > 0 {
		t.Errorf("compose project left %d containers", len(cs.Items))
	}

	// Unsafe Compose files are refused before anything runs.
	res = Grade(t.Context(), Job{
		Spec:  Spec{Mode: ModeRuntime, ComposeFile: "docker-compose.yml"},
		Files: map[string]string{"docker-compose.yml": "services: {a: {image: busybox:1.36, volumes: [/:/host]}}\n"},
	})
	if c, _ := checkByName(res, "Compose file only uses lesson-safe settings"); res.Passed || c.Status != StatusFail || res.Report.Session != "" {
		t.Errorf("unsafe compose: passed=%v session=%q check=%+v", res.Passed, res.Report.Session, c)
	}
}

func TestIntegrationLab(t *testing.T) {
	e := dockerEngine(t)
	ctx := t.Context()
	lab := "itest/lab"
	d := &DaemonVerify{
		Setup: LabSetup{
			Networks:   []LabNetwork{{Name: "fk-itest-back"}},
			Containers: []LabContainer{{Name: "fk-itest-api", Image: "busybox:1.36", Command: []string{"sleep", "600"}, Volumes: map[string]string{"fk-itest-data": "/data"}, HealthCmd: "true"}},
		},
		Assertions: []LabAssert{
			{Type: AssertRunning, Container: "fk-itest-api"},
			{Type: AssertHealthy, Container: "fk-itest-api"},
			{Type: AssertNetwork, Container: "fk-itest-api", Network: "fk-itest-back"},
			{Type: AssertVolume, Container: "fk-itest-api", Volume: "fk-itest-data", Target: "/data"},
		},
		Solution: [][]string{{"docker", "network", "connect", "fk-itest-back", "fk-itest-api"}},
	}
	t.Cleanup(func() { _ = e.CleanLab(context.Background(), lab, d) })
	out := &streamed{}
	if err := e.ResetLab(ctx, lab, d, out.fn); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Lab ready") {
		t.Errorf("reset output: %q", out.String())
	}
	statuses := func() []string {
		var s []string
		for _, c := range e.VerifyLab(ctx, d) {
			s = append(s, c.Status)
		}
		return s
	}
	if got := strings.Join(statuses(), " "); got != "pass pass fail pass" {
		t.Errorf("broken lab: %s", got)
	}
	if err := e.RunSolution(ctx, d, nil); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(statuses(), " "); got != "pass pass pass pass" {
		t.Errorf("fixed lab: %s", got)
	}
	// Grading a daemon_verify lesson verifies without changing anything.
	res := Grade(ctx, Job{Spec: Spec{Mode: ModeDaemon, DaemonVerify: d}})
	requirePassed(t, res)

	// Reset puts the broken state back, even after the learner's fix.
	if err := e.ResetLab(ctx, lab, d, nil); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(statuses(), " "); got != "pass pass fail pass" {
		t.Errorf("after reset: %s", got)
	}
	if err := e.CleanLab(ctx, lab, d); err != nil {
		t.Fatal(err)
	}
	if c := e.VerifyLab(ctx, d)[0]; c.Status != StatusFail || !strings.Contains(c.Message, "no container named") {
		t.Errorf("after clean: %+v", c)
	}
}

func TestIntegrationReapOrphans(t *testing.T) {
	e := dockerEngine(t)
	ctx := t.Context()
	session := NewSessionID()
	labels := sessionLabels(session)
	if _, err := e.Client.NetworkCreate(ctx, "fk-"+session, client.NetworkCreateOptions{Labels: labels}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Client.VolumeCreate(ctx, client.VolumeCreateOptions{Name: "fk-" + session, Labels: labels}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.runOnce(ctx, "busybox:1.36", []string{"true"}, container.NetworkMode("fk-"+session), session); err != nil {
		t.Fatal(err)
	}
	ReapOrphans(ctx)
	assertNoLeftovers(t, e, session)
}

func TestIntegrationReapStaleLabs(t *testing.T) {
	e := dockerEngine(t)
	ctx := t.Context()
	lab := "itest/stale-" + NewSessionID()
	d := &DaemonVerify{Setup: LabSetup{
		Networks:   []LabNetwork{{Name: "fk-itest-stale-net"}},
		Containers: []LabContainer{{Name: "fk-itest-stale", Image: "busybox:1.36", Command: []string{"sleep", "600"}, Networks: []string{"fk-itest-stale-net"}}},
	}, Assertions: []LabAssert{{Type: "container_running", Container: "fk-itest-stale"}}}
	t.Cleanup(func() { _ = e.CleanLab(context.WithoutCancel(ctx), lab, d) })
	if err := e.ResetLab(ctx, lab, d, nil); err != nil {
		t.Fatal(err)
	}
	only := LabelLab + "=" + lab
	count := func() int {
		cs, _ := e.Client.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: client.Filters{}.Add("label", only)})
		ns, _ := e.Client.NetworkList(ctx, client.NetworkListOptions{Filters: client.Filters{}.Add("label", only)})
		return len(cs.Items) + len(ns.Items)
	}
	if err := e.reapStaleLabs(ctx, time.Hour, only); err != nil || count() != 2 {
		t.Fatalf("a fresh lab was removed (err %v, %d resources left)", err, count())
	}
	// A cutoff in the future makes the lab look old.
	if err := e.reapStaleLabs(ctx, -time.Minute, only); err != nil {
		t.Fatal(err)
	}
	if n := count(); n != 0 {
		t.Errorf("%d resources of a stale lab are left", n)
	}
}

// Stopping a run (the learner's Stop button cancels the context) must end it
// promptly and still clean up, whether it's building or already running.
func TestIntegrationCancel(t *testing.T) {
	e := dockerEngine(t)
	cases := map[string]struct {
		files map[string]string
		spec  Spec
		// cancel once this much of the run's output has appeared
		after string
	}{
		"during the build": {
			files: map[string]string{"Dockerfile": "FROM busybox:1.36\nRUN echo fk-slow-step && sleep 120\n"},
			spec:  Spec{Mode: ModeBuild},
			after: "fk-slow-step",
		},
		"while running": {
			files: map[string]string{"Dockerfile": "FROM busybox:1.36\nEXPOSE 8080\nCMD [\"sleep\", \"600\"]\n"},
			spec: Spec{Mode: ModeRuntime, RuntimeAssertions: &RuntimeAssertions{
				// Nothing listens on 8080, so this retries until stopped.
				HTTPChecks: []HTTPCheck{{Port: 8080, Path: "/", TimeoutMs: 120_000}},
			}},
			after: "Starting",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			out := &streamed{}
			go func() {
				for ctx.Err() == nil {
					if strings.Contains(out.String(), tc.after) {
						time.Sleep(500 * time.Millisecond)
						cancel()
						return
					}
					time.Sleep(100 * time.Millisecond)
				}
			}()
			start := time.Now()
			res := Grade(ctx, Job{Spec: tc.spec, Files: tc.files, Timeout: 5 * time.Minute, OnOutput: out.fn})
			took := time.Since(start)
			if ctx.Err() == nil {
				t.Fatalf("finished before it was stopped: %+v\n%s", res, tail(out.String(), 800))
			}
			if res.Passed {
				t.Error("a stopped run passed")
			}
			if took > 45*time.Second {
				t.Errorf("took %v to stop", took)
			}
			assertNoLeftovers(t, e, res.Report.Session)
		})
	}
}

// A script written on Windows (CRLF) and never chmod'ed still runs in the image.
func TestIntegrationScriptsRun(t *testing.T) {
	dockerEngine(t)
	// A unique marker keeps BuildKit from serving the RUN step from cache,
	// which would hide the script's output on a second run.
	marker := fmt.Sprintf("fk-script-ran-%d", time.Now().UnixNano())
	res := Grade(t.Context(), Job{
		Spec: Spec{Mode: ModeBuild},
		Files: map[string]string{
			"Dockerfile": "FROM busybox:1.36\r\nCOPY entry.sh /entry.sh\r\nRUN /entry.sh\r\n",
			"entry.sh":   "#!/bin/sh\r\nset -e\r\necho " + marker + "\r\n",
		},
		Timeout: 2 * time.Minute,
	})
	requirePassed(t, res)
	if !strings.Contains(res.Stdout+res.Stderr, marker) {
		t.Errorf("the script's output isn't in the build log:\n%s", tail(res.Stdout+res.Stderr, 800))
	}
}

// Labs whose faults are inside a container, checked by running a command in
// another one.
func TestIntegrationLabCommands(t *testing.T) {
	e := dockerEngine(t)
	ctx := t.Context()
	lab := "itest/commands"
	get := []string{"wget", "-T", "2", "-qO-", "http://intranet"}
	d := &DaemonVerify{
		Setup: LabSetup{
			Networks: []LabNetwork{{Name: "fk-itestcmd-a"}, {Name: "fk-itestcmd-b"}},
			Containers: []LabContainer{
				{Name: "fk-itestcmd-web", Image: "busybox:1.36", Networks: []string{"fk-itestcmd-a", "fk-itestcmd-b"}, Aliases: []string{"intranet"},
					Command: []string{"sh", "-c", "mkdir /www; echo hello > /www/index.html; exec httpd -f -p 80 -h /www"}},
				{Name: "fk-itestcmd-pc", Image: "busybox:1.36", Networks: []string{"fk-itestcmd-b"},
					Command: []string{"sh", "-c", "echo 192.0.2.1 intranet >> /etc/hosts; exec sleep 600"}},
			},
		},
		Assertions: []LabAssert{
			{Type: AssertCommand, Container: "fk-itestcmd-pc", Command: get, StdoutContains: "hello"},
			{Type: AssertDetached, Container: "fk-itestcmd-pc", Network: "fk-itestcmd-a"},
			{Type: AssertDetached, Container: "fk-itestcmd-pc", Network: "fk-itestcmd-b"},
			{Type: AssertCommand, Container: "fk-itestcmd-web", Command: get, StdoutContains: "goodbye"},
		},
		// /etc/hosts is a mount, so it's rewritten in place.
		Solution: [][]string{{"docker", "exec", "fk-itestcmd-pc", "sh", "-c", "echo 127.0.0.1 localhost > /etc/hosts"}},
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.CleanLab(context.Background(), lab, d) })
	if err := e.ResetLab(ctx, lab, d, nil); err != nil {
		t.Fatal(err)
	}
	check := func(want string) []Check {
		t.Helper()
		cs := e.VerifyLab(ctx, d)
		var got []string
		for _, c := range cs {
			got = append(got, c.Status)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("got %v, want %s: %+v", got, want, cs)
		}
		return cs
	}
	// The rest would give away what's wrong.
	if cs := check("fail skip skip skip"); !strings.Contains(cs[0].Message, "timed out") {
		t.Errorf("message: %q", cs[0].Message)
	}
	if err := e.RunSolution(ctx, d, nil); err != nil {
		t.Fatal(err)
	}
	if cs := check("pass pass fail fail"); !strings.Contains(cs[3].Message, "doesn't contain") {
		t.Errorf("message: %q", cs[3].Message)
	}
}
