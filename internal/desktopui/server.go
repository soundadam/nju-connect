package desktopui

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

//go:embed web/index.html web/tokens.css web/app.css web/app.js web/favicon.svg
var embeddedWebFS embed.FS

const (
	sessionCookieName = "nju_desktop_session"
	csrfHeaderName    = "X-NJU-CSRF"
	maxJSONBodyBytes  = 16 * 1024
)

// ServerOptions configures the loopback control server.
type ServerOptions struct {
	ListenAddr string
	Controller Controller
}

// Server serves the authenticated Desktop Control Panel, SSE stream, and Auto-PAC on loopback.
type Server struct {
	controller    Controller
	listener      net.Listener
	httpServer    *http.Server
	port          int
	baseURL       string
	launchToken   string
	sessionSecret string
	csrfToken     string
	indexTemplate string
}

// NewServer binds a strict loopback listener (`127.0.0.1:<port>`) and initializes
// independent 32-byte cryptographic tokens for launch handoff, HttpOnly cookie, and CSRF.
func NewServer(opts ServerOptions) (*Server, error) {
	if opts.Controller == nil {
		return nil, errors.New("controller is required")
	}
	listenAddr := strings.TrimSpace(opts.ListenAddr)
	if listenAddr == "" {
		listenAddr = "127.0.0.1:0"
	}
	host, _, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return nil, fmt.Errorf("invalid listen address %q: %w", listenAddr, err)
	}
	if !isStrictLoopbackHost(host) {
		return nil, fmt.Errorf("refusing to bind non-loopback host %q; desktop control server is loopback-only", host)
	}

	launchToken, err := randomHex32()
	if err != nil {
		return nil, err
	}
	sessionSecret, err := randomHex32()
	if err != nil {
		return nil, err
	}
	csrfToken, err := randomHex32()
	if err != nil {
		return nil, err
	}

	rawHTML, err := embeddedWebFS.ReadFile("web/index.html")
	if err != nil {
		return nil, fmt.Errorf("read embedded index.html: %w", err)
	}

	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		return nil, fmt.Errorf("listen on %s: %w", listenAddr, err)
	}
	tcpAddr, ok := ln.Addr().(*net.TCPAddr)
	if !ok || !tcpAddr.IP.IsLoopback() {
		_ = ln.Close()
		return nil, errors.New("listener did not bind a loopback TCP address")
	}

	baseHost := "127.0.0.1"
	if tcpAddr.IP.To4() == nil {
		baseHost = "[::1]"
	}
	baseURL := fmt.Sprintf("http://%s:%d", baseHost, tcpAddr.Port)

	s := &Server{
		controller:    opts.Controller,
		listener:      ln,
		port:          tcpAddr.Port,
		baseURL:       baseURL,
		launchToken:   launchToken,
		sessionSecret: sessionSecret,
		csrfToken:     csrfToken,
		indexTemplate: string(rawHTML),
	}
	opts.Controller.SetPACURL(s.PACURL())

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealthz)
	mux.HandleFunc("/proxy.pac", s.handlePAC)
	mux.HandleFunc("/nju-campus.pac", s.handlePACDownload)
	mux.HandleFunc("/favicon.svg", s.handleAsset("web/favicon.svg", "image/svg+xml; charset=utf-8"))
	mux.HandleFunc("/favicon.png", s.handleFavicon)
	mux.HandleFunc("/launch", s.handleLaunch)
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/assets/tokens.css", s.handleAsset("web/tokens.css", "text/css; charset=utf-8"))
	mux.HandleFunc("/assets/app.css", s.handleAsset("web/app.css", "text/css; charset=utf-8"))
	mux.HandleFunc("/assets/app.js", s.handleAsset("web/app.js", "application/javascript; charset=utf-8"))

	mux.HandleFunc("/api/state", s.requireSession(s.handleGetState))
	mux.HandleFunc("/api/events", s.requireSession(s.handleEvents))
	mux.HandleFunc("/api/connect", s.requireMutation(s.handleConnect))
	mux.HandleFunc("/api/disconnect", s.requireMutation(s.handleDisconnect))
	mux.HandleFunc("/api/retry", s.requireMutation(s.handleRetry))
	mux.HandleFunc("/api/setup", s.requireMutation(s.handleSetup))
	mux.HandleFunc("/api/verify-code", s.requireMutation(s.handleVerifyCode))
	mux.HandleFunc("/api/oauth-callback", s.requireMutation(s.handleOAuthCallback))
	mux.HandleFunc("/api/forget-session", s.requireMutation(s.handleForgetSession))
	mux.HandleFunc("/api/open-oauth", s.requireMutation(s.handleOpenOAuth))
	mux.HandleFunc("/api/speedtest/probe", s.requireMutation(s.handleSpeedProbe))
	mux.HandleFunc("/api/speedtest/start", s.requireMutation(s.handleSpeedStart))
	mux.HandleFunc("/api/speedtest/install", s.requireMutation(s.handleSpeedInstall))
	mux.HandleFunc("/api/speedtest/cancel", s.requireMutation(s.handleSpeedCancel))
	mux.HandleFunc("/api/demo/scenario", s.requireMutation(s.handleDemoScenario))

	s.httpServer = &http.Server{
		Handler:           s.withHostGuard(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}
	return s, nil
}

func isStrictLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return false // Bind numeric loopback so IPv4/IPv6 ambiguity never occurs.
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func randomHex32() (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("crypto/rand failed: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

func constantTimeEquals(a, b string) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// Serve runs the HTTP server until Shutdown or Close is called.
func (s *Server) Serve() error {
	err := s.httpServer.Serve(s.listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Shutdown gracefully stops the HTTP server.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}

// BaseURL returns `http://127.0.0.1:<port>`.
func (s *Server) BaseURL() string { return s.baseURL }

// Port returns the bound TCP port.
func (s *Server) Port() int { return s.port }

// PACURL returns `http://127.0.0.1:<port>/proxy.pac`.
func (s *Server) PACURL() string { return s.baseURL + "/proxy.pac" }

// LaunchURL returns the one-step authenticated bootstrap URL (`/launch?token=<tok>`).
func (s *Server) LaunchURL() string {
	return s.baseURL + "/launch?token=" + s.launchToken
}

// CSRFToken exposes the instance CSRF token for in-process tests.
func (s *Server) CSRFToken() string { return s.csrfToken }

func (s *Server) withHostGuard(next http.Handler) http.Handler {
	allowedIPv4 := fmt.Sprintf("127.0.0.1:%d", s.port)
	allowedLocal := fmt.Sprintf("localhost:%d", s.port)
	allowedIPv6 := fmt.Sprintf("[::1]:%d", s.port)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")

		// Defend against DNS rebinding: Host must explicitly name our bound loopback port.
		host := strings.ToLower(strings.TrimSpace(r.Host))
		if host != allowedIPv4 && host != allowedLocal && host != allowedIPv6 {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) hasValidSession(r *http.Request) bool {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie == nil {
		return false
	}
	return constantTimeEquals(cookie.Value, s.sessionSecret)
}

func (s *Server) validateOrigin(r *http.Request) bool {
	if sfs := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); sfs != "" && sfs != "same-origin" && sfs != "none" {
		return false
	}
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		// Non-browser local callers must still supply cookie + X-NJU-CSRF; browser POSTs always send Origin.
		if referer := strings.TrimSpace(r.Header.Get("Referer")); referer != "" {
			return s.matchesLoopbackOrigin(referer)
		}
		return true
	}
	return s.matchesLoopbackOrigin(origin)
}

func (s *Server) matchesLoopbackOrigin(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "http" {
		return false
	}
	h := strings.ToLower(parsed.Host)
	return h == fmt.Sprintf("127.0.0.1:%d", s.port) ||
		h == fmt.Sprintf("localhost:%d", s.port) ||
		h == fmt.Sprintf("[::1]:%d", s.port)
}

func (s *Server) requireSession(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !s.hasValidSession(r) {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized: open nju-connect-desktop from the system tray")
			return
		}
		next(w, r)
	}
}

func (s *Server) requireMutation(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if !s.hasValidSession(r) {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized session")
			return
		}
		if !s.validateOrigin(r) {
			writeJSONError(w, http.StatusForbidden, "cross-origin request blocked")
			return
		}
		if !constantTimeEquals(strings.TrimSpace(r.Header.Get(csrfHeaderName)), s.csrfToken) {
			writeJSONError(w, http.StatusForbidden, "missing or invalid CSRF token")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
		next(w, r)
	}
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, `{"ok":true}`)
}

func (s *Server) handlePAC(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	snap := s.controller.Snapshot()
	w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = io.WriteString(w, GeneratePAC(snap.SOCKSListen))
}

func (s *Server) handlePACDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	snap := s.controller.Snapshot()
	w.Header().Set("Content-Type", "application/x-ns-proxy-autoconfig; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="nju-campus.pac"`)
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = io.WriteString(w, GeneratePAC(snap.SOCKSListen))
}

func (s *Server) handleFavicon(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	snap := s.controller.Snapshot()
	pngData, err := RenderTrayIconPNG(snap.IconState, 32)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(pngData)
}

func (s *Server) handleLaunch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	tok := r.URL.Query().Get("token")
	if !constantTimeEquals(tok, s.launchToken) {
		http.Error(w, "invalid launch token", http.StatusUnauthorized)
		return
	}

	// Optional demo scenario initialization prior to first render when running with --demo.
	if demoScen := strings.TrimSpace(r.URL.Query().Get("scenario")); demoScen != "" {
		if s.controller.Snapshot().DemoMode {
			_ = s.controller.SetDemoScenario(demoScen)
		}
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    s.sessionSecret,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})

	// Forward only whitelisted UI view parameters while scrubbing `token` from the URL bar.
	cleanQuery := url.Values{}
	for _, key := range []string{"lang", "theme", "expand", "tab", "nodemo", "oneshot"} {
		if v := strings.TrimSpace(r.URL.Query().Get(key)); v != "" && len(v) <= 32 {
			cleanQuery.Set(key, v)
		}
	}
	target := "/"
	if encoded := cleanQuery.Encode(); encoded != "" {
		target = "/?" + encoded
	}
	http.Redirect(w, r, target, http.StatusFound)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy",
		"default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	if !s.hasValidSession(r) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, "nju-connect-desktop: session required. Open the Control Panel from the system tray icon.\n")
		return
	}
	rendered := strings.Replace(s.indexTemplate, "{{CSRF_TOKEN}}", s.csrfToken, 1)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, rendered)
}

func (s *Server) handleAsset(path, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		data, err := embeddedWebFS.ReadFile(path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	}
}

func (s *Server) handleGetState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, s.controller.Snapshot())
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, unsub := s.controller.Subscribe()
	defer unsub()

	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepalive.C:
			if _, err := io.WriteString(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case snap, open := <-ch:
			if !open {
				return
			}
			payload, err := json.Marshal(snap)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "event: state\ndata: %s\n\n", payload); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Backend string `json:"backend"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	backend := BackendID(strings.TrimSpace(body.Backend))
	if !backend.Valid() {
		writeJSONError(w, http.StatusBadRequest, "invalid backend")
		return
	}
	if err := s.controller.ActivateBackend(r.Context(), backend); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.controller.Snapshot())
}

func (s *Server) handleDisconnect(w http.ResponseWriter, r *http.Request) {
	if err := s.controller.Disconnect(r.Context()); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.controller.Snapshot())
}

func (s *Server) handleRetry(w http.ResponseWriter, r *http.Request) {
	if err := s.controller.Retry(r.Context()); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.controller.Snapshot())
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	// Read into a zeroable byte buffer so the password can be scrubbed from memory immediately.
	raw, err := io.ReadAll(r.Body)
	defer clear(raw)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "unable to read setup request")
		return
	}
	var payload struct {
		Backend  string `json:"backend"`
		Server   string `json:"server"`
		Username string `json:"username"`
		AuthType string `json:"auth_type"`
		Password string `json:"password"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid setup JSON")
		return
	}
	pwBytes := []byte(payload.Password)
	payload.Password = ""
	req := SetupRequest{
		Backend:  BackendID(strings.TrimSpace(payload.Backend)),
		Server:   payload.Server,
		Username: payload.Username,
		AuthType: payload.AuthType,
		Password: pwBytes,
	}
	defer req.Clear()

	if err := s.controller.SaveSetup(r.Context(), req); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.controller.Snapshot())
}

func (s *Server) handleVerifyCode(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(r.Body)
	defer clear(raw)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "unable to read verification code")
		return
	}
	var payload struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	codeBytes := []byte(payload.Code)
	payload.Code = ""
	defer clear(codeBytes)

	if err := s.controller.SubmitVerificationCode(codeBytes); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.controller.Snapshot())
}

func (s *Server) handleOAuthCallback(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(r.Body)
	defer clear(raw)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "unable to read callback URL")
		return
	}
	var payload struct {
		CallbackURL string `json:"callback_url"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(raw), &payload); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := s.controller.SubmitOAuthCallback(payload.CallbackURL); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.controller.Snapshot())
}

func (s *Server) handleOpenOAuth(w http.ResponseWriter, _ *http.Request) {
	snap := s.controller.Snapshot()
	if snap.OAuthLoginURL == "" {
		writeJSONError(w, http.StatusBadRequest, "no active OAuth login URL")
		return
	}
	if err := OpenExternalHTTPSURL(snap.OAuthLoginURL); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"opened": true})
}

func (s *Server) handleForgetSession(w http.ResponseWriter, r *http.Request) {
	if err := s.controller.ForgetSession(r.Context()); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.controller.Snapshot())
}

func (s *Server) handleSpeedProbe(w http.ResponseWriter, _ *http.Request) {
	go func() { _ = s.controller.ProbeCampusSpeed(context.Background()) }()
	writeJSON(w, http.StatusOK, s.controller.Snapshot())
}

func (s *Server) handleSpeedStart(w http.ResponseWriter, r *http.Request) {
	if err := s.controller.StartCampusSpeedTest(r.Context()); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.controller.Snapshot())
}

func (s *Server) handleSpeedInstall(w http.ResponseWriter, r *http.Request) {
	if err := s.controller.InstallSpeedTestComponent(r.Context()); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.controller.Snapshot())
}

func (s *Server) handleSpeedCancel(w http.ResponseWriter, _ *http.Request) {
	if err := s.controller.CancelCampusSpeedTest(); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.controller.Snapshot())
}

func (s *Server) handleDemoScenario(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Scenario string `json:"scenario"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := s.controller.SetDemoScenario(body.Scenario); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.controller.Snapshot())
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
