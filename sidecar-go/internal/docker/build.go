package docker

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"github.com/moby/moby/client"

	"freeknowledge/engine/internal/runner"
)

// MB is a megabyte as docker images reports sizes (10^6 bytes).
const MB = 1_000_000

// Layer is one entry of the final image's history, oldest first.
type Layer struct {
	// Instruction is the Dockerfile keyword (RUN, COPY, ENV, …).
	Instruction string `json:"instruction"`
	// CreatedBy is the cleaned-up command, e.g. "COPY /out/server /app/server".
	CreatedBy string `json:"createdBy"`
	SizeBytes int64  `json:"sizeBytes"`
	// Base marks layers inherited from the base image rather than added by
	// this Dockerfile's final stage.
	Base bool `json:"base"`
	// Empty marks metadata-only entries (ENV, CMD, USER, …) that add no
	// files; they aren't counted as layers.
	Empty bool `json:"empty"`
	// Line is the Dockerfile line, for the lesson's own layers.
	Line int `json:"line,omitempty"`
}

// ImageReport describes the built image for the Layer Inspector.
type ImageReport struct {
	Ref string `json:"ref"`
	ID  string `json:"id"`
	// SizeBytes is the uncompressed size: the sum of the layers.
	SizeBytes int64 `json:"sizeBytes"`
	// ContentBytes is the daemon's reported size (compressed on the
	// containerd image store).
	ContentBytes int64    `json:"contentBytes"`
	BudgetBytes  int64    `json:"budgetBytes,omitempty"`
	BaseImage    string   `json:"baseImage"`
	BaseBytes    int64    `json:"baseBytes"`
	LayerCount   int      `json:"layerCount"`
	MaxLayers    int      `json:"maxLayers,omitempty"`
	Stages       int      `json:"stages"`
	Layers       []Layer  `json:"layers"`
	ExposedPorts []string `json:"exposedPorts"`
	Env          []string `json:"env"`
	User         string   `json:"user,omitempty"`
	Healthcheck  bool     `json:"healthcheck"`
}

// BuildImage builds the lesson's Dockerfile with BuildKit, streaming the
// plain progress output, and returns the image's tag. The image carries the
// session labels; the caller's reaper removes it.
func (e *Engine) BuildImage(ctx context.Context, workdir string, spec Spec, session string, timeout time.Duration, onOutput runner.OutputFunc) (string, runner.Result) {
	spec = spec.WithDefaults()
	tag := "fk-grade-" + session + ":build"
	iid := filepath.Join(filepath.Dir(workdir), "image.iid")
	argv := []string{"docker", "build", "--progress=plain", "--load",
		"-f", filepath.Join(workdir, filepath.FromSlash(spec.DockerfilePath())),
		"-t", tag, "--iidfile", iid,
		"--label", LabelEphemeral + "=true", "--label", LabelSession + "=" + session,
		filepath.Join(workdir, filepath.FromSlash(spec.ContextDir)),
	}
	res := runner.Exec(ctx, runner.Command{Dir: workdir, Argv: argv, Env: e.cliEnv(), Timeout: timeout, Phase: runner.PhaseCompile}, onOutput)
	if b, err := os.ReadFile(iid); err == nil && res.ExitCode == 0 {
		return strings.TrimSpace(string(b)), res
	}
	return "", res
}

// InspectImage builds the layer breakdown of image. df (the parsed
// Dockerfile) tells the final stage's layers from the base image's: a
// multi-stage build's earlier stages leave nothing in the final image's
// history, so only the final stage and the images it starts from appear.
func (e *Engine) InspectImage(ctx context.Context, image string, df *Dockerfile) (*ImageReport, error) {
	insp, err := e.Client.ImageInspect(ctx, image)
	if err != nil {
		return nil, fmt.Errorf("inspect image: %w", err)
	}
	hist, err := e.Client.ImageHistory(ctx, image)
	if err != nil {
		return nil, fmt.Errorf("image history: %w", err)
	}
	r := &ImageReport{Ref: image, ID: insp.ID, ContentBytes: insp.Size, LayerCount: len(insp.RootFS.Layers), ExposedPorts: []string{}, Env: []string{}}
	if cfg := insp.Config; cfg != nil {
		for p := range cfg.ExposedPorts {
			r.ExposedPorts = append(r.ExposedPorts, p)
		}
		slices.Sort(r.ExposedPorts)
		r.Env = append(r.Env, cfg.Env...)
		r.User = cfg.User
		r.Healthcheck = cfg.Healthcheck != nil && len(cfg.Healthcheck.Test) > 0 && cfg.Healthcheck.Test[0] != "NONE"
	}
	// History is newest first; the Layer Inspector reads oldest first.
	for i := len(hist.Items) - 1; i >= 0; i-- {
		h := hist.Items[i]
		instr, text := FormatCreatedBy(h.CreatedBy)
		r.Layers = append(r.Layers, Layer{Instruction: instr, CreatedBy: text, SizeBytes: h.Size, Empty: h.Size == 0, Base: true})
	}
	if df != nil {
		r.Stages = len(df.Stages)
		r.BaseImage = df.RootImage()
		markOwnLayers(r.Layers, df.finalInstructions())
	}
	// The size is the layers' uncompressed total, which is what the layer
	// bar shows and what docker history adds up to. ImageInspect's Size is
	// the compressed content size on the containerd image store, but the
	// unpacked size on the classic one, so it isn't comparable across setups.
	for _, l := range r.Layers {
		r.SizeBytes += l.SizeBytes
	}
	for _, l := range r.Layers {
		if l.Base {
			r.BaseBytes += l.SizeBytes
		}
	}
	return r, nil
}

// markOwnLayers matches the newest history entries to the final stage's
// instructions, walking both backwards. An instruction without a history
// entry of its keyword (some builders skip ARG) is skipped; everything older
// than the oldest match came from the base image.
func markOwnLayers(layers []Layer, instrs []*parser.Node) {
	li := len(layers) - 1
	for ii := len(instrs) - 1; ii >= 0 && li >= 0; ii-- {
		n := instrs[ii]
		want := strings.ToUpper(n.Value)
		if want == "ONBUILD" {
			continue // recorded in the image config, not its history
		}
		if layers[li].Instruction != want {
			if want == "ARG" {
				continue
			}
			// Unknown shape (a builder we don't recognize): stop rather than
			// mislabel base layers as the lesson's.
			return
		}
		layers[li].Base, layers[li].Line = false, n.StartLine
		li--
	}
}

var (
	argPrefix   = regexp.MustCompile(`^\|\d+(?: \S+=\S*)* `)
	exposeList  = regexp.MustCompile(`^EXPOSE (?:map)?\[(.*)\]$`)
	exposeEntry = regexp.MustCompile(`(\d+/\w+)`)
	healthGo    = regexp.MustCompile(`^HEALTHCHECK &\{\[(.*?)\]`)
	quoted      = regexp.MustCompile(`"((?:[^"\\]|\\.)*)"`)
)

// FormatCreatedBy turns a history entry's CreatedBy into its Dockerfile
// keyword and a readable command, for both BuildKit ("RUN /bin/sh -c x #
// buildkit") and the classic builder ("/bin/sh -c #(nop)  CMD [...]").
func FormatCreatedBy(s string) (instruction, text string) {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "# buildkit"))
	if rest, ok := strings.CutPrefix(s, "RUN "); ok {
		s = rest
		s = argPrefix.ReplaceAllString(s, "")
		s = "RUN " + strings.TrimPrefix(s, "/bin/sh -c ")
	} else {
		s = argPrefix.ReplaceAllString(s, "")
		if rest, ok := strings.CutPrefix(s, "/bin/sh -c #(nop) "); ok {
			s = strings.TrimSpace(rest)
		} else if rest, ok := strings.CutPrefix(s, "/bin/sh -c "); ok {
			s = "RUN " + rest
		}
	}
	if m := exposeList.FindStringSubmatch(s); m != nil {
		var ports []string
		for _, p := range exposeEntry.FindAllStringSubmatch(m[1], -1) {
			ports = append(ports, p[1])
		}
		s = "EXPOSE " + strings.Join(ports, " ")
	}
	if m := healthGo.FindStringSubmatch(s); m != nil {
		var parts []string
		for _, q := range quoted.FindAllStringSubmatch(m[1], -1) {
			parts = append(parts, q[1])
		}
		if len(parts) > 0 && (parts[0] == "CMD-SHELL" || parts[0] == "CMD") {
			parts[0] = "CMD"
		}
		s = "HEALTHCHECK " + strings.Join(parts, " ")
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ""
	}
	word, _, _ := strings.Cut(s, " ")
	if strings.ToUpper(word) != word || !instrName.MatchString(word) {
		return "", s // e.g. a base image imported without a Dockerfile
	}
	return word, s
}

// CheckBuild evaluates the build assertions against the image.
func CheckBuild(a *BuildAssertions, r *ImageReport) []Check {
	if a == nil {
		return nil
	}
	const g = "build"
	var checks []Check
	if a.MaxSizeMB > 0 {
		name := fmt.Sprintf("Image is at most %g MB", a.MaxSizeMB)
		r.BudgetBytes = int64(a.MaxSizeMB * MB)
		if r.SizeBytes <= r.BudgetBytes {
			checks = append(checks, pass(g, name))
		} else {
			biggest := ""
			var size int64
			for _, l := range r.Layers {
				if l.SizeBytes > size {
					biggest, size = l.CreatedBy, l.SizeBytes
				}
			}
			checks = append(checks, fail(g, name, "the image is %.1f MB, %.1f MB over budget. The largest layer is %.1f MB: %s", float64(r.SizeBytes)/MB, float64(r.SizeBytes-r.BudgetBytes)/MB, float64(size)/MB, truncate(biggest, 120)))
		}
	}
	if a.MaxLayers > 0 {
		r.MaxLayers = a.MaxLayers
		name := fmt.Sprintf("At most %d filesystem layers", a.MaxLayers)
		if r.LayerCount <= a.MaxLayers {
			checks = append(checks, pass(g, name))
		} else {
			checks = append(checks, fail(g, name, "the image has %d layers; combine RUN steps or copy fewer times", r.LayerCount))
		}
	}
	if len(a.ExpectedExposedPorts) > 0 {
		var missing []string
		for _, p := range a.ExpectedExposedPorts {
			if !strings.Contains(p, "/") {
				p += "/tcp"
			}
			if !slices.Contains(r.ExposedPorts, p) {
				missing = append(missing, p)
			}
		}
		name := "Exposes " + strings.Join(a.ExpectedExposedPorts, ", ")
		if len(missing) == 0 {
			checks = append(checks, pass(g, name))
		} else {
			checks = append(checks, fail(g, name, "missing EXPOSE for %s (the image exposes %s)", strings.Join(missing, ", "), orNone(r.ExposedPorts)))
		}
	}
	for _, k := range sortedKeys(a.ExpectedEnv) {
		want := a.ExpectedEnv[k]
		name := "Sets " + k
		if want != "" {
			name += "=" + want
		}
		got, found := "", false
		for _, kv := range r.Env {
			if key, v, _ := strings.Cut(kv, "="); key == k {
				got, found = v, true
			}
		}
		switch {
		case !found:
			checks = append(checks, fail(g, name, "the image doesn't set %s; add ENV %s=…", k, k))
		case want != "" && got != want:
			checks = append(checks, fail(g, name, "%s is %q, expected %q", k, got, want))
		default:
			checks = append(checks, pass(g, name))
		}
	}
	if a.ExpectedUser != "" {
		name := "Runs as user " + a.ExpectedUser
		if r.User == a.ExpectedUser {
			checks = append(checks, pass(g, name))
		} else {
			checks = append(checks, fail(g, name, "the image's user is %q", cmpOr(r.User, "root")))
		}
	}
	return checks
}

func orNone(l []string) string {
	if len(l) == 0 {
		return "nothing"
	}
	return strings.Join(l, ", ")
}

func cmpOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}

// removeImage deletes a built image (best effort; the reaper backs it up).
func (e *Engine) removeImage(ctx context.Context, ref string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	_, _ = e.Client.ImageRemove(ctx, ref, client.ImageRemoveOptions{Force: true, PruneChildren: true})
}
