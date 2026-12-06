//go:build windows

package input

import (
	"testing"
	"unsafe"
)

func TestInputStructSize(t *testing.T) {
	want := uintptr(40)
	if unsafe.Sizeof(uintptr(0)) == 4 {
		want = 28
	}
	if got := unsafe.Sizeof(winInput{}); got != want {
		t.Fatalf("sizeof(INPUT) = %d, want %d", got, want)
	}
}

func TestVirtualKeys(t *testing.T) {
	cases := map[string]uint16{"a": 0x41, "z": 0x5A, "0": 0x30, "f1": 0x70, "f24": 0x87, "num5": 0x65,
		"ctrl": 0x11, "win": 0x5B, "playpause": 0xB3, "enter": 0x0D}
	for k, want := range cases {
		got, _, err := vkFor(k)
		if err != nil || got != want {
			t.Errorf("vkFor(%q) = %#x, %v; want %#x", k, got, err, want)
		}
	}
	if _, _, err := vkFor("nope"); err == nil {
		t.Error("unknown key accepted")
	}
	in := keyInput(0x25, true) // left arrow, key up
	if in.Ki.Flags&keyeventfExtended == 0 || in.Ki.Flags&keyeventfKeyUp == 0 {
		t.Errorf("arrow key flags %#x", in.Ki.Flags)
	}
}

func TestExpandEnv(t *testing.T) {
	t.Setenv("SD_TEST", `C:\x`)
	if got := expandEnv(`%SD_TEST%\y %NOPE_SD%`); got != `C:\x\y %NOPE_SD%` {
		t.Errorf("expandEnv: %q", got)
	}
}
