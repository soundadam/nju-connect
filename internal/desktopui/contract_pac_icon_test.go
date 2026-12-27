package desktopui

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readContractFixture(t *testing.T, name string) []byte {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", "contract", name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}

func TestSharedCLIContractFixtures(t *testing.T) {
	t.Parallel()

	// 1. backends.json
	cat, err := DecodeBackendCatalog(readContractFixture(t, "backends.json"))
	if err != nil {
		t.Fatalf("DecodeBackendCatalog: %v", err)
	}
	if cat.SOCKSListen != "127.0.0.1:1081" || len(cat.Backends) != 2 {
		t.Fatalf("unexpected backend catalog: %+v", cat)
	}
	if _, ok := cat.Descriptor(BackendEasyConnect); !ok {
		t.Fatal("missing easyconnect descriptor")
	}
	if atrust, ok := cat.Descriptor(BackendATrust); !ok || atrust.DefaultGateway != "vpn.nju.edu.cn" {
		t.Fatalf("unexpected atrust descriptor: %+v", atrust)
	}

	// 2. connect_credential_rejected*.stderr
	for _, name := range []string{
		"connect_credential_rejected.stderr",
		"connect_credential_rejected_atrust.stderr",
	} {
		stderrText := string(readContractFixture(t, name))
		if !IsCredentialFailure(stderrText) {
			t.Fatalf("expected IsCredentialFailure=true for %s: %q", name, stderrText)
		}
	}

	// 3. doctor_missing.json & doctor_ready.json
	docMissing, err := DecodeDoctor(readContractFixture(t, "doctor_missing.json"))
	if err != nil || docMissing.Ready || docMissing.NextStep != "nju-connect setup" {
		t.Fatalf("unexpected doctor_missing: %+v, err=%v", docMissing, err)
	}
	docReady, err := DecodeDoctor(readContractFixture(t, "doctor_ready.json"))
	if err != nil || !docReady.Ready {
		t.Fatalf("unexpected doctor_ready: %+v, err=%v", docReady, err)
	}

	// 4. status_running.json, status_running_atrust.json, status_stopped.json
	stEasy, err := DecodeRuntimeStatus(readContractFixture(t, "status_running.json"))
	if err != nil || !stEasy.Running || stEasy.State != "connected" || stEasy.Traffic == nil {
		t.Fatalf("unexpected status_running: %+v, err=%v", stEasy, err)
	}
	if b, ok := stEasy.Backend(); !ok || b != BackendEasyConnect {
		t.Fatalf("expected easyconnect backend from profile %q, got %v/%v", stEasy.Profile, b, ok)
	}

	stATrust, err := DecodeRuntimeStatus(readContractFixture(t, "status_running_atrust.json"))
	if err != nil || !stATrust.Running {
		t.Fatalf("unexpected status_running_atrust: %+v, err=%v", stATrust, err)
	}
	if b, ok := stATrust.Backend(); !ok || b != BackendATrust {
		t.Fatalf("expected atrust backend from profile %q, got %v/%v", stATrust.Profile, b, ok)
	}

	stStopped, err := DecodeRuntimeStatus(readContractFixture(t, "status_stopped.json"))
	if err != nil || stStopped.Running || stStopped.State != "stopped" {
		t.Fatalf("unexpected status_stopped: %+v, err=%v", stStopped, err)
	}

	// 5. speedtest_component_status_{installed,missing}.json
	compInst, err := DecodeComponentStatus(readContractFixture(t, "speedtest_component_status_installed.json"))
	if err != nil || !compInst.Installed || !compInst.DownloadReady {
		t.Fatalf("unexpected component installed: %+v, err=%v", compInst, err)
	}
	compMiss, err := DecodeComponentStatus(readContractFixture(t, "speedtest_component_status_missing.json"))
	if err != nil || compMiss.Installed || !compMiss.DownloadReady {
		t.Fatalf("unexpected component missing: %+v, err=%v", compMiss, err)
	}

	// 6. speedtest_probe.json & speedtest_last.json
	probe, err := DecodeCampusProbe(readContractFixture(t, "speedtest_probe.json"))
	if err != nil || probe.Target != "speed.nju.edu.cn" || probe.Route != "direct" || probe.LatencyMs != 1.5 {
		t.Fatalf("unexpected probe: %+v, err=%v", probe, err)
	}
	lastRes, err := DecodeSpeedTestResult(readContractFixture(t, "speedtest_last.json"))
	if err != nil || lastRes.Status != "success" || lastRes.DownloadMbps == nil || *lastRes.DownloadMbps != 50 {
		t.Fatalf("unexpected speedtest_last: %+v, err=%v", lastRes, err)
	}

	// 7. speedtest_campus_events.ndjson & speedtest_component_install_events.ndjson
	for _, ndjsonFile := range []string{
		"speedtest_campus_events.ndjson",
		"speedtest_component_install_events.ndjson",
	} {
		raw := bytes.TrimSpace(readContractFixture(t, ndjsonFile))
		lines := bytes.Split(raw, []byte("\n"))
		if len(lines) == 0 {
			t.Fatalf("no lines in %s", ndjsonFile)
		}
		for i, line := range lines {
			ev, decErr := DecodeSpeedTestEvent(line)
			if decErr != nil {
				t.Fatalf("%s line %d: %v", ndjsonFile, i+1, decErr)
			}
			if ev.Type == "" {
				t.Fatalf("%s line %d empty event type", ndjsonFile, i+1)
			}
		}
	}
}

func TestPromptAndErrorDetectors(t *testing.T) {
	t.Parallel()

	prompted, dest := DetectVerificationPrompt("A verification code was sent to +86 138****0001.\nVerification code: ")
	if !prompted || dest != "+86 138****0001" {
		t.Fatalf("DetectVerificationPrompt = (%v, %q)", prompted, dest)
	}

	oauthPrompt, loginURL := DetectOAuthPrompt(
		"Visit https://authserver.nju.edu.cn/authserver/login?service=vpn to sign in.\nPaste the resulting /passport/v1/auth/httpsOauth2 callback URL here; it stays local.\nCallback URL: ",
	)
	if !oauthPrompt || loginURL != "https://authserver.nju.edu.cn/authserver/login?service=vpn" {
		t.Fatalf("DetectOAuthPrompt = (%v, %q)", oauthPrompt, loginURL)
	}

	// Unsafe non-https schemes must never be surfaced as clickable OAuth URLs.
	badPrompt, badURL := DetectOAuthPrompt("Visit http://evil.example/login to sign in.\nCallback URL: ")
	if !badPrompt || badURL != "" {
		t.Fatalf("expected non-https OAuth URL to be stripped, got (%v, %q)", badPrompt, badURL)
	}

	if !IsSessionExpiredFailure("connect aTrust backend: session expired; please sign in again") {
		t.Fatal("expected IsSessionExpiredFailure=true")
	}
}

func TestCampusPACRoutingAndSnippets(t *testing.T) {
	t.Parallel()

	const expectedProxy = "SOCKS5 127.0.0.1:1081; SOCKS 127.0.0.1:1081; DIRECT"

	proxiedHosts := []string{
		"nju.edu.cn",
		"ehall.nju.edu.cn",
		"lib.njulib.cn",
		"www.cnki.net",
		"ieeexplore.ieee.org",
		"dl.acm.org",
		"link.springer.com",
		"www.sciencedirect.com",
		"www.webofscience.com",
		"www.nature.com",
		"www.jstor.org",
		"journals.aps.org",
		"onlinelibrary.wiley.com",
		"academic.oup.com",
		"www.TaylorFrancis.com",
		"58.192.32.10",
		"58.192.48.10",
		"58.193.224.10",
		"114.212.81.10",
		"180.209.0.10",
		"202.119.32.10",
		"202.127.247.10",
		"210.28.132.9",
		"210.29.240.10",
		"219.219.118.20",
	}
	for _, host := range proxiedHosts {
		if got := EvaluatePACTarget(host, "127.0.0.1:1081"); got != expectedProxy {
			t.Errorf("EvaluatePACTarget(%q) = %q, want %q", host, got, expectedProxy)
		}
	}

	directHosts := []string{
		"vpn.nju.edu.cn",
		"ztna.nju.edu.cn",
		"example.com",
		"github.com",
		"fake-nju.edu.cn",
		"8.8.8.8",
		"172.16.1.1",
		"172.17.0.1",
		"172.31.255.254",
		"172.32.0.1",
		"210.28.1.1",
		"210.28.144.1",
		"219.219.128.1",
		"127.0.0.1",
		"localhost",
	}
	for _, host := range directHosts {
		if got := EvaluatePACTarget(host, "127.0.0.1:1081"); got != "DIRECT" {
			t.Errorf("EvaluatePACTarget(%q) = %q, want DIRECT", host, got)
		}
	}

	// Verify generated PAC script content & injection defense.
	pac := GeneratePAC(`127.0.0.1:1081"; alert(1); //`)
	if strings.Contains(pac, "alert(1)") {
		t.Fatalf("PAC script failed to sanitize socksListen: %s", pac)
	}
	if strings.Contains(pac, "dnsResolve(") {
		t.Fatal("PAC script must not call blocking dnsResolve()")
	}
	if !strings.Contains(pac, `"114.212.0.0", "255.255.0.0"`) ||
		!strings.Contains(pac, `"202.119.32.0", "255.255.224.0"`) ||
		!strings.Contains(pac, `"vpn.nju.edu.cn": true`) ||
		!strings.Contains(pac, `"nju.edu.cn"`) {
		t.Fatalf("PAC script missing expected NJU rules: %s", pac)
	}
	if strings.Contains(pac, `"172.16.0.0"`) {
		t.Fatalf("PAC script must not route Docker/WSL2 172.16.0.0/12: %s", pac)
	}

	// Verify ecosystem snippets including valid sing-box JSON.
	snippets := GenerateEcosystemSnippets("127.0.0.1:1089", "http://127.0.0.1:54321/proxy.pac")
	var singBoxCfg struct {
		Route struct {
			Rules []map[string]any `json:"rules"`
		} `json:"route"`
	}
	if err := json.Unmarshal([]byte(snippets.SingBox), &singBoxCfg); err != nil {
		t.Fatalf("sing-box snippet is not valid JSON: %v\n%s", err, snippets.SingBox)
	}
	// In sing-box, fields inside one rule are ANDed: domain_suffix and ip_cidr must be separate rules.
	var hasDomainRule, hasCIDRRule bool
	for i, rule := range singBoxCfg.Route.Rules {
		_, hasDomain := rule["domain_suffix"]
		_, hasCIDR := rule["ip_cidr"]
		if hasDomain && hasCIDR {
			t.Fatalf("sing-box rule %d combines domain_suffix and ip_cidr (ANDed in sing-box):\n%s", i, snippets.SingBox)
		}
		if hasDomain {
			hasDomainRule = true
		}
		if hasCIDR && rule["outbound"] == "nju-campus" {
			hasCIDRRule = true
		}
	}
	if !hasDomainRule || !hasCIDRRule {
		t.Fatalf("sing-box snippet must contain separate domain_suffix and ip_cidr campus rules:\n%s", snippets.SingBox)
	}
	if !strings.Contains(snippets.Mihomo, "port: 1089") || !strings.Contains(snippets.Mihomo, "no-resolve") {
		t.Fatalf("unexpected mihomo snippet: %s", snippets.Mihomo)
	}
	// All authoritative NJU campus CIDRs must appear in both snippets, and 172.16.0.0/12 must not.
	for _, block := range CampusIPv4Blocks {
		if !strings.Contains(snippets.SingBox, block.CIDR) {
			t.Errorf("sing-box snippet missing CIDR %s", block.CIDR)
		}
		if !strings.Contains(snippets.Mihomo, block.CIDR) {
			t.Errorf("mihomo snippet missing CIDR %s", block.CIDR)
		}
	}
	if strings.Contains(snippets.SingBox, "172.16.0.0/12") || strings.Contains(snippets.Mihomo, "172.16.0.0/12") {
		t.Fatal("snippets must not include 172.16.0.0/12")
	}
	// The VPN's own traffic must leave directly, ahead of the campus rules.
	for name, order := range map[string][3]string{
		"sing-box": {snippets.SingBox, `"ztna.nju.edu.cn"`, `"nju.edu.cn"`},
		"mihomo":   {snippets.Mihomo, "DOMAIN,ztna.nju.edu.cn,DIRECT", "DOMAIN-SUFFIX,nju.edu.cn"},
	} {
		gateway, campus := strings.Index(order[0], order[1]), strings.Index(order[0], order[2])
		if gateway < 0 || campus < 0 || gateway > campus {
			t.Errorf("%s: gateway rule at %d, campus rule at %d", name, gateway, campus)
		}
	}
}

func TestTrayIconPixelGeneration(t *testing.T) {
	t.Parallel()

	states := []IconState{
		IconConnected,
		IconInProgress,
		IconNeedsAttention,
		IconInactive,
	}
	seenBGRA := make(map[string]IconState)

	for _, st := range states {
		bgra := RenderTrayIconBGRA(st, 32)
		if len(bgra) != 32*32*4 {
			t.Fatalf("state %s: BGRA len = %d, want %d", st, len(bgra), 32*32*4)
		}
		argb := RenderTrayIconARGBNetworkOrder(st, 32)
		if len(argb) != 32*32*4 {
			t.Fatalf("state %s: ARGB len = %d, want %d", st, len(argb), 32*32*4)
		}

		// Ensure non-empty alpha coverage (shield + badge).
		nonZeroPixels := 0
		for i := 3; i < len(bgra); i += 4 {
			if bgra[i] > 0 {
				nonZeroPixels++
			}
		}
		if nonZeroPixels < 180 || nonZeroPixels > 950 {
			t.Fatalf("state %s: unexpected non-zero alpha pixel count %d", st, nonZeroPixels)
		}

		sig := string(bgra)
		if prev, dup := seenBGRA[sig]; dup {
			t.Fatalf("state %s produced identical icon pixels as %s", st, prev)
		}
		seenBGRA[sig] = st

		pngBytes, err := RenderTrayIconPNG(st, 32)
		if err != nil {
			t.Fatalf("RenderTrayIconPNG(%s): %v", st, err)
		}
		decoded, err := png.Decode(bytes.NewReader(pngBytes))
		if err != nil || decoded.Bounds().Dx() != 32 || decoded.Bounds().Dy() != 32 {
			t.Fatalf("invalid PNG for %s: err=%v bounds=%v", st, err, decoded.Bounds())
		}
	}
}
