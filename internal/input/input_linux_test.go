//go:build linux

package input

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeTool puts a script named tool on PATH that records its arguments.
func fakeTool(t *testing.T, dir, tool string) string {
	t.Helper()
	log := filepath.Join(dir, tool+".log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + log + "\n"
	if err := os.WriteFile(filepath.Join(dir, tool), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return log
}

func TestLinuxDriverUsesXdotool(t *testing.T) {
	dir := t.TempDir()
	log := fakeTool(t, dir, "xdotool")
	t.Setenv("PATH", dir)
	t.Setenv("DISPLAY", ":0")
	d := native{}
	if err := d.Hotkey([]string{"ctrl", "shift", "pageup"}); err != nil {
		t.Fatal(err)
	}
	if err := d.TypeText("Merhaba dünya"); err != nil {
		t.Fatal(err)
	}
	if err := d.Media("next"); err != nil { // no playerctl on PATH: falls back to the media key
		t.Fatal(err)
	}
	if err := d.Hotkey([]string{"win", "f5", "num3"}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(log)
	want := "key --clearmodifiers ctrl+shift+Prior\n" +
		"type --clearmodifiers --delay 4 -- Merhaba dünya\n" +
		"key --clearmodifiers XF86AudioNext\n" +
		"key --clearmodifiers super+F5+KP_3\n"
	if string(got) != want {
		t.Fatalf("xdotool calls:\n%s\nwant:\n%s", got, want)
	}
}

func TestLinuxDriverWithoutTools(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if err := (native{}).Hotkey([]string{"a"}); err == nil || !strings.Contains(err.Error(), "xdotool") {
		t.Fatalf("want a helpful error, got %v", err)
	}
}

func TestLinuxCommand(t *testing.T) {
	out, err := native{}.Command("echo merhaba")
	if err != nil || out != "merhaba" {
		t.Fatalf("Command: %q %v", out, err)
	}
	if _, err := (native{}).Command("echo kötü >&2; exit 3"); err == nil || !strings.Contains(err.Error(), "kötü") {
		t.Fatalf("want stderr in error, got %v", err)
	}
}

func TestHelpers(t *testing.T) {
	if got := splitArgs(`-a "iki kelime" c`); strings.Join(got, "|") != "-a|iki kelime|c" {
		t.Errorf("splitArgs: %q", got)
	}
	for s, want := range map[string]bool{"https://x": true, "ms-settings:": true, `C:\x`: false, "notepad": false, "~/a": false} {
		if looksLikeURL(s) != want {
			t.Errorf("looksLikeURL(%q) != %v", s, want)
		}
	}
	if h, _ := os.UserHomeDir(); expandHome("~/x") != filepath.Join(h, "x") {
		t.Error("expandHome")
	}
}
