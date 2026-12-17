package progress

import (
	"errors"
	"strings"
	"testing"
)

func TestVocab(t *testing.T) {
	s := open(t)
	if v, err := s.Vocab("net"); err != nil || v == nil || len(v) != 0 {
		t.Fatalf("new store: %+v %v", v, err)
	}
	port, err := s.AddVocab("net", "  Port ", " A number that picks a program. ")
	must(t, err)
	if port.ID == 0 || port.Term != "Port" || port.Definition != "A number that picks a program." {
		t.Fatalf("added %+v", port)
	}
	if _, err := s.AddVocab("net", "PORT", "again"); !errors.Is(err, ErrVocabExists) {
		t.Fatalf("duplicate: %v", err)
	}
	// The same word can mean something else in another course.
	other, err := s.AddVocab("os", "port", "To adapt software to another platform.")
	must(t, err)
	tcp, err := s.AddVocab("net", "TCP\n handshake", "SYN, SYN-ACK, ACK")
	must(t, err)
	if tcp.Term != "TCP handshake" {
		t.Fatalf("spacing: %q", tcp.Term)
	}

	if _, err := s.UpdateVocab("net", tcp.ID, "port", "x"); !errors.Is(err, ErrVocabExists) {
		t.Fatalf("rename onto another word: %v", err)
	}
	if _, err := s.UpdateVocab("net", other.ID, "port!", "x"); !errors.Is(err, ErrVocabNotFound) {
		t.Fatalf("update through the wrong course: %v", err)
	}
	if _, err := s.UpdateVocab("net", port.ID, "port", "new"); err != nil {
		t.Fatalf("changing only the case and definition: %v", err)
	}
	must(t, s.DeleteVocab("net", other.ID)) // wrong course: no effect
	must(t, s.DeleteVocab("net", tcp.ID))

	v, _ := s.Vocab("net")
	if len(v) != 1 || v[0].Term != "port" || v[0].Definition != "new" {
		t.Fatalf("net: %+v", v)
	}
	if v, _ := s.Vocab("os"); len(v) != 1 || v[0].Definition != other.Definition {
		t.Fatalf("os: %+v", v)
	}
}

func TestVocabValidation(t *testing.T) {
	s := open(t)
	for _, c := range [][2]string{{"", "d"}, {"  ", "d"}, {"--", "d"}, {"word", " "}, {strings.Repeat("a", 101), "d"}, {"word", strings.Repeat("a", 5001)}} {
		var bad VocabError
		if _, err := s.AddVocab("c", c[0], c[1]); !errors.As(err, &bad) {
			t.Errorf("%.10q / %.10q: %v", c[0], c[1], err)
		}
	}
}
