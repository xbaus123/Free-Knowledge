package docker

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestSpecValidate(t *testing.T) {
	ok := []Spec{
		{Mode: ModeLint, LintRules: &LintRules{ForbidLatestTag: true}},
		{Mode: ModeBuild, ContextDir: "app", Dockerfile: "Dockerfile.prod", BuildAssertions: &BuildAssertions{MaxSizeMB: 20, ExpectedExposedPorts: []string{"8080", "53/udp"}}},
		{Mode: ModeRuntime, ComposeFile: "docker-compose.yml", RuntimeAssertions: &RuntimeAssertions{
			HTTPChecks:    []HTTPCheck{{Service: "web", Port: 80}},
			NetworkChecks: []NetworkCheck{{From: "web", To: "db", Port: 5432, Expect: ExpectReachable}, {From: "web", To: "db", Expect: ExpectResolves}},
			ExecChecks:    []ExecCheck{{Command: []string{"id", "-u"}, StdoutMatches: `^[1-9]`}},
		}},
		{Mode: ModeDaemon, DaemonVerify: &DaemonVerify{
			Setup:      LabSetup{Networks: []LabNetwork{{Name: "fk-back"}}, Containers: []LabContainer{{Name: "fk-api", Image: "busybox:1.36", Ports: map[string]int{"80/tcp": 18080}}}},
			Assertions: []LabAssert{{Type: AssertNetwork, Container: "fk-api", Network: "fk-back"}},
			Solution:   [][]string{{"docker", "network", "connect", "fk-back", "fk-api"}},
		}},
	}
	for i, s := range ok {
		if err := s.Validate(); err != nil {
			t.Errorf("spec %d: unexpected error: %v", i, err)
		}
	}
	bad := map[string]Spec{
		"no mode":           {},
		"unknown mode":      {Mode: "docker_magic"},
		"escaping context":  {Mode: ModeBuild, ContextDir: "../.."},
		"absolute file":     {Mode: ModeBuild, Dockerfile: "/etc/passwd"},
		"bad instruction":   {Mode: ModeLint, LintRules: &LintRules{ForbiddenInstructions: []string{"RUN; rm"}}},
		"runtime in build":  {Mode: ModeBuild, RuntimeAssertions: &RuntimeAssertions{}},
		"no http port":      {Mode: ModeRuntime, RuntimeAssertions: &RuntimeAssertions{HTTPChecks: []HTTPCheck{{}}}},
		"bad expect":        {Mode: ModeRuntime, RuntimeAssertions: &RuntimeAssertions{NetworkChecks: []NetworkCheck{{From: "a", To: "b", Expect: "maybe"}}}},
		"bad regexp":        {Mode: ModeRuntime, RuntimeAssertions: &RuntimeAssertions{ExecChecks: []ExecCheck{{Command: []string{"x"}, StdoutMatches: "("}}}},
		"bind in container": {Mode: ModeRuntime, RuntimeAssertions: &RuntimeAssertions{Container: &ContainerRun{Volumes: map[string]string{"/etc": "/data"}}}},
		"daemon w/o block":  {Mode: ModeDaemon},
		"lab name prefix": {Mode: ModeDaemon, DaemonVerify: &DaemonVerify{
			Setup:      LabSetup{Containers: []LabContainer{{Name: "postgres", Image: "postgres:16"}}},
			Assertions: []LabAssert{{Type: AssertRunning, Container: "postgres"}},
		}},
		"low host port": {Mode: ModeDaemon, DaemonVerify: &DaemonVerify{
			Setup:      LabSetup{Containers: []LabContainer{{Name: "fk-web", Image: "nginx:1.27", Ports: map[string]int{"80/tcp": 80}}}},
			Assertions: []LabAssert{{Type: AssertRunning, Container: "fk-web"}},
		}},
	}
	for name, s := range bad {
		if err := s.Validate(); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestSpecJSONFieldNames(t *testing.T) {
	raw := `{"mode":"docker_runtime","context_dir":"app","compose_file":"docker-compose.yml",
	  "lint_rules":{"require_non_root_user":true,"forbidden_instructions":["ADD"]},
	  "build_assertions":{"max_size_mb":30,"max_layers":8,"expected_exposed_ports":["8080"],"expected_env":{"PORT":"8080"}},
	  "runtime_assertions":{"http_checks":[{"port":8080,"expect_status":204,"body_contains":"ok","timeout_ms":500}],
	    "volume_persistence_checks":[{"write":["a"],"read":["b"],"expect_stdout":"c"}],
	    "exec_checks":[{"command":["id"],"expect_exit_code":1}]}}`
	var s Spec
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		t.Fatal(err)
	}
	if s.BuildAssertions.MaxSizeMB != 30 || s.RuntimeAssertions.HTTPChecks[0].ExpectStatus != 204 || s.RuntimeAssertions.VolumeChecks[0].ExpectStdout != "c" || s.RuntimeAssertions.ExecChecks[0].ExpectExitCode != 1 {
		t.Errorf("decoded wrong: %+v", s)
	}
	if got := s.DockerfilePath(); got != "app/Dockerfile" {
		t.Errorf("DockerfilePath = %q", got)
	}
}

func TestCheckSolutionCommand(t *testing.T) {
	allowed := [][]string{
		{"docker", "start", "fk-api"},
		{"docker", "network", "connect", "fk-back", "fk-api"},
		{"docker", "network", "connect", "--alias", "db", "fk-back", "fk-db"},
		{"docker", "stop", "-t", "1", "fk-api"},
		{"docker", "rm", "-f", "fk-api"},
		{"docker", "run", "-d", "--name", "fk-api", "-p", "127.0.0.1:18080:80", "-v", "fk-data:/data", "--network", "fk-back", "nginx:1.27", "nginx", "-g", "daemon off;"},
		{"docker", "volume", "create", "fk-data"},
		{"docker", "exec", "fk-api", "sh", "-c", "echo 0.0.0.0:80 > /etc/listen"},
		{"docker", "exec", "-d", "-e", "A=b", "fk-api", "httpd"},
	}
	for _, argv := range allowed {
		if err := CheckSolutionCommand(argv); err != nil {
			t.Errorf("%v: unexpected error: %v", argv, err)
		}
	}
	denied := [][]string{
		{"rm", "-rf", "/"},
		{"docker"},
		{"docker", "exec", "fk-api"},
		{"docker", "exec", "my-database", "sh"},
		{"docker", "exec", "-d", "my-database", "fk-api"},
		{"docker", "exec", "--privileged", "fk-api", "sh"},
		{"docker", "rm", "-f", "my-database"},
		{"docker", "network", "connect", "bridge", "fk-api"},
		{"docker", "system", "prune", "-af"},
		{"docker", "run", "--name", "fk-x", "--privileged", "alpine"},
		{"docker", "run", "--name=fk-x", "--cap-add=SYS_ADMIN", "alpine"},
		{"docker", "run", "--name", "fk-x", "-v", "/:/host", "alpine"},
		{"docker", "run", "--name", "fk-x", "-v", "/var/run/docker.sock:/var/run/docker.sock", "alpine"},
		{"docker", "run", "--name", "fk-x", "--network", "host", "alpine"},
		{"docker", "run", "--name", "fk-x", "--mount", "type=bind,src=/,dst=/h", "alpine"},
		{"docker", "run", "-d", "alpine"}, // unnamed
		{"docker", "run", "--name", "other", "alpine"},
	}
	for _, argv := range denied {
		if err := CheckSolutionCommand(argv); err == nil {
			t.Errorf("%v: expected an error", argv)
		}
	}
}

func lintChecks(t *testing.T, spec Spec, files map[string]string) map[string]Check {
	t.Helper()
	out := map[string]Check{}
	for _, c := range Lint(spec, files) {
		out[c.Name] = c
	}
	return out
}

func TestLintDockerfile(t *testing.T) {
	rules := &LintRules{
		RequireNonRootUser: true, ForbidLatestTag: true, RequireMultistage: true, RequireHealthcheck: true,
		RequireDockerignore: true, DockerignoreEntries: []string{".git", "node_modules/"},
		ForbiddenInstructions: []string{"ADD"}, RequiredInstructions: []string{"EXPOSE"},
	}
	spec := Spec{Mode: ModeLint, LintRules: rules}

	bad := lintChecks(t, spec, map[string]string{
		"Dockerfile": "FROM node\nWORKDIR /app\nADD . .\nRUN npm ci \\\n  && npm run build\nCMD [\"node\", \"server.js\"]\n",
	})
	wantFail := map[string]string{
		"Base images are pinned (no :latest)": "Dockerfile:1: FROM node floats",
		"Uses a multi-stage build":            "Dockerfile:1: this is the only stage",
		"Runs as a non-root user":             "Dockerfile:1: the final stage has no USER instruction",
		"Defines a HEALTHCHECK":               "Dockerfile:1: the final stage has no HEALTHCHECK",
		"Has a .dockerignore":                 ".dockerignore",
		"Avoids ADD":                          "Dockerfile:3: ADD",
		"Uses EXPOSE":                         "Dockerfile:1: the final stage is missing a EXPOSE instruction",
	}
	for name, msg := range wantFail {
		c, ok := bad[name]
		if !ok {
			t.Errorf("missing check %q (got %v)", name, slices.Collect(mapKeys(bad)))
			continue
		}
		if c.Status != StatusFail || !strings.Contains(c.Message, msg) {
			t.Errorf("%s: got %s %q, want fail containing %q", name, c.Status, c.Message, msg)
		}
	}

	good := lintChecks(t, spec, map[string]string{
		"Dockerfile": `# syntax=docker/dockerfile:1
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY . .
RUN go build -o /out/server .

FROM alpine:3.20
RUN adduser -D -u 10001 app
COPY --from=build /out/server /app/server
USER app
EXPOSE 8080
HEALTHCHECK CMD wget -qO- http://localhost:8080/health || exit 1
CMD ["/app/server"]
`,
		".dockerignore": "# junk\n.git\nnode_modules\n",
	})
	for name, c := range good {
		if c.Status != StatusPass {
			t.Errorf("%s: %s %q", name, c.Status, c.Message)
		}
	}
	if len(good) != len(wantFail) {
		t.Errorf("got %d checks, want %d", len(good), len(wantFail))
	}
}

func TestLintEdgeCases(t *testing.T) {
	spec := Spec{Mode: ModeLint, LintRules: &LintRules{RequireNonRootUser: true, ForbidLatestTag: true, RequireMultistage: true}}
	cases := map[string]struct {
		dockerfile string
		fails      []string
	}{
		"root user": {"FROM alpine:3.20\nUSER root\n", []string{"Runs as a non-root user", "Uses a multi-stage build"}},
		"uid 0":     {"FROM alpine:3.20\nUSER 0:0\n", []string{"Runs as a non-root user", "Uses a multi-stage build"}},
		"latest + stage ref ok": {"FROM golang:latest AS build\nRUN true\nFROM build AS final\nUSER app\n",
			[]string{"Base images are pinned (no :latest)", "Uses a multi-stage build"}}, // no COPY --from
		"digest and variable are fine": {"ARG BASE=alpine\nFROM $BASE AS b\nFROM alpine@sha256:abc\nCOPY --from=b /x /x\nUSER 1000\n", nil},
		"registry port isn't a tag":    {"FROM localhost:5000/app AS b\nFROM scratch\nCOPY --from=b / /\nUSER 1000\n", []string{"Base images are pinned (no :latest)"}},
	}
	for name, tc := range cases {
		checks := lintChecks(t, spec, map[string]string{"Dockerfile": tc.dockerfile})
		var fails []string
		for n, c := range checks {
			if c.Status != StatusPass {
				fails = append(fails, n)
			}
		}
		slices.Sort(fails)
		want := slices.Clone(tc.fails)
		slices.Sort(want)
		if !slices.Equal(fails, want) {
			t.Errorf("%s: failing %v, want %v", name, fails, want)
		}
	}
	// A broken Dockerfile is one clear failure, not a cascade.
	checks := Lint(spec, map[string]string{"Dockerfile": "RUN echo no from\n"})
	if len(checks) != 1 || checks[0].Status != StatusFail {
		t.Errorf("unparseable Dockerfile: %+v", checks)
	}
}

const sampleCompose = `services:
  web:
    build: ./web
    ports: ["8080:80", "127.0.0.1:9090:9090/udp"]
    networks: [front, back]
    depends_on:
      db: {condition: service_healthy}
    container_name: fixed-name
  db:
    image: postgres:16-alpine
    volumes:
      - pgdata:/var/lib/postgresql/data
      - ./init:/docker-entrypoint-initdb.d
    networks: [back]
    healthcheck:
      test: ["CMD", "pg_isready"]
  cache:
    image: redis
    ports:
      - target: 6379
        published: 6379
networks:
  front: {}
  back: {internal: true}
volumes:
  pgdata:
`

func TestParseCompose(t *testing.T) {
	c, err := ParseCompose([]byte(sampleCompose))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.ServiceNames(); !slices.Equal(got, []string{"cache", "db", "web"}) {
		t.Errorf("services = %v", got)
	}
	web, _ := c.Service("web")
	if web.Build != "./web" || !slices.Equal(web.Networks, []string{"front", "back"}) || !slices.Equal(web.DependsOn, []string{"db"}) || web.Line != 2 {
		t.Errorf("web = %+v", web)
	}
	db, _ := c.Service("db")
	if !db.Healthcheck || len(db.Volumes) != 2 || db.Volumes[0].Type != "volume" || db.Volumes[1].Type != "bind" {
		t.Errorf("db = %+v", db)
	}
	cache, _ := c.Service("cache")
	if !slices.Equal(cache.Networks, []string{"default"}) || cache.Ports[0] != "6379:6379" {
		t.Errorf("cache = %+v", cache)
	}
	if !slices.Equal(c.Networks, []string{"default", "back", "front"}) || !slices.Equal(c.Volumes, []string{"pgdata"}) {
		t.Errorf("networks %v volumes %v", c.Networks, c.Volumes)
	}
	if _, err := ParseCompose([]byte("services: {}\n")); err == nil {
		t.Error("expected an error for no services")
	}
	if _, err := ParseCompose([]byte("- a\n")); err == nil {
		t.Error("expected an error for a non-mapping document")
	}
}

func TestComposeLint(t *testing.T) {
	spec := Spec{Mode: ModeLint, ComposeFile: "docker-compose.yml", LintRules: &LintRules{
		ForbidLatestTag: true, RequiredServices: []string{"web", "db", "worker"}, RequireServiceHealthchecks: true, RequireNamedVolumes: true,
	}}
	checks := lintChecks(t, spec, map[string]string{"docker-compose.yml": sampleCompose})
	for name, msg := range map[string]string{
		"Base images are pinned (no :latest)": "service cache uses image redis",
		"Defines services web, db, worker":    `add a "worker" service`,
		"Every service has a healthcheck":     "service web has no healthcheck",
		"Data lives in named volumes":         "/docker-entrypoint-initdb.d with a bind mount",
	} {
		if c := checks[name]; c.Status != StatusFail || !strings.Contains(c.Message, msg) {
			t.Errorf("%s: got %s %q, want fail containing %q", name, c.Status, c.Message, msg)
		}
	}
}

func TestComposeSafety(t *testing.T) {
	c, _ := ParseCompose([]byte(sampleCompose))
	if err := c.CheckSafety("."); err != nil {
		t.Errorf("sample compose: %v", err)
	}
	unsafe := map[string]string{
		"privileged":     "services: {a: {image: x, privileged: true}}",
		"host network":   "services: {a: {image: x, network_mode: host}}",
		"host pid":       "services: {a: {image: x, pid: host}}",
		"cap_add":        "services: {a: {image: x, cap_add: [SYS_ADMIN]}}",
		"devices":        "services: {a: {image: x, devices: [/dev/sda]}}",
		"docker socket":  "services: {a: {image: x, volumes: [/var/run/docker.sock:/var/run/docker.sock]}}",
		"abs bind":       "services: {a: {image: x, volumes: [/etc:/host-etc]}}",
		"home bind":      "services: {a: {image: x, volumes: [~/.ssh:/ssh]}}",
		"escaping bind":  "services: {a: {image: x, volumes: [../../:/up]}}",
		"long bind":      "services: {a: {image: x, volumes: [{type: bind, source: /, target: /h}]}}",
		"escaping build": "services: {a: {build: ../..}}",
		"build network":  "services: {a: {build: {context: ., network: host}}}",
		"driver_opts":    "services: {a: {image: x}}\nvolumes: {v: {driver_opts: {type: none, o: bind, device: /}}}",
		"external net":   "services: {a: {image: x}}\nnetworks: {n: {external: true}}",
		"include":        "include: [../other.yml]\nservices: {a: {image: x}}",
		"env_file":       "services: {a: {image: x, env_file: /etc/environment}}",
	}
	for name, src := range unsafe {
		c, err := ParseCompose([]byte(src))
		if err != nil {
			t.Errorf("%s: parse: %v", name, err)
			continue
		}
		if err := c.CheckSafety("."); err == nil {
			t.Errorf("%s: expected a safety error", name)
		}
	}
	// A compose file in a subfolder may bind ./data, not ../../.
	c, _ = ParseCompose([]byte("services: {a: {image: x, volumes: [../shared:/s]}}"))
	if err := c.CheckSafety("deploy"); err != nil {
		t.Errorf("../shared from deploy/ stays inside: %v", err)
	}
}

func TestComposeRewrite(t *testing.T) {
	c, _ := ParseCompose([]byte(sampleCompose))
	out, err := c.Rewrite("abc123")
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	services := doc["services"].(map[string]any)
	web := services["web"].(map[string]any)
	if got := web["ports"].([]any); got[0] != "127.0.0.1::80" || got[1] != "127.0.0.1::9090/udp" {
		t.Errorf("web ports = %v", got)
	}
	if _, ok := web["container_name"]; ok {
		t.Error("container_name should be dropped")
	}
	if l := web["labels"].(map[string]any); l[LabelSession] != "abc123" || l[LabelEphemeral] != "true" {
		t.Errorf("web labels = %v", l)
	}
	if b := web["build"].(map[string]any); b["context"] != "./web" || b["labels"].(map[string]any)[LabelSession] != "abc123" {
		t.Errorf("web build = %v", b)
	}
	cache := services["cache"].(map[string]any)
	if p := cache["ports"].([]any)[0].(map[string]any); p["host_ip"] != "127.0.0.1" || p["published"] != nil {
		t.Errorf("cache port = %v", p)
	}
	nets := doc["networks"].(map[string]any)
	for _, n := range []string{"default", "front", "back"} {
		if l := nets[n].(map[string]any)["labels"].(map[string]any); l[LabelSession] != "abc123" {
			t.Errorf("network %s labels = %v", n, l)
		}
	}
	if nets["back"].(map[string]any)["internal"] != true {
		t.Error("network settings should be kept")
	}
	if l := doc["volumes"].(map[string]any)["pgdata"].(map[string]any)["labels"].(map[string]any); l[LabelEphemeral] != "true" {
		t.Errorf("volume labels = %v", l)
	}
	// The original document is untouched.
	if c.raw["services"].(map[string]any)["web"].(map[string]any)["container_name"] != "fixed-name" {
		t.Error("Rewrite changed the parsed Compose file")
	}
}

func TestFormatCreatedBy(t *testing.T) {
	cases := map[string][2]string{
		`RUN |1 VERSION=1 /bin/sh -c adduser -D app # buildkit`:     {"RUN", "RUN adduser -D app"},
		`RUN /bin/sh -c apk add --no-cache curl # buildkit`:         {"RUN", "RUN apk add --no-cache curl"},
		`COPY /out /app/out # buildkit`:                             {"COPY", "COPY /out /app/out"},
		`ADD alpine-minirootfs-3.20.10-aarch64.tar.gz / # buildkit`: {"ADD", "ADD alpine-minirootfs-3.20.10-aarch64.tar.gz /"},
		`EXPOSE [8080/tcp]`:                   {"EXPOSE", "EXPOSE 8080/tcp"},
		`EXPOSE map[8080/tcp:{} 9090/udp:{}]`: {"EXPOSE", "EXPOSE 8080/tcp 9090/udp"},
		`HEALTHCHECK &{["CMD-SHELL" "wget -qO- localhost"] "0s" "0s" "0s" "0s" '\x00'}`: {"HEALTHCHECK", "HEALTHCHECK CMD wget -qO- localhost"},
		`/bin/sh -c #(nop)  CMD ["/bin/sh"]`:                                            {"CMD", `CMD ["/bin/sh"]`},
		`/bin/sh -c apk add git`:                                                        {"RUN", "RUN apk add git"},
		`|2 A=1 B=2 /bin/sh -c make`:                                                    {"RUN", "RUN make"},
		`ENV APP_ENV=prod`:                                                              {"ENV", "ENV APP_ENV=prod"},
		`ARG VERSION=1`:                                                                 {"ARG", "ARG VERSION=1"},
		``:                                                                              {"", ""},
		`created by some tool`:                                                          {"", "created by some tool"},
	}
	for in, want := range cases {
		instr, text := FormatCreatedBy(in)
		if instr != want[0] || text != want[1] {
			t.Errorf("FormatCreatedBy(%q) = %q, %q; want %q, %q", in, instr, text, want[0], want[1])
		}
	}
}

// TestMarkOwnLayers uses the real history of a multi-stage build (newest
// last here, as InspectImage orders it): the build stage leaves nothing,
// and the base image's CMD isn't mistaken for the final stage's.
func TestMarkOwnLayers(t *testing.T) {
	df, err := ParseDockerfile("Dockerfile", []byte(`FROM alpine:3.20 AS build
RUN echo hi > /out
FROM alpine:3.20
ARG VERSION=1
ENV APP_ENV=prod
WORKDIR /app
COPY --from=build /out /app/out
RUN adduser -D app
USER app
EXPOSE 8080
HEALTHCHECK CMD true
CMD ["sh"]
`))
	if err != nil {
		t.Fatal(err)
	}
	if df.RootImage() != "alpine:3.20" || len(df.Stages) != 2 {
		t.Fatalf("root %q stages %d", df.RootImage(), len(df.Stages))
	}
	history := []string{
		`ADD alpine-minirootfs-3.20.10-aarch64.tar.gz / # buildkit`, `CMD ["/bin/sh"]`,
		`ARG VERSION=1`, `ENV APP_ENV=prod`, `WORKDIR /app`, `COPY /out /app/out # buildkit`,
		`RUN |1 VERSION=1 /bin/sh -c adduser -D app # buildkit`, `USER app`, `EXPOSE [8080/tcp]`,
		`HEALTHCHECK &{["CMD-SHELL" "true"] "0s" "0s" "0s" "0s" '\x00'}`, `CMD ["sh"]`,
	}
	layers := make([]Layer, len(history))
	for i, h := range history {
		layers[i].Instruction, layers[i].CreatedBy = FormatCreatedBy(h)
		layers[i].Base = true
	}
	markOwnLayers(layers, df.finalInstructions())
	for i, l := range layers {
		if wantBase := i < 2; l.Base != wantBase {
			t.Errorf("layer %d (%s): base = %v", i, l.CreatedBy, l.Base)
		}
	}
	if layers[5].Line != 7 || layers[6].Line != 8 {
		t.Errorf("lines: COPY %d RUN %d", layers[5].Line, layers[6].Line)
	}

	// FROM an earlier stage: that stage's instructions are in the image too.
	df, _ = ParseDockerfile("Dockerfile", []byte("FROM alpine:3.20 AS base\nRUN apk add curl\nFROM base\nCOPY a /a\n"))
	if got := len(df.finalInstructions()); got != 2 || df.RootImage() != "alpine:3.20" {
		t.Errorf("chained stage: %d instructions, root %q", got, df.RootImage())
	}
}

func TestCheckBuild(t *testing.T) {
	r := &ImageReport{
		SizeBytes: 25 * MB, LayerCount: 5, ExposedPorts: []string{"8080/tcp"}, Env: []string{"PATH=/bin", "PORT=8080"}, User: "app",
		Layers: []Layer{{CreatedBy: "ADD rootfs", SizeBytes: 8 * MB, Base: true}, {CreatedBy: "COPY node_modules", SizeBytes: 17 * MB}},
	}
	a := &BuildAssertions{MaxSizeMB: 20, MaxLayers: 4, ExpectedExposedPorts: []string{"8080", "9090"}, ExpectedEnv: map[string]string{"PORT": "8080", "NODE_ENV": ""}, ExpectedUser: "app"}
	got := map[string]Check{}
	for _, c := range CheckBuild(a, r) {
		got[c.Name] = c
	}
	expect := map[string]string{
		"Image is at most 20 MB":      "fail:5.0 MB over budget",
		"At most 4 filesystem layers": "fail:5 layers",
		"Exposes 8080, 9090":          "fail:9090/tcp",
		"Sets PORT=8080":              "pass:",
		"Sets NODE_ENV":               "fail:doesn't set NODE_ENV",
		"Runs as user app":            "pass:",
	}
	for name, want := range expect {
		status, msg, _ := strings.Cut(want, ":")
		c, ok := got[name]
		if !ok || c.Status != status || !strings.Contains(c.Message, msg) {
			t.Errorf("%s: got %+v, want %s containing %q", name, c, status, msg)
		}
	}
	if !strings.Contains(got["Image is at most 20 MB"].Message, "COPY node_modules") {
		t.Errorf("size failure should name the biggest layer: %q", got["Image is at most 20 MB"].Message)
	}
	if r.BudgetBytes != 20*MB || r.MaxLayers != 4 {
		t.Errorf("report budget %d layers %d", r.BudgetBytes, r.MaxLayers)
	}
}

func TestLintModeNeedsNoDaemon(t *testing.T) {
	t.Setenv("DOCKER_HOST", "unix:///nonexistent.sock")
	res := Grade(t.Context(), Job{
		Spec:  Spec{Mode: ModeLint, LintRules: &LintRules{RequireNonRootUser: true}},
		Files: map[string]string{"Dockerfile": "FROM alpine:3.20\nUSER nobody\n"},
	})
	if !res.Passed || res.Error != "" || len(res.Checks) != 1 {
		t.Errorf("lint-only grade: %+v", res)
	}
}

func mapKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func TestComposeResourceCaps(t *testing.T) {
	src := `services:
  big: {image: x, mem_limit: 4g, pids_limit: 100000, memswap_limit: 8g, deploy: {resources: {limits: {memory: 2g, pids: 9000}}}}
  small: {image: x, mem_limit: 128m, pids_limit: 50}
  deploysmall: {image: x, deploy: {resources: {limits: {memory: 64M}}}}
  none: {image: x}
`
	c, err := ParseCompose([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	out, err := c.Rewrite("s")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Services map[string]map[string]any `yaml:"services"`
	}
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	want := map[string][2]int{
		"big":         {containerMemory, containerPids},
		"small":       {128 << 20, 50},
		"deploysmall": {64 << 20, containerPids},
		"none":        {containerMemory, containerPids},
	}
	for name, w := range want {
		s := doc.Services[name]
		if s["mem_limit"] != w[0] || s["pids_limit"] != w[1] {
			t.Errorf("%s: mem_limit=%v pids_limit=%v, want %d and %d", name, s["mem_limit"], s["pids_limit"], w[0], w[1])
		}
		if s["memswap_limit"] != nil {
			t.Errorf("%s: memswap_limit should be dropped", name)
		}
	}
	if l := doc.Services["big"]["deploy"].(map[string]any)["resources"].(map[string]any)["limits"].(map[string]any); len(l) != 0 {
		t.Errorf("deploy limits should be replaced by mem_limit/pids_limit: %v", l)
	}

	for name, src := range map[string]string{
		"too many services": "services: {a: {image: x}, b: {image: x}, c: {image: x}, d: {image: x}, e: {image: x}, f: {image: x}, g: {image: x}, h: {image: x}, i: {image: x}}",
		"scale":             "services: {a: {image: x, scale: 50}}",
		"replicas":          "services: {a: {image: x, deploy: {replicas: 20}}}",
	} {
		c, _ := ParseCompose([]byte(src))
		if err := c.CheckSafety("."); err == nil {
			t.Errorf("%s: expected a safety error", name)
		}
	}
}

func TestParseBytes(t *testing.T) {
	for in, want := range map[any]int64{"512m": 512 << 20, "1g": 1 << 30, "1.5G": 3 << 29, "100kb": 100 << 10, "2048": 2048, 4096: 4096, "64MB": 64 << 20} {
		if got, ok := parseBytes(in); !ok || got != want {
			t.Errorf("parseBytes(%v) = %d, %v; want %d", in, got, ok, want)
		}
	}
	if _, ok := parseBytes("lots"); ok {
		t.Error(`parseBytes("lots") should fail`)
	}
}
