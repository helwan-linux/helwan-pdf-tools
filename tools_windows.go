//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// hideWindow stops console windows from flashing when the GUI starts helpers.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}
