package desktopui

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestServerSecurityCSRFOriginAndSSE(t *testing.T) {
	t.Parallel()

	demo := NewDemoController("1.2.0-test")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	demo.Start(ctx)
	defer func() { _ = demo.Close() }()

	// 1. Non-loopback bind must be rejected.
	if _, err := NewServer(ServerOptions{ListenAddr: "0.0.0.0:0", Controller: demo}); err == nil {
		t.Fatal("expected NewServer to reject non-loopback 0.0.0.0")
	}

	srv, err := NewServer(ServerOptions{ListenAddr: "127.0.0.1:0", Controller: demo})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	go func() { _ = srv.Serve() }()
	defer func() {
		sCtx, sCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer sCancel()
		_ = srv.Shutdown(sCtx)
	}()

	noRedirectClient := &http.Client{
		Timeout: 3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// 2. Unauthenticated requests to / and /api/state must return 401.
	for _, path := range []string{"/", "/api/state", "/api/events"} {
		resp, reqErr := noRedirectClient.Get(srv.BaseURL() + path)
		if reqErr != nil {
			t.Fatalf("GET %s: %v", path, reqErr)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("unauthenticated GET %s = %d, want 401", path, resp.StatusCode)
		}
	}

	// 3. Invalid launch token must return 401.
	badLaunch, err := noRedirectClient.Get(srv.BaseURL() + "/launch?token=deadbeef")
	if err != nil {
		t.Fatalf("GET bad launch: %v", err)
	}
	_ = badLaunch.Body.Close()
	if badLaunch.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad launch status = %d, want 401", badLaunch.StatusCode)
	}

	// 4. DNS rebinding Host header must return 403 even on /healthz or /proxy.pac.
	rebindReq, _ := http.NewRequest(http.MethodGet, srv.BaseURL()+"/healthz", nil)
	rebindReq.Host = "evil.rebind.attacker"
	rebindResp, err := noRedirectClient.Do(rebindReq)
	if err != nil {
		t.Fatalf("rebind request: %v", err)
	}
	_ = rebindResp.Body.Close()
	if rebindResp.StatusCode != http.StatusForbidden {
		t.Fatalf("DNS rebind Host status = %d, want 403", rebindResp.StatusCode)
	}

	// 5. Public loopback /proxy.pac must work without session cookie and leak no token.
	pacResp, err := noRedirectClient.Get(srv.PACURL())
	if err != nil {
		t.Fatalf("GET /proxy.pac: %v", err)
	}
	pacBytes, _ := io.ReadAll(pacResp.Body)
	_ = pacResp.Body.Close()
	if pacResp.StatusCode != http.StatusOK || !strings.Contains(string(pacBytes), "FindProxyForURL") {
		t.Fatalf("unexpected /proxy.pac response: status=%d body=%s", pacResp.StatusCode, string(pacBytes))
	}
	if strings.Contains(string(pacBytes), srv.CSRFToken()) {
		t.Fatal("PAC leaked CSRF token")
	}

	// 6. Valid /launch sets HttpOnly; SameSite=Strict cookie and redirects 302 to clean "/".
	launchResp, err := noRedirectClient.Get(srv.LaunchURL())
	if err != nil {
		t.Fatalf("GET LaunchURL: %v", err)
	}
	_ = launchResp.Body.Close()
	if launchResp.StatusCode != http.StatusFound || launchResp.Header.Get("Location") != "/" {
		t.Fatalf("launch status=%d location=%q", launchResp.StatusCode, launchResp.Header.Get("Location"))
	}
	cookies := launchResp.Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("unexpected session cookie attributes: %+v", cookies)
	}
	sessionCookie := cookies[0]

	// 7. Authenticated GET / returns strict CSP without 'unsafe-inline' and injects CSRF meta.
	idxReq, _ := http.NewRequest(http.MethodGet, srv.BaseURL()+"/", nil)
	idxReq.AddCookie(sessionCookie)
	idxResp, err := noRedirectClient.Do(idxReq)
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	idxBody, _ := io.ReadAll(idxResp.Body)
	_ = idxResp.Body.Close()
	csp := idxResp.Header.Get("Content-Security-Policy")
	if strings.Contains(csp, "unsafe-inline") || !strings.Contains(csp, "default-src 'none'") {
		t.Fatalf("weak CSP header: %q", csp)
	}
	if !strings.Contains(string(idxBody), srv.CSRFToken()) {
		t.Fatal("index HTML did not contain CSRF meta token")
	}

	// 8. POST /api/disconnect without CSRF must be blocked (403).
	noCSRFReq, _ := http.NewRequest(http.MethodPost, srv.BaseURL()+"/api/disconnect", strings.NewReader("{}"))
	noCSRFReq.AddCookie(sessionCookie)
	noCSRFResp, err := noRedirectClient.Do(noCSRFReq)
	if err != nil {
		t.Fatalf("POST without CSRF: %v", err)
	}
	_ = noCSRFResp.Body.Close()
	if noCSRFResp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST without CSRF = %d, want 403", noCSRFResp.StatusCode)
	}

	// 9. POST /api/disconnect with foreign Origin must be blocked (403).
	badOriginReq, _ := http.NewRequest(http.MethodPost, srv.BaseURL()+"/api/disconnect", strings.NewReader("{}"))
	badOriginReq.AddCookie(sessionCookie)
	badOriginReq.Header.Set(csrfHeaderName, srv.CSRFToken())
	badOriginReq.Header.Set("Origin", "https://attacker.example")
	badOriginResp, err := noRedirectClient.Do(badOriginReq)
	if err != nil {
		t.Fatalf("POST bad Origin: %v", err)
	}
	_ = badOriginResp.Body.Close()
	if badOriginResp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST bad Origin = %d, want 403", badOriginResp.StatusCode)
	}

	// 10. SSE stream delivers immediate state snapshot, and valid POST mutates state.
	sseCtx, sseCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer sseCancel()
	sseReq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, srv.BaseURL()+"/api/events", nil)
	sseReq.AddCookie(sessionCookie)
	sseResp, err := noRedirectClient.Do(sseReq)
	if err != nil {
		t.Fatalf("GET /api/events: %v", err)
	}
	defer func() { _ = sseResp.Body.Close() }()
	reader := bufio.NewReader(sseResp.Body)
	line1, _ := reader.ReadString('\n')
	line2, _ := reader.ReadString('\n')
	if !strings.HasPrefix(line1, "event: state") || !strings.HasPrefix(line2, "data: ") {
		t.Fatalf("unexpected SSE initial frame: %q / %q", line1, line2)
	}

	validPost, _ := http.NewRequest(http.MethodPost, srv.BaseURL()+"/api/demo/scenario", strings.NewReader(`{"scenario":"forced_disconnect"}`))
	validPost.AddCookie(sessionCookie)
	validPost.Header.Set(csrfHeaderName, srv.CSRFToken())
	validPost.Header.Set("Origin", srv.BaseURL())
	postResp, err := noRedirectClient.Do(validPost)
	if err != nil {
		t.Fatalf("valid POST: %v", err)
	}
	var updatedSnap PanelSnapshot
	_ = json.NewDecoder(postResp.Body).Decode(&updatedSnap)
	_ = postResp.Body.Close()
	if postResp.StatusCode != http.StatusOK || updatedSnap.Scenario != ScenarioTransportFailed || updatedSnap.DegradedReason != DegradedUnexpectedDisconnect {
		t.Fatalf("unexpected snapshot after forced_disconnect: status=%d snap=%+v", postResp.StatusCode, updatedSnap)
	}
}

func TestCLIControllerLifecycleAndForcedDisconnect(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell fake helper runs on Unix; contract & state logic are cross-platform")
	}
	t.Parallel()

	tmpDir := t.TempDir()
	stateFile := filepath.Join(tmpDir, "fake-state")
	pwReceivedFile := filepath.Join(tmpDir, "pw-ok")
	helperPath := filepath.Join(tmpDir, "nju-connect")

	// Scripted fake nju-connect implementing strong CLI contract endpoints.
	script := `#!/bin/sh
set -eu
STATE_FILE="` + stateFile + `"
PW_FILE="` + pwReceivedFile + `"
mode="stopped"
if [ -f "$STATE_FILE" ]; then
  mode="$(cat "$STATE_FILE")"
fi

cmd="${1:-}"
case "$cmd" in
  backends)
    echo '{"schema_version":1,"socks_listen":"127.0.0.1:1081","backends":[{"id":"easyconnect","display_name":"EasyConnect","short_name":"easyconnect","default_gateway":"vpn.nju.edu.cn","authentication":["shared_password","verification_code"]},{"id":"atrust","display_name":"aTrust","short_name":"aTrust","default_gateway":"vpn.nju.edu.cn","authentication":["shared_password","verification_code","oauth"]}]}'
    exit 0
    ;;
  account)
    sub="${2:-show}"
    if [ "$sub" = "show" ]; then
      echo '{"schema_version":1,"configuration":"ready","backend":"easyconnect","server":"vpn.nju.edu.cn","username":"221250001","password":"saved","atrust_session":"saved"}'
      exit 0
    fi
    if [ "$sub" = "forget" ]; then
      echo 'atrust_session_forgotten: true'
      exit 0
    fi
    ;;
  doctor)
    echo '{"ready":true,"configuration":"ready","credential_store":"ready","upstream_proxy":"not_configured","next_step":"nju-connect connect"}'
    exit 0
    ;;
  configure)
    exit 0
    ;;
  setup)
    IFS= read -r pw
    if [ -n "$pw" ]; then
      echo "saved" > "$PW_FILE"
    fi
    exit 0
    ;;
  disconnect)
    if [ "$mode" = "running" ]; then
      echo "stopped" > "$STATE_FILE"
    fi
    echo "stopping: true"
    exit 0
    ;;
  status)
    if [ "${3:-}" = "--watch" ]; then
      if [ "$mode" = "running" ]; then
        echo '{"schema_version":1,"running":true,"state":"connected","profile":"community-utls","socks_listen":"127.0.0.1:1081","access_evidence":"available","traffic":{"sampled_at_unix_milli":1788249690000,"upload_bytes":1000,"download_bytes":5000,"active_connections":2}}'
        sleep 0.15
        echo '{"schema_version":1,"running":true,"state":"connected","profile":"community-utls","socks_listen":"127.0.0.1:1081","access_evidence":"available","traffic":{"sampled_at_unix_milli":1788249691000,"upload_bytes":3000,"download_bytes":25000,"active_connections":3}}'
        sleep 0.25
        # Simulate unexpected forced disconnect of background runtime!
        echo "stopped" > "$STATE_FILE"
        echo '{"schema_version":1,"running":false,"state":"stopped","access_evidence":"unknown"}'
        exit 1
      fi
      echo '{"schema_version":1,"running":false,"state":"stopped","access_evidence":"unknown"}'
      exit 1
    fi
    if [ "$mode" = "running" ]; then
      echo '{"schema_version":1,"running":true,"state":"connected","profile":"community-utls","socks_listen":"127.0.0.1:1081","access_evidence":"available","traffic":{"sampled_at_unix_milli":1788249690000,"upload_bytes":1000,"download_bytes":5000,"active_connections":2}}'
      exit 0
    fi
    echo '{"schema_version":1,"running":false,"state":"stopped","access_evidence":"unknown"}'
    exit 1
    ;;
  connect)
    if [ "$mode" = "reject_creds" ]; then
      echo 'credential_rejected: gateway rejected the username or password; run "nju-connect account set-password"' >&2
      exit 1
    fi
    printf "A verification code was sent to +86 138****9999.\nVerification code: " >&2
    IFS= read -r code
    if [ "$code" = "654321" ]; then
      echo "running" > "$STATE_FILE"
      echo "authentication: accepted"
      echo "background: pid=9999 log=/tmp/runtime.log"
      exit 0
    fi
    echo "invalid code" >&2
    exit 1
    ;;
  speedtest)
    if [ "${2:-}" = "probe" ]; then
      echo '{"schema_version":1,"target":"speed.nju.edu.cn","route":"direct","latency_ms":12.4}'
      exit 0
    fi
    if [ "${2:-}" = "component" ]; then
      echo '{"installed":true,"version":"test","helper_version":"v1.0.13-campus.1","architecture":"arm64","path":"/tmp/helper","download_size":470,"download_ready":true}'
      exit 0
    fi
    exit 1
    ;;
esac
exit 0
`
	if err := os.WriteFile(helperPath, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake helper: %v", err)
	}

	ctrl := NewCLIController(CLIControllerOptions{
		Version:    "test",
		HelperPath: helperPath,
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctrl.Start(ctx)
	defer func() { _ = ctrl.Close() }()

	waitForScenario := func(want Scenario, timeout time.Duration) PanelSnapshot {
		t.Helper()
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			snap := ctrl.Snapshot()
			if snap.Scenario == want {
				return snap
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for scenario %q; current=%+v", want, ctrl.Snapshot())
		return PanelSnapshot{}
	}

	waitForScenario(ScenarioStopped, 3*time.Second)

	// 1. SaveSetup pipes password via stdin and enters MFA prompt (detected without trailing newline!).
	pwBuf := []byte("super-secret-password")
	if err := ctrl.SaveSetup(ctx, SetupRequest{
		Backend:  BackendEasyConnect,
		Server:   "vpn.nju.edu.cn",
		Username: "221250001",
		Password: pwBuf,
	}); err != nil {
		t.Fatalf("SaveSetup: %v", err)
	}
	// Verify password buffer was zeroed in-place!
	for i, b := range pwBuf {
		if b != 0 {
			t.Fatalf("password byte %d was not zeroed!", i)
		}
	}
	if _, err := os.Stat(pwReceivedFile); err != nil {
		t.Fatalf("fake helper did not receive password over stdin: %v", err)
	}

	mfaSnap := waitForScenario(ScenarioWaitingMFA, 3*time.Second)
	if mfaSnap.MFADestination != "+86 138****9999" {
		t.Fatalf("unexpected MFADestination: %q", mfaSnap.MFADestination)
	}

	// 2. Submit verification code -> transitions to Connected -> then simulated forced disconnect!
	codeBuf := []byte("654321")
	if err := ctrl.SubmitVerificationCode(codeBuf); err != nil {
		t.Fatalf("SubmitVerificationCode: %v", err)
	}
	for i, b := range codeBuf {
		if b != 0 {
			t.Fatalf("verification code byte %d was not zeroed!", i)
		}
	}

	waitForScenario(ScenarioConnected, 3*time.Second)

	// Wait for the fake watch session to drop unexpectedly -> must surface ScenarioTransportFailed!
	dropSnap := waitForScenario(ScenarioTransportFailed, 4*time.Second)
	if dropSnap.Phase != PhaseDegraded || dropSnap.DegradedReason != DegradedUnexpectedDisconnect || dropSnap.ServiceEnabled {
		t.Fatalf("expected unexpected_disconnect degraded state, got: %+v", dropSnap)
	}
	if dropSnap.Traffic.DownloadSamples == nil || dropSnap.Traffic.UploadSamples == nil {
		t.Fatal("traffic sample slices must never be nil after forced disconnect")
	}

	// 3. Test credential_rejected classification on Retry.
	if err := os.WriteFile(stateFile, []byte("reject_creds"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = ctrl.Retry(ctx)
	credSnap := waitForScenario(ScenarioCredentialRejected, 3*time.Second)
	if credSnap.DegradedReason != DegradedCredentialRejected || credSnap.Phase != PhaseDegraded {
		t.Fatalf("expected credential_rejected degraded state, got: %+v", credSnap)
	}
}

func TestDBusSNIPureGoProtocol(t *testing.T) {
	t.Parallel()

	if netw, addr, err := ParseDBusSessionAddress("unix:path=/run/user/1000/bus,guid=0123"); err != nil || netw != "unix" || addr != "/run/user/1000/bus" {
		t.Fatalf("ParseDBusSessionAddress = (%q, %q, %v)", netw, addr, err)
	}

	clientConn, serverConn := net.Pipe()
	defer func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
	}()

	var activated atomic.Bool
	var registeredName atomic.Value

	// Fake D-Bus daemon + StatusNotifierWatcher on serverConn.
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		br := bufio.NewReader(serverConn)
		// 1. SASL handshake: read NUL + AUTH EXTERNAL, reply OK, read BEGIN.
		authLine, err := br.ReadString('\n')
		if err != nil || !strings.Contains(authLine, "AUTH EXTERNAL") {
			return
		}
		_, _ = io.WriteString(serverConn, "OK 0123456789abcdef0123456789abcdef\r\n")
		beginLine, err := br.ReadString('\n')
		if err != nil || !strings.HasPrefix(beginLine, "BEGIN") {
			return
		}

		for {
			msg, err := readDBusMessage(br)
			if err != nil {
				return
			}
			if msg.msgType != dbusTypeMethodCall {
				continue
			}
			switch msg.member {
			case "Hello":
				var b dbusWriter
				b.writeString(":1.42")
				_, _ = serverConn.Write(encodeDBusMessage(dbusMessage{
					msgType:     dbusTypeMethodReturn,
					serial:      1,
					replySerial: msg.serial,
					signature:   "s",
					body:        b.bytes(),
				}))
			case "RequestName":
				var b dbusWriter
				b.writeUint32(1)
				_, _ = serverConn.Write(encodeDBusMessage(dbusMessage{
					msgType:     dbusTypeMethodReturn,
					serial:      2,
					replySerial: msg.serial,
					signature:   "u",
					body:        b.bytes(),
				}))
			case "RegisterStatusNotifierItem":
				name, _ := readSingleDBusString(msg.body)
				registeredName.Store(name)
				_, _ = serverConn.Write(encodeDBusMessage(dbusMessage{
					msgType:     dbusTypeMethodReturn,
					serial:      3,
					replySerial: msg.serial,
				}))

				// Query IconPixmap property from the SNI client and verify its reply!
				var getBody dbusWriter
				getBody.writeString(sniInterface)
				getBody.writeString("IconPixmap")
				_, _ = serverConn.Write(encodeDBusMessage(dbusMessage{
					msgType:   dbusTypeMethodCall,
					serial:    10,
					path:      sniObjectPath,
					iface:     "org.freedesktop.DBus.Properties",
					member:    "Get",
					sender:    ":1.1",
					signature: "ss",
					body:      getBody.bytes(),
				}))
				if pixReply, rErr := readDBusMessage(br); rErr != nil || pixReply.msgType != dbusTypeMethodReturn || len(pixReply.body) < 32*32*4 {
					return
				}

				// Trigger Activate(0, 0) left-click on the tray icon!
				var actBody dbusWriter
				actBody.writeInt32(0)
				actBody.writeInt32(0)
				_, _ = serverConn.Write(encodeDBusMessage(dbusMessage{
					msgType:   dbusTypeMethodCall,
					serial:    11,
					path:      sniObjectPath,
					iface:     sniInterface,
					member:    "Activate",
					sender:    ":1.1",
					signature: "ii",
					body:      actBody.bytes(),
				}))
			}
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	demo := NewDemoController("test")
	sni, err := StartSNIOverConn(ctx, clientConn, demo.Snapshot(), SNICallbacks{
		OnOpenPanel: func() {
			activated.Store(true)
		},
	})
	if err != nil {
		t.Fatalf("StartSNIOverConn: %v", err)
	}
	defer func() { _ = sni.Close() }()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !activated.Load() {
		time.Sleep(20 * time.Millisecond)
	}
	if !activated.Load() {
		t.Fatal("expected SNI Activate call to invoke OnOpenPanel callback")
	}
	gotName, _ := registeredName.Load().(string)
	if !strings.HasPrefix(gotName, "org.kde.StatusNotifierItem-") {
		t.Fatalf("unexpected registered SNI service name: %q", gotName)
	}
	cancel()
	<-serverDone
}
