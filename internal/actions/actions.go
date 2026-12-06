// Package actions turns deck actions into calls on an OS input driver.
package actions

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"streamdesk/internal/deck"
)

// Driver performs actions on the computer. Each OS has its own implementation.
type Driver interface {
	Hotkey(keys []string) error
	TypeText(text string) error
	Media(key string) error
	Open(target, args string) error
	// Command runs a shell command and returns a short status or output.
	Command(cmd string) (string, error)
	Lock() error
}

// Runner executes actions one at a time so key presses never interleave.
type Runner struct {
	drv Driver
	mu  sync.Mutex
}

// NewRunner returns a Runner that uses drv.
func NewRunner(drv Driver) *Runner { return &Runner{drv: drv} }

// Check validates an action's syntax without running it.
func Check(a deck.Action) error {
	switch a.Type {
	case "hotkey":
		if strings.TrimSpace(a.Keys) == "" {
			return nil // incomplete buttons may be saved; pressing reports it
		}
		_, err := ParseHotkey(a.Keys)
		return err
	case "media":
		if a.Key != "" && !MediaKeys[a.Key] {
			return fmt.Errorf("bilinmeyen medya tuşu: %q", a.Key)
		}
	case "macro":
		if strings.TrimSpace(a.Script) == "" {
			return nil
		}
		_, err := ParseMacro(a.Script)
		return err
	}
	return nil
}

// Run performs a and returns an optional message for the user.
func (r *Runner) Run(ctx context.Context, a deck.Action) (string, error) {
	switch a.Type {
	case "", "none", "page":
		return "", nil
	case "hotkey":
		keys, err := ParseHotkey(a.Keys)
		if err != nil {
			return "", err
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		return "", r.drv.Hotkey(keys)
	case "media":
		if !MediaKeys[a.Key] {
			return "", fmt.Errorf("bilinmeyen medya tuşu: %q", a.Key)
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		return "", r.drv.Media(a.Key)
	case "text":
		if a.Text == "" && !a.Enter {
			return "", errors.New("yazılacak metin boş")
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		if a.Text != "" {
			if err := r.drv.TypeText(a.Text); err != nil {
				return "", err
			}
		}
		if a.Enter {
			return "", r.drv.Hotkey([]string{"enter"})
		}
		return "", nil
	case "open":
		t := strings.TrimSpace(a.Target)
		if t == "" {
			return "", errors.New("açılacak hedef boş")
		}
		return "", r.drv.Open(t, strings.TrimSpace(a.Args))
	case "command":
		c := strings.TrimSpace(a.Cmd)
		if c == "" {
			return "", errors.New("komut boş")
		}
		return r.drv.Command(c)
	case "lock":
		return "", r.drv.Lock()
	case "macro":
		steps, err := ParseMacro(a.Script)
		if err != nil {
			return "", err
		}
		for _, st := range steps {
			if st.Wait > 0 {
				select {
				case <-time.After(st.Wait):
				case <-ctx.Done():
					return "", errors.New("makro zaman aşımına uğradı")
				}
				continue
			}
			if _, err := r.Run(ctx, st.Action); err != nil {
				return "", fmt.Errorf("%d. satır: %w", st.Line, err)
			}
		}
		return "", nil
	}
	return "", fmt.Errorf("bilinmeyen eylem türü: %q", a.Type)
}

// Step is one line of a macro: either a wait or an action.
type Step struct {
	Line   int
	Wait   time.Duration
	Action deck.Action
}

const maxMacroSteps = 200

// ParseMacro parses one command per line. Turkish and English keywords work:
//
//	tuş ctrl+c | yaz Merhaba | bekle 200 | aç notepad | medya next | komut dir | kilitle
func ParseMacro(script string) ([]Step, error) {
	var steps []Step
	lines := strings.Split(strings.ReplaceAll(script, "\r\n", "\n"), "\n")
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		n := i + 1
		word, arg, _ := strings.Cut(line, " ")
		arg = strings.TrimSpace(arg)
		st := Step{Line: n}
		need := func() error {
			if arg == "" {
				return fmt.Errorf("%d. satır: %q komutundan sonra bir değer yazın", n, word)
			}
			return nil
		}
		switch strings.ToLower(word) {
		case "tuş", "tus", "key", "hotkey", "kısayol":
			if err := need(); err != nil {
				return nil, err
			}
			if _, err := ParseHotkey(arg); err != nil {
				return nil, fmt.Errorf("%d. satır: %w", n, err)
			}
			st.Action = deck.Action{Type: "hotkey", Keys: arg}
		case "yaz", "type", "text", "metin":
			// Keep inner spacing exactly as written after the keyword.
			text := strings.TrimLeft(raw, " \t")
			text = strings.TrimRight(text[len(word):], "\r")
			text = strings.TrimPrefix(text, " ")
			if text == "" {
				return nil, need()
			}
			st.Action = deck.Action{Type: "text", Text: text}
		case "bekle", "wait", "sleep", "delay":
			ms, err := strconv.Atoi(strings.TrimSuffix(arg, "ms"))
			if err != nil || ms < 0 || ms > 60000 {
				return nil, fmt.Errorf("%d. satır: bekleme 0-60000 ms arasında bir sayı olmalı", n)
			}
			st.Wait = time.Duration(ms) * time.Millisecond
			if ms == 0 {
				continue
			}
		case "aç", "ac", "open", "başlat":
			if err := need(); err != nil {
				return nil, err
			}
			st.Action = deck.Action{Type: "open", Target: arg}
		case "medya", "media":
			if !MediaKeys[strings.ToLower(arg)] {
				return nil, fmt.Errorf("%d. satır: medya tuşu şunlardan biri olmalı: playpause, next, prev, stop, volup, voldown, mute", n)
			}
			st.Action = deck.Action{Type: "media", Key: strings.ToLower(arg)}
		case "komut", "run", "cmd", "command":
			if err := need(); err != nil {
				return nil, err
			}
			st.Action = deck.Action{Type: "command", Cmd: arg}
		case "kilitle", "lock":
			st.Action = deck.Action{Type: "lock"}
		default:
			return nil, fmt.Errorf("%d. satır: bilinmeyen komut %q (tuş, yaz, bekle, aç, medya, komut, kilitle)", n, word)
		}
		steps = append(steps, st)
		if len(steps) > maxMacroSteps {
			return nil, fmt.Errorf("makro en fazla %d adım olabilir", maxMacroSteps)
		}
	}
	if len(steps) == 0 {
		return nil, errors.New("makro boş")
	}
	return steps, nil
}
