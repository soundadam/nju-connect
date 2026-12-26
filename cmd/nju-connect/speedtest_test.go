package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/soundadam/nju-connect/internal/app"
	"github.com/soundadam/nju-connect/internal/config"
	"github.com/soundadam/nju-connect/internal/speedtest"
)

func TestSpeedtestJSONFailsClosedWithoutPublishedComponent(t *testing.T) {
	root := t.TempDir()
	deps := speedtestTestDeps(t, root)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if code := run(deps, []string{"speedtest", "--json"}, &stdout, &stderr); code != 1 {
		t.Fatalf("code = %d stderr=%q", code, stderr.String())
	}
	var payload struct {
		Type  string `json:"type"`
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Type != "error" || payload.Error.Code != "component_missing" {
		t.Fatalf("payload = %#v", payload)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestInteractiveSpeedtestDownloadsComponentAndRuns(t *testing.T) {
	root := t.TempDir()
	deps := speedtestTestDeps(t, root)
	helper := []byte(`#!/bin/sh
if [ "${1:-}" = "--version" ]; then
  printf 'librespeed-cli v1.0.13-campus.1 (built on test)\n'
  exit 0
fi
cat >/dev/null
printf '%s\n' '{"type":"progress","test":"download","elapsed_ms":1000,"bytes":6250000,"mbps":50}' >&2
printf '%s\n' '[{"server":{"name":"NJU Campus IPv4","url":"http://speed.nju.edu.cn"},"ping":6,"jitter":1,"upload":10,"download":50}]'
`)
	digest := sha256.Sum256(helper)
	server := httptest.NewTLSServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		_, _ = response.Write(helper)
	}))
	defer server.Close()
	deps.Speedtest.Asset = func() speedtest.ComponentAsset {
		return speedtest.ComponentAsset{
			Version: "test", HelperVersion: speedtest.HelperVersion,
			OS: runtime.GOOS, Architecture: runtime.GOARCH,
			URL: server.URL, Size: int64(len(helper)), SHA256: hex.EncodeToString(digest[:]),
		}
	}
	deps.Speedtest.HTTPClient = func() *http.Client { return server.Client() }
	deps.Speedtest.Probe = func(context.Context, speedtest.Route, string) error { return nil }
	deps = answeredBy(t, deps, "yes\n")

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if code := run(deps, []string{"speedtest"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code = %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "download_mbps: 50.00") || !strings.Contains(stdout.String(), "route: direct") {
		t.Fatalf("stdout = %q", stdout.String())
	}
	last, err := (speedtest.Store{Path: speedtest.LastResultPath(root)}).Load()
	if err != nil || last.Status != speedtest.StatusSuccess {
		t.Fatalf("last=%#v err=%v", last, err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run(deps, []string{"speedtest", "--json-events"}, &stdout, &stderr); code != 0 {
		t.Fatalf("events code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if strings.Contains(stdout.String(), "\x1b") || !strings.Contains(stdout.String(), `"type":"result"`) {
		t.Fatalf("events = %q", stdout.String())
	}
	for _, line := range strings.Split(strings.TrimSpace(stdout.String()), "\n") {
		var value map[string]any
		if err := json.Unmarshal([]byte(line), &value); err != nil {
			t.Fatalf("invalid NDJSON line %q: %v", line, err)
		}
	}
}

func TestSpeedtestRejectsUnknownSubcommandWithGuidance(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if code := run(isolatedDeps(t), []string{"speedtest", "bogus"}, &stdout, &stderr); code != 2 {
		t.Fatalf("code = %d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), `unknown speedtest command "bogus"`) ||
		!strings.Contains(stderr.String(), "campus (default), component, and last") {
		t.Fatalf("stderr = %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestSpeedtestLastJSONReadsSavedResult(t *testing.T) {
	root := t.TempDir()
	deps := speedtestTestDeps(t, root)
	download, upload := 50.0, 10.0
	result := speedtest.Result{
		SchemaVersion: speedtest.SchemaVersion, Status: speedtest.StatusSuccess,
		StartedAt: parseTime(t, "2026-08-04T00:00:00Z"), EndedAt: parseTime(t, "2026-08-04T00:00:20Z"),
		Target: speedtest.TargetHost, Family: "ipv4", Route: speedtest.RouteDirect,
		Server: speedtest.TargetHost, DownloadMbps: &download, UploadMbps: &upload,
		HelperVersion: speedtest.HelperVersion,
	}
	if err := (speedtest.Store{Path: speedtest.LastResultPath(root)}).Save(result); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if code := run(deps, []string{"speedtest", "last", "--json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"download_mbps":50`) {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestSpeedtestProbeDoesNotRequireMeasurementComponent(t *testing.T) {
	root := t.TempDir()
	deps := speedtestTestDeps(t, root)
	deps.Speedtest.Probe = func(_ context.Context, route speedtest.Route, socks string) error {
		if route != speedtest.RouteDirect || socks != "" {
			t.Fatalf("route=%s socks=%q", route, socks)
		}
		return nil
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if code := run(deps, []string{"speedtest", "probe", "--json"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	var result speedtest.ProbeResult
	if err := json.Unmarshal(stdout.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.SchemaVersion != speedtest.SchemaVersion || result.Target != speedtest.TargetHost || result.Route != speedtest.RouteDirect {
		t.Fatalf("result = %#v", result)
	}
}

func speedtestTestDeps(t *testing.T, root string) app.Deps {
	t.Helper()
	return testDeps(t, config.Paths{Root: root, Config: filepath.Join(root, "config.toml"), Credential: filepath.Join(root, "credential")})
}

func parseTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestLocateExternalSpeedtestHelperAcrossPlatforms(t *testing.T) {
	winDir := t.TempDir()
	winExe := filepath.Join(winDir, "nju-connect.exe")
	winHelper := filepath.Join(winDir, "librespeed-cli-nju-connect.exe")
	if err := os.WriteFile(winHelper, []byte("PE"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := locateExternalSpeedtestHelper(
		"windows",
		"",
		defaultExternalSpeedtestPrefixes("windows"),
		func() (string, error) { return winExe, nil },
		func(string) (string, error) { return "", errors.New("not found") },
	)
	if got != winHelper {
		t.Fatalf("windows adjacent helper = %q, want %q", got, winHelper)
	}

	linuxPrefix := t.TempDir()
	linuxPrefixBin := filepath.Join(linuxPrefix, "bin")
	if err := os.MkdirAll(linuxPrefixBin, 0o755); err != nil {
		t.Fatal(err)
	}
	prefixHelper := filepath.Join(linuxPrefixBin, "librespeed-cli-nju-connect")
	if err := os.WriteFile(prefixHelper, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	got = locateExternalSpeedtestHelper(
		"linux",
		"",
		[]string{linuxPrefix},
		func() (string, error) { return filepath.Join(t.TempDir(), "nju-connect"), nil },
		func(string) (string, error) { return "", errors.New("not found") },
	)
	if got != prefixHelper {
		t.Fatalf("linux prefix helper = %q, want %q", got, prefixHelper)
	}

	linuxBinDir := t.TempDir()
	realHelper := filepath.Join(linuxBinDir, "real-librespeed-cli")
	if err := os.WriteFile(realHelper, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	symlinkHelper := filepath.Join(linuxBinDir, "librespeed-cli-nju-connect")
	if err := os.Symlink(realHelper, symlinkHelper); err == nil {
		expected, evalErr := filepath.EvalSymlinks(realHelper)
		if evalErr != nil {
			expected = realHelper
		}
		got = locateExternalSpeedtestHelper(
			"linux",
			"",
			[]string{filepath.Join(t.TempDir(), "empty-prefix")},
			func() (string, error) { return filepath.Join(t.TempDir(), "nju-connect"), nil },
			func(name string) (string, error) {
				if name == "librespeed-cli-nju-connect" {
					return symlinkHelper, nil
				}
				return "", errors.New("not found")
			},
		)
		if got != expected {
			t.Fatalf("linux PATH symlink helper = %q, want %q", got, expected)
		}
	}
}
