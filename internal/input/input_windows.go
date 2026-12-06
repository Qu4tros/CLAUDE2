//go:build windows

package input

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"streamdesk/internal/actions"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procSendInput           = user32.NewProc("SendInput")
	procMapVirtualKeyW      = user32.NewProc("MapVirtualKeyW")
	procVkKeyScanW          = user32.NewProc("VkKeyScanW")
	procLockWorkStation     = user32.NewProc("LockWorkStation")
	procShellExecuteW       = shell32.NewProc("ShellExecuteW")
	procCoInitializeEx      = ole32.NewProc("CoInitializeEx")
	procCoUninitialize      = ole32.NewProc("CoUninitialize")
	procMultiByteToWideChar = kernel32.NewProc("MultiByteToWideChar")
)

const (
	inputKeyboard     = 1
	keyeventfExtended = 0x0001
	keyeventfKeyUp    = 0x0002
	keyeventfUnicode  = 0x0004
	mapvkVkToVscEx    = 4
	vkShift           = 0x10
	vkReturn          = 0x0D
	vkTab             = 0x09
	createNoWindow    = 0x08000000
)

type keybdInput struct {
	Vk        uint16
	Scan      uint16
	Flags     uint32
	Time      uint32
	ExtraInfo uintptr
}

// winInput mirrors the Win32 INPUT struct. The padding makes it as large as
// the union's biggest member (MOUSEINPUT): 40 bytes on 64-bit, 28 on 32-bit.
type winInput struct {
	Type uint32
	Ki   keybdInput
	_    [8]byte
}

var vkCodes = map[string]uint16{
	"ctrl": 0x11, "shift": 0x10, "alt": 0x12, "win": 0x5B,
	"enter": 0x0D, "esc": 0x1B, "tab": 0x09, "space": 0x20, "backspace": 0x08,
	"delete": 0x2E, "insert": 0x2D, "home": 0x24, "end": 0x23, "pageup": 0x21, "pagedown": 0x22,
	"up": 0x26, "down": 0x28, "left": 0x25, "right": 0x27,
	"printscreen": 0x2C, "pause": 0x13, "capslock": 0x14, "numlock": 0x90, "scrolllock": 0x91, "menu": 0x5D,
	"minus": 0xBD, "equal": 0xBB, "comma": 0xBC, "period": 0xBE, "slash": 0xBF, "backslash": 0xDC,
	"semicolon": 0xBA, "quote": 0xDE, "bracketleft": 0xDB, "bracketright": 0xDD, "backquote": 0xC0,
	"nummul": 0x6A, "numadd": 0x6B, "numsub": 0x6D, "numdec": 0x6E, "numdiv": 0x6F,
	"playpause": 0xB3, "next": 0xB0, "prev": 0xB1, "stop": 0xB2, "volup": 0xAF, "voldown": 0xAE, "mute": 0xAD,
}

// Keys whose scan code carries the E0 prefix.
var extendedVK = map[uint16]bool{
	0x21: true, 0x22: true, 0x23: true, 0x24: true, 0x25: true, 0x26: true, 0x27: true, 0x28: true,
	0x2C: true, 0x2D: true, 0x2E: true, 0x5B: true, 0x5C: true, 0x5D: true, 0x6F: true, 0x90: true,
	0xA3: true, 0xA5: true, 0xAD: true, 0xAE: true, 0xAF: true, 0xB0: true, 0xB1: true, 0xB2: true, 0xB3: true,
}

type native struct{}

func newNative() actions.Driver { return native{} }

func keyInput(vk uint16, up bool) winInput {
	sc, _, _ := procMapVirtualKeyW.Call(uintptr(vk), mapvkVkToVscEx)
	var flags uint32
	if extendedVK[vk] || sc&0xFF00 == 0xE000 {
		flags |= keyeventfExtended
	}
	if up {
		flags |= keyeventfKeyUp
	}
	return winInput{Type: inputKeyboard, Ki: keybdInput{Vk: vk, Scan: uint16(sc & 0xFF), Flags: flags}}
}

func unicodeInput(unit uint16, up bool) winInput {
	flags := uint32(keyeventfUnicode)
	if up {
		flags |= keyeventfKeyUp
	}
	return winInput{Type: inputKeyboard, Ki: keybdInput{Scan: unit, Flags: flags}}
}

func sendInputs(in []winInput) error {
	if len(in) == 0 {
		return nil
	}
	n, _, err := procSendInput.Call(uintptr(len(in)), uintptr(unsafe.Pointer(&in[0])), unsafe.Sizeof(in[0]))
	if int(n) != len(in) {
		return fmt.Errorf("tuşlar gönderilemedi; yönetici olarak çalışan bir pencere girdiyi engelliyor olabilir (StreamDesk'i de yönetici olarak açmayı deneyin): %v", err)
	}
	return nil
}

// vkFor maps a canonical key to a virtual-key code; shift reports that the
// current keyboard layout needs Shift for that character.
func vkFor(k string) (vk uint16, shift bool, err error) {
	if v, ok := vkCodes[k]; ok {
		return v, false, nil
	}
	switch {
	case len(k) == 1 && k[0] >= 'a' && k[0] <= 'z':
		return uint16(k[0]-'a') + 0x41, false, nil
	case len(k) == 1 && k[0] >= '0' && k[0] <= '9':
		return uint16(k[0]-'0') + 0x30, false, nil
	case len(k) == 4 && strings.HasPrefix(k, "num") && k[3] >= '0' && k[3] <= '9':
		return 0x60 + uint16(k[3]-'0'), false, nil
	case len(k) >= 2 && k[0] == 'f':
		if n, e := strconv.Atoi(k[1:]); e == nil && n >= 1 && n <= 24 {
			return 0x6F + uint16(n), false, nil
		}
	}
	if k == "plus" {
		k = "+"
	}
	if r, size := utf8.DecodeRuneInString(k); size == len(k) && r <= 0xFFFF {
		res, _, _ := procVkKeyScanW.Call(uintptr(r))
		if int16(res) == -1 {
			return 0, false, fmt.Errorf("%q tuşu bu klavye düzeninde yok", k)
		}
		return uint16(res & 0xFF), res&0x100 != 0, nil
	}
	return 0, false, fmt.Errorf("bilinmeyen tuş: %q", k)
}

func (native) Hotkey(keys []string) error {
	vks := make([]uint16, 0, len(keys)+1)
	needShift, hasShift := false, false
	for _, k := range keys {
		vk, sh, err := vkFor(k)
		if err != nil {
			return err
		}
		needShift = needShift || sh
		hasShift = hasShift || vk == vkShift
		vks = append(vks, vk)
	}
	if needShift && !hasShift {
		vks = append([]uint16{vkShift}, vks...)
	}
	down := make([]winInput, 0, len(vks))
	up := make([]winInput, 0, len(vks))
	for i := range vks {
		down = append(down, keyInput(vks[i], false))
		up = append(up, keyInput(vks[len(vks)-1-i], true))
	}
	if err := sendInputs(down); err != nil {
		return err
	}
	// Hold briefly: apps that poll key state (games, OBS hotkeys) miss instant taps.
	time.Sleep(40 * time.Millisecond)
	return sendInputs(up)
}

func (native) TypeText(s string) error {
	in := make([]winInput, 0, 128)
	flush := func() error {
		err := sendInputs(in)
		in = in[:0]
		time.Sleep(5 * time.Millisecond)
		return err
	}
	for _, r := range s {
		switch r {
		case '\r':
			continue
		case '\n':
			in = append(in, keyInput(vkReturn, false), keyInput(vkReturn, true))
		case '\t':
			in = append(in, keyInput(vkTab, false), keyInput(vkTab, true))
		default:
			for _, u := range utf16.Encode([]rune{r}) {
				in = append(in, unicodeInput(u, false), unicodeInput(u, true))
			}
		}
		if len(in) >= 96 {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	return sendInputs(in)
}

func (n native) Media(key string) error { return n.Hotkey([]string{key}) }

var envRe = regexp.MustCompile(`%([A-Za-z0-9_()]+)%`)

// expandEnv expands %VAR% references that are set.
func expandEnv(s string) string {
	return envRe.ReplaceAllStringFunc(s, func(m string) string {
		if v, ok := os.LookupEnv(m[1 : len(m)-1]); ok {
			return v
		}
		return m
	})
}

func (native) Open(target, args string) error {
	target = expandEnv(expandHome(target))
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// ShellExecute may hand work to shell extensions, which need COM.
	if hr, _, _ := procCoInitializeEx.Call(0, 0x2|0x4); hr == 0 || hr == 1 {
		defer procCoUninitialize.Call()
	}
	verb, _ := syscall.UTF16PtrFromString("open")
	file, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	var params *uint16
	if args != "" {
		if params, err = syscall.UTF16PtrFromString(expandEnv(args)); err != nil {
			return err
		}
	}
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)),
		uintptr(unsafe.Pointer(params)), 0, 1 /* SW_SHOWNORMAL */)
	switch {
	case r > 32:
		return nil
	case r == 2:
		return fmt.Errorf("bulunamadı: %s", target)
	case r == 3:
		return fmt.Errorf("klasör yolu bulunamadı: %s", target)
	case r == 5:
		return fmt.Errorf("erişim reddedildi: %s", target)
	case r == 31:
		return fmt.Errorf("bu dosya türünü açacak bir uygulama yok: %s", target)
	}
	return fmt.Errorf("açılamadı (kod %d): %s", r, target)
}

func (native) Command(cmd string) (string, error) {
	c := exec.Command("cmd.exe")
	// /S strips the outer quotes so the command is passed through untouched.
	c.SysProcAttr = &syscall.SysProcAttr{
		CmdLine:       `cmd.exe /S /C "` + cmd + `"`,
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
	return runShell(c)
}

func (native) Lock() error {
	if r, _, err := procLockWorkStation.Call(); r == 0 {
		return fmt.Errorf("ekran kilitlenemedi: %v", err)
	}
	return nil
}

func detach(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

func init() {
	// cmd.exe prints in the console's OEM code page (CP857 on Turkish Windows).
	decodeOutput = func(b []byte) string {
		if utf8.Valid(b) || len(b) == 0 {
			return string(b)
		}
		n, _, _ := procMultiByteToWideChar.Call(1 /* CP_OEMCP */, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0, 0)
		if n == 0 {
			return string(b)
		}
		w := make([]uint16, n)
		procMultiByteToWideChar.Call(1, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&w[0])), n)
		return string(utf16.Decode(w))
	}
}
