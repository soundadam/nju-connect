//go:build !windows

package desktopui

import (
	"os"
	"os/exec"
	"syscall"
)

func configureChildCommand(_ *exec.Cmd) {}

func interruptOrTerminateProcess(p *os.Process) error {
	if p == nil {
		return nil
	}
	if err := p.Signal(syscall.SIGINT); err == nil {
		return nil
	}
	if err := p.Signal(syscall.SIGTERM); err == nil {
		return nil
	}
	return p.Kill()
}

func helperExecutableNames() []string {
	return []string{"nju-connect"}
}
