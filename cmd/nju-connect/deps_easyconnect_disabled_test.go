//go:build !easyconnect

package main

import (
	"testing"

	"github.com/soundadam/nju-connect/internal/app"
)

func stubEasyConnectTestDeps(*app.Deps) {}

func forbidEasyConnectSession(*testing.T, *app.Deps, string) {}

func forbidBackgroundStart(*testing.T, *app.Deps, string) {}
