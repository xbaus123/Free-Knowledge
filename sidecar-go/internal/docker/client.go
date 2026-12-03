package docker

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/client"
)

// ErrUnavailable means the Docker daemon can't be reached.
var ErrUnavailable = errors.New("Docker isn't running")

// Engine talks to the local Docker daemon. The SDK client and the docker CLI
// (used for builds and Compose) are pointed at the same daemon via Host.
type Engine struct {
	Client *client.Client
	// Host is the daemon address, passed to the CLI as DOCKER_HOST.
	Host string
}

var (
	hostMu     sync.Mutex
	cachedHost string
)

// socketCandidates are where Docker Desktop, Colima, OrbStack, Rancher
// Desktop, rootless Docker, and Podman (its Docker-compatible API) put their
// sockets on macOS and Linux. Windows uses a named pipe, which the SDK
// finds by default.
func socketCandidates() []string {
	home, _ := os.UserHomeDir()
	c := []string{
		"/var/run/docker.sock",
		filepath.Join(home, ".docker", "run", "docker.sock"),
		filepath.Join(home, ".colima", "default", "docker.sock"),
		filepath.Join(home, ".orbstack", "run", "docker.sock"),
		filepath.Join(home, ".rd", "docker.sock"),
	}
	if xdg := os.Getenv("XDG_RUNTIME_DIR"); xdg != "" {
		c = append(c, filepath.Join(xdg, "docker.sock"), filepath.Join(xdg, "podman", "podman.sock"))
	}
	return append(c,
		"/run/podman/podman.sock",
		filepath.Join(home, ".local", "share", "containers", "podman", "machine", "podman.sock"),
	)
}

// resolveHost finds the daemon: DOCKER_HOST, then the CLI's current
// context, then well-known socket paths. Only a found address is cached:
// Docker Desktop creates its socket when it starts, which may be after us.
func resolveHost() string {
	hostMu.Lock()
	defer hostMu.Unlock()
	if cachedHost == "" {
		cachedHost = findHost()
	}
	return cachedHost
}

func findHost() string {
	if h := os.Getenv("DOCKER_HOST"); h != "" {
		return h
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "docker", "context", "inspect", "--format", "{{.Endpoints.docker.Host}}").Output(); err == nil {
		if h := strings.TrimSpace(string(out)); h != "" {
			return h
		}
	}
	for _, p := range socketCandidates() {
		if fi, err := os.Stat(p); err == nil && fi.Mode()&os.ModeSocket != 0 {
			return "unix://" + p
		}
	}
	return ""
}

// Connect returns an Engine for the local daemon, after checking it answers.
func Connect(ctx context.Context) (*Engine, error) {
	host := resolveHost()
	opts := []client.Opt{client.FromEnv}
	if host != "" {
		opts = append(opts, client.WithHost(host))
	}
	cli, err := client.New(opts...)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if _, err := cli.Ping(pctx, client.PingOptions{NegotiateAPIVersion: true}); err != nil {
		cli.Close()
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return &Engine{Client: cli, Host: host}, nil
}

func (e *Engine) Close() error { return e.Client.Close() }

// cliEnv points docker CLI subprocesses at the same daemon as the SDK.
func (e *Engine) cliEnv() []string {
	env := []string{"DOCKER_CLI_HINTS=false", "BUILDKIT_PROGRESS=plain", "COMPOSE_MENU=false"}
	if e.Host != "" {
		env = append(env, "DOCKER_HOST="+e.Host)
	}
	return env
}

// Status is what the UI shows about the local Docker setup.
type Status struct {
	Available  bool   `json:"available"`
	Version    string `json:"version,omitempty"`
	APIVersion string `json:"apiVersion,omitempty"`
	OS         string `json:"os,omitempty"`
	// CLI: the docker command is installed. Builds and Compose use it.
	CLI           bool     `json:"cli"`
	Compose       bool     `json:"compose"` // docker compose v2 is installed
	ComposeVer    string   `json:"composeVersion,omitempty"`
	Error         string   `json:"error,omitempty"`
	MissingImages []string `json:"missingImages"`
}

// GetStatus pings the daemon and reports which of images aren't local.
func GetStatus(ctx context.Context, images []string) Status {
	st := Status{MissingImages: []string{}}
	e, err := Connect(ctx)
	if err != nil {
		st.Error = err.Error()
		st.MissingImages = append(st.MissingImages, images...)
		return st
	}
	defer e.Close()
	st.Available = true
	_, err = exec.LookPath("docker")
	st.CLI = err == nil
	if v, err := e.Client.ServerVersion(ctx, client.ServerVersionOptions{}); err == nil {
		st.Version, st.APIVersion, st.OS = v.Version, v.APIVersion, v.Os
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "docker", "compose", "version", "--short")
	cmd.Env = append(os.Environ(), e.cliEnv()...)
	if out, err := cmd.Output(); err == nil {
		st.Compose, st.ComposeVer = true, strings.TrimSpace(string(out))
	}
	st.MissingImages = e.MissingImages(ctx, images)
	return st
}

// MissingImages returns the images that aren't in the local image store.
func (e *Engine) MissingImages(ctx context.Context, images []string) []string {
	missing := []string{}
	for _, ref := range images {
		if _, err := e.Client.ImageInspect(ctx, ref); err != nil {
			missing = append(missing, ref)
		}
	}
	return missing
}

// PullProgress reports one image's download progress.
type PullProgress struct {
	Image   string  `json:"image"`
	Status  string  `json:"status"`
	Percent float64 `json:"percent"` // 0–100, across the image's layers
	Done    bool    `json:"done"`
	Error   string  `json:"error,omitempty"`
}

// Pull downloads images one after another, reporting progress. It returns
// the first error but keeps going so one bad tag doesn't block the rest.
func (e *Engine) Pull(ctx context.Context, images []string, onProgress func(PullProgress)) error {
	var firstErr error
	for _, ref := range images {
		err := e.pullOne(ctx, ref, onProgress)
		p := PullProgress{Image: ref, Done: true, Percent: 100, Status: "Pulled"}
		if err != nil {
			p.Percent, p.Status, p.Error = 0, "Failed", err.Error()
			if firstErr == nil {
				firstErr = fmt.Errorf("%s: %w", ref, err)
			}
		}
		if onProgress != nil {
			onProgress(p)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return firstErr
}

func (e *Engine) pullOne(ctx context.Context, ref string, onProgress func(PullProgress)) error {
	resp, err := e.Client.ImagePull(ctx, ref, client.ImagePullOptions{})
	if err != nil {
		return err
	}
	defer resp.Close()
	type layer struct{ current, total int64 }
	layers := map[string]*layer{}
	last := time.Time{}
	for msg, err := range resp.JSONMessages(ctx) {
		if err != nil {
			return err
		}
		if msg.Error != nil {
			return errors.New(msg.Error.Message)
		}
		if msg.ID != "" && msg.Progress != nil && msg.Progress.Total > 0 {
			layers[msg.ID] = &layer{msg.Progress.Current, msg.Progress.Total}
		}
		if msg.ID != "" && (msg.Status == "Pull complete" || msg.Status == "Already exists" || msg.Status == "Download complete") {
			if l, ok := layers[msg.ID]; ok {
				l.current = l.total
			}
		}
		if onProgress == nil || time.Since(last) < 150*time.Millisecond {
			continue
		}
		last = time.Now()
		var cur, total int64
		for _, l := range layers {
			cur, total = cur+l.current, total+l.total
		}
		pct := 0.0
		if total > 0 {
			pct = min(99, float64(cur)*100/float64(total))
		}
		onProgress(PullProgress{Image: ref, Status: msg.Status, Percent: pct})
	}
	return nil
}

// NewSessionID returns a short random id for one grading run.
func NewSessionID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// sessionLabels are put on every resource a grading session creates.
func sessionLabels(session string) map[string]string {
	return map[string]string{LabelEphemeral: "true", LabelSession: session}
}

// drain reads r to the end, keeping at most limit bytes.
func drain(r io.Reader, limit int64) string {
	b, _ := io.ReadAll(io.LimitReader(r, limit))
	_, _ = io.Copy(io.Discard, r)
	return string(b)
}

// isNotFound reports a missing container, image, network, or volume.
func isNotFound(err error) bool { return cerrdefs.IsNotFound(err) }
