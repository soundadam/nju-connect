//go:build windows

package desktopui

import (
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func configureChildCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
}

func interruptOrTerminateProcess(p *os.Process) error {
	if p == nil {
		return nil
	}
	return p.Kill()
}

func helperExecutableNames() []string {
	return []string{"nju-connect.exe", "nju-connect"}
}
