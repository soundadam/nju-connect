//go:build !easyconnect

package app

import (
	"context"

	"github.com/soundadam/nju-connect/internal/backend"
	"github.com/soundadam/nju-connect/internal/config"
)

func connectEasyConnect(
	_ context.Context,
	_ Deps,
	_ config.Paths,
	_ config.Config,
	_ bool,
	_ ConnectEvents,
) (ConnectResult, error) {
	return ConnectResult{}, backend.ErrEasyConnectDisabled
}
