//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps a child process (ffmpeg) from opening a console window when
// ee14play itself was started without a console, e.g. from Explorer.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
