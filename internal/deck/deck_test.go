package deck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultDecksAreValid(t *testing.T) {
	for _, goos := range []string{"windows", "darwin", "linux", "freebsd"} {
		d := Default(goos)
		if err := d.Validate(); err != nil {
			t.Errorf("%s: %v", goos, err)
		}
		if d.Pages[0].ID != "home" || len(d.Pages[0].Buttons) != 12 {
			t.Errorf("%s: unexpected home page", goos)
		}
	}
}

func TestValidate(t *testing.T) {
	btn := func(id string) *Button { return &Button{ID: id, Label: "x", Action: Action{Type: "none"}} }
	cases := map[string]*Deck{
		"no pages":      {},
		"bad page id":   {Pages: []*Page{{ID: "a b", Name: "x"}}},
		"dup page id":   {Pages: []*Page{{ID: "a"}, {ID: "a"}}},
		"dup button id": {Pages: []*Page{{ID: "a", Buttons: []*Button{btn("1"), btn("1")}}}},
		"bad color":     {Pages: []*Page{{ID: "a", Buttons: []*Button{{ID: "1", Color: "red", Action: Action{Type: "none"}}}}}},
		"bad type":      {Pages: []*Page{{ID: "a", Buttons: []*Button{{ID: "1", Action: Action{Type: "nuke"}}}}}},
		"long label":    {Pages: []*Page{{ID: "a", Buttons: []*Button{{ID: "1", Label: strings.Repeat("ş", 61), Action: Action{Type: "none"}}}}}},
	}
	for name, d := range cases {
		if err := d.Validate(); err == nil {
			t.Errorf("%s: Validate succeeded, want error", name)
		}
	}
	d := &Deck{Pages: []*Page{{ID: "a", Buttons: []*Button{nil, {Label: "x", Action: Action{Type: "none"}}, nil, nil}}}}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	b := d.Pages[0].Buttons
	if len(b) != 2 || b[0] != nil || b[1].ID == "" {
		t.Errorf("want gaps kept, trailing slots trimmed and IDs filled: %+v", b)
	}
	if d.Pages[0].Name == "" {
		t.Error("empty page names get a default")
	}
}

func TestStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.json")
	s, warn, err := Open(path, "windows")
	if err != nil || warn != "" {
		t.Fatal(err, warn)
	}
	d := s.Deck()
	d.Pages[0].Name = "Değişti"
	saved, err := s.SetDeck(d)
	if err != nil || saved.Rev != 2 {
		t.Fatalf("SetDeck: %v rev=%v", err, saved)
	}
	if _, err := s.SetDeck(&Deck{}); err == nil {
		t.Error("invalid deck was stored")
	}

	dev, token, err := s.AddDevice("Telefon")
	if err != nil || len(token) != 64 || dev.TokenHash != "" {
		t.Fatalf("AddDevice: %v %q %+v", err, token, dev)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), token) {
		t.Fatal("token stored in plain text")
	}

	s2, _, err := Open(path, "windows")
	if err != nil {
		t.Fatal(err)
	}
	if s2.Deck().Pages[0].Name != "Değişti" || s2.Deck().Rev != 2 {
		t.Error("deck not persisted")
	}
	if got, ok := s2.DeviceByToken(token); !ok || got.ID != dev.ID {
		t.Error("device token not recognised after reload")
	}
	if _, ok := s2.DeviceByToken("x" + token[1:]); ok {
		t.Error("wrong token accepted")
	}
	if !s2.RemoveDevice(dev.ID) || len(s2.Devices()) != 0 {
		t.Error("RemoveDevice failed")
	}
	if _, ok := s2.DeviceByToken(token); ok {
		t.Error("removed device still accepted")
	}
}

func TestCorruptFileIsMovedAside(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte("{bozuk"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, warn, err := Open(path, "linux")
	if err != nil || warn == "" || len(s.Deck().Pages) == 0 {
		t.Fatalf("want default deck with warning: %v %q", err, warn)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "config.json.bozuk-*"))
	if len(matches) != 1 {
		t.Errorf("corrupt file not kept: %v", matches)
	}
}
