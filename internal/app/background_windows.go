//go:build windows && easyconnect

package app

import (
	"errors"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func configureBackgroundCommand(command *exec.Cmd, logFile, reader, readyWriter *os.File) (func(), error) {
	command.Stdin = reader
	command.Stdout = readyWriter
	command.Stderr = logFile
	command.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW,
	}
	return func() {}, nil
}

// BackgroundFiles adopts standard input as the private handoff pipe and
// standard output as the 1-byte readiness pipe on Windows, duplicating both
// non-inheritably and redirecting standard input to NUL and standard output
// to standard error (the private background log).
func BackgroundFiles() (handoff, ready *os.File, err error) {
	if !isWindowsPipe(os.Stdin) || !isWindowsPipe(os.Stdout) {
		return nil, nil, errors.New("background runtime: private handoff is unavailable")
	}
	currentProcess := windows.CurrentProcess()
	var handoffHandle, readyHandle windows.Handle
	if err := windows.DuplicateHandle(currentProcess, windows.Handle(os.Stdin.Fd()), currentProcess, &handoffHandle, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
		return nil, nil, errors.New("background runtime: private handoff is unavailable")
	}
	if err := windows.DuplicateHandle(currentProcess, windows.Handle(os.Stdout.Fd()), currentProcess, &readyHandle, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
		_ = windows.CloseHandle(handoffHandle)
		return nil, nil, errors.New("background runtime: private handoff is unavailable")
	}
	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		_ = windows.CloseHandle(handoffHandle)
		_ = windows.CloseHandle(readyHandle)
		return nil, nil, errors.New("background runtime: private handoff is unavailable")
	}

	handoff = os.NewFile(uintptr(handoffHandle), "nju-connect-background-handoff")
	ready = os.NewFile(uintptr(readyHandle), "nju-connect-background-ready")
	if handoff == nil || ready == nil {
		if handoff != nil {
			_ = handoff.Close()
		} else {
			_ = windows.CloseHandle(handoffHandle)
		}
		if ready != nil {
			_ = ready.Close()
		} else {
			_ = windows.CloseHandle(readyHandle)
		}
		_ = devNull.Close()
		return nil, nil, errors.New("background runtime: private handoff is unavailable")
	}

	oldStdin, oldStdout := os.Stdin, os.Stdout
	_ = windows.SetStdHandle(windows.STD_INPUT_HANDLE, windows.Handle(devNull.Fd()))
	os.Stdin = devNull
	if os.Stderr != nil {
		_ = windows.SetStdHandle(windows.STD_OUTPUT_HANDLE, windows.Handle(os.Stderr.Fd()))
		os.Stdout = os.Stderr
	} else {
		_ = windows.SetStdHandle(windows.STD_OUTPUT_HANDLE, windows.Handle(devNull.Fd()))
		os.Stdout = devNull
	}
	_ = oldStdin.Close()
	_ = oldStdout.Close()
	return handoff, ready, nil
}

func isWindowsPipe(file *os.File) bool {
	if file == nil {
		return false
	}
	fileType, err := windows.GetFileType(windows.Handle(file.Fd()))
	if err == nil && fileType == windows.FILE_TYPE_PIPE {
		return true
	}
	info, statErr := file.Stat()
	return statErr == nil && info.Mode()&os.ModeNamedPipe != 0
}
