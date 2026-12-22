//go:build windows

package deps

import (
	"os/exec"
	"syscall"
)

// CREATE_NO_WINDOW prevents Windows from allocating a console for a console
// subsystem child process spawned by this GUI-subsystem executable.
const createNoWindow = 0x08000000

// HideConsole makes cmd run without opening a console window on Windows.
func HideConsole(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
