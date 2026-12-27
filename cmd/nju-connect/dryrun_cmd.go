//go:build easyconnect

package main

import (
	"context"
	"fmt"
	"io"

	"github.com/soundadam/nju-connect/internal/app"
)

// dryRun renders as much of the dry-run report as the gateway allowed.
func dryRun(ctx context.Context, deps app.Deps, stdout io.Writer) error {
	report, err := app.DryRun(ctx, deps)
	if report.Accepted {
		fmt.Fprintln(stdout, "authentication: accepted")
	}
	if report.SessionRetained {
		fmt.Fprintln(stdout, "session: retained_in_memory")
	}
	if bootstrap := report.Bootstrap; bootstrap != nil {
		fmt.Fprintln(stdout, "initialization: gateway_bootstrap_available")
		fmt.Fprintf(stdout, "resources: web=%d tcp=%d l3vpn=%d unknown=%d\n",
			bootstrap.Resources.Web, bootstrap.Resources.TCP, bootstrap.Resources.L3VPN, bootstrap.Resources.Unknown)
		fmt.Fprintf(stdout, "services: tcp_required=%t l3vpn_required=%t local_agent_required=%t\n",
			bootstrap.Services.TCP, bootstrap.Services.L3VPN, bootstrap.Services.LocalAgentRequired())
		fmt.Fprintf(stdout, "policies: internal_dns=%t dedicated_line=%t security_check=%t\n",
			bootstrap.Services.InternalDNS, bootstrap.Services.DedicatedLine, bootstrap.Services.SecurityCheck)
	}
	if plan := report.Plan; plan != nil {
		fmt.Fprintf(stdout, "handoff: mode=%s ready=%t\n", plan.Mode, plan.BoundaryReady)
		fmt.Fprintln(stdout, "dataplane: not_started")
	}
	return err
}
