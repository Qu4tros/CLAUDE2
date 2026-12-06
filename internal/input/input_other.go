//go:build !windows && !linux && !darwin

package input

import (
	"errors"
	"os/exec"

	"streamdesk/internal/actions"
)

var errUnsupported = errors.New("bu işletim sistemi desteklenmiyor")

type native struct{}

func newNative() actions.Driver { return native{} }

func (native) Hotkey([]string) error          { return errUnsupported }
func (native) TypeText(string) error          { return errUnsupported }
func (native) Media(string) error             { return errUnsupported }
func (native) Open(string, string) error      { return errUnsupported }
func (native) Command(string) (string, error) { return "", errUnsupported }
func (native) Lock() error                    { return errUnsupported }
func detach(*exec.Cmd)                        {}
