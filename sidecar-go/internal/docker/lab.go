package docker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"

	"freeknowledge/engine/internal/runner"
)

// ResetLab seeds a daemon_verify lesson's broken state on the learner's
// daemon: it removes the lab's containers, networks, and volumes (by name,
// since the learner may have recreated them) and creates them again from the
// setup spec. lab is "<course>/<lesson>".
func (e *Engine) ResetLab(ctx context.Context, lab string, d *DaemonVerify, onOutput runner.OutputFunc) error {
	if err := d.Validate(); err != nil {
		return err
	}
	say := func(format string, a ...any) {
		if onOutput != nil {
			onOutput(runner.PhaseRun, "stdout", fmt.Sprintf(format, a...)+"\n")
		}
	}
	if err := e.CleanLab(ctx, lab, d); err != nil {
		return err
	}
	labels := map[string]string{LabelLab: lab}
	for _, n := range d.Setup.Networks {
		if _, err := e.Client.NetworkCreate(ctx, n.Name, client.NetworkCreateOptions{Driver: "bridge", Internal: n.Internal, Labels: labels}); err != nil {
			return fmt.Errorf("create network %s: %w", n.Name, err)
		}
		say("Created network %s", n.Name)
	}
	volumes := map[string]bool{}
	for _, v := range d.Setup.Volumes {
		volumes[v.Name] = true
	}
	for _, c := range d.Setup.Containers {
		for v := range c.Volumes {
			volumes[v] = true
		}
	}
	for _, v := range sortedKeys(volumes) {
		if _, err := e.Client.VolumeCreate(ctx, client.VolumeCreateOptions{Name: v, Labels: labels}); err != nil {
			return fmt.Errorf("create volume %s: %w", v, err)
		}
		say("Created volume %s", v)
	}
	for _, c := range d.Setup.Containers {
		if err := e.ensureImage(ctx, c.Image, onOutput); err != nil {
			return fmt.Errorf("pull %s: %w", c.Image, err)
		}
		if err := e.createLabContainer(ctx, c, labels); err != nil {
			return fmt.Errorf("container %s: %w", c.Name, err)
		}
		state := "started"
		if c.Stopped {
			state = "created (stopped)"
		}
		say("Container %s %s", c.Name, state)
	}
	say("Lab ready. Fix it with docker commands in your terminal, then click Verify My Fix.")
	return nil
}

func (e *Engine) createLabContainer(ctx context.Context, c LabContainer, labels map[string]string) error {
	cfg := &container.Config{Image: c.Image, Cmd: c.Command, Labels: labels, ExposedPorts: network.PortSet{}}
	for _, k := range sortedKeys(c.Env) {
		cfg.Env = append(cfg.Env, k+"="+c.Env[k])
	}
	if c.HealthCmd != "" {
		cfg.Healthcheck = &container.HealthConfig{Test: []string{"CMD-SHELL", c.HealthCmd}, Interval: 2 * time.Second, Timeout: 2 * time.Second, Retries: 3}
	}
	host := &container.HostConfig{PortBindings: network.PortMap{}, Resources: container.Resources{Memory: containerMemory, PidsLimit: ptr(int64(containerPids))}}
	for p, hostPort := range c.Ports {
		port, err := network.ParsePort(p)
		if err != nil {
			return err
		}
		cfg.ExposedPorts[port] = struct{}{}
		host.PortBindings[port] = []network.PortBinding{{HostIP: loopback, HostPort: fmt.Sprint(hostPort)}}
	}
	for _, v := range sortedKeys(c.Volumes) {
		host.Mounts = append(host.Mounts, mount.Mount{Type: mount.TypeVolume, Source: v, Target: c.Volumes[v]})
	}
	if len(c.Networks) > 0 {
		host.NetworkMode = container.NetworkMode(c.Networks[0])
	}
	endpoint := func() *network.EndpointSettings { return &network.EndpointSettings{Aliases: c.Aliases} }
	var nets *network.NetworkingConfig
	if len(c.Networks) > 0 {
		nets = &network.NetworkingConfig{EndpointsConfig: map[string]*network.EndpointSettings{c.Networks[0]: endpoint()}}
	}
	res, err := e.Client.ContainerCreate(ctx, client.ContainerCreateOptions{Config: cfg, HostConfig: host, NetworkingConfig: nets, Name: c.Name})
	if err != nil {
		return err
	}
	for _, n := range c.Networks[min(1, len(c.Networks)):] {
		if _, err := e.Client.NetworkConnect(ctx, n, client.NetworkConnectOptions{Container: res.ID, EndpointConfig: endpoint()}); err != nil {
			return fmt.Errorf("connect to %s: %w", n, err)
		}
	}
	if c.Stopped {
		return nil
	}
	_, err = e.Client.ContainerStart(ctx, res.ID, client.ContainerStartOptions{})
	return err
}

// CleanLab removes a lab's resources: its labelled ones, and any by the
// names in its setup and assertions (the learner may have recreated them
// without labels). Every name starts with LabPrefix, so the learner's own
// resources are never touched.
func (e *Engine) CleanLab(ctx context.Context, lab string, d *DaemonVerify) error {
	var errs []error
	containers, networks, volumes := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, c := range d.Setup.Containers {
		containers[c.Name] = true
		for v := range c.Volumes {
			volumes[v] = true
		}
		for _, n := range c.Networks {
			networks[n] = true
		}
	}
	for _, n := range d.Setup.Networks {
		networks[n.Name] = true
	}
	for _, v := range d.Setup.Volumes {
		volumes[v.Name] = true
	}
	for _, a := range d.Assertions {
		containers[a.Container] = true
		if a.Network != "" {
			networks[a.Network] = true
		}
		if a.Volume != "" {
			volumes[a.Volume] = true
		}
	}
	for _, name := range sortedKeys(containers) {
		if !strings.HasPrefix(name, LabPrefix) {
			continue
		}
		if _, err := e.Client.ContainerRemove(ctx, name, client.ContainerRemoveOptions{Force: true}); err != nil && !isNotFound(err) {
			errs = append(errs, err)
		}
	}
	if err := e.ReapLab(ctx, lab); err != nil {
		errs = append(errs, err)
	}
	for _, name := range sortedKeys(networks) {
		if !strings.HasPrefix(name, LabPrefix) {
			continue
		}
		if _, err := e.Client.NetworkRemove(ctx, name, client.NetworkRemoveOptions{}); err != nil && !isNotFound(err) {
			errs = append(errs, fmt.Errorf("network %s: %w (is another container still using it?)", name, err))
		}
	}
	for _, name := range sortedKeys(volumes) {
		if !strings.HasPrefix(name, LabPrefix) {
			continue
		}
		if _, err := e.Client.VolumeRemove(ctx, name, client.VolumeRemoveOptions{Force: true}); err != nil && !isNotFound(err) {
			errs = append(errs, fmt.Errorf("volume %s: %w", name, err))
		}
	}
	return errors.Join(errs...)
}

// VerifyLab checks the lab's assertions against the live daemon. It never
// changes anything itself (a command_succeeds check runs the author's command).
// Once one of those fails, the checks after it are skipped: their messages say
// exactly what's wrong, and finding that out is the exercise.
func (e *Engine) VerifyLab(ctx context.Context, d *DaemonVerify) []Check {
	var checks []Check
	symptom := ""
	for _, a := range d.Assertions {
		start := time.Now()
		c := e.verify(ctx, a, symptom)
		c.DurationMs = time.Since(start).Milliseconds()
		if a.Type == AssertCommand && c.Status == StatusFail && symptom == "" {
			symptom = c.Name
		}
		checks = append(checks, c)
	}
	return checks
}

// verify checks one assertion, or skips it if symptom names a failed check.
func (e *Engine) verify(ctx context.Context, a LabAssert, symptom string) Check {
	const g = "lab"
	var name string
	switch a.Type {
	case AssertRunning:
		name = a.Container + " is running"
	case AssertHealthy:
		name = a.Container + " is healthy"
	case AssertNetwork:
		name = a.Container + " is attached to " + a.Network
	case AssertDetached:
		name = a.Container + " is off " + a.Network
	case AssertCommand:
		name = fmt.Sprintf("`%s` works in %s", strings.Join(a.Command, " "), a.Container)
	case AssertPort:
		name = fmt.Sprintf("%s publishes %s", a.Container, a.Port)
		if a.HostPort > 0 {
			name = fmt.Sprintf("%s publishes %s on host port %d", a.Container, a.Port, a.HostPort)
		}
	case AssertVolume:
		name = fmt.Sprintf("%s mounts volume %s", a.Container, a.Volume)
		if a.Target != "" {
			name += " at " + a.Target
		}
	}
	name = checkName(a.Name, name)
	if symptom != "" {
		return Check{Group: g, Name: name, Status: StatusSkip, Message: fmt.Sprintf("checked once %q passes", symptom)}
	}
	insp, err := e.Client.ContainerInspect(ctx, a.Container, client.ContainerInspectOptions{})
	if isNotFound(err) {
		return fail(g, name, "there's no container named %s (docker ps -a lists them)", a.Container)
	}
	if err != nil {
		return Check{Group: g, Name: name, Status: StatusError, Message: err.Error()}
	}
	ct := insp.Container
	switch a.Type {
	case AssertRunning:
		if ct.State.Running {
			return pass(g, name)
		}
		return fail(g, name, "%s is %s (exit code %d); docker logs %s shows why", a.Container, ct.State.Status, ct.State.ExitCode, a.Container)
	case AssertHealthy:
		// A health check that's still starting gets a few seconds.
		for i := 0; i < 20 && ct.State.Health != nil && ct.State.Health.Status == container.Starting; i++ {
			time.Sleep(500 * time.Millisecond)
			if r, err := e.Client.ContainerInspect(ctx, a.Container, client.ContainerInspectOptions{}); err == nil {
				ct = r.Container
			}
		}
		switch {
		case !ct.State.Running:
			return fail(g, name, "%s isn't running", a.Container)
		case ct.State.Health == nil:
			return fail(g, name, "%s has no health check", a.Container)
		case ct.State.Health.Status == container.Healthy:
			return pass(g, name)
		default:
			msg := fmt.Sprintf("%s is %s", a.Container, ct.State.Health.Status)
			if l := ct.State.Health.Log; len(l) > 0 {
				msg += ": " + truncate(strings.TrimSpace(l[len(l)-1].Output), 200)
			}
			return fail(g, name, "%s", msg)
		}
	case AssertNetwork:
		if ct.NetworkSettings != nil {
			if _, ok := ct.NetworkSettings.Networks[a.Network]; ok {
				return pass(g, name)
			}
		}
		var nets []string
		if ct.NetworkSettings != nil {
			nets = sortedKeys(ct.NetworkSettings.Networks)
		}
		return fail(g, name, "%s is on %s, not %s", a.Container, orNone(nets), a.Network)
	case AssertDetached:
		if ct.NetworkSettings != nil {
			if _, ok := ct.NetworkSettings.Networks[a.Network]; ok {
				return fail(g, name, "%s is still on %s", a.Container, a.Network)
			}
		}
		return pass(g, name)
	case AssertCommand:
		if !ct.State.Running {
			return fail(g, name, "%s isn't running", a.Container)
		}
		return e.verifyCommand(ctx, a, name)
	case AssertPort:
		want := a.Port
		if !strings.Contains(want, "/") {
			want += "/tcp"
		}
		port, _ := network.ParsePort(want)
		var bound []string
		if ct.NetworkSettings != nil {
			for _, b := range ct.NetworkSettings.Ports[port] {
				if a.HostPort == 0 || b.HostPort == fmt.Sprint(a.HostPort) {
					return pass(g, name)
				}
				bound = append(bound, b.HostPort)
			}
		}
		if len(bound) > 0 {
			return fail(g, name, "%s is published on host port %s, expected %d", want, strings.Join(bound, ", "), a.HostPort)
		}
		return fail(g, name, "%s isn't published (docker port %s); containers' ports are set when they're created, so recreate it with -p", want, a.Container)
	case AssertVolume:
		for _, m := range ct.Mounts {
			if m.Type == mount.TypeVolume && m.Name == a.Volume && (a.Target == "" || m.Destination == a.Target) {
				return pass(g, name)
			}
		}
		var mounts []string
		for _, m := range ct.Mounts {
			mounts = append(mounts, cmpOr(m.Name, m.Source)+":"+m.Destination)
		}
		return fail(g, name, "%s mounts %s", a.Container, orNone(mounts))
	}
	return Check{Group: g, Name: name, Status: StatusError, Message: "unknown assertion " + a.Type}
}

// Limits for a command_succeeds check.
const (
	commandTimeout = 20 * time.Second
	// commandRetry: how long a failing command is tried again for, since a
	// container the learner just restarted may still be starting up.
	commandRetry = 3 * time.Second
)

// verifyCommand runs an assertion's command inside its container.
func (e *Engine) verifyCommand(ctx context.Context, a LabAssert, name string) Check {
	const g = "lab"
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	for start := time.Now(); ; {
		code, out, errOut, err := e.execIn(ctx, a.Container, a.Command)
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			return fail(g, name, "`%s` didn't finish in %d seconds", strings.Join(a.Command, " "), int(commandTimeout.Seconds()))
		case err != nil:
			return Check{Group: g, Name: name, Status: StatusError, Message: err.Error()}
		case code == 0 && strings.Contains(out, a.StdoutContains):
			return pass(g, name)
		}
		if time.Since(start) < commandRetry {
			select {
			case <-ctx.Done():
			case <-time.After(500 * time.Millisecond):
			}
			continue
		}
		if code != 0 {
			return fail(g, name, "`%s` failed in %s%s", strings.Join(a.Command, " "), a.Container, outputNote(out, errOut))
		}
		return fail(g, name, "`%s` worked in %s, but the output doesn't contain %q%s", strings.Join(a.Command, " "), a.Container, a.StdoutContains, outputNote(out, errOut))
	}
}

// RunSolution runs the author's fix (Studio lesson check only). Each command
// is checked by CheckSolutionCommand first.
func (e *Engine) RunSolution(ctx context.Context, d *DaemonVerify, onOutput runner.OutputFunc) error {
	for _, argv := range d.Solution {
		if err := CheckSolutionCommand(argv); err != nil {
			return err
		}
		if onOutput != nil {
			onOutput(runner.PhaseRun, "stdout", "$ "+strings.Join(argv, " ")+"\n")
		}
		res := runner.Exec(ctx, runner.Command{Argv: argv, Env: e.cliEnv(), Timeout: 2 * time.Minute, Phase: runner.PhaseRun}, onOutput)
		if res.ExitCode != 0 || res.TimedOut {
			return fmt.Errorf("%q failed: %s", strings.Join(argv, " "), tail(res.Stderr+res.Error, 500))
		}
	}
	return nil
}

// LabStatus is what's on the learner's daemon for a lab right now.
type LabStatus struct {
	// Exists: Reset Lab Environment has been run and the lab wasn't removed.
	Exists     bool                 `json:"exists"`
	Containers []LabContainerStatus `json:"containers"`
}

// LabContainerStatus is one of the lab's containers, as docker ps would show it.
type LabContainerStatus struct {
	Name   string `json:"name"`
	Image  string `json:"image"`
	Exists bool   `json:"exists"`
	// State: "running", "exited", "created", … ("" if it doesn't exist).
	State string `json:"state,omitempty"`
	// Health: "healthy", "unhealthy", "starting" ("" without a health check).
	Health   string   `json:"health,omitempty"`
	Networks []string `json:"networks,omitempty"`
}

// LabStatus reports whether a lab is set up, and the state of its containers
// (including any the learner recreated by hand under the same name).
func (e *Engine) LabStatus(ctx context.Context, lab string, d *DaemonVerify) (LabStatus, error) {
	st := LabStatus{Containers: []LabContainerStatus{}}
	f := client.Filters{}.Add("label", LabelLab+"="+lab)
	cs, err := e.Client.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: f.Clone()})
	if err != nil {
		return st, err
	}
	ns, err := e.Client.NetworkList(ctx, client.NetworkListOptions{Filters: f.Clone()})
	if err != nil {
		return st, err
	}
	st.Exists = len(cs.Items)+len(ns.Items) > 0
	for _, c := range d.Setup.Containers {
		cst := LabContainerStatus{Name: c.Name, Image: c.Image}
		insp, err := e.Client.ContainerInspect(ctx, c.Name, client.ContainerInspectOptions{})
		switch {
		case isNotFound(err):
		case err != nil:
			return st, err
		default:
			ct := insp.Container
			st.Exists = true
			cst.Exists, cst.State = true, string(ct.State.Status)
			if ct.State.Health != nil {
				cst.Health = string(ct.State.Health.Status)
			}
			if ct.NetworkSettings != nil {
				cst.Networks = sortedKeys(ct.NetworkSettings.Networks)
			}
		}
		st.Containers = append(st.Containers, cst)
	}
	return st, nil
}
