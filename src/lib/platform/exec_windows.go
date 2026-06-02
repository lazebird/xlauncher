//go:build windows

package platform

import (
	"os/exec"
	"syscall"
)

func applyPlatformAttributes(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	// CREATE_NO_WINDOW prevents a console window from appearing for child
	// processes (which are console subsystem) when the parent is GUI subsystem.
	cmd.SysProcAttr.CreationFlags = syscall.CREATE_NEW_PROCESS_GROUP | 0x08000000
}
