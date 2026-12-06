package actions

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Modifiers in the order they are pressed.
var modifierOrder = []string{"ctrl", "shift", "alt", "win"}

// IsModifier reports whether k is a canonical modifier name.
func IsModifier(k string) bool {
	for _, m := range modifierOrder {
		if k == m {
			return true
		}
	}
	return false
}

// MediaKeys are the canonical media key names.
var MediaKeys = map[string]bool{
	"playpause": true, "next": true, "prev": true, "stop": true,
	"volup": true, "voldown": true, "mute": true,
}

var namedKeys = map[string]bool{
	"enter": true, "esc": true, "tab": true, "space": true, "backspace": true,
	"delete": true, "insert": true, "home": true, "end": true, "pageup": true, "pagedown": true,
	"up": true, "down": true, "left": true, "right": true,
	"printscreen": true, "pause": true, "capslock": true, "numlock": true, "scrolllock": true, "menu": true,
	"minus": true, "equal": true, "plus": true, "comma": true, "period": true, "slash": true,
	"backslash": true, "semicolon": true, "quote": true, "bracketleft": true, "bracketright": true, "backquote": true,
	"nummul": true, "numadd": true, "numsub": true, "numdec": true, "numdiv": true,
}

var keyAliases = map[string]string{
	"control": "ctrl", "ctl": "ctrl", "strg": "ctrl",
	"option": "alt", "opt": "alt",
	"cmd": "win", "command": "win", "meta": "win", "super": "win", "windows": "win", "os": "win", "⌘": "win",
	"return": "enter", "escape": "esc", "del": "delete", "ins": "insert",
	"pgup": "pageup", "pgdn": "pagedown", "pgdown": "pagedown",
	"arrowup": "up", "arrowdown": "down", "arrowleft": "left", "arrowright": "right",
	"prtsc": "printscreen", "prtscr": "printscreen", "print": "printscreen", "printscr": "printscreen",
	"spacebar": "space", "bksp": "backspace", "apps": "menu", "contextmenu": "menu",
	"-": "minus", "=": "equal", ",": "comma", ".": "period", "/": "slash", "\\": "backslash",
	";": "semicolon", "'": "quote", "[": "bracketleft", "]": "bracketright", "`": "backquote",
	"grave": "backquote", "dot": "period",
	"play": "playpause", "mediaplaypause": "playpause", "medianext": "next", "nexttrack": "next",
	"previous": "prev", "prevtrack": "prev", "mediaprev": "prev", "mediastop": "stop",
	"volumeup": "volup", "volumedown": "voldown", "volumemute": "mute",
	"multiply": "nummul", "add": "numadd", "subtract": "numsub", "decimal": "numdec", "divide": "numdiv",
}

// CanonicalKey normalizes one key name, or returns an error if it is unknown.
func CanonicalKey(k string) (string, error) {
	k = strings.ToLower(strings.TrimSpace(k))
	if a, ok := keyAliases[k]; ok {
		k = a
	}
	switch {
	case k == "":
		return "", errors.New("boş tuş adı")
	case IsModifier(k), namedKeys[k], MediaKeys[k]:
		return k, nil
	case len(k) == 4 && strings.HasPrefix(k, "num") && k[3] >= '0' && k[3] <= '9':
		return k, nil
	case len(k) >= 2 && k[0] == 'f':
		if n, err := strconv.Atoi(k[1:]); err == nil && n >= 1 && n <= 24 {
			return k, nil
		}
	case utf8.RuneCountInString(k) == 1:
		return k, nil // a single character: letters, digits or keyboard-layout characters like "ş"
	}
	return "", fmt.Errorf("bilinmeyen tuş: %q", k)
}

// ParseHotkey turns "Ctrl + Shift + M" into [ctrl shift m]: modifiers first,
// in a fixed order, then the other keys in the order given.
func ParseHotkey(s string) ([]string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, errors.New("tuş belirtilmedi")
	}
	if s == "+" {
		s = "plus"
	}
	s = strings.ReplaceAll(s, "++", "+plus")
	var mods, rest []string
	seen := map[string]bool{}
	for _, part := range strings.Split(s, "+") {
		k, err := CanonicalKey(part)
		if err != nil {
			return nil, err
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		if IsModifier(k) {
			mods = append(mods, k)
		} else {
			rest = append(rest, k)
		}
	}
	var keys []string
	for _, m := range modifierOrder {
		for _, k := range mods {
			if k == m {
				keys = append(keys, k)
			}
		}
	}
	keys = append(keys, rest...)
	if len(keys) > 6 {
		return nil, errors.New("en fazla 6 tuş birlikte basılabilir")
	}
	return keys, nil
}
