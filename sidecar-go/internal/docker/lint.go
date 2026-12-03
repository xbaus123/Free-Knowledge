package docker

import (
	"bytes"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/moby/buildkit/frontend/dockerfile/parser"
)

// Check statuses, the same strings the grader uses for tests.
const (
	StatusPass  = "pass"
	StatusFail  = "fail"
	StatusError = "error"
	StatusSkip  = "skip"
)

// Check is one graded assertion.
type Check struct {
	Group      string `json:"group"` // lint, build, runtime, lab
	Name       string `json:"name"`
	Status     string `json:"status"`
	Message    string `json:"message,omitempty"`
	DurationMs int64  `json:"durationMs"`
}

func pass(group, name string) Check { return Check{Group: group, Name: name, Status: StatusPass} }
func fail(group, name, format string, a ...any) Check {
	return Check{Group: group, Name: name, Status: StatusFail, Message: fmt.Sprintf(format, a...)}
}

// Stage is one FROM … section of a Dockerfile.
type Stage struct {
	Name  string // "AS" name, lowercased; "" if unnamed
	Base  string // image or earlier stage
	Line  int
	Nodes []*parser.Node // instructions after FROM
}

// Dockerfile is a parsed Dockerfile.
type Dockerfile struct {
	Path   string
	Stages []Stage
	Nodes  []*parser.Node // every instruction, in order
}

// ParseDockerfile parses with BuildKit's own parser, so line numbers and
// continuation handling match docker build exactly.
func ParseDockerfile(name string, content []byte) (*Dockerfile, error) {
	res, err := parser.Parse(bytes.NewReader(content))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	df := &Dockerfile{Path: name, Nodes: res.AST.Children}
	for _, n := range res.AST.Children {
		if strings.EqualFold(n.Value, "from") {
			st := Stage{Line: n.StartLine}
			args := nodeArgs(n)
			if len(args) > 0 {
				st.Base = args[0]
			}
			if len(args) >= 3 && strings.EqualFold(args[1], "as") {
				st.Name = strings.ToLower(args[2])
			}
			df.Stages = append(df.Stages, st)
			continue
		}
		if len(df.Stages) > 0 {
			last := &df.Stages[len(df.Stages)-1]
			last.Nodes = append(last.Nodes, n)
		}
	}
	if len(df.Stages) == 0 {
		return nil, fmt.Errorf("%s: no FROM instruction", name)
	}
	return df, nil
}

// Final is the stage that becomes the image.
func (d *Dockerfile) Final() Stage { return d.Stages[len(d.Stages)-1] }

// IsStage reports whether ref names an earlier stage (by name or index).
func (d *Dockerfile) IsStage(ref string, before int) bool {
	ref = strings.ToLower(ref)
	for i, st := range d.Stages[:before] {
		if st.Name == ref || fmt.Sprint(i) == ref {
			return true
		}
	}
	return false
}

// RootImage follows the final stage's FROM through earlier stages to the
// image it really starts from ("scratch" for none).
func (d *Dockerfile) RootImage() string {
	i := len(d.Stages) - 1
	for range d.Stages {
		base := strings.ToLower(d.Stages[i].Base)
		j := slices.IndexFunc(d.Stages[:i], func(s Stage) bool { return s.Name == base })
		if j < 0 {
			return d.Stages[i].Base
		}
		i = j
	}
	return d.Stages[i].Base
}

// finalInstructions are the final stage's instructions, including those of
// earlier stages it builds FROM, oldest first: these are the image's own
// history entries on top of RootImage.
func (d *Dockerfile) finalInstructions() []*parser.Node {
	var chain []int
	i := len(d.Stages) - 1
	for {
		chain = append(chain, i)
		base := strings.ToLower(d.Stages[i].Base)
		j := slices.IndexFunc(d.Stages[:i], func(s Stage) bool { return s.Name == base })
		if j < 0 {
			break
		}
		i = j
	}
	var out []*parser.Node
	for k := len(chain) - 1; k >= 0; k-- {
		out = append(out, d.Stages[chain[k]].Nodes...)
	}
	return out
}

func nodeArgs(n *parser.Node) []string {
	var out []string
	for a := n.Next; a != nil; a = a.Next {
		out = append(out, a.Value)
	}
	return out
}

func hasFlag(n *parser.Node, prefix string) bool {
	return slices.ContainsFunc(n.Flags, func(f string) bool { return strings.HasPrefix(f, prefix) })
}

// usesLatest reports an image reference that floats: no tag, or :latest.
// Digests are pinned; variables can't be checked statically.
func usesLatest(ref string) bool {
	if ref == "" || strings.EqualFold(ref, "scratch") || strings.Contains(ref, "$") || strings.Contains(ref, "@") {
		return false
	}
	last := ref[strings.LastIndex(ref, "/")+1:]
	_, tag, ok := strings.Cut(last, ":")
	return !ok || tag == "latest"
}

func isRootUser(u string) bool {
	user, _, _ := strings.Cut(strings.TrimSpace(u), ":")
	return user == "" || user == "root" || user == "0"
}

// Lint evaluates the lesson's lint rules against its files (paths relative
// to the lesson files root). Each rule is one check, with line numbers.
func Lint(spec Spec, files map[string]string) []Check {
	spec = spec.WithDefaults()
	r := spec.LintRules
	if r == nil {
		return nil
	}
	const g = "lint"
	var checks []Check
	var df *Dockerfile
	var compose *Compose
	dfPath := spec.DockerfilePath()
	if src, ok := files[dfPath]; ok {
		var err error
		if df, err = ParseDockerfile(dfPath, []byte(src)); err != nil {
			return []Check{fail(g, "Dockerfile parses", "%v", err)}
		}
	}
	if spec.HasCompose() {
		src, ok := files[spec.ComposeFile]
		if !ok {
			return append(checks, fail(g, "Compose file exists", "%s is missing", spec.ComposeFile))
		}
		var err error
		if compose, err = ParseCompose([]byte(src)); err != nil {
			return append(checks, fail(g, "Compose file parses", "%v", err))
		}
	}
	needDF := func(name string) bool {
		if df == nil {
			checks = append(checks, fail(g, name, "%s is missing", dfPath))
			return false
		}
		return true
	}

	if r.ForbidLatestTag {
		const name = "Base images are pinned (no :latest)"
		var problems []string
		if df != nil {
			for i, st := range df.Stages {
				if !df.IsStage(st.Base, i) && usesLatest(st.Base) {
					problems = append(problems, fmt.Sprintf("%s:%d: FROM %s floats; pin a version like %s:<version>", dfPath, st.Line, st.Base, strings.TrimSuffix(st.Base, ":latest")))
				}
			}
		}
		if compose != nil {
			for _, s := range compose.Services {
				if s.Build == "" && usesLatest(s.Image) {
					problems = append(problems, fmt.Sprintf("%s:%d: service %s uses image %s; pin a version", spec.ComposeFile, s.Line, s.Name, s.Image))
				}
			}
		}
		checks = append(checks, result(g, name, problems))
	}
	if r.RequireMultistage && needDF("Uses a multi-stage build") {
		name := "Uses a multi-stage build"
		copiesFrom := slices.ContainsFunc(df.Final().Nodes, func(n *parser.Node) bool {
			return strings.EqualFold(n.Value, "copy") && hasFlag(n, "--from=")
		})
		switch {
		case len(df.Stages) < 2:
			checks = append(checks, fail(g, name, "%s:%d: this is the only stage; build in one FROM … AS build stage and COPY --from=build into a small final image", dfPath, df.Final().Line))
		case !copiesFrom:
			checks = append(checks, fail(g, name, "%s:%d: the final stage doesn't COPY --from an earlier stage, so the build stage is wasted", dfPath, df.Final().Line))
		default:
			checks = append(checks, pass(g, name))
		}
	}
	if r.RequireNonRootUser && needDF("Runs as a non-root user") {
		name := "Runs as a non-root user"
		final := df.Final()
		var user *parser.Node
		for _, n := range final.Nodes {
			if strings.EqualFold(n.Value, "user") {
				user = n
			}
		}
		switch {
		case user == nil:
			checks = append(checks, fail(g, name, "%s:%d: the final stage has no USER instruction, so the container runs as root", dfPath, final.Line))
		case isRootUser(strings.Join(nodeArgs(user), " ")):
			checks = append(checks, fail(g, name, "%s:%d: USER %s is root", dfPath, user.StartLine, strings.Join(nodeArgs(user), " ")))
		default:
			checks = append(checks, pass(g, name))
		}
	}
	if r.RequireHealthcheck {
		name := "Defines a HEALTHCHECK"
		ok := false
		if df != nil {
			for _, n := range df.Final().Nodes {
				if strings.EqualFold(n.Value, "healthcheck") {
					args := nodeArgs(n)
					ok = len(args) == 0 || !strings.EqualFold(args[0], "none")
				}
			}
		}
		if !ok && compose != nil && spec.Service != "" {
			if s, found := compose.Service(spec.Service); found {
				ok = s.Healthcheck
			}
		}
		switch {
		case ok:
			checks = append(checks, pass(g, name))
		case df != nil:
			checks = append(checks, fail(g, name, "%s:%d: the final stage has no HEALTHCHECK; add HEALTHCHECK CMD … so Docker knows when the app is ready", dfPath, df.Final().Line))
		default:
			msg := fmt.Sprintf("%s: add a HEALTHCHECK so Docker knows when the app is ready", dfPath)
			if compose != nil {
				if s, found := compose.Service(spec.Service); found {
					msg = fmt.Sprintf("%s:%d: service %s has no healthcheck", spec.ComposeFile, s.Line, s.Name)
				}
			}
			checks = append(checks, fail(g, name, "%s", msg))
		}
	}
	if r.RequireDockerignore || len(r.DockerignoreEntries) > 0 {
		name := "Has a .dockerignore"
		ignorePath := path.Join(spec.ContextDir, ".dockerignore")
		content, ok := files[ignorePath]
		if !ok {
			content, ok = files[dfPath+".dockerignore"]
		}
		if !ok {
			checks = append(checks, fail(g, name, "add %s so local junk (.git, node_modules, build output) isn't sent to the builder", ignorePath))
		} else {
			entries := map[string]bool{}
			for line := range strings.Lines(content) {
				if t := strings.TrimSpace(line); t != "" && !strings.HasPrefix(t, "#") {
					entries[strings.TrimSuffix(strings.TrimPrefix(t, "/"), "/")] = true
				}
			}
			var missing []string
			for _, e := range r.DockerignoreEntries {
				if !entries[strings.TrimSuffix(strings.TrimPrefix(e, "/"), "/")] {
					missing = append(missing, e)
				}
			}
			if len(missing) > 0 {
				checks = append(checks, fail(g, name, "%s:1: also ignore %s", ignorePath, strings.Join(missing, ", ")))
			} else {
				checks = append(checks, pass(g, name))
			}
		}
	}
	if len(r.ForbiddenInstructions) > 0 && needDF("Avoids forbidden instructions") {
		var problems []string
		for _, n := range df.Nodes {
			for _, f := range r.ForbiddenInstructions {
				if strings.EqualFold(n.Value, f) {
					problems = append(problems, fmt.Sprintf("%s:%d: %s isn't allowed in this lesson", dfPath, n.StartLine, strings.ToUpper(f)))
				}
			}
		}
		checks = append(checks, result(g, "Avoids "+strings.ToUpper(strings.Join(r.ForbiddenInstructions, ", ")), problems))
	}
	for _, req := range r.RequiredInstructions {
		name := "Uses " + strings.ToUpper(req)
		if !needDF(name) {
			continue
		}
		if slices.ContainsFunc(df.Final().Nodes, func(n *parser.Node) bool { return strings.EqualFold(n.Value, req) }) {
			checks = append(checks, pass(g, name))
		} else {
			checks = append(checks, fail(g, name, "%s:%d: the final stage is missing a %s instruction", dfPath, df.Final().Line, strings.ToUpper(req)))
		}
	}
	if compose != nil {
		if len(r.RequiredServices) > 0 {
			var problems []string
			for _, s := range r.RequiredServices {
				if _, ok := compose.Service(s); !ok {
					problems = append(problems, fmt.Sprintf("%s: add a %q service", spec.ComposeFile, s))
				}
			}
			checks = append(checks, result(g, "Defines services "+strings.Join(r.RequiredServices, ", "), problems))
		}
		if r.RequireServiceHealthchecks {
			var problems []string
			for _, s := range compose.Services {
				if !s.Healthcheck {
					problems = append(problems, fmt.Sprintf("%s:%d: service %s has no healthcheck", spec.ComposeFile, s.Line, s.Name))
				}
			}
			checks = append(checks, result(g, "Every service has a healthcheck", problems))
		}
		if r.RequireNamedVolumes {
			var problems []string
			for _, s := range compose.Services {
				for _, v := range s.Volumes {
					if v.Type == "bind" || (v.Type == "volume" && v.Source == "") {
						problems = append(problems, fmt.Sprintf("%s:%d: service %s mounts %s with a %s; use a named volume", spec.ComposeFile, s.Line, s.Name, v.Target, map[bool]string{true: "bind mount", false: "anonymous volume"}[v.Type == "bind"]))
					}
				}
			}
			checks = append(checks, result(g, "Data lives in named volumes", problems))
		}
	}
	return checks
}

func result(group, name string, problems []string) Check {
	if len(problems) == 0 {
		return pass(group, name)
	}
	return Check{Group: group, Name: name, Status: StatusFail, Message: strings.Join(problems, "\n")}
}
