//go:build easyconnect

package app

import (
	"context"
	"testing"

	"github.com/soundadam/nju-connect/internal/runtime"
)

func TestRunResultAsksForRenewalWithoutReauthenticating(t *testing.T) {
	err := runResult(context.Background(), &runtime.RenewalRequired{Reason: runtime.RenewalGatewayRejected})
	if err == nil || err.Error() != `renewal_required: run "nju-connect connect" to sign in again` {
		t.Fatalf("runResult() = %v", err)
	}
}

func TestRunResultSanitizesUnknownTransportFailure(t *testing.T) {
	const sensitive = "gateway-reply-secret"
	err := runResult(context.Background(), &runtime.TransportFailure{Code: runtime.FailureCode(sensitive)})
	if err == nil || err.Error() != "native transport: runtime_stopped" {
		t.Fatalf("runResult() = %v", err)
	}
}

func TestRunResultTreatsAStopAsSuccess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := runResult(ctx, context.Canceled); err != nil {
		t.Fatalf("runResult() = %v", err)
	}
}
