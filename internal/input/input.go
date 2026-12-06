// Package input carries out actions on the local computer: key presses,
// typing, media keys, opening things and running commands.
package input

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"streamdesk/internal/actions"
)

// New returns the driver for this OS, or a logging-only driver when dryRun is set.
func New(dryRun bool, logf func(string, ...any)) actions.Driver {
	if dryRun {
		return &DryRun{Logf: logf}
	}
	return newNative()
}

// commandWait is how long Command waits before reporting a still-running command as started.
const commandWait = 4 * time.Second

// expandHome replaces a leading ~ with the user's home folder.
func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[1:])
		}
	}
	return p
}

// looksLikeURL reports whether s has a scheme such as https: or ms-settings:.
func looksLikeURL(s string) bool {
	i := strings.Index(s, ":")
	if i < 2 { // "C:\..." has the colon at index 1
		return false
	}
	for _, r := range s[:i] {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.') {
			return false
		}
	}
	return true
}

// splitArgs splits a command line on spaces, honoring double quotes.
func splitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	inQ, has := false, false
	for _, r := range s {
		switch {
		case r == '"':
			inQ, has = !inQ, true
		case (r == ' ' || r == '\t') && !inQ:
			if has {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(r)
			has = true
		}
	}
	if has {
		out = append(out, cur.String())
	}
	return out
}

// startDetached starts a program without waiting for it.
func startDetached(name string, args ...string) error {
	c := exec.Command(name, args...)
	detach(c)
	if err := c.Start(); err != nil {
		return err
	}
	go func() { _ = c.Wait() }()
	return nil
}

// runQuiet runs a short helper program and reports its output on failure.
func runQuiet(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("%s: %s", name, tail(msg, 200))
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// decodeOutput turns command output into UTF-8; Windows overrides it for OEM code pages.
var decodeOutput = func(b []byte) string { return string(b) }

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.buf.Len() < 16<<10 {
		b.buf.Write(p)
	}
	return len(p), nil
}

func (b *lockedBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.buf.Bytes()...)
}

// runShell starts c and waits up to commandWait. A command that is still
// running then keeps going in the background.
func runShell(c *exec.Cmd) (string, error) {
	var out lockedBuffer
	c.Stdout, c.Stderr = &out, &out
	if err := c.Start(); err != nil {
		return "", fmt.Errorf("komut başlatılamadı: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case err := <-done:
		msg := tail(strings.TrimSpace(decodeOutput(out.Bytes())), 300)
		if err != nil {
			if msg != "" {
				return "", fmt.Errorf("komut hata verdi: %s", msg)
			}
			return "", fmt.Errorf("komut hata verdi: %w", err)
		}
		return msg, nil
	case <-time.After(commandWait):
		return "Komut arka planda çalışıyor", nil
	}
}

// tail keeps the last n bytes of s on a rune boundary.
func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[len(s)-n:]
	for len(s) > 0 && !utf8.RuneStart(s[0]) {
		s = s[1:]
	}
	return "…" + s
}

// DryRun records actions instead of performing them (for tests and -dry-run).
type DryRun struct {
	Logf  func(string, ...any)
	mu    sync.Mutex
	calls []string
}

func (d *DryRun) rec(s string) error {
	d.mu.Lock()
	d.calls = append(d.calls, s)
	d.mu.Unlock()
	if d.Logf != nil {
		d.Logf("[deneme] %s", s)
	}
	return nil
}

// Calls returns everything recorded so far.
func (d *DryRun) Calls() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.calls...)
}

func (d *DryRun) Hotkey(keys []string) error { return d.rec("tuş " + strings.Join(keys, "+")) }
func (d *DryRun) TypeText(t string) error    { return d.rec("yaz " + t) }
func (d *DryRun) Media(k string) error       { return d.rec("medya " + k) }
func (d *DryRun) Open(t, a string) error     { return d.rec(strings.TrimSpace("aç " + t + " " + a)) }
func (d *DryRun) Lock() error                { return d.rec("kilitle") }
func (d *DryRun) Command(c string) (string, error) {
	return "", d.rec("komut " + c)
}
