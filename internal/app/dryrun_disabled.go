//go:build !easyconnect

package app

import (
	"context"

	"github.com/soundadam/nju-connect/internal/backend"
)

// DryRunReport is empty when EasyConnect is excluded from this build.
type DryRunReport struct{}

// DryRun reports that EasyConnect dry-run is disabled in this build.
func DryRun(_ context.Context, _ Deps) (DryRunReport, error) {
	return DryRunReport{}, backend.ErrEasyConnectDisabled
}
