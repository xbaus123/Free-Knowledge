package course

import (
	"errors"
	"fmt"
	"strings"
)

// Diagram is a network map above a quiz. A quiz with one is a journey: it's
// shown one question at a time, and each question's Scene says where the
// packet has got to.
type Diagram struct {
	Nodes []DiagramNode `json:"nodes"`
	// Links are the IDs of the two nodes each line joins.
	Links [][2]string `json:"links,omitempty"`
}

// DiagramNode is one device on the map.
type DiagramNode struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Kind picks the icon ("laptop", "router", …). The UI shows a plain box
	// for one it doesn't know.
	Kind string `json:"kind,omitempty"`
	// X and Y place the node's center, as percentages of the map.
	X float64 `json:"x"`
	Y float64 `json:"y"`
	// Detail is small text under the label, such as an IP address.
	Detail string `json:"detail,omitempty"`
}

// Scene is the state of the map during one question. A question without one
// keeps the previous question's.
type Scene struct {
	// At is the node the packet is at; empty for no packet.
	At string `json:"at,omitempty"`
	// NewPacket: this isn't the packet from the scene before, so it appears
	// instead of moving there, and its headers aren't compared.
	NewPacket bool `json:"new_packet,omitempty"`
	// Note says what's going on, in a few words.
	Note string `json:"note,omitempty"`
	// Packet lists the headers to show, in order.
	Packet []PacketField `json:"packet,omitempty"`
	// Tables are what the device knows, such as a switch's MAC address table.
	// Each stays on show, found by name, until a later scene replaces it.
	Tables []SceneTable `json:"tables,omitempty"`
}

// SceneTable is a device's table at one moment.
type SceneTable struct {
	Name    string     `json:"name"`
	Columns []string   `json:"columns"`
	Rows    [][]string `json:"rows"`
}

// PacketField is one header field and its value.
type PacketField struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

const (
	maxDiagramNodes = 16
	maxDiagramLinks = 40
	maxPacketFields = 12
	maxSceneTables  = 3
	maxTableColumns = 6
	maxTableRows    = 16
)

// Validate reports the first problem with the map itself.
func (d *Diagram) Validate() error {
	if len(d.Nodes) < 2 || len(d.Nodes) > maxDiagramNodes {
		return fmt.Errorf("the diagram needs 2 to %d devices", maxDiagramNodes)
	}
	if len(d.Links) > maxDiagramLinks {
		return fmt.Errorf("the diagram has more than %d links", maxDiagramLinks)
	}
	seen := map[string]bool{}
	for i, n := range d.Nodes {
		switch {
		case strings.TrimSpace(n.ID) == "":
			return fmt.Errorf("diagram device %d needs an id", i+1)
		case seen[n.ID]:
			return fmt.Errorf("two diagram devices have the id %q", n.ID)
		case strings.TrimSpace(n.Label) == "":
			return fmt.Errorf("diagram device %d needs a name", i+1)
		case n.X < 0 || n.X > 100 || n.Y < 0 || n.Y > 100:
			return fmt.Errorf("diagram device %q is off the map (x and y go from 0 to 100)", n.Label)
		}
		seen[n.ID] = true
	}
	for _, l := range d.Links {
		if l[0] == l[1] || !seen[l[0]] || !seen[l[1]] {
			return fmt.Errorf("the diagram link from %q to %q doesn't join two devices", l[0], l[1])
		}
	}
	return nil
}

func (t SceneTable) validate() error {
	if strings.TrimSpace(t.Name) == "" {
		return errors.New("has a table without a name")
	}
	if len(t.Columns) < 1 || len(t.Columns) > maxTableColumns {
		return fmt.Errorf("table %q needs 1 to %d columns", t.Name, maxTableColumns)
	}
	if len(t.Rows) > maxTableRows {
		return fmt.Errorf("table %q has more than %d rows", t.Name, maxTableRows)
	}
	for i, r := range t.Rows {
		if len(r) != len(t.Columns) {
			return fmt.Errorf("table %q has %d columns, but row %d has %d", t.Name, len(t.Columns), i+1, len(r))
		}
	}
	return nil
}

// labels are the parts of a question answered on the map, in order.
func (d *Diagram) labels() []string {
	if d == nil {
		return nil
	}
	out := make([]string, len(d.Nodes))
	for i, n := range d.Nodes {
		out[i] = n.Label
	}
	return out
}

// Bind ties a question to its quiz's map (nil for none) and reports what
// doesn't fit. Questions answered on the map need this before Regions.
func (q *QuizQuestion) Bind(d *Diagram) error {
	q.devices = d.labels()
	if q.OnDiagram {
		if !q.IsClick() {
			return errors.New(`uses "on_diagram", which is only for click questions`)
		}
		if d == nil {
			return errors.New(`uses "on_diagram", but the quiz has no diagram`)
		}
	}
	if q.Scene == nil {
		return nil
	}
	if d == nil {
		return errors.New("has a scene, but the quiz has no diagram")
	}
	if len(q.Scene.Packet) > maxPacketFields {
		return fmt.Errorf("shows more than %d packet fields", maxPacketFields)
	}
	for _, f := range q.Scene.Packet {
		if strings.TrimSpace(f.Name) == "" {
			return errors.New("has a packet field without a name")
		}
	}
	if len(q.Scene.Tables) > maxSceneTables {
		return fmt.Errorf("changes more than %d tables", maxSceneTables)
	}
	names := map[string]bool{}
	for _, t := range q.Scene.Tables {
		if err := t.validate(); err != nil {
			return err
		}
		if names[t.Name] {
			return fmt.Errorf("has two tables named %q", t.Name)
		}
		names[t.Name] = true
	}
	if q.Scene.At != "" {
		for _, n := range d.Nodes {
			if n.ID == q.Scene.At {
				return nil
			}
		}
		return fmt.Errorf("puts the packet at %q, which isn't on the diagram", q.Scene.At)
	}
	return nil
}
