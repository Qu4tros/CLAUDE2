//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// prepareConsole names the console window and turns off QuickEdit: with it
// on, a click in the window starts a text selection that blocks every
// console write, which would freeze button presses until Esc is pressed.
func prepareConsole() {
	k := syscall.NewLazyDLL("kernel32.dll")
	if title, err := syscall.UTF16PtrFromString("StreamDesk"); err == nil {
		k.NewProc("SetConsoleTitleW").Call(uintptr(unsafe.Pointer(title)))
	}
	h, err := syscall.GetStdHandle(syscall.STD_INPUT_HANDLE)
	if err != nil {
		return
	}
	var mode uint32
	if r, _, _ := k.NewProc("GetConsoleMode").Call(uintptr(h), uintptr(unsafe.Pointer(&mode))); r == 0 {
		return
	}
	const quickEdit, extendedFlags = 0x0040, 0x0080
	k.NewProc("SetConsoleMode").Call(uintptr(h), uintptr(mode&^quickEdit|extendedFlags))
}
