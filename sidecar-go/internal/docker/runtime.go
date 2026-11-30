package docker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/moby/moby/api/pkg/stdcopy"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	"freeknowledge/engine/internal/runner"
)

// DefaultHelperImage runs network probes inside a service's network
// namespace (busybox's nc -z and nslookup).
const DefaultHelperImage = "busybox:1.36"

// Limits for single-container runs, so a runaway lesson can't take the
// machine down.
const (
	containerMemory = 512 << 20
	containerPids   = 512
	maxLogBytes     = 64 << 10
)

var loopback = netip.MustParseAddr("127.0.0.1")

// stack is a running lesson: one container, or a Compose project.
type stack interface {
	// container returns the running container for a service.
	container(ctx context.Context, service string) (string, error)
	services() []string
	// recreate removes the containers (keeping volumes) and starts them again.
	recreate(ctx context.Context) error
	down(ctx context.Context)
}

// singleStack runs the lesson's image as service "app".
type singleStack struct {
	e       *Engine
	session string
	image   string
	run     ContainerRun
	id      string
}

func (s *singleStack) name() string { return "fk-" + s.session + "-" + SingleService }

func (s *singleStack) start(ctx context.Context) error {
	labels := sessionLabels(s.session)
	insp, err := s.e.Client.ImageInspect(ctx, s.image)
	if err != nil {
		return err
	}
	cfg := &container.Config{Image: s.image, Labels: labels, ExposedPorts: network.PortSet{}, Cmd: s.run.Command}
	host := &container.HostConfig{
		NetworkMode:  container.NetworkMode("fk-" + s.session),
		PortBindings: network.PortMap{},
		Resources:    container.Resources{Memory: containerMemory, PidsLimit: ptr(int64(containerPids))},
	}
	if insp.Config != nil {
		for p := range insp.Config.ExposedPorts {
			port, err := network.ParsePort(p)
			if err != nil {
				continue
			}
			cfg.ExposedPorts[port] = struct{}{}
			host.PortBindings[port] = []network.PortBinding{{HostIP: loopback}}
		}
	}
	for _, k := range sortedKeys(s.run.Env) {
		cfg.Env = append(cfg.Env, k+"="+s.run.Env[k])
	}
	for _, v := range sortedKeys(s.run.Volumes) {
		host.Mounts = append(host.Mounts, mount.Mount{Type: mount.TypeVolume, Source: s.volume(v), Target: s.run.Volumes[v]})
	}
	res, err := s.e.Client.ContainerCreate(ctx, client.ContainerCreateOptions{Config: cfg, HostConfig: host, Name: s.name()})
	if err != nil {
		return err
	}
	s.id = res.ID
	_, err = s.e.Client.ContainerStart(ctx, s.id, client.ContainerStartOptions{})
	return err
}

func (s *singleStack) volume(name string) string { return "fk-" + s.session + "-" + name }

func (s *singleStack) setup(ctx context.Context) error {
	labels := sessionLabels(s.session)
	if _, err := s.e.Client.NetworkCreate(ctx, "fk-"+s.session, client.NetworkCreateOptions{Driver: "bridge", Labels: labels}); err != nil {
		return fmt.Errorf("create network: %w", err)
	}
	for v := range s.run.Volumes {
		if _, err := s.e.Client.VolumeCreate(ctx, client.VolumeCreateOptions{Name: s.volume(v), Labels: labels}); err != nil {
			return fmt.Errorf("create volume: %w", err)
		}
	}
	return s.start(ctx)
}

func (s *singleStack) container(ctx context.Context, service string) (string, error) {
	if service != "" && service != SingleService {
		return "", fmt.Errorf("there's no service %q (this lesson runs one container, %q)", service, SingleService)
	}
	return s.id, nil
}

func (s *singleStack) services() []string { return []string{SingleService} }

func (s *singleStack) recreate(ctx context.Context) error {
	if _, err := s.e.Client.ContainerRemove(ctx, s.id, client.ContainerRemoveOptions{Force: true}); err != nil {
		return err
	}
	return s.start(ctx)
}

func (s *singleStack) down(context.Context) {} // the session reaper removes everything

// composeStack is a Compose project named fk-<session>.
type composeStack struct {
	e        *Engine
	session  string
	file     string // the rewritten Compose file
	dir      string
	compose  *Compose
	timeout  time.Duration
	onOutput runner.OutputFunc
	started  bool
}

func (s *composeStack) project() string { return "fk-" + s.session }

func (s *composeStack) run(ctx context.Context, args ...string) runner.Result {
	argv := append([]string{"docker", "compose", "-p", s.project(), "-f", s.file}, args...)
	return runner.Exec(ctx, runner.Command{Dir: s.dir, Argv: argv, Env: s.e.cliEnv(), Timeout: s.timeout, Phase: runner.PhaseRun}, s.onOutput)
}

func (s *composeStack) up(ctx context.Context) error {
	s.started = true
	res := s.run(ctx, "up", "-d", "--build", "--remove-orphans")
	if res.ExitCode != 0 || res.TimedOut {
		return fmt.Errorf("docker compose up failed:\n%s", tail(res.Stderr+res.Stdout, 2000))
	}
	return nil
}

func (s *composeStack) container(ctx context.Context, service string) (string, error) {
	if service == "" {
		service = s.compose.Services[0].Name
	}
	if _, ok := s.compose.Service(service); !ok {
		return "", fmt.Errorf("there's no %q service in the Compose file", service)
	}
	f := client.Filters{}.Add("label", "com.docker.compose.project="+s.project(), "com.docker.compose.service="+service)
	list, err := s.e.Client.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: f})
	if err != nil {
		return "", err
	}
	if len(list.Items) == 0 {
		return "", fmt.Errorf("service %q has no container", service)
	}
	return list.Items[0].ID, nil
}

func (s *composeStack) services() []string { return s.compose.ServiceNames() }

func (s *composeStack) recreate(ctx context.Context) error {
	if res := s.run(ctx, "down", "--remove-orphans"); res.ExitCode != 0 {
		return fmt.Errorf("docker compose down failed:\n%s", tail(res.Stderr, 2000))
	}
	return s.up(ctx)
}

// down tears the project down first, then the session reaper sweeps up
// anything Compose missed (built images, a half-created network).
func (s *composeStack) down(ctx context.Context) {
	if !s.started {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	s.run(ctx, "down", "-v", "--remove-orphans", "--rmi", "local", "--timeout", "3")
}

// runtimeChecks runs a lesson's runtime assertions against a stack.
type runtimeChecks struct {
	e        *Engine
	st       stack
	a        *RuntimeAssertions
	session  string
	deadline time.Time
	onOutput runner.OutputFunc
}

func (r *runtimeChecks) info(format string, a ...any) {
	if r.onOutput != nil {
		r.onOutput(runner.PhaseRun, "stdout", fmt.Sprintf(format, a...)+"\n")
	}
}

func (r *runtimeChecks) runAll(ctx context.Context) []Check {
	var checks []Check
	timed := func(c func() Check) {
		start := time.Now()
		ch := c()
		ch.DurationMs = time.Since(start).Milliseconds()
		checks = append(checks, ch)
	}
	for _, c := range r.a.HTTPChecks {
		timed(func() Check { return r.http(ctx, c) })
	}
	for _, c := range r.a.ExecChecks {
		timed(func() Check { return r.exec(ctx, c) })
	}
	for _, c := range r.a.NetworkChecks {
		timed(func() Check { return r.network(ctx, c) })
	}
	for _, c := range r.a.VolumeChecks {
		timed(func() Check { return r.volume(ctx, c) })
	}
	return checks
}

const g = "runtime"

func checkName(name, fallback string) string {
	if name != "" {
		return name
	}
	return fallback
}

// waitRunning waits for a service's container to be running, failing fast
// if it exits.
func (r *runtimeChecks) waitRunning(ctx context.Context, service string, within time.Duration) (string, error) {
	until := time.Now().Add(within)
	for {
		id, err := r.st.container(ctx, service)
		if err == nil {
			insp, ierr := r.e.Client.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
			switch {
			case ierr != nil:
				err = ierr
			case insp.Container.State.Running:
				return id, nil
			case insp.Container.State.Status == "exited" || insp.Container.State.Status == "dead":
				msg := fmt.Sprintf("the %s container exited with code %d", cmpOr(service, "app"), insp.Container.State.ExitCode)
				if insp.Container.State.OOMKilled {
					msg += " (out of memory)"
				}
				return "", errors.New(msg)
			default:
				err = fmt.Errorf("the %s container is %s", cmpOr(service, "app"), insp.Container.State.Status)
			}
		}
		if time.Now().After(until) || ctx.Err() != nil {
			return "", err
		}
		select {
		case <-ctx.Done():
		case <-time.After(300 * time.Millisecond):
		}
	}
}

func (r *runtimeChecks) http(ctx context.Context, c HTTPCheck) Check {
	method := cmpOr(strings.ToUpper(c.Method), http.MethodGet)
	p := "/" + strings.TrimPrefix(c.Path, "/")
	want := c.ExpectStatus
	if want == 0 {
		want = http.StatusOK
	}
	name := checkName(c.Name, fmt.Sprintf("%s %s on port %d returns %d", method, p, c.Port, want))
	timeout := time.Duration(c.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	until := time.Now().Add(timeout)
	id, err := r.waitRunning(ctx, c.Service, timeout)
	if err != nil {
		return fail(g, name, "%v", err)
	}
	var hostPort string
	insp, err := r.e.Client.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return Check{Group: g, Name: name, Status: StatusError, Message: err.Error()}
	}
	port, _ := network.ParsePort(fmt.Sprintf("%d/tcp", c.Port))
	if insp.Container.NetworkSettings != nil {
		for _, b := range insp.Container.NetworkSettings.Ports[port] {
			if b.HostPort != "" {
				hostPort = b.HostPort
				break
			}
		}
	}
	if hostPort == "" {
		return fail(g, name, "container port %d isn't published. EXPOSE it in the Dockerfile (or add it to the service's ports) so it can be reached", c.Port)
	}
	url := "http://127.0.0.1:" + hostPort + p
	hc := &http.Client{Timeout: 5 * time.Second}
	var last string
	for {
		req, _ := http.NewRequestWithContext(ctx, method, url, nil)
		resp, err := hc.Do(req)
		if err == nil {
			body := drain(resp.Body, 64<<10)
			resp.Body.Close()
			switch {
			case resp.StatusCode != want:
				last = fmt.Sprintf("got status %d, expected %d", resp.StatusCode, want)
			case c.BodyContains != "" && !strings.Contains(body, c.BodyContains):
				last = fmt.Sprintf("the response doesn't contain %q (got %q)", c.BodyContains, truncate(strings.TrimSpace(body), 200))
			default:
				return pass(g, name)
			}
		} else {
			last = "no response: " + err.Error()
		}
		if time.Now().After(until) || ctx.Err() != nil {
			return fail(g, name, "%s (after %s of retries)", last, timeout.Round(time.Second))
		}
		if _, err := r.waitRunning(ctx, c.Service, 0); err != nil {
			return fail(g, name, "%v", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// execIn runs argv in a container and returns its exit code and output.
func (e *Engine) execIn(ctx context.Context, id string, argv []string) (int, string, string, error) {
	ex, err := e.Client.ExecCreate(ctx, id, client.ExecCreateOptions{Cmd: argv, AttachStdout: true, AttachStderr: true})
	if err != nil {
		return 0, "", "", err
	}
	att, err := e.Client.ExecAttach(ctx, ex.ID, client.ExecAttachOptions{})
	if err != nil {
		return 0, "", "", err
	}
	defer att.Close()
	var stdout, stderr bytes.Buffer
	done := make(chan error, 1)
	go func() {
		_, err := stdcopy.StdCopy(&limited{&stdout, maxLogBytes}, &limited{&stderr, maxLogBytes}, att.Reader)
		done <- err
	}()
	select {
	case <-ctx.Done():
		return 0, "", "", ctx.Err()
	case err := <-done:
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, "", "", err
		}
	}
	insp, err := e.Client.ExecInspect(ctx, ex.ID, client.ExecInspectOptions{})
	if err != nil {
		return 0, "", "", err
	}
	return insp.ExitCode, stdout.String(), stderr.String(), nil
}

func (r *runtimeChecks) exec(ctx context.Context, c ExecCheck) Check {
	name := checkName(c.Name, fmt.Sprintf("`%s` exits %d", strings.Join(c.Command, " "), c.ExpectExitCode))
	id, err := r.waitRunning(ctx, c.Service, 15*time.Second)
	if err != nil {
		return fail(g, name, "%v", err)
	}
	code, out, errOut, err := r.e.execIn(ctx, id, c.Command)
	if err != nil {
		return fail(g, name, "couldn't run %q in the container: %v", strings.Join(c.Command, " "), err)
	}
	if code != c.ExpectExitCode {
		return fail(g, name, "exited with %d, expected %d%s", code, c.ExpectExitCode, outputNote(out, errOut))
	}
	if c.StdoutContains != "" && !strings.Contains(out, c.StdoutContains) {
		return fail(g, name, "the output doesn't contain %q%s", c.StdoutContains, outputNote(out, errOut))
	}
	if c.StdoutMatches != "" {
		if re, err := regexp.Compile(c.StdoutMatches); err == nil && !re.MatchString(out) {
			return fail(g, name, "the output doesn't match /%s/%s", c.StdoutMatches, outputNote(out, errOut))
		}
	}
	return pass(g, name)
}

func outputNote(out, errOut string) string {
	s := strings.TrimSpace(out + "\n" + errOut)
	if s == "" {
		return ""
	}
	return "\noutput: " + truncate(s, 400)
}

// network probes connectivity from one service to another with a helper
// container sharing the source container's network namespace, so the
// source image needs no tools of its own.
func (r *runtimeChecks) network(ctx context.Context, c NetworkCheck) Check {
	var name, script string
	switch c.Expect {
	case ExpectReachable:
		name, script = fmt.Sprintf("%s can reach %s:%d", c.From, c.To, c.Port), fmt.Sprintf("nc -z -w 3 %s %d", shellQuote(c.To), c.Port)
	case ExpectUnreachable:
		name, script = fmt.Sprintf("%s can't reach %s:%d", c.From, c.To, c.Port), fmt.Sprintf("nc -z -w 3 %s %d", shellQuote(c.To), c.Port)
	case ExpectResolves:
		name, script = fmt.Sprintf("%s resolves %s", c.From, c.To), "nslookup "+shellQuote(c.To)
	default:
		name, script = fmt.Sprintf("%s can't resolve %s", c.From, c.To), "nslookup "+shellQuote(c.To)
	}
	name = checkName(c.Name, name)
	from, err := r.waitRunning(ctx, c.From, 15*time.Second)
	if err != nil {
		return fail(g, name, "%v", err)
	}
	helper := cmpOr(r.a.HelperImage, DefaultHelperImage)
	if err := r.e.ensureImage(ctx, helper, r.onOutput); err != nil {
		return Check{Group: g, Name: name, Status: StatusError, Message: fmt.Sprintf("couldn't get the %s probe image: %v", helper, err)}
	}
	code, out, err := r.e.runOnce(ctx, helper, []string{"sh", "-c", script}, container.NetworkMode("container:"+from), r.session)
	if err != nil {
		return Check{Group: g, Name: name, Status: StatusError, Message: err.Error()}
	}
	ok := code == 0
	if c.Expect == ExpectUnreachable || c.Expect == ExpectNoResolve {
		ok = !ok
	}
	if ok {
		return pass(g, name)
	}
	switch c.Expect {
	case ExpectReachable:
		return fail(g, name, "%s couldn't connect to %s on port %d. Are they on a shared network, and is %s listening on that port?", c.From, c.To, c.Port, c.To)
	case ExpectUnreachable:
		return fail(g, name, "%s connected to %s on port %d, but they should be isolated; put them on separate networks", c.From, c.To, c.Port)
	case ExpectResolves:
		return fail(g, name, "%s couldn't look up %q. Services find each other by name only on a shared network%s", c.From, c.To, outputNote(out, ""))
	default:
		return fail(g, name, "%s can look up %q, but they should be isolated", c.From, c.To)
	}
}

func (r *runtimeChecks) volume(ctx context.Context, c VolumeCheck) Check {
	name := checkName(c.Name, fmt.Sprintf("Data in %s survives recreating the containers", cmpOr(c.Service, "the service")))
	id, err := r.waitRunning(ctx, c.Service, 15*time.Second)
	if err != nil {
		return fail(g, name, "%v", err)
	}
	code, out, errOut, err := r.e.execIn(ctx, id, c.Write)
	if err != nil || code != 0 {
		return fail(g, name, "writing the test data failed (exit %d)%s%s", code, errSuffix(err), outputNote(out, errOut))
	}
	r.info("── Recreating containers to check persistence ──")
	if err := r.st.recreate(ctx); err != nil {
		return fail(g, name, "recreating the containers failed: %v", err)
	}
	if id, err = r.waitRunning(ctx, c.Service, 20*time.Second); err != nil {
		return fail(g, name, "after recreating: %v", err)
	}
	code, out, errOut, err = r.e.execIn(ctx, id, c.Read)
	if err != nil || code != 0 || !strings.Contains(out, c.ExpectStdout) {
		return fail(g, name, "the data was gone after the containers were recreated; store it in a named volume%s", outputNote(out, errOut))
	}
	return pass(g, name)
}

func errSuffix(err error) string {
	if err == nil {
		return ""
	}
	return ": " + err.Error()
}

// runOnce runs a short-lived labelled container to completion and returns
// its exit code and combined output.
func (e *Engine) runOnce(ctx context.Context, image string, cmd []string, mode container.NetworkMode, session string) (int, string, error) {
	res, err := e.Client.ContainerCreate(ctx, client.ContainerCreateOptions{
		Config:     &container.Config{Image: image, Cmd: cmd, Labels: sessionLabels(session)},
		HostConfig: &container.HostConfig{NetworkMode: mode, Resources: container.Resources{Memory: 64 << 20}},
	})
	if err != nil {
		return 0, "", err
	}
	defer func() {
		_, _ = e.Client.ContainerRemove(context.WithoutCancel(ctx), res.ID, client.ContainerRemoveOptions{Force: true})
	}()
	wait := e.Client.ContainerWait(ctx, res.ID, client.ContainerWaitOptions{Condition: container.WaitConditionNextExit})
	if _, err := e.Client.ContainerStart(ctx, res.ID, client.ContainerStartOptions{}); err != nil {
		return 0, "", err
	}
	var code int
	select {
	case w := <-wait.Result:
		code = int(w.StatusCode)
	case err := <-wait.Error:
		return 0, "", err
	case <-ctx.Done():
		return 0, "", ctx.Err()
	}
	return code, e.logs(ctx, res.ID), nil
}

// logs returns a container's recent output.
func (e *Engine) logs(ctx context.Context, id string) string {
	rc, err := e.Client.ContainerLogs(ctx, id, client.ContainerLogsOptions{ShowStdout: true, ShowStderr: true, Tail: "200", Timestamps: false})
	if err != nil {
		return ""
	}
	defer rc.Close()
	var buf bytes.Buffer
	w := &limited{&buf, maxLogBytes}
	_, _ = stdcopy.StdCopy(w, w, rc)
	return buf.String()
}

// serviceLogs collects every service's logs, for the Logs tab after a run.
func (e *Engine) serviceLogs(ctx context.Context, st stack) map[string]string {
	out := map[string]string{}
	for _, svc := range st.services() {
		if id, err := st.container(ctx, svc); err == nil {
			out[svc] = e.logs(ctx, id)
		}
	}
	return out
}

// ensureImage pulls ref if it isn't local, reporting progress as output.
func (e *Engine) ensureImage(ctx context.Context, ref string, onOutput runner.OutputFunc) error {
	if _, err := e.Client.ImageInspect(ctx, ref); err == nil {
		return nil
	}
	if onOutput != nil {
		onOutput(runner.PhaseRun, "stdout", "Pulling "+ref+"…\n")
	}
	return e.pullOne(ctx, ref, nil)
}

// newComposeStack writes the rewritten Compose file next to the original,
// so relative build contexts and bind mounts resolve the same way.
func newComposeStack(e *Engine, workdir string, spec Spec, c *Compose, session string, timeout time.Duration, onOutput runner.OutputFunc) (*composeStack, error) {
	rewritten, err := c.Rewrite(session)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(workdir, filepath.FromSlash(path.Dir(spec.ComposeFile)))
	file := filepath.Join(dir, ".fk-compose-"+session+".yml")
	if err := writeFile(file, rewritten); err != nil {
		return nil, err
	}
	return &composeStack{e: e, session: session, file: file, dir: dir, compose: c, timeout: timeout, onOutput: onOutput}, nil
}

type limited struct {
	w io.Writer
	n int
}

func (l *limited) Write(p []byte) (int, error) {
	if l.n > 0 {
		k := min(len(p), l.n)
		_, _ = l.w.Write(p[:k])
		l.n -= k
	}
	return len(p), nil
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return "…" + s[len(s)-n:]
}

func ptr[T any](v T) *T { return &v }
