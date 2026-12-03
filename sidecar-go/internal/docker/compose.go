package docker

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Compose is the part of a Compose file the grader reads. The raw document
// is kept so the grader can rewrite it (labels, ports) without losing
// fields it doesn't model.
type Compose struct {
	Services []Service `json:"services"`
	Networks []string  `json:"networks"`
	Volumes  []string  `json:"volumes"`
	raw      map[string]any
}

// Service is one Compose service, normalized from short and long syntax.
type Service struct {
	Name        string        `json:"name"`
	Image       string        `json:"image,omitempty"`
	Build       string        `json:"build,omitempty"` // build context, if built
	Dockerfile  string        `json:"dockerfile,omitempty"`
	Ports       []string      `json:"ports,omitempty"`
	Networks    []string      `json:"networks,omitempty"`
	Volumes     []VolumeMount `json:"volumes,omitempty"`
	DependsOn   []string      `json:"dependsOn,omitempty"`
	Healthcheck bool          `json:"healthcheck"`
	Line        int           `json:"line"`
}

// VolumeMount is a service's volume: a named volume or a bind mount.
type VolumeMount struct {
	Source string `json:"source,omitempty"`
	Target string `json:"target"`
	Type   string `json:"type"` // "volume", "bind", or "tmpfs"
}

// Topology is the service/network/volume graph the UI draws.
type Topology = Compose

// ParseCompose reads a Compose file.
func ParseCompose(content []byte) (*Compose, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return nil, fmt.Errorf("compose file: %w", err)
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("compose file: expected a mapping at the top level")
	}
	c := &Compose{Services: []Service{}, Networks: []string{}, Volumes: []string{}}
	if err := doc.Content[0].Decode(&c.raw); err != nil {
		return nil, fmt.Errorf("compose file: %w", err)
	}
	lines := map[string]int{}
	if svcs := mapValue(doc.Content[0], "services"); svcs != nil {
		for i := 0; i+1 < len(svcs.Content); i += 2 {
			lines[svcs.Content[i].Value] = svcs.Content[i].Line
		}
	}
	services, _ := c.raw["services"].(map[string]any)
	if len(services) == 0 {
		return nil, errors.New(`compose file: no "services"`)
	}
	for _, name := range sortedKeys(services) {
		m, _ := services[name].(map[string]any)
		s := Service{Name: name, Line: lines[name]}
		s.Image, _ = m["image"].(string)
		switch b := m["build"].(type) {
		case string:
			s.Build = b
		case map[string]any:
			s.Build, _ = b["context"].(string)
			if s.Build == "" {
				s.Build = "."
			}
			s.Dockerfile, _ = b["dockerfile"].(string)
		}
		for _, p := range asList(m["ports"]) {
			switch p := p.(type) {
			case map[string]any:
				s.Ports = append(s.Ports, fmt.Sprintf("%v:%v", p["published"], p["target"]))
			default:
				s.Ports = append(s.Ports, fmt.Sprint(p))
			}
		}
		switch n := m["networks"].(type) {
		case []any:
			for _, v := range n {
				s.Networks = append(s.Networks, fmt.Sprint(v))
			}
		case map[string]any:
			s.Networks = sortedKeys(n)
		}
		if len(s.Networks) == 0 && m["network_mode"] == nil {
			s.Networks = []string{"default"}
		}
		for _, v := range asList(m["volumes"]) {
			s.Volumes = append(s.Volumes, parseMount(v))
		}
		switch d := m["depends_on"].(type) {
		case []any:
			for _, v := range d {
				s.DependsOn = append(s.DependsOn, fmt.Sprint(v))
			}
		case map[string]any:
			s.DependsOn = sortedKeys(d)
		}
		if hc, ok := m["healthcheck"].(map[string]any); ok && hc["disable"] != true {
			s.Healthcheck = true
		}
		c.Services = append(c.Services, s)
	}
	nets, _ := c.raw["networks"].(map[string]any)
	c.Networks = sortedKeys(nets)
	if slices.ContainsFunc(c.Services, func(s Service) bool { return slices.Contains(s.Networks, "default") }) && !slices.Contains(c.Networks, "default") {
		c.Networks = append([]string{"default"}, c.Networks...)
	}
	vols, _ := c.raw["volumes"].(map[string]any)
	c.Volumes = sortedKeys(vols)
	return c, nil
}

// Service returns the named service.
func (c *Compose) Service(name string) (Service, bool) {
	i := slices.IndexFunc(c.Services, func(s Service) bool { return s.Name == name })
	if i < 0 {
		return Service{}, false
	}
	return c.Services[i], true
}

// ServiceNames lists the services in order.
func (c *Compose) ServiceNames() []string {
	out := make([]string, len(c.Services))
	for i, s := range c.Services {
		out[i] = s.Name
	}
	return out
}

func parseMount(v any) VolumeMount {
	switch v := v.(type) {
	case map[string]any:
		m := VolumeMount{}
		m.Type, _ = v["type"].(string)
		m.Source, _ = v["source"].(string)
		m.Target, _ = v["target"].(string)
		if m.Type == "" {
			m.Type = "volume"
		}
		return m
	default:
		s := fmt.Sprint(v)
		parts := strings.Split(s, ":")
		if len(parts) == 1 {
			return VolumeMount{Target: parts[0], Type: "volume"} // anonymous
		}
		m := VolumeMount{Source: parts[0], Target: parts[1], Type: "volume"}
		if strings.ContainsAny(m.Source[:1], "./~$") {
			m.Type = "bind"
		}
		return m
	}
}

// Limits on how many containers one Compose lesson starts. Each is also
// capped at 512 MB and 512 processes (see capResources).
const (
	MaxServices = 8
	MaxReplicas = 3
)

// CheckSafety rejects Compose settings that would give a lesson's
// containers access to the host. Files are referred to relative to the
// Compose file's folder, and must stay inside the lesson's files.
func (c *Compose) CheckSafety(composeDir string) error {
	var errs []error
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	inside := func(p string) bool {
		if p == "" || path.IsAbs(p) || strings.HasPrefix(p, "~") || strings.Contains(p, "$") {
			return false
		}
		return relPath(path.Join(composeDir, p))
	}
	for _, key := range []string{"include", "secrets", "configs"} {
		if c.raw[key] != nil {
			bad("compose %q isn't supported in lessons", key)
		}
	}
	vols, _ := c.raw["volumes"].(map[string]any)
	for name, v := range vols {
		if m, ok := v.(map[string]any); ok && (m["driver_opts"] != nil || m["external"] == true || m["driver"] != nil) {
			bad("volume %q: driver, driver_opts, and external volumes aren't allowed", name)
		}
	}
	nets, _ := c.raw["networks"].(map[string]any)
	for name, v := range nets {
		if m, ok := v.(map[string]any); ok && (m["external"] == true || m["driver"] == "host") {
			bad("network %q: external and host networks aren't allowed", name)
		}
	}
	services, _ := c.raw["services"].(map[string]any)
	if len(services) > MaxServices {
		bad("lessons can have at most %d services (this file has %d)", MaxServices, len(services))
	}
	for _, name := range sortedKeys(services) {
		m, _ := services[name].(map[string]any)
		svc := fmt.Sprintf("service %q", name)
		replicas, _ := toInt(m["scale"])
		if d, _ := m["deploy"].(map[string]any); d != nil {
			if r, ok := toInt(d["replicas"]); ok && r > replicas {
				replicas = r
			}
		}
		if replicas > MaxReplicas {
			bad("%s: at most %d replicas per service", svc, MaxReplicas)
		}
		if m["privileged"] == true {
			bad("%s: privileged isn't allowed", svc)
		}
		for _, key := range []string{"cap_add", "devices", "security_opt", "cgroup_parent", "extends", "volumes_from", "device_cgroup_rules", "runtime", "sysctls", "env_file", "userns_mode"} {
			if m[key] != nil {
				bad("%s: %s isn't allowed in lessons", svc, key)
			}
		}
		for _, key := range []string{"network_mode", "pid", "ipc", "uts", "cgroup"} {
			if v, _ := m[key].(string); v == "host" {
				bad("%s: %s: host isn't allowed", svc, key)
			}
		}
		if b, ok := m["build"].(map[string]any); ok {
			if ctx, _ := b["context"].(string); ctx != "" && !inside(ctx) {
				bad("%s: build context %q must be inside the lesson files", svc, ctx)
			}
			if b["network"] == "host" || b["additional_contexts"] != nil || b["entitlements"] != nil || b["privileged"] == true || b["secrets"] != nil || b["ssh"] != nil {
				bad("%s: build network, privileged, entitlements, secrets, ssh, and additional_contexts aren't allowed", svc)
			}
		} else if ctx, ok := m["build"].(string); ok && !inside(ctx) {
			bad("%s: build context %q must be inside the lesson files", svc, ctx)
		}
		for _, v := range asList(m["volumes"]) {
			mt := parseMount(v)
			switch {
			case strings.Contains(mt.Source, "docker.sock") || strings.Contains(mt.Target, "docker.sock"):
				bad("%s: the Docker socket can't be mounted", svc)
			case mt.Type == "bind" && !inside(mt.Source):
				bad("%s: bind mount %q must be inside the lesson files", svc, mt.Source)
			case mt.Type != "bind" && mt.Type != "volume" && mt.Type != "tmpfs":
				bad("%s: %s mounts aren't allowed", svc, mt.Type)
			}
		}
	}
	return errors.Join(errs...)
}

// Rewrite returns the Compose file the grader runs: every service, network,
// volume, and built image carries the session labels, and published ports
// bind to random ports on 127.0.0.1 so runs never collide with each other
// or with the learner's own services. Checks find the ports by inspecting
// the containers.
func (c *Compose) Rewrite(session string) ([]byte, error) {
	labels := sessionLabels(session)
	doc := deepCopy(c.raw).(map[string]any)
	services, _ := doc["services"].(map[string]any)
	for _, name := range sortedKeys(services) {
		m, _ := services[name].(map[string]any)
		if m == nil {
			m = map[string]any{}
			services[name] = m
		}
		m["labels"] = mergeLabels(m["labels"], labels)
		delete(m, "container_name") // fixed names would collide between runs
		capResources(m)
		switch b := m["build"].(type) {
		case string:
			m["build"] = map[string]any{"context": b, "labels": labels}
		case map[string]any:
			b["labels"] = mergeLabels(b["labels"], labels)
		}
		if ports := asList(m["ports"]); len(ports) > 0 {
			var out []any
			for _, p := range ports {
				out = append(out, randomizePort(p))
			}
			m["ports"] = out
		}
	}
	for _, key := range []string{"networks", "volumes"} {
		top, _ := doc[key].(map[string]any)
		if top == nil {
			top = map[string]any{}
		}
		for name, v := range top {
			m, _ := v.(map[string]any)
			if m == nil {
				m = map[string]any{}
			}
			m["labels"] = mergeLabels(m["labels"], labels)
			top[name] = m
		}
		if key == "networks" {
			if _, ok := top["default"]; !ok {
				top["default"] = map[string]any{"labels": labels}
			}
		}
		doc[key] = top
	}
	return yaml.Marshal(doc)
}

// capResources gives a service the same memory and process limits as a
// single-container run, keeping the lesson's own limits when they're lower,
// so a stack (or a downloaded course) can't take the machine down.
func capResources(m map[string]any) {
	mem := int64(containerMemory)
	pids := int64(containerPids)
	lower := func(cap *int64, v int64, ok bool) {
		if ok && v > 0 && v < *cap {
			*cap = v
		}
	}
	b, ok := parseBytes(m["mem_limit"])
	lower(&mem, b, ok)
	n, ok := toInt(m["pids_limit"])
	lower(&pids, n, ok)
	if d, _ := m["deploy"].(map[string]any); d != nil {
		if r, _ := d["resources"].(map[string]any); r != nil {
			if l, _ := r["limits"].(map[string]any); l != nil {
				b, ok := parseBytes(l["memory"])
				lower(&mem, b, ok)
				n, ok := toInt(l["pids"])
				lower(&pids, n, ok)
				// Compose rejects limits that disagree with mem_limit and
				// pids_limit; ours replace them.
				delete(l, "memory")
				delete(l, "pids")
			}
			if res, _ := r["reservations"].(map[string]any); res != nil {
				delete(res, "memory")
			}
		}
	}
	m["mem_limit"] = mem
	m["pids_limit"] = pids
	// A reservation or swap limit must agree with mem_limit; Docker's
	// defaults (no reservation, swap of twice the memory) always do.
	delete(m, "mem_reservation")
	delete(m, "memswap_limit")
}

// parseBytes reads a Compose byte size: a number, or "512m", "1g", "100kb".
// Docker's units are binary (1k = 1024).
func parseBytes(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int64:
		return x, true
	case float64:
		return int64(x), true
	case string:
		s := strings.ToLower(strings.TrimSpace(x))
		s = strings.TrimSuffix(s, "b")
		mult := int64(1)
		if n := len(s); n > 0 {
			switch s[n-1] {
			case 'k':
				mult = 1 << 10
			case 'm':
				mult = 1 << 20
			case 'g':
				mult = 1 << 30
			case 't':
				mult = 1 << 40
			}
			if mult > 1 {
				s = s[:n-1]
			}
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || f < 0 {
			return 0, false
		}
		return int64(f * float64(mult)), true
	}
	return 0, false
}

func toInt(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int64:
		return x, true
	case float64:
		return int64(x), true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n, err == nil
	}
	return 0, false
}

// randomizePort turns "8080:80" (or the long form) into "127.0.0.1::80".
func randomizePort(p any) any {
	if m, ok := p.(map[string]any); ok {
		delete(m, "published")
		m["host_ip"] = "127.0.0.1"
		return m
	}
	s := fmt.Sprint(p)
	target, proto, _ := strings.Cut(s, "/")
	if i := strings.LastIndex(target, ":"); i >= 0 {
		target = target[i+1:]
	}
	out := "127.0.0.1::" + target
	if proto != "" {
		out += "/" + proto
	}
	return out
}

func mergeLabels(existing any, add map[string]string) map[string]any {
	out := map[string]any{}
	switch e := existing.(type) {
	case map[string]any:
		for k, v := range e {
			out[k] = v
		}
	case []any:
		for _, kv := range e {
			k, v, _ := strings.Cut(fmt.Sprint(kv), "=")
			out[k] = v
		}
	}
	for k, v := range add {
		out[k] = v
	}
	return out
}

func mapValue(n *yaml.Node, key string) *yaml.Node {
	if n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func deepCopy(v any) any {
	switch v := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, x := range v {
			out[k] = deepCopy(x)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = deepCopy(x)
		}
		return out
	default:
		return v
	}
}
