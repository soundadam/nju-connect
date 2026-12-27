//go:build (linux || darwin) && easyconnect

package app

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

const (
	backgroundHandoffFD = 3
	backgroundReadyFD   = 4
)

func configureBackgroundCommand(command *exec.Cmd, logFile, reader, readyWriter *os.File) (func(), error) {
	devNull, err := os.Open(os.DevNull)
	if err != nil {
		return nil, errors.New("open background standard input")
	}
	command.Stdin = devNull
	command.Stdout = logFile
	command.Stderr = logFile
	command.ExtraFiles = []*os.File{reader, readyWriter}
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return func() { _ = devNull.Close() }, nil
}

// BackgroundFiles opens the handoff and readiness descriptors a detached
// runtime inherits. Run by hand, fds 3 and 4 may belong to the Go runtime
// itself, so they are adopted only when both are inherited pipes.
func BackgroundFiles() (handoff, ready *os.File, err error) {
	if !inheritedPipe(backgroundHandoffFD) || !inheritedPipe(backgroundReadyFD) {
		return nil, nil, errors.New("background runtime: private handoff is unavailable")
	}
	handoff = os.NewFile(backgroundHandoffFD, "nju-connect-background-handoff")
	ready = os.NewFile(backgroundReadyFD, "nju-connect-background-ready")
	if handoff == nil || ready == nil {
		if handoff != nil {
			_ = handoff.Close()
		}
		if ready != nil {
			_ = ready.Close()
		}
		return nil, nil, errors.New("background runtime: private handoff is unavailable")
	}
	return handoff, ready, nil
}

// inheritedPipe reports whether fd is an open pipe.
func inheritedPipe(fd int) bool {
	var status syscall.Stat_t
	return syscall.Fstat(fd, &status) == nil && status.Mode&syscall.S_IFMT == syscall.S_IFIFO
}
