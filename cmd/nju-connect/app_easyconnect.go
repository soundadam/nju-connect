//go:build easyconnect

package main

import "github.com/soundadam/nju-connect/internal/app"

func configureEasyConnectDeps(deps *app.Deps) {
	deps.EasyConnectSession = app.NewEasyConnectSession
	deps.StartBackground = app.StartBackground
}
