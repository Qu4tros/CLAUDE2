//go:build darwin

package input

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unicode/utf8"

	"streamdesk/internal/actions"
)

type native struct{}

func newNative() actions.Driver { return native{} }

var macKeyCodes = map[string]int{
	"enter": 36, "tab": 48, "space": 49, "backspace": 51, "esc": 53, "delete": 117,
	"home": 115, "end": 119, "pageup": 116, "pagedown": 121,
	"left": 123, "right": 124, "down": 125, "up": 126, "capslock": 57,
	"f1": 122, "f2": 120, "f3": 99, "f4": 118, "f5": 96, "f6": 97, "f7": 98, "f8": 100, "f9": 101, "f10": 109,
	"f11": 103, "f12": 111, "f13": 105, "f14": 107, "f15": 113, "f16": 106, "f17": 64, "f18": 79, "f19": 80, "f20": 90,
	"num0": 82, "num1": 83, "num2": 84, "num3": 85, "num4": 86, "num5": 87, "num6": 88, "num7": 89, "num8": 91, "num9": 92,
	"nummul": 67, "numadd": 69, "numsub": 78, "numdec": 65, "numdiv": 75,
	"minus": 27, "equal": 24, "comma": 43, "period": 47, "slash": 44, "backslash": 42,
	"semicolon": 41, "quote": 39, "bracketleft": 33, "bracketright": 30, "backquote": 50,
}

var macMods = map[string]string{"ctrl": "control down", "shift": "shift down", "alt": "option down", "win": "command down"}

// asQuote returns s as an AppleScript string literal.
func asQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func osascript(lang, script string) error {
	return runQuiet("osascript", "-l", lang, "-e", script)
}

func (n native) Hotkey(keys []string) error {
	var mods, main []string
	for _, k := range keys {
		if m, ok := macMods[k]; ok {
			mods = append(mods, m)
		} else {
			main = append(main, k)
		}
	}
	if len(main) != 1 {
		return errors.New("macOS'ta kısayol tam olarak bir ana tuş içermeli")
	}
	k := main[0]
	if actions.MediaKeys[k] {
		return n.Media(k)
	}
	using := ""
	if len(mods) > 0 {
		using = " using {" + strings.Join(mods, ", ") + "}"
	}
	var stmt string
	switch code, ok := macKeyCodes[k]; {
	case ok:
		stmt = fmt.Sprintf("key code %d%s", code, using)
	case k == "plus":
		stmt = `keystroke "+"` + using
	case utf8.RuneCountInString(k) == 1:
		stmt = "keystroke " + asQuote(k) + using
	default:
		return fmt.Errorf("bu tuş macOS'ta desteklenmiyor: %s", k)
	}
	return osascript("AppleScript", `tell application "System Events" to `+stmt)
}

func (native) TypeText(s string) error {
	var b strings.Builder
	b.WriteString("tell application \"System Events\"\n")
	for i, line := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		if i > 0 {
			b.WriteString("key code 36\n")
		}
		if line != "" {
			b.WriteString("keystroke " + asQuote(line) + "\n")
		}
	}
	b.WriteString("end tell")
	return osascript("AppleScript", b.String())
}

// Media keys are system-defined events; JXA can post them through Cocoa.
const jxaMediaKey = `ObjC.import("Cocoa");
[0xa, 0xb].forEach(function (s) {
  var e = $.NSEvent.otherEventWithTypeLocationModifierFlagsTimestampWindowNumberContextSubtypeData1Data2(
    14, $.NSMakePoint(0, 0), s << 8, 0, 0, null, 8, (%d << 16) | (s << 8), -1);
  $.CGEventPost(0, e.CGEvent);
});`

func (native) Media(key string) error {
	switch key {
	case "volup":
		return osascript("AppleScript", "set volume output volume ((output volume of (get volume settings)) + 6)")
	case "voldown":
		return osascript("AppleScript", "set volume output volume ((output volume of (get volume settings)) - 6)")
	case "mute":
		return osascript("AppleScript", "set volume output muted (not (output muted of (get volume settings)))")
	}
	code := map[string]int{"playpause": 16, "stop": 16, "next": 17, "prev": 18}[key]
	return osascript("JavaScript", fmt.Sprintf(jxaMediaKey, code))
}

func (native) Open(target, args string) error {
	target = expandHome(target)
	var a []string
	if _, err := os.Stat(target); err == nil || looksLikeURL(target) {
		a = []string{target}
	} else {
		a = []string{"-a", target}
	}
	if args != "" {
		a = append(a, "--args")
		a = append(a, splitArgs(args)...)
	}
	return runQuiet("open", a...)
}

func (native) Command(cmd string) (string, error) {
	c := exec.Command("/bin/sh", "-c", cmd)
	detach(c)
	return runShell(c)
}

func (native) Lock() error {
	return osascript("AppleScript", `tell application "System Events" to keystroke "q" using {control down, command down}`)
}

func detach(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
