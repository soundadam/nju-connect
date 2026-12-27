//go:build !linux && !darwin && !windows && easyconnect

package app

import (
	"errors"
	"os"
	"os/exec"
)

func configureBackgroundCommand(*exec.Cmd, *os.File, *os.File, *os.File) (func(), error) {
	return nil, errors.New("background native runtime is not supported on this platform")
}

func BackgroundFiles() (*os.File, *os.File, error) {
	return nil, nil, errors.New("background runtime: private handoff is unavailable")
}
