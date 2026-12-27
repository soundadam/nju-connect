//go:build easyconnect

package main

import (
	"errors"
	"testing"

	"github.com/soundadam/nju-connect/internal/app"
	nativeapp "github.com/soundadam/nju-connect/internal/backend/easyconnect/session"
)

func stubEasyConnectTestDeps(deps *app.Deps) {
	deps.EasyConnectSession = func(nativeapp.SessionConfig) (app.NativeSession, error) {
		return nil, errors.New("the test has no EasyConnect runtime")
	}
	deps.StartBackground = func(nativeapp.SessionConfig, string) (int, error) {
		return 0, errors.New("the test has no background runtime")
	}
}

func forbidEasyConnectSession(t *testing.T, deps *app.Deps, msg string) {
	t.Helper()
	deps.EasyConnectSession = func(nativeapp.SessionConfig) (app.NativeSession, error) {
		t.Fatal(msg)
		return nil, nil
	}
}

func forbidBackgroundStart(t *testing.T, deps *app.Deps, msg string) {
	t.Helper()
	deps.StartBackground = func(nativeapp.SessionConfig, string) (int, error) {
		t.Fatal(msg)
		return 0, nil
	}
}
