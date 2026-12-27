//go:build easyconnect

package app

import nativeapp "github.com/soundadam/nju-connect/internal/backend/easyconnect/session"

type easyConnectDeps struct {
	// EasyConnectSession builds the in-process EasyConnect runtime for an
	// authenticated session.
	EasyConnectSession func(nativeapp.SessionConfig) (NativeSession, error)
	// StartBackground hands an authenticated EasyConnect session to a
	// detached runtime process whose output goes to logPath, and returns its
	// process ID once it is connected.
	StartBackground func(sessionConfig nativeapp.SessionConfig, logPath string) (int, error)
}
