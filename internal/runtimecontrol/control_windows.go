//go:build windows

package runtimecontrol

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Server serves the authenticated loopback control channel for one running
// runtime on Windows.
type Server struct {
	inner *loopbackServer
}

// Path returns the owner-only control metadata path (keeping the .sock
// extension expected by status-path checks) for configuration root.
func Path(root string) string {
	cleaned := filepath.Clean(root)
	if abs, err := filepath.Abs(cleaned); err == nil {
		cleaned = abs
	}
	digest := sha256.Sum256([]byte(cleaned))
	directory := filepath.Join(os.TempDir(), "nju-connect-runtime-"+windowsUserKey())
	return filepath.Join(directory, fmt.Sprintf("%x.sock", digest[:12]))
}

func windowsUserKey() string {
	token, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil || token.User.Sid == nil {
		return "user"
	}
	digest := sha256.Sum256([]byte(token.User.Sid.String()))
	return fmt.Sprintf("%x", digest[:8])
}

// SetStop installs the callback run when a client requests a disconnect.
func (server *Server) SetStop(stop func()) {
	if server == nil {
		return
	}
	server.inner.setStop(stop)
}

// Serve binds a loopback TCP control listener, writes its owner-only metadata
// file at path, and answers authenticated status and disconnect requests.
func Serve(path string, snapshot func() Snapshot) (*Server, error) {
	inner, err := serveLoopback(path, snapshot)
	if err != nil {
		return nil, err
	}
	return &Server{inner: inner}, nil
}

// Close stops serving and removes the metadata file it created.
func (server *Server) Close() error {
	if server == nil {
		return nil
	}
	return server.inner.close()
}

// Query reads and validates the snapshot of the runtime on path. It returns
// ErrNotRunning when nothing answers.
func Query(path string) (Snapshot, error) {
	return queryLoopback(path)
}

// RequestDisconnect asks the runtime on path to stop. It returns
// ErrNotRunning when nothing answers.
func RequestDisconnect(path string) error {
	return requestLoopbackDisconnect(path)
}
