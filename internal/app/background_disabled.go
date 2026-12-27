//go:build !easyconnect

package app

import (
	"context"
	"io"
	"os"

	"github.com/soundadam/nju-connect/internal/backend"
)

// BackgroundFiles reports that detached EasyConnect handoff is unavailable
// when EasyConnect is excluded from the build.
func BackgroundFiles() (*os.File, *os.File, error) {
	return nil, nil, backend.ErrEasyConnectDisabled
}

// RunBackground reports that detached EasyConnect runtime is disabled in this build.
func RunBackground(_ context.Context, _ Deps, _ io.ReadCloser, _ io.WriteCloser, _ ConnectEvents) error {
	return backend.ErrEasyConnectDisabled
}
