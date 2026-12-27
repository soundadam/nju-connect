//go:build !easyconnect

package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/soundadam/nju-connect/internal/backend"
	"github.com/soundadam/nju-connect/internal/config"
)

func TestEasyConnectCommandsReportDisabledInDefaultBuild(t *testing.T) {
	deps := isolatedDeps(t)

	for name, args := range map[string][]string{
		"setup":     {"setup", "--backend", "easyconnect", "--username", "student"},
		"configure": {"configure", "--backend", "easyconnect"},
	} {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(deps, args, &stdout, &stderr)
			if code != 2 || !strings.Contains(stderr.String(), "easyconnect backend is disabled") {
				t.Fatalf("run(%v) = %d, stdout=%q stderr=%q", args, code, stdout.String(), stderr.String())
			}
		})
	}

	t.Run("dry-run", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run(deps, []string{"dry-run"}, &stdout, &stderr)
		if code != 1 || !strings.Contains(stderr.String(), "easyconnect backend is disabled") {
			t.Fatalf("dry-run = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})

	t.Run("connect_legacy_easyconnect_config", func(t *testing.T) {
		paths, testD := useATrustTestState(t)
		if err := config.Replace(paths.Config, config.Config{
			Backend:     backend.EasyConnect,
			Server:      config.DefaultServer,
			Username:    "student",
			SOCKSListen: config.DefaultSOCKSListen,
		}); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		code := runConnectContext(context.Background(), testD, nil, &stdout, &stderr)
		if code != 1 || !strings.Contains(stderr.String(), "easyconnect backend is disabled") {
			t.Fatalf("connect = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	})
}
