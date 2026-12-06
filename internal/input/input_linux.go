//go:build linux

package input

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"streamdesk/internal/actions"
)

type native struct{}

func newNative() actions.Driver { return native{} }

var errNoKeyTool = errors.New("tuş göndermek için xdotool (X11) ya da wtype (Wayland) kurun, örn. sudo apt install xdotool")

func has(tool string) bool {
	_, err := exec.LookPath(tool)
	return err == nil
}

var xKeys = map[string]string{
	"ctrl": "ctrl", "shift": "shift", "alt": "alt", "win": "super",
	"enter": "Return", "esc": "Escape", "tab": "Tab", "space": "space", "backspace": "BackSpace",
	"delete": "Delete", "insert": "Insert", "home": "Home", "end": "End", "pageup": "Prior", "pagedown": "Next",
	"up": "Up", "down": "Down", "left": "Left", "right": "Right",
	"printscreen": "Print", "pause": "Pause", "capslock": "Caps_Lock", "numlock": "Num_Lock",
	"scrolllock": "Scroll_Lock", "menu": "Menu",
	"minus": "minus", "equal": "equal", "plus": "plus", "comma": "comma", "period": "period", "slash": "slash",
	"backslash": "backslash", "semicolon": "semicolon", "quote": "apostrophe", "bracketleft": "bracketleft",
	"bracketright": "bracketright", "backquote": "grave",
	"nummul": "KP_Multiply", "numadd": "KP_Add", "numsub": "KP_Subtract", "numdec": "KP_Decimal", "numdiv": "KP_Divide",
	"playpause": "XF86AudioPlay", "next": "XF86AudioNext", "prev": "XF86AudioPrev", "stop": "XF86AudioStop",
	"volup": "XF86AudioRaiseVolume", "voldown": "XF86AudioLowerVolume", "mute": "XF86AudioMute",
}

// wtype names modifiers differently from xdotool.
var wtypeMods = map[string]string{"ctrl": "ctrl", "shift": "shift", "alt": "alt", "win": "logo"}

func xKey(k string) string {
	if v, ok := xKeys[k]; ok {
		return v
	}
	if len(k) == 4 && strings.HasPrefix(k, "num") {
		return "KP_" + k[3:]
	}
	if len(k) >= 2 && k[0] == 'f' && k[1] >= '0' && k[1] <= '9' {
		return "F" + k[1:]
	}
	return k
}

func (native) Hotkey(keys []string) error {
	if has("xdotool") && os.Getenv("DISPLAY") != "" {
		xs := make([]string, len(keys))
		for i, k := range keys {
			xs[i] = xKey(k)
		}
		return runQuiet("xdotool", "key", "--clearmodifiers", strings.Join(xs, "+"))
	}
	if has("wtype") {
		var args, release []string
		for _, k := range keys {
			if m, ok := wtypeMods[k]; ok {
				args = append(args, "-M", m)
				release = append([]string{"-m", m}, release...)
			} else {
				args = append(args, "-k", xKey(k))
			}
		}
		return runQuiet("wtype", append(args, release...)...)
	}
	return errNoKeyTool
}

func (native) TypeText(s string) error {
	if has("xdotool") && os.Getenv("DISPLAY") != "" {
		return runQuiet("xdotool", "type", "--clearmodifiers", "--delay", "4", "--", s)
	}
	if has("wtype") {
		return runQuiet("wtype", "--", s)
	}
	return errNoKeyTool
}

func (n native) Media(key string) error {
	player := map[string]string{"playpause": "play-pause", "next": "next", "prev": "previous", "stop": "stop"}
	if cmd, ok := player[key]; ok && has("playerctl") {
		if err := runQuiet("playerctl", cmd); err == nil {
			return nil
		}
	}
	if has("pactl") {
		switch key {
		case "volup":
			return runQuiet("pactl", "set-sink-volume", "@DEFAULT_SINK@", "+5%")
		case "voldown":
			return runQuiet("pactl", "set-sink-volume", "@DEFAULT_SINK@", "-5%")
		case "mute":
			return runQuiet("pactl", "set-sink-mute", "@DEFAULT_SINK@", "toggle")
		}
	}
	return n.Hotkey([]string{key})
}

func (native) Open(target, args string) error {
	target = expandHome(target)
	if args != "" {
		return startDetached(target, splitArgs(args)...)
	}
	if _, err := os.Stat(target); err == nil || looksLikeURL(target) {
		return startDetached("xdg-open", target)
	}
	if path, err := exec.LookPath(target); err == nil {
		return startDetached(path)
	}
	return errors.New("bulunamadı: " + target)
}

func (native) Command(cmd string) (string, error) {
	c := exec.Command("/bin/sh", "-c", cmd)
	detach(c)
	return runShell(c)
}

func (native) Lock() error {
	if err := runQuiet("loginctl", "lock-session"); err == nil {
		return nil
	}
	return runQuiet("xdg-screensaver", "lock")
}

func detach(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
