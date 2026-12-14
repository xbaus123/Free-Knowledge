// Package docker grades Docker and Docker Compose lessons against the local
// Docker daemon: Dockerfile/Compose linting, image builds with layer
// inspection, container and Compose runtime checks, and live-daemon
// troubleshooting labs.
//
// A docker lesson's config.json has "type": "docker" and a "docker" block:
//
//	"docker": {
//	  "mode": "docker_build",            // dockerfile_lint | docker_build | docker_runtime | daemon_verify
//	  "context_dir": ".",                // relative to the lesson files (starter/ root)
//	  "dockerfile": "Dockerfile",        // relative to context_dir
//	  "compose_file": "docker-compose.yml",
//	  "lint_rules": {...}, "build_assertions": {...},
//	  "runtime_assertions": {...}, "daemon_verify": {...}
//	}
//
// Modes are cumulative: docker_build also runs the lint rules, and
// docker_runtime also builds and checks the image. daemon_verify is separate:
// it seeds a broken state on the learner's daemon and checks their fix.
//
// This file only declares the schema and validates it; it doesn't talk to
// Docker, so the course loader can use it.
package docker

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
)

// Grading modes.
const (
	ModeLint    = "dockerfile_lint"
	ModeBuild   = "docker_build"
	ModeRuntime = "docker_runtime"
	ModeDaemon  = "daemon_verify"
)

// Labels on everything the engine creates, so the reaper can find leftovers.
const (
	LabelEphemeral = "com.freeknowledge.ephemeral"
	LabelSession   = "com.freeknowledge.session"
	// LabelLab marks daemon_verify lab resources ("<course>/<lesson>"). Labs
	// aren't ephemeral: they survive an engine restart so a learner's
	// half-finished fix isn't wiped.
	LabelLab = "com.freeknowledge.lab"
)

// LabPrefix is required on every lab resource name, so resets never touch
// the learner's own containers, networks, or volumes.
const LabPrefix = "fk-"

// Docker lessons get longer time limits than code lessons: builds pull and
// compile.
const (
	DefaultTimeoutMs = 5 * 60 * 1000
	MaxTimeoutMs     = 15 * 60 * 1000
)

// Spec is a lesson's "docker" block.
type Spec struct {
	Mode        string `json:"mode"`
	ContextDir  string `json:"context_dir,omitempty"`
	Dockerfile  string `json:"dockerfile,omitempty"`
	ComposeFile string `json:"compose_file,omitempty"`
	// Service is the Compose service built from Dockerfile, whose image the
	// build assertions and the layer inspector describe.
	Service           string             `json:"service,omitempty"`
	LintRules         *LintRules         `json:"lint_rules,omitempty"`
	BuildAssertions   *BuildAssertions   `json:"build_assertions,omitempty"`
	RuntimeAssertions *RuntimeAssertions `json:"runtime_assertions,omitempty"`
	DaemonVerify      *DaemonVerify      `json:"daemon_verify,omitempty"`
}

// LintRules are static checks on the Dockerfile and Compose file.
type LintRules struct {
	RequireNonRootUser    bool     `json:"require_non_root_user,omitempty"`
	ForbidLatestTag       bool     `json:"forbid_latest_tag,omitempty"`
	RequireMultistage     bool     `json:"require_multistage,omitempty"`
	RequireHealthcheck    bool     `json:"require_healthcheck,omitempty"`
	RequireDockerignore   bool     `json:"require_dockerignore,omitempty"`
	DockerignoreEntries   []string `json:"dockerignore_entries,omitempty"`
	ForbiddenInstructions []string `json:"forbidden_instructions,omitempty"`
	RequiredInstructions  []string `json:"required_instructions,omitempty"`
	// Compose rules.
	RequiredServices           []string `json:"required_services,omitempty"`
	RequireServiceHealthchecks bool     `json:"require_service_healthchecks,omitempty"`
	RequireNamedVolumes        bool     `json:"require_named_volumes,omitempty"`
}

// BuildAssertions are checked against the built image.
type BuildAssertions struct {
	MaxSizeMB            float64           `json:"max_size_mb,omitempty"`
	MaxLayers            int               `json:"max_layers,omitempty"`
	ExpectedExposedPorts []string          `json:"expected_exposed_ports,omitempty"` // "8080" or "8080/tcp"
	ExpectedEnv          map[string]string `json:"expected_env,omitempty"`           // "" matches any value
	ExpectedUser         string            `json:"expected_user,omitempty"`
}

// RuntimeAssertions run against a started container or Compose stack.
type RuntimeAssertions struct {
	// Container configures the single container run when there's no
	// Compose file.
	Container     *ContainerRun  `json:"container,omitempty"`
	HTTPChecks    []HTTPCheck    `json:"http_checks,omitempty"`
	NetworkChecks []NetworkCheck `json:"network_checks,omitempty"`
	VolumeChecks  []VolumeCheck  `json:"volume_persistence_checks,omitempty"`
	ExecChecks    []ExecCheck    `json:"exec_checks,omitempty"`
	// HelperImage runs network probes (nslookup, nc); default busybox.
	HelperImage string `json:"helper_image,omitempty"`
}

// ContainerRun is how the lesson's image is started without Compose. Its
// service name in checks is "app".
type ContainerRun struct {
	Env     map[string]string `json:"env,omitempty"`
	Command []string          `json:"command,omitempty"`
	// Volumes maps named volumes to container paths (no bind mounts).
	Volumes map[string]string `json:"volumes,omitempty"`
}

// SingleService is the service name of a lesson without a Compose file.
const SingleService = "app"

type HTTPCheck struct {
	Name         string `json:"name,omitempty"`
	Service      string `json:"service,omitempty"` // default: the only/first service
	Port         int    `json:"port"`              // container port
	Path         string `json:"path,omitempty"`
	Method       string `json:"method,omitempty"`
	ExpectStatus int    `json:"expect_status,omitempty"` // default 200
	BodyContains string `json:"body_contains,omitempty"`
	TimeoutMs    int    `json:"timeout_ms,omitempty"` // how long to keep retrying; default 20s
}

// Network check expectations.
const (
	ExpectReachable   = "reachable"
	ExpectUnreachable = "unreachable"
	ExpectResolves    = "resolves"
	ExpectNoResolve   = "no_resolve"
)

type NetworkCheck struct {
	Name   string `json:"name,omitempty"`
	From   string `json:"from"`
	To     string `json:"to"`
	Port   int    `json:"port,omitempty"` // required for reachable/unreachable
	Expect string `json:"expect"`
}

// VolumeCheck writes data, recreates the stack, and reads it back.
type VolumeCheck struct {
	Name         string   `json:"name,omitempty"`
	Service      string   `json:"service,omitempty"`
	Write        []string `json:"write"`
	Read         []string `json:"read"`
	ExpectStdout string   `json:"expect_stdout"` // substring of the read output
}

type ExecCheck struct {
	Name           string   `json:"name,omitempty"`
	Service        string   `json:"service,omitempty"`
	Command        []string `json:"command"`
	ExpectExitCode int      `json:"expect_exit_code"`
	StdoutContains string   `json:"stdout_contains,omitempty"`
	StdoutMatches  string   `json:"stdout_matches,omitempty"` // regexp
}

// DaemonVerify is a CLI troubleshooting drill: Setup seeds a broken state on
// the learner's daemon, they fix it with docker commands, and Assertions
// check the live state. Solution is the author's fix, as docker CLI argv
// lists, used only by the Studio's lesson check.
type DaemonVerify struct {
	Setup      LabSetup    `json:"setup"`
	Assertions []LabAssert `json:"assertions"`
	Solution   [][]string  `json:"solution,omitempty"`
}

// LabSetup is declarative on purpose: no scripts, no host access.
type LabSetup struct {
	Networks   []LabNetwork   `json:"networks,omitempty"`
	Volumes    []LabVolume    `json:"volumes,omitempty"`
	Containers []LabContainer `json:"containers,omitempty"`
}

type LabNetwork struct {
	Name     string `json:"name"`
	Internal bool   `json:"internal,omitempty"`
}

type LabVolume struct {
	Name string `json:"name"`
}

type LabContainer struct {
	Name     string            `json:"name"`
	Image    string            `json:"image"`
	Command  []string          `json:"command,omitempty"`
	Env      map[string]string `json:"env,omitempty"`
	Networks []string          `json:"networks,omitempty"`
	// Aliases are extra names other containers on those networks can use.
	Aliases []string `json:"aliases,omitempty"`
	// Ports maps container ports ("80/tcp") to host ports, bound to 127.0.0.1.
	Ports   map[string]int    `json:"ports,omitempty"`
	Volumes map[string]string `json:"volumes,omitempty"` // named volume → path
	// HealthCmd is a shell command for a health check (CMD-SHELL).
	HealthCmd string `json:"health_cmd,omitempty"`
	// Stopped leaves the container created but not started.
	Stopped bool `json:"stopped,omitempty"`
}

// Lab assertion types.
const (
	AssertRunning = "container_running"
	AssertHealthy = "container_healthy"
	AssertNetwork = "network_attached"
	AssertPort    = "port_published"
	AssertVolume  = "volume_mounted"
	// AssertDetached: the container must not be on Network.
	AssertDetached = "network_detached"
	// AssertCommand: Command, run inside the container, exits 0 (and prints
	// StdoutContains). It should only look, not change anything.
	AssertCommand = "command_succeeds"
)

type LabAssert struct {
	Type      string `json:"type"`
	Name      string `json:"name,omitempty"`
	Container string `json:"container"`
	Network   string `json:"network,omitempty"`
	Port      string `json:"port,omitempty"`      // container port, "80/tcp"
	HostPort  int    `json:"host_port,omitempty"` // 0: any
	Volume    string `json:"volume,omitempty"`
	Target    string `json:"target,omitempty"`

	Command        []string `json:"command,omitempty"`
	StdoutContains string   `json:"stdout_contains,omitempty"`
}

var (
	// hostAlias is one label of a host name.
	hostAlias = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	labName   = regexp.MustCompile(`^fk-[a-z0-9][a-z0-9_.-]{0,62}$`)
	portSpec  = regexp.MustCompile(`^[0-9]{1,5}(/(tcp|udp|sctp))?$`)
	instrName = regexp.MustCompile(`^[A-Za-z]+$`)
)

// WithDefaults fills in default paths.
func (s Spec) WithDefaults() Spec {
	if s.ContextDir == "" {
		s.ContextDir = "."
	}
	if s.Dockerfile == "" {
		s.Dockerfile = "Dockerfile"
	}
	return s
}

// DockerfilePath is the Dockerfile's path relative to the lesson files.
func (s Spec) DockerfilePath() string {
	s = s.WithDefaults()
	return path.Join(s.ContextDir, s.Dockerfile)
}

// HasCompose reports whether the lesson uses Docker Compose.
func (s Spec) HasCompose() bool { return s.ComposeFile != "" }

func relPath(p string) bool {
	if p == "" || path.IsAbs(p) || strings.Contains(p, "\\") {
		return false
	}
	c := path.Clean(p)
	return c == "." || (c != ".." && !strings.HasPrefix(c, "../"))
}

// Validate checks the spec's shape. It doesn't check that referenced files
// exist; the course loader does that.
func (s Spec) Validate() error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	switch s.Mode {
	case ModeLint, ModeBuild, ModeRuntime, ModeDaemon:
	case "":
		bad(`"mode" is required (%s, %s, %s, or %s)`, ModeLint, ModeBuild, ModeRuntime, ModeDaemon)
	default:
		bad("unknown mode %q", s.Mode)
	}
	for name, p := range map[string]string{"context_dir": s.ContextDir, "dockerfile": s.Dockerfile, "compose_file": s.ComposeFile} {
		if p != "" && !relPath(p) {
			bad("%s %q must be a relative path inside the lesson files", name, p)
		}
	}
	if r := s.LintRules; r != nil {
		for _, list := range [][]string{r.ForbiddenInstructions, r.RequiredInstructions} {
			for _, in := range list {
				if !instrName.MatchString(in) {
					bad("%q isn't a Dockerfile instruction", in)
				}
			}
		}
	}
	if b := s.BuildAssertions; b != nil {
		if b.MaxSizeMB < 0 || b.MaxLayers < 0 {
			bad("build assertion limits can't be negative")
		}
		for _, p := range b.ExpectedExposedPorts {
			if !portSpec.MatchString(p) {
				bad("expected_exposed_ports: %q isn't a port like 8080/tcp", p)
			}
		}
	}
	if r := s.RuntimeAssertions; r != nil {
		if s.Mode != ModeRuntime {
			bad("runtime_assertions need mode %q", ModeRuntime)
		}
		if r.Container != nil {
			if s.HasCompose() {
				bad(`runtime_assertions.container is for lessons without a compose_file`)
			}
			for v, target := range r.Container.Volumes {
				if !namedVolume(v) || !path.IsAbs(target) {
					bad("container volume %q:%q must be a named volume and an absolute path", v, target)
				}
			}
		}
		for i, c := range r.HTTPChecks {
			if c.Port <= 0 || c.Port > 65535 {
				bad("http check %d needs a container port", i+1)
			}
		}
		for i, c := range r.NetworkChecks {
			switch c.Expect {
			case ExpectReachable, ExpectUnreachable:
				if c.Port <= 0 || c.Port > 65535 {
					bad("network check %d needs a port", i+1)
				}
			case ExpectResolves, ExpectNoResolve:
			default:
				bad("network check %d: unknown expect %q", i+1, c.Expect)
			}
			if c.From == "" || c.To == "" {
				bad(`network check %d needs "from" and "to"`, i+1)
			}
		}
		for i, c := range r.VolumeChecks {
			if len(c.Write) == 0 || len(c.Read) == 0 {
				bad(`volume check %d needs "write" and "read" commands`, i+1)
			}
		}
		for i, c := range r.ExecChecks {
			if len(c.Command) == 0 {
				bad("exec check %d needs a command", i+1)
			}
			if c.StdoutMatches != "" {
				if _, err := regexp.Compile(c.StdoutMatches); err != nil {
					bad("exec check %d: stdout_matches: %v", i+1, err)
				}
			}
		}
	}
	if s.Mode == ModeDaemon {
		if s.DaemonVerify == nil {
			bad(`mode %q needs a "daemon_verify" block`, ModeDaemon)
		} else if err := s.DaemonVerify.Validate(); err != nil {
			errs = append(errs, err)
		}
	} else if s.DaemonVerify != nil {
		bad(`"daemon_verify" needs mode %q`, ModeDaemon)
	}
	return errors.Join(errs...)
}

// namedVolume reports whether v is a volume name rather than a host path.
func namedVolume(v string) bool {
	return v != "" && !strings.ContainsAny(v[:1], "/.~") && !strings.ContainsAny(v, "/\\:")
}

// Validate checks a lab: every name carries LabPrefix, and assertions refer
// to declared resources' kinds correctly.
func (d DaemonVerify) Validate() error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	name := func(kind, n string) {
		if !labName.MatchString(n) {
			bad("lab %s %q must be lowercase and start with %q", kind, n, LabPrefix)
		}
	}
	for _, n := range d.Setup.Networks {
		name("network", n.Name)
	}
	for _, v := range d.Setup.Volumes {
		name("volume", v.Name)
	}
	if len(d.Setup.Containers) == 0 {
		bad("daemon_verify.setup needs at least one container")
	}
	for _, c := range d.Setup.Containers {
		name("container", c.Name)
		if c.Image == "" {
			bad("lab container %q needs an image", c.Name)
		}
		for _, a := range c.Aliases {
			if !hostAlias.MatchString(a) {
				bad("lab container %q: alias %q isn't a host name", c.Name, a)
			}
		}
		if len(c.Aliases) > 0 && len(c.Networks) == 0 {
			bad("lab container %q needs a network to have aliases on", c.Name)
		}
		for p, host := range c.Ports {
			if !portSpec.MatchString(p) || host < 1024 || host > 65535 {
				bad("lab container %q: port %q → %d must map to a host port from 1024 to 65535", c.Name, p, host)
			}
		}
		for v, target := range c.Volumes {
			name("volume", v)
			if !path.IsAbs(target) {
				bad("lab container %q: volume target %q must be absolute", c.Name, target)
			}
		}
	}
	if len(d.Assertions) == 0 {
		bad("daemon_verify needs at least one assertion")
	}
	for i, a := range d.Assertions {
		name("container", a.Container)
		switch a.Type {
		case AssertRunning, AssertHealthy:
		case AssertNetwork, AssertDetached:
			name("network", a.Network)
		case AssertCommand:
			if len(a.Command) == 0 {
				bad("assertion %d needs a command", i+1)
			}
		case AssertPort:
			if !portSpec.MatchString(a.Port) {
				bad("assertion %d: port %q isn't like 80/tcp", i+1, a.Port)
			}
		case AssertVolume:
			name("volume", a.Volume)
		default:
			bad("assertion %d: unknown type %q", i+1, a.Type)
		}
	}
	for i, argv := range d.Solution {
		if err := CheckSolutionCommand(argv); err != nil {
			bad("solution command %d: %v", i+1, err)
		}
	}
	return errors.Join(errs...)
}

// solutionSubcommands are the docker commands a lab solution may run.
var solutionSubcommands = map[string]bool{
	"start": true, "stop": true, "restart": true, "rm": true, "kill": true, "rename": true, "run": true, "exec": true,
	"network connect": true, "network disconnect": true, "network create": true, "volume create": true,
}

// deniedFlags would give a solution's containers host access.
var deniedFlags = []string{"--privileged", "--cap-add", "--device", "--pid", "--ipc", "--userns", "--security-opt", "--uts", "--cgroup-parent", "--mount", "--volumes-from", "--runtime"}

// valueFlags take the next argument as their value.
var valueFlags = map[string]bool{
	"-t": true, "--time": true, "-s": true, "--signal": true, "--alias": true, "--ip": true, "-d": true, "--driver": true,
	"--name": true, "-e": true, "--env": true, "-p": true, "--publish": true, "--network": true, "--net": true,
	"-v": true, "--volume": true, "-w": true, "--workdir": true, "-u": true, "--user": true, "--restart": true,
	"--health-cmd": true, "--health-interval": true, "--health-retries": true, "--entrypoint": true, "-l": true, "--label": true,
	"--network-alias": true, "-h": true, "--hostname": true,
}

// CheckSolutionCommand allows a small, safe subset of the docker CLI: the
// commands a troubleshooting drill needs, acting only on fk- resources, with
// no flags that reach the host.
func CheckSolutionCommand(argv []string) error {
	if len(argv) < 2 || argv[0] != "docker" {
		return errors.New(`must start with "docker"`)
	}
	sub, rest := argv[1], argv[2:]
	if (sub == "network" || sub == "volume") && len(rest) > 0 {
		sub, rest = sub+" "+rest[0], rest[1:]
	}
	if !solutionSubcommands[sub] {
		return fmt.Errorf("docker %s isn't allowed in a lab solution", sub)
	}
	var positional []string
	named := false
	for i := 0; i < len(rest); i++ {
		a := rest[i]
		if !strings.HasPrefix(a, "-") {
			positional = append(positional, a)
			if sub == "run" {
				positional = append(positional, rest[i+1:]...) // image and its command
				break
			}
			if sub == "exec" { // only the container is a resource; the rest runs inside it
				if i+1 == len(rest) {
					return errors.New("docker exec needs a command")
				}
				break
			}
			continue
		}
		flag, val, hasVal := strings.Cut(a, "=")
		for _, d := range deniedFlags {
			if flag == d {
				return fmt.Errorf("%s isn't allowed", flag)
			}
		}
		takesValue := valueFlags[flag]
		if (sub == "run" || sub == "exec") && (flag == "-d" || flag == "-t") {
			takesValue = false // --detach and --tty, not --driver and --time
		}
		if !hasVal && takesValue && i+1 < len(rest) {
			i++
			val = rest[i]
		}
		switch flag {
		case "--network", "--net":
			if val == "host" || strings.HasPrefix(val, "container:") {
				return fmt.Errorf("--network %s isn't allowed", val)
			}
		case "-v", "--volume":
			src, _, _ := strings.Cut(val, ":")
			if !namedVolume(src) || !strings.HasPrefix(src, LabPrefix) {
				return fmt.Errorf("volume %q must be a named %s volume", src, LabPrefix)
			}
		case "--name":
			if !strings.HasPrefix(val, LabPrefix) {
				return fmt.Errorf("--name must start with %q", LabPrefix)
			}
			named = true
		}
		if strings.Contains(val, "docker.sock") {
			return errors.New("the Docker socket can't be used")
		}
	}
	if sub == "run" {
		if !named {
			return fmt.Errorf("docker run needs --name %s…", LabPrefix)
		}
		return nil
	}
	if len(positional) == 0 {
		return fmt.Errorf("docker %s needs a resource name", sub)
	}
	for _, p := range positional {
		if !strings.HasPrefix(p, LabPrefix) {
			return fmt.Errorf("%q: lab solutions may only act on %s resources", p, LabPrefix)
		}
	}
	return nil
}
