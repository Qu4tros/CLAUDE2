package actions

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"streamdesk/internal/deck"
)

func TestParseHotkey(t *testing.T) {
	ok := map[string][]string{
		"Ctrl + Shift + M": {"ctrl", "shift", "m"},
		"m+ctrl":           {"ctrl", "m"},
		"cmd+c":            {"win", "c"},
		"alt+Tab":          {"alt", "tab"},
		"win":              {"win"},
		"ctrl++":           {"ctrl", "plus"},
		"+":                {"plus"},
		"F5":               {"f5"},
		"shift+f24":        {"shift", "f24"},
		"ctrl+ş":           {"ctrl", "ş"},
		"ctrl+alt+Delete":  {"ctrl", "alt", "delete"},
		"PlayPause":        {"playpause"},
		"num7":             {"num7"},
		"ctrl+ctrl+c":      {"ctrl", "c"},
	}
	for in, want := range ok {
		got, err := ParseHotkey(in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("ParseHotkey(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "ctrl+", "ctrl+foo", "f25", "f0", "a+b+c+d+e+f+g"} {
		if _, err := ParseHotkey(in); err == nil {
			t.Errorf("ParseHotkey(%q) succeeded, want error", in)
		}
	}
}

func TestParseMacro(t *testing.T) {
	steps, err := ParseMacro("# yorum\nTuş ctrl+c\n\nbekle 250\nyaz  iki  boşluk \naç notepad\nmedya NEXT\nkilitle\nwait 0\nkomut echo hi")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range steps {
		if s.Wait > 0 {
			got = append(got, "wait "+s.Wait.String())
			continue
		}
		a := s.Action
		got = append(got, a.Type+":"+a.Keys+a.Text+a.Target+a.Key+a.Cmd)
	}
	want := []string{"hotkey:ctrl+c", "wait 250ms", "text: iki  boşluk ", "open:notepad", "media:next", "lock:", "command:echo hi"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	for _, bad := range []string{"", "# sadece yorum", "zıpla 3", "bekle -1", "bekle 70000", "tuş", "tuş ctrl+xyz", "medya louder"} {
		if _, err := ParseMacro(bad); err == nil {
			t.Errorf("ParseMacro(%q) succeeded, want error", bad)
		}
	}
	if _, err := ParseMacro("zıpla 3"); err == nil || !strings.Contains(err.Error(), "1. satır") {
		t.Errorf("error should name the line: %v", err)
	}
}

type fakeDriver struct{ calls []string }

func (f *fakeDriver) Hotkey(k []string) error {
	f.calls = append(f.calls, "key "+strings.Join(k, "+"))
	return nil
}
func (f *fakeDriver) TypeText(s string) error { f.calls = append(f.calls, "type "+s); return nil }
func (f *fakeDriver) Media(k string) error    { f.calls = append(f.calls, "media "+k); return nil }
func (f *fakeDriver) Open(t, a string) error  { f.calls = append(f.calls, "open "+t+"|"+a); return nil }
func (f *fakeDriver) Lock() error             { f.calls = append(f.calls, "lock"); return nil }
func (f *fakeDriver) Command(c string) (string, error) {
	if c == "fail" {
		return "", errors.New("boom")
	}
	f.calls = append(f.calls, "cmd "+c)
	return "ok", nil
}

func TestRunner(t *testing.T) {
	d := &fakeDriver{}
	r := NewRunner(d)
	ctx := context.Background()
	run := func(a deck.Action) (string, error) { return r.Run(ctx, a) }

	if _, err := run(deck.Action{Type: "hotkey", Keys: "shift+ctrl+m"}); err != nil {
		t.Fatal(err)
	}
	if _, err := run(deck.Action{Type: "text", Text: "Merhaba", Enter: true}); err != nil {
		t.Fatal(err)
	}
	if msg, err := run(deck.Action{Type: "command", Cmd: "dir"}); err != nil || msg != "ok" {
		t.Fatal(msg, err)
	}
	start := time.Now()
	if _, err := run(deck.Action{Type: "macro", Script: "medya volup\nbekle 30\naç notepad\nkilitle"}); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < 30*time.Millisecond {
		t.Error("macro did not wait")
	}
	want := []string{"key ctrl+shift+m", "type Merhaba", "key enter", "cmd dir", "media volup", "open notepad|", "lock"}
	if !reflect.DeepEqual(d.calls, want) {
		t.Fatalf("calls %q\nwant  %q", d.calls, want)
	}

	for _, a := range []deck.Action{
		{Type: "hotkey"}, {Type: "media", Key: "loud"}, {Type: "text"}, {Type: "open"},
		{Type: "command"}, {Type: "command", Cmd: "fail"}, {Type: "macro", Script: "zıpla"}, {Type: "warp"},
	} {
		if _, err := run(a); err == nil {
			t.Errorf("Run(%+v) succeeded, want error", a)
		}
	}
	if _, err := run(deck.Action{Type: "macro", Script: "tuş a\nkomut fail"}); err == nil || !strings.Contains(err.Error(), "2. satır") {
		t.Errorf("macro error should name the line: %v", err)
	}
	if _, err := run(deck.Action{Type: "page", Page: "x"}); err != nil {
		t.Error("page actions are handled by the phone and must succeed:", err)
	}
	ctx2, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := r.Run(ctx2, deck.Action{Type: "macro", Script: "bekle 5000"}); err == nil {
		t.Error("cancelled macro should stop")
	}
}

func TestCheck(t *testing.T) {
	good := []deck.Action{{Type: "hotkey"}, {Type: "hotkey", Keys: "ctrl+c"}, {Type: "media", Key: "mute"}, {Type: "macro"}, {Type: "text"}}
	for _, a := range good {
		if err := Check(a); err != nil {
			t.Errorf("Check(%+v) = %v", a, err)
		}
	}
	bad := []deck.Action{{Type: "hotkey", Keys: "ctrl+zz"}, {Type: "media", Key: "x"}, {Type: "macro", Script: "foo"}}
	for _, a := range bad {
		if Check(a) == nil {
			t.Errorf("Check(%+v) = nil, want error", a)
		}
	}
}
