//go:build !easyconnect

package main

import (
	"context"
	"io"

	"github.com/soundadam/nju-connect/internal/app"
)

func dryRun(ctx context.Context, deps app.Deps, _ io.Writer) error {
	_, err := app.DryRun(ctx, deps)
	return err
}
