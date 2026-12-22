//go:build !windows

package deps

import "os/exec"

// HideConsole is a no-op on non-Windows platforms.
func HideConsole(*exec.Cmd) {}
