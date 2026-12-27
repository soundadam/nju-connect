package desktopui

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// SetupRequest carries non-persisted setup parameters from the UI to `nju-connect setup`.
type SetupRequest struct {
	Backend  BackendID
	Server   string
	Username string
	AuthType string
	Password []byte
}

// Clear zeroes any secret bytes held by SetupRequest.
func (r *SetupRequest) Clear() {
	if len(r.Password) > 0 {
		clear(r.Password)
		r.Password = nil
	}
}

// Controller drives either the real `nju-connect` CLI or `--demo` simulation.
type Controller interface {
	Start(ctx context.Context)
	Close() error
	SetPACURL(pacURL string)
	Snapshot() PanelSnapshot
	Subscribe() (<-chan PanelSnapshot, func())

	ActivateBackend(ctx context.Context, backend BackendID) error
	Disconnect(ctx context.Context) error
	Retry(ctx context.Context) error
	SaveSetup(ctx context.Context, req SetupRequest) error
	SubmitVerificationCode(code []byte) error
	SubmitOAuthCallback(callbackURL string) error
	ForgetSession(ctx context.Context) error

	ProbeCampusSpeed(ctx context.Context) error
	StartCampusSpeedTest(ctx context.Context) error
	InstallSpeedTestComponent(ctx context.Context) error
	CancelCampusSpeedTest() error

	// SetDemoScenario is available only when DemoMode is enabled.
	SetDemoScenario(name string) error
}

// Broadcaster fans out PanelSnapshot updates to SSE clients and the OS system tray.
type Broadcaster struct {
	mu      sync.Mutex
	nextID  int
	clients map[int]chan PanelSnapshot
}

func newBroadcaster() *Broadcaster {
	return &Broadcaster{
		clients: make(map[int]chan PanelSnapshot),
	}
}

func (b *Broadcaster) Subscribe(initial PanelSnapshot) (<-chan PanelSnapshot, func()) {
	ch := make(chan PanelSnapshot, 8)
	ch <- initial.Clone()

	b.mu.Lock()
	id := b.nextID
	b.nextID++
	b.clients[id] = ch
	b.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			b.mu.Lock()
			delete(b.clients, id)
			close(ch)
			b.mu.Unlock()
		})
	}
	return ch, unsubscribe
}

func (b *Broadcaster) Publish(snap PanelSnapshot) {
	cloned := snap.Clone()
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, ch := range b.clients {
		select {
		case ch <- cloned:
		default:
			// Drop oldest queued frame so slow UI clients always receive the latest state.
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- cloned:
			default:
			}
		}
	}
}

// DiscoverHelper locates the `nju-connect` CLI binary without shelling out.
func DiscoverHelper(explicitPath string) (string, bool) {
	candidates := make([]string, 0, 8)
	if trimmed := strings.TrimSpace(explicitPath); trimmed != "" {
		candidates = append(candidates, trimmed)
	}
	if envPath := strings.TrimSpace(os.Getenv("NJU_CONNECT_HELPER")); envPath != "" {
		candidates = append(candidates, envPath)
	}
	if selfPath, err := os.Executable(); err == nil {
		dir := filepath.Dir(selfPath)
		for _, name := range helperExecutableNames() {
			candidates = append(candidates,
				filepath.Join(dir, name),
				filepath.Join(dir, "..", "Helpers", name),
			)
		}
	}
	for _, candidate := range candidates {
		if isExecutableFile(candidate) {
			if abs, err := filepath.Abs(candidate); err == nil {
				return abs, true
			}
			return candidate, true
		}
	}
	for _, name := range helperExecutableNames() {
		if found, err := exec.LookPath(name); err == nil && isExecutableFile(found) {
			return found, true
		}
	}
	return "", false
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode()&0o111 != 0
}

// CLIControllerOptions configures a CLIController.
type CLIControllerOptions struct {
	Version    string
	HelperPath string
	Env        []string
}

// CLIController drives the strong CLI contract of `nju-connect`.
type CLIController struct {
	mu          sync.Mutex
	version     string
	helperPath  string
	env         []string
	pacURL      string
	broadcaster *Broadcaster

	state   PanelSnapshot
	traffic TrafficTracker

	rootCtx    context.Context
	rootCancel context.CancelFunc
	wg         sync.WaitGroup

	// Active foreground/background connect child process
	connectGen     uint64
	connectCmd     *exec.Cmd
	connectStdin   io.WriteCloser
	connectCancel  context.CancelFunc
	connectHandOff bool
	userStopping   bool
	switchingTo    BackendID

	// Active speedtest process
	speedCmd     *exec.Cmd
	speedCancel  context.CancelFunc
	speedRunning bool
	probing      bool
}

// NewCLIController constructs a strict CLI-contract desktop controller.
func NewCLIController(opts CLIControllerOptions) *CLIController {
	ver := strings.TrimSpace(opts.Version)
	if ver == "" {
		ver = "dev"
	}
	helper, ok := DiscoverHelper(opts.HelperPath)
	catalog := DefaultBackendCatalog()
	helperStatus := "missing"
	if ok {
		helperStatus = filepath.Base(helper)
	}

	initial := PanelSnapshot{
		Version:            ver,
		Platform:           runtime.GOOS + "/" + runtime.GOARCH,
		DemoMode:           false,
		HelperAvailable:    ok,
		HelperStatus:       helperStatus,
		Configured:         false,
		Scenario:           ScenarioStopped,
		Phase:              PhaseStopped,
		IconState:          IconInactive,
		ServiceEnabled:     false,
		Backend:            catalog.DefaultBackend(),
		GatewayServer:      "vpn.nju.edu.cn",
		PasswordState:      "missing",
		ATrustSessionState: "missing",
		SOCKSListen:        DefaultSOCKSListen,
		AccessEvidence:     "unknown",
		Catalog:            catalog,
		Traffic: TrafficView{
			UploadSamples:   []float64{},
			DownloadSamples: []float64{},
		},
		SpeedTest: SpeedTestView{
			Phase:           "idle",
			Reachability:    "unknown",
			Message:         "speed.nju.edu.cn",
			LatencySamples:  []float64{},
			DownloadSamples: []float64{},
			UploadSamples:   []float64{},
		},
		Ecosystem: GenerateEcosystemSnippets(DefaultSOCKSListen, ""),
	}
	if !ok {
		initial.Scenario = ScenarioTransportFailed
		initial.Phase = PhaseDegraded
		initial.IconState = IconNeedsAttention
		initial.DegradedReason = DegradedConnectFailed
		initial.ActionMessage = "The nju-connect CLI binary was not found next to nju-connect-desktop or in PATH."
	}

	ctx, cancel := context.WithCancel(context.Background())
	return &CLIController{
		version:     ver,
		helperPath:  helper,
		env:         opts.Env,
		broadcaster: newBroadcaster(),
		state:       initial,
		rootCtx:     ctx,
		rootCancel:  cancel,
	}
}

func (c *CLIController) Start(ctx context.Context) {
	if ctx != nil {
		go func() {
			select {
			case <-ctx.Done():
				_ = c.Close()
			case <-c.rootCtx.Done():
			}
		}()
	}

	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		c.bootstrapAndMonitor()
	}()
}

func (c *CLIController) Close() error {
	c.rootCancel()
	c.mu.Lock()
	if c.speedCancel != nil {
		c.speedCancel()
	}
	// Note: EasyConnect background runtime persists independently unless Disconnect() is called;
	// an owned foreground aTrust child terminates when the desktop host exits.
	if c.connectCancel != nil && c.connectCmd != nil && c.connectCmd.Process != nil {
		c.userStopping = true
		_ = interruptOrTerminateProcess(c.connectCmd.Process)
		c.connectCancel()
	}
	c.mu.Unlock()
	c.wg.Wait()
	return nil
}

func (c *CLIController) SetPACURL(pacURL string) {
	c.mu.Lock()
	c.pacURL = pacURL
	c.state.Ecosystem = GenerateEcosystemSnippets(c.state.SOCKSListen, c.pacURL)
	snap := c.state.Clone()
	c.mu.Unlock()
	c.broadcaster.Publish(snap)
}

func (c *CLIController) Snapshot() PanelSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state.Clone()
}

func (c *CLIController) Subscribe() (<-chan PanelSnapshot, func()) {
	return c.broadcaster.Subscribe(c.Snapshot())
}

func (c *CLIController) SetDemoScenario(string) error {
	return errors.New("demo scenario switching is only available with --demo")
}

func (c *CLIController) helper() (string, error) {
	c.mu.Lock()
	cur := c.helperPath
	c.mu.Unlock()
	if cur != "" && isExecutableFile(cur) {
		return cur, nil
	}
	found, ok := DiscoverHelper("")
	if !ok {
		return "", errors.New("The nju-connect CLI helper was not found. Place nju-connect next to nju-connect-desktop or set NJU_CONNECT_HELPER.")
	}
	c.mu.Lock()
	c.helperPath = found
	c.state.HelperAvailable = true
	c.state.HelperStatus = filepath.Base(found)
	c.mu.Unlock()
	return found, nil
}

func (c *CLIController) childEnv() []string {
	base := c.env
	if len(base) == 0 {
		base = os.Environ()
	}
	out := make([]string, 0, len(base)+2)
	for _, kv := range base {
		if strings.HasPrefix(kv, "NJU_CONNECT_DEBUG=") {
			// Never set NJU_CONNECT_DEBUG=1 from GUI; docs/cli-contract.md notes
			// debug logs break one-line stderr guarantees.
			continue
		}
		out = append(out, kv)
	}
	out = append(out, "NJU_CONNECT_ACCESSIBLE=1")
	return out
}

func (c *CLIController) runCapture(ctx context.Context, timeout time.Duration, args ...string) ([]byte, int, string, error) {
	helper, err := c.helper()
	if err != nil {
		return nil, 127, err.Error(), err
	}
	runCtx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(runCtx, helper, args...)
	configureChildCommand(cmd)
	cmd.Env = c.childEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	errText := sanitizeLine(stderr.String())
	exitCode := 0
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = 127
		}
	}
	return stdout.Bytes(), exitCode, errText, runErr
}

func sanitizeLine(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return ""
	}
	lines := strings.Split(trimmed, "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if len(last) > 280 {
		return last[:280] + "…"
	}
	return last
}

func (c *CLIController) bootstrapAndMonitor() {
	c.refreshMetadata(c.rootCtx)
	c.refreshStatusOnce(c.rootCtx)
	c.loadSpeedTestInitial(c.rootCtx)
	go func() {
		_ = c.ProbeCampusSpeed(c.rootCtx)
	}()

	// Continuous watch / poll loop:
	// Runs `status --json --watch` while a runtime is active or available,
	// and falls back to 2.5s `status --json` checks when stopped so external CLI
	// `nju-connect connect` or forced disconnects are detected immediately.
	ticker := time.NewTicker(2500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-c.rootCtx.Done():
			return
		default:
		}

		c.mu.Lock()
		active := c.state.ServiceEnabled || c.state.Phase == PhaseConnected || c.state.Phase == PhaseReconnect
		hasHelper := c.state.HelperAvailable
		c.mu.Unlock()

		if hasHelper && active {
			c.runStatusWatchSession(c.rootCtx)
			// Immediately inspect status when `--watch` exits (e.g. runtime stopped unexpectedly).
			c.refreshStatusOnce(c.rootCtx)
		}

		select {
		case <-c.rootCtx.Done():
			return
		case <-ticker.C:
			c.refreshStatusOnce(c.rootCtx)
		}
	}
}

func (c *CLIController) refreshMetadata(ctx context.Context) {
	if out, code, _, _ := c.runCapture(ctx, 5*time.Second, "backends", "--json"); code == 0 {
		if cat, err := DecodeBackendCatalog(out); err == nil {
			c.mu.Lock()
			c.state.Catalog = cat
			if !c.state.ServiceEnabled && !cat.Has(c.state.Backend) {
				c.state.Backend = cat.DefaultBackend()
			}
			if c.state.SOCKSListen == "" || c.state.SOCKSListen == DefaultSOCKSListen {
				if _, _, norm := NormalizeSOCKSListen(cat.SOCKSListen); norm != "" {
					c.state.SOCKSListen = norm
				}
			}
			c.syncGatewayLocked()
			c.state.Ecosystem = GenerateEcosystemSnippets(c.state.SOCKSListen, c.pacURL)
			snap := c.state.Clone()
			c.mu.Unlock()
			c.broadcaster.Publish(snap)
		}
	}

	if out, code, _, _ := c.runCapture(ctx, 5*time.Second, "account", "show", "--json"); code == 0 {
		if info, err := DecodeAccountInfo(out); err == nil {
			c.mu.Lock()
			c.applyAccountInfoLocked(info)
			snap := c.state.Clone()
			c.mu.Unlock()
			c.broadcaster.Publish(snap)
		}
	}
}

func (c *CLIController) applyAccountInfoLocked(info AccountInfoPayload) {
	c.state.PasswordState = info.Password
	c.state.ATrustSessionState = info.ATrustSession
	if info.Configuration == "ready" {
		if BackendID(info.Backend).Valid() && !c.state.ServiceEnabled && !c.state.PerformingAction {
			c.state.Backend = BackendID(info.Backend)
		}
		if info.Server != "" {
			c.state.GatewayServer = info.Server
		}
		c.state.Username = info.Username
		c.state.AuthType = info.AuthType
	}
	c.syncGatewayLocked()
}

func (c *CLIController) syncGatewayLocked() {
	if strings.TrimSpace(c.state.GatewayServer) == "" {
		if desc, ok := c.state.Catalog.Descriptor(c.state.Backend); ok && desc.DefaultGateway != "" {
			c.state.GatewayServer = desc.DefaultGateway
		} else {
			c.state.GatewayServer = "vpn.nju.edu.cn"
		}
	}
}

func (c *CLIController) refreshStatusOnce(ctx context.Context) {
	out, _, errText, err := c.runCapture(ctx, 5*time.Second, "status", "--json")
	if len(bytes.TrimSpace(out)) == 0 {
		if err != nil {
			c.mu.Lock()
			if !c.state.HelperAvailable {
				c.setScenarioLocked(ScenarioTransportFailed)
				c.state.DegradedReason = DegradedConnectFailed
				c.state.ActionMessage = errText
				snap := c.state.Clone()
				c.mu.Unlock()
				c.broadcaster.Publish(snap)
				return
			}
			c.mu.Unlock()
		}
		return
	}
	status, decErr := DecodeRuntimeStatus(out)
	if decErr != nil {
		return
	}
	configured := true
	if !status.Running {
		configured = c.checkDoctorReady(ctx)
	}
	c.applyRuntimeStatus(status, configured)
}

func (c *CLIController) checkDoctorReady(ctx context.Context) bool {
	out, _, _, _ := c.runCapture(ctx, 5*time.Second, "doctor", "--json")
	if doc, err := DecodeDoctor(out); err == nil {
		return doc.Ready
	}
	return false
}

func (c *CLIController) runStatusWatchSession(ctx context.Context) {
	helper, err := c.helper()
	if err != nil {
		return
	}
	watchCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	cmd := exec.CommandContext(watchCtx, helper, "status", "--json", "--watch")
	configureChildCommand(cmd)
	cmd.Env = c.childEnv()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return
	}

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 16*1024), 256*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		status, err := DecodeRuntimeStatus(line)
		if err != nil {
			continue
		}
		configured := true
		if !status.Running {
			configured = c.checkDoctorReady(ctx)
		}
		c.applyRuntimeStatus(status, configured)
		if !status.Running {
			break
		}
	}
	cancel()
	_ = cmd.Wait()
}

func (c *CLIController) applyRuntimeStatus(status RuntimeStatusPayload, configured bool) {
	var triggerProbe bool
	c.mu.Lock()
	c.state.HelperAvailable = true
	c.state.Configured = configured

	if status.Running {
		wasConnected := c.state.Scenario == ScenarioConnected
		if owner, ok := status.Backend(); ok && !c.state.PerformingAction {
			c.state.Backend = owner
			c.syncGatewayLocked()
		}
		c.state.ServiceEnabled = true
		c.state.DegradedReason = DegradedNone
		c.state.MFADestination = ""
		c.state.OAuthLoginURL = ""
		switch status.State {
		case "connected":
			c.setScenarioLocked(ScenarioConnected)
			if c.state.ActionMessage == "Starting service…" || c.state.ActionMessage == "Reconnecting…" {
				c.state.ActionMessage = ""
			}
			if !wasConnected {
				triggerProbe = true
			}
		case "reconnecting":
			c.setScenarioLocked(ScenarioReconnecting)
		default:
			if c.state.Scenario != ScenarioWaitingMFA && c.state.Scenario != ScenarioWaitingOAuth {
				c.setScenarioLocked(ScenarioConnecting)
			}
		}
		if status.SOCKSListen != "" {
			_, _, norm := NormalizeSOCKSListen(status.SOCKSListen)
			if norm != c.state.SOCKSListen {
				c.state.SOCKSListen = norm
				c.state.Ecosystem = GenerateEcosystemSnippets(c.state.SOCKSListen, c.pacURL)
			}
		}
		if status.AccessEvidence != "" {
			c.state.AccessEvidence = status.AccessEvidence
		}
		c.traffic.Update(status.Traffic, time.Now().UnixMilli())
		c.state.Traffic = c.traffic.View()
		snap := c.state.Clone()
		c.mu.Unlock()
		c.broadcaster.Publish(snap)
		if triggerProbe {
			go func() { _ = c.ProbeCampusSpeed(c.rootCtx) }()
		}
		return
	}

	// status.Running == false
	if c.state.PerformingAction || c.connectCmd != nil {
		// Connect attempt or intentional switch/stop is in flight; let its handler drive state.
		c.mu.Unlock()
		return
	}

	wasActive := c.state.ServiceEnabled && (c.state.Scenario == ScenarioConnected || c.state.Scenario == ScenarioReconnecting)
	if wasActive && !c.userStopping {
		// Forced-Disconnect Resilience: background EasyConnect runtime dropped unexpectedly!
		c.state.ServiceEnabled = false
		c.setScenarioLocked(ScenarioTransportFailed)
		c.state.DegradedReason = DegradedUnexpectedDisconnect
		c.state.ActionMessage = "VPN session ended unexpectedly. Reconnect to restore campus SOCKS5 routing."
		// Zero live rate & active count while preserving clean slice semantics (never blank/NaN).
		c.traffic.ResetCountersKeepHistory(false)
		c.state.Traffic = c.traffic.View()
		snap := c.state.Clone()
		c.mu.Unlock()
		c.broadcaster.Publish(snap)
		return
	}

	// Preserve existing degraded state until the user acts (Retry / Reset / Off).
	if c.state.Phase == PhaseDegraded {
		c.mu.Unlock()
		return
	}

	c.state.ServiceEnabled = false
	if configured {
		c.setScenarioLocked(ScenarioStopped)
	} else {
		c.setScenarioLocked(ScenarioSetup)
	}
	c.traffic.ResetCountersKeepHistory(false)
	c.state.Traffic = c.traffic.View()
	snap := c.state.Clone()
	c.mu.Unlock()
	c.broadcaster.Publish(snap)
}

func (c *CLIController) setScenarioLocked(s Scenario) {
	c.state.Scenario = s
	c.state.Phase = PhaseForScenario(s)
	c.state.IconState = IconStateForScenario(s)
}

// SaveSetup runs `nju-connect setup --backend ... --password-stdin` (or `configure` for OAuth without password)
// and starts a connection immediately on success.
func (c *CLIController) SaveSetup(ctx context.Context, req SetupRequest) error {
	defer req.Clear()
	if !req.Backend.Valid() {
		return errors.New("unknown backend")
	}
	server := strings.TrimSpace(req.Server)
	if server == "" {
		server = "vpn.nju.edu.cn"
	}
	username := strings.TrimSpace(req.Username)
	authType := strings.TrimSpace(req.AuthType)
	if strings.ContainsAny(server, "\r\n") || strings.ContainsAny(username, "\r\n") {
		return errors.New("invalid characters in account or gateway")
	}

	isATrustOAuth := req.Backend == BackendATrust && authType == "httpsOauth2" && len(req.Password) == 0
	if !isATrustOAuth {
		if username == "" {
			return errors.New("NJU account is required")
		}
		if len(bytes.TrimSpace(req.Password)) == 0 {
			return errors.New("VPN password is required")
		}
	}

	helper, err := c.helper()
	if err != nil {
		return err
	}

	c.mu.Lock()
	c.state.PerformingAction = true
	c.state.Backend = req.Backend
	c.state.GatewayServer = server
	if username != "" {
		c.state.Username = username
	}
	if authType != "" {
		c.state.AuthType = authType
	}
	c.state.DegradedReason = DegradedNone
	c.state.ActionMessage = "Saving configuration…"
	c.setScenarioLocked(ScenarioConnecting)
	snap := c.state.Clone()
	c.mu.Unlock()
	c.broadcaster.Publish(snap)

	// Ensure no active runtime blocks setup/configure.
	_ = c.stopRuntimeInternal(ctx)

	var setupErr error
	var errMsg string
	if isATrustOAuth {
		args := []string{"configure", "--backend", string(req.Backend), "--server", server, "--auth-type", "httpsOauth2"}
		if username != "" {
			args = append(args, "--username", username)
		}
		_, code, stderrText, runErr := c.runCapture(ctx, 15*time.Second, args...)
		if code != 0 || runErr != nil {
			errMsg = stderrText
			if errMsg == "" {
				errMsg = "Unable to configure aTrust OAuth."
			}
			setupErr = errors.New(errMsg)
		}
	} else {
		args := []string{
			"setup",
			"--backend", string(req.Backend),
			"--server", server,
			"--username", username,
			"--password-stdin",
		}
		if req.Backend == BackendATrust && authType != "" {
			args = append(args, "--auth-type", authType)
		}
		runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		cmd := exec.CommandContext(runCtx, helper, args...)
		configureChildCommand(cmd)
		cmd.Env = c.childEnv()
		stdin, pipeErr := cmd.StdinPipe()
		var stderr bytes.Buffer
		cmd.Stdout = io.Discard
		cmd.Stderr = &stderr
		if pipeErr != nil {
			cancel()
			setupErr = pipeErr
		} else if startErr := cmd.Start(); startErr != nil {
			cancel()
			setupErr = startErr
		} else {
			line := make([]byte, len(req.Password)+1)
			copy(line, req.Password)
			line[len(req.Password)] = '\n'
			req.Clear()
			_, writeErr := stdin.Write(line)
			clear(line)
			_ = stdin.Close()
			waitErr := cmd.Wait()
			cancel()
			if writeErr != nil || waitErr != nil {
				errMsg = sanitizeLine(stderr.String())
				if errMsg == "" {
					errMsg = "Unable to save account credentials."
				}
				setupErr = errors.New(errMsg)
			}
		}
	}

	if setupErr != nil {
		c.mu.Lock()
		c.state.PerformingAction = false
		c.state.ServiceEnabled = false
		c.setScenarioLocked(ScenarioSetup)
		c.state.ActionMessage = setupErr.Error()
		failSnap := c.state.Clone()
		c.mu.Unlock()
		c.broadcaster.Publish(failSnap)
		return setupErr
	}

	c.refreshMetadata(ctx)
	return c.startConnectFlow(req.Backend)
}

// ActivateBackend switches to backend (stopping any active runtime first) and connects.
func (c *CLIController) ActivateBackend(ctx context.Context, backend BackendID) error {
	if !backend.Valid() {
		return errors.New("unknown backend")
	}
	c.mu.Lock()
	if c.state.PerformingAction && c.connectCmd == nil {
		c.mu.Unlock()
		return errors.New("another action is in progress")
	}
	if c.state.ServiceEnabled && c.state.Backend == backend &&
		(c.state.Scenario == ScenarioConnected || c.state.Scenario == ScenarioConnecting || c.state.Scenario == ScenarioWaitingMFA || c.state.Scenario == ScenarioWaitingOAuth) {
		c.mu.Unlock()
		return nil
	}
	c.state.PerformingAction = true
	c.state.Backend = backend
	c.syncGatewayLocked()
	c.state.DegradedReason = DegradedNone
	c.state.MFADestination = ""
	c.state.OAuthLoginURL = ""
	c.state.ActionMessage = fmt.Sprintf("Starting %s…", backend.Title())
	c.setScenarioLocked(ScenarioConnecting)
	c.traffic.ResetCountersKeepHistory(false)
	c.state.Traffic = c.traffic.View()
	snap := c.state.Clone()
	c.mu.Unlock()
	c.broadcaster.Publish(snap)

	_ = c.stopRuntimeInternal(ctx)
	return c.startConnectFlow(backend)
}

func (c *CLIController) Retry(ctx context.Context) error {
	c.mu.Lock()
	target := c.state.Backend
	c.mu.Unlock()
	return c.ActivateBackend(ctx, target)
}

func (c *CLIController) startConnectFlow(backend BackendID) error {
	// Select backend in non-secret profile (`configure --backend <b>`).
	_, code, errText, _ := c.runCapture(c.rootCtx, 10*time.Second, "configure", "--backend", string(backend))
	if code != 0 {
		// If profile has no saved username yet (exit 2), guide user directly into inline Setup!
		c.mu.Lock()
		c.state.PerformingAction = false
		c.state.ServiceEnabled = false
		if strings.Contains(strings.ToLower(errText), "setup") || strings.Contains(strings.ToLower(errText), "username") || !c.state.Configured {
			c.setScenarioLocked(ScenarioSetup)
			c.state.ActionMessage = errText
		} else {
			c.setScenarioLocked(ScenarioTransportFailed)
			c.state.DegradedReason = DegradedConnectFailed
			if errText == "" {
				errText = fmt.Sprintf("Unable to select %s.", backend.Title())
			}
			c.state.ActionMessage = errText
		}
		snap := c.state.Clone()
		c.mu.Unlock()
		c.broadcaster.Publish(snap)
		return errors.New(c.Snapshot().ActionMessage)
	}

	background := backend == BackendEasyConnect
	return c.launchConnectChild(backend, background)
}

func (c *CLIController) launchConnectChild(backend BackendID, background bool) error {
	helper, err := c.helper()
	if err != nil {
		c.mu.Lock()
		c.state.PerformingAction = false
		c.state.ServiceEnabled = false
		c.setScenarioLocked(ScenarioTransportFailed)
		c.state.DegradedReason = DegradedConnectFailed
		c.state.ActionMessage = err.Error()
		snap := c.state.Clone()
		c.mu.Unlock()
		c.broadcaster.Publish(snap)
		return err
	}

	args := []string{"connect", "--verification-code-stdin"}
	if background {
		args = []string{"connect", "--background", "--verification-code-stdin"}
	}

	connCtx, connCancel := context.WithCancel(c.rootCtx)
	cmd := exec.CommandContext(connCtx, helper, args...)
	configureChildCommand(cmd)
	cmd.Env = c.childEnv()

	stdinPipe, err := cmd.StdinPipe()
	if err != nil {
		connCancel()
		return err
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		connCancel()
		return err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		connCancel()
		return err
	}

	c.mu.Lock()
	c.connectGen++
	gen := c.connectGen
	c.connectCmd = cmd
	c.connectStdin = stdinPipe
	c.connectCancel = connCancel
	c.connectHandOff = false
	c.userStopping = false
	c.state.PerformingAction = true
	c.state.ServiceEnabled = true
	c.state.Configured = true
	c.setScenarioLocked(ScenarioConnecting)
	snap := c.state.Clone()
	c.mu.Unlock()
	c.broadcaster.Publish(snap)

	if err := cmd.Start(); err != nil {
		connCancel()
		c.mu.Lock()
		if c.connectGen == gen {
			c.clearConnectLocked()
			c.state.PerformingAction = false
			c.state.ServiceEnabled = false
			c.setScenarioLocked(ScenarioTransportFailed)
			c.state.DegradedReason = DegradedConnectFailed
			c.state.ActionMessage = "Unable to launch nju-connect."
		}
		failSnap := c.state.Clone()
		c.mu.Unlock()
		c.broadcaster.Publish(failSnap)
		return err
	}

	var streamWG sync.WaitGroup
	var muBuf sync.Mutex
	var stdoutBuf, stderrBuf strings.Builder

	streamWG.Add(2)
	// Chunk-based stdout reader (detects foreground aTrust handoff immediately).
	go func() {
		defer streamWG.Done()
		buf := make([]byte, 1024)
		for {
			n, readErr := stdoutPipe.Read(buf)
			if n > 0 {
				chunk := string(buf[:n])
				muBuf.Lock()
				stdoutBuf.WriteString(chunk)
				text := tailString(stdoutBuf.String(), 8192)
				muBuf.Unlock()
				c.inspectConnectStdout(gen, backend, background, text)
			}
			if readErr != nil {
				return
			}
		}
	}()

	// Chunk-based stderr reader (prompts like "Verification code: " and "Callback URL: "
	// have no trailing newline, so chunk reading detects them instantaneously).
	go func() {
		defer streamWG.Done()
		buf := make([]byte, 1024)
		for {
			n, readErr := stderrPipe.Read(buf)
			if n > 0 {
				chunk := string(buf[:n])
				muBuf.Lock()
				stderrBuf.WriteString(chunk)
				text := tailString(stderrBuf.String(), 8192)
				muBuf.Unlock()
				c.inspectConnectStderr(gen, text)
			}
			if readErr != nil {
				return
			}
		}
	}()

	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		waitErr := cmd.Wait()
		streamWG.Wait()
		connCancel()

		exitCode := 0
		if waitErr != nil {
			var exitErr *exec.ExitError
			if errors.As(waitErr, &exitErr) {
				exitCode = exitErr.ExitCode()
			} else {
				exitCode = 1
			}
		}
		muBuf.Lock()
		finalStderr := stderrBuf.String()
		muBuf.Unlock()

		c.handleConnectExit(gen, backend, background, exitCode, finalStderr)
	}()

	return nil
}

func tailString(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	return s[len(s)-maxBytes:]
}

func (c *CLIController) inspectConnectStdout(gen uint64, backend BackendID, background bool, text string) {
	if background {
		return
	}
	if (strings.Contains(text, "authentication: accepted") || strings.Contains(text, "authentication: resumed")) &&
		(backend != BackendATrust || strings.Contains(text, "backend: atrust")) {
		var publish bool
		var snap PanelSnapshot
		c.mu.Lock()
		if c.connectGen == gen && !c.connectHandOff {
			c.connectHandOff = true
			c.state.PerformingAction = false
			c.state.ServiceEnabled = true
			c.state.MFADestination = ""
			c.state.OAuthLoginURL = ""
			c.state.DegradedReason = DegradedNone
			c.state.ActionMessage = ""
			c.setScenarioLocked(ScenarioConnected)
			snap = c.state.Clone()
			publish = true
		}
		c.mu.Unlock()
		if publish {
			c.broadcaster.Publish(snap)
			go c.refreshStatusOnce(c.rootCtx)
		}
	}
}

func (c *CLIController) inspectConnectStderr(gen uint64, text string) {
	var publish bool
	var snap PanelSnapshot

	if prompted, loginURL := DetectOAuthPrompt(text); prompted {
		c.mu.Lock()
		if c.connectGen == gen && c.state.Scenario != ScenarioWaitingOAuth {
			c.state.PerformingAction = false
			c.state.OAuthLoginURL = loginURL
			c.state.ActionMessage = "Complete NJU Unified Authentication in your browser and paste the callback URL."
			c.setScenarioLocked(ScenarioWaitingOAuth)
			snap = c.state.Clone()
			publish = true
		}
		c.mu.Unlock()
		if publish {
			c.broadcaster.Publish(snap)
		}
		return
	}

	if prompted, dest := DetectVerificationPrompt(text); prompted {
		c.mu.Lock()
		if c.connectGen == gen && c.state.Scenario != ScenarioWaitingMFA {
			c.state.PerformingAction = false
			c.state.MFADestination = dest
			c.state.ActionMessage = "Enter the one-time verification code sent by the gateway."
			c.setScenarioLocked(ScenarioWaitingMFA)
			snap = c.state.Clone()
			publish = true
		}
		c.mu.Unlock()
		if publish {
			c.broadcaster.Publish(snap)
		}
	}
}

func (c *CLIController) handleConnectExit(gen uint64, backend BackendID, background bool, exitCode int, rawStderr string) {
	errLine := sanitizeLine(rawStderr)

	// Seamless fallback if an older Windows CLI binary doesn't support `connect --background` yet.
	if background && exitCode == 2 && strings.Contains(strings.ToLower(rawStderr), "background") {
		c.mu.Lock()
		sameGen := c.connectGen == gen && !c.userStopping
		if sameGen {
			c.clearConnectLocked()
		}
		c.mu.Unlock()
		if sameGen {
			_ = c.launchConnectChild(backend, false)
			return
		}
	}

	var triggerRefresh bool
	var snap PanelSnapshot
	var shouldPublish bool

	c.mu.Lock()
	if c.connectGen != gen {
		c.mu.Unlock()
		return
	}
	wasHandOff := c.connectHandOff
	wasUserStop := c.userStopping
	c.clearConnectLocked()

	if wasUserStop {
		c.state.PerformingAction = false
		c.state.ServiceEnabled = false
		c.setScenarioLocked(ScenarioStopped)
		c.state.ActionMessage = ""
		c.traffic.ResetCountersKeepHistory(false)
		c.state.Traffic = c.traffic.View()
		snap = c.state.Clone()
		shouldPublish = true
	} else if background && exitCode == 0 {
		// EasyConnect background runtime successfully handed off to detached `_native-runtime`!
		c.state.PerformingAction = false
		c.state.ServiceEnabled = true
		c.state.DegradedReason = DegradedNone
		c.state.MFADestination = ""
		c.state.OAuthLoginURL = ""
		c.state.ActionMessage = ""
		c.setScenarioLocked(ScenarioConnected)
		snap = c.state.Clone()
		shouldPublish = true
		triggerRefresh = true
	} else {
		// Either initial connect failed OR foreground runtime (e.g. aTrust) dropped unexpectedly after handoff!
		c.state.PerformingAction = false
		c.state.ServiceEnabled = false
		c.state.MFADestination = ""
		c.state.OAuthLoginURL = ""
		c.traffic.ResetCountersKeepHistory(false)
		c.state.Traffic = c.traffic.View()

		switch {
		case strings.Contains(rawStderr, `run "nju-connect setup"`):
			c.state.Configured = false
			c.setScenarioLocked(ScenarioSetup)
			c.state.ActionMessage = errLine
		case IsCredentialFailure(rawStderr):
			c.setScenarioLocked(ScenarioCredentialRejected)
			c.state.DegradedReason = DegradedCredentialRejected
			if errLine == "" {
				errLine = "Gateway rejected the saved username or password."
			}
			c.state.ActionMessage = errLine
		case IsSessionExpiredFailure(rawStderr):
			c.setScenarioLocked(ScenarioCredentialRejected)
			c.state.DegradedReason = DegradedSessionExpired
			if errLine == "" {
				errLine = "Saved aTrust session expired. Forget session or sign in again."
			}
			c.state.ActionMessage = errLine
		case wasHandOff:
			// Unexpected disconnect after a foreground runtime was already live!
			c.setScenarioLocked(ScenarioTransportFailed)
			c.state.DegradedReason = DegradedUnexpectedDisconnect
			if errLine == "" {
				errLine = "VPN session disconnected unexpectedly."
			}
			c.state.ActionMessage = errLine
		default:
			c.setScenarioLocked(ScenarioTransportFailed)
			c.state.DegradedReason = DegradedConnectFailed
			if errLine == "" {
				errLine = "Connection attempt failed."
			}
			c.state.ActionMessage = errLine
		}
		snap = c.state.Clone()
		shouldPublish = true
	}
	c.mu.Unlock()

	if shouldPublish {
		c.broadcaster.Publish(snap)
	}
	if triggerRefresh {
		c.refreshStatusOnce(c.rootCtx)
	}
}

func (c *CLIController) clearConnectLocked() {
	if c.connectStdin != nil {
		_ = c.connectStdin.Close()
		c.connectStdin = nil
	}
	c.connectCmd = nil
	c.connectCancel = nil
	c.connectHandOff = false
}

// SubmitVerificationCode pipes the one-time verification code to the active
// `connect --verification-code-stdin` child and immediately zeroes the slice.
func (c *CLIController) SubmitVerificationCode(code []byte) error {
	defer func() {
		if len(code) > 0 {
			clear(code)
		}
	}()
	trimmed := bytes.TrimSpace(code)
	if len(trimmed) == 0 || bytes.ContainsAny(trimmed, "\r\n") {
		return errors.New("enter a valid verification code")
	}

	c.mu.Lock()
	stdin := c.connectStdin
	if stdin == nil {
		c.mu.Unlock()
		return errors.New("no active verification request")
	}
	line := make([]byte, len(trimmed)+1)
	copy(line, trimmed)
	line[len(trimmed)] = '\n'
	clear(code)

	c.state.PerformingAction = true
	c.state.MFADestination = ""
	c.state.ActionMessage = "Verification code submitted. Waiting for gateway…"
	c.setScenarioLocked(ScenarioConnecting)
	snap := c.state.Clone()
	c.mu.Unlock()

	_, err := stdin.Write(line)
	clear(line)
	if err != nil {
		return fmt.Errorf("send verification code: %w", err)
	}
	c.broadcaster.Publish(snap)
	return nil
}

// SubmitOAuthCallback writes the pasted `/passport/v1/auth/httpsOauth2` callback URL
// to the active foreground `connect` child's stdin.
func (c *CLIController) SubmitOAuthCallback(callbackURL string) error {
	trimmed := strings.TrimSpace(callbackURL)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n ") {
		return errors.New("paste the full https:// callback URL")
	}
	c.mu.Lock()
	stdin := c.connectStdin
	if stdin == nil {
		c.mu.Unlock()
		return errors.New("no active OAuth sign-in request")
	}
	c.state.PerformingAction = true
	c.state.OAuthLoginURL = ""
	c.state.ActionMessage = "Callback submitted. Establishing aTrust tunnel…"
	c.setScenarioLocked(ScenarioConnecting)
	snap := c.state.Clone()
	c.mu.Unlock()

	if _, err := io.WriteString(stdin, trimmed+"\n"); err != nil {
		return fmt.Errorf("send OAuth callback: %w", err)
	}
	c.broadcaster.Publish(snap)
	return nil
}

func (c *CLIController) stopRuntimeInternal(ctx context.Context) error {
	c.mu.Lock()
	c.userStopping = true
	cmd := c.connectCmd
	cancel := c.connectCancel
	stdin := c.connectStdin
	c.connectStdin = nil
	c.mu.Unlock()

	if stdin != nil {
		_ = stdin.Close()
	}
	if cmd != nil && cmd.Process != nil {
		_ = interruptOrTerminateProcess(cmd.Process)
	}
	if cancel != nil {
		time.AfterFunc(1200*time.Millisecond, cancel)
	}
	_, code, errText, _ := c.runCapture(ctx, 8*time.Second, "disconnect")
	if code != 0 && errText != "" {
		return errors.New(errText)
	}
	return nil
}

// Disconnect stops any active foreground or background VPN runtime.
func (c *CLIController) Disconnect(ctx context.Context) error {
	c.mu.Lock()
	c.state.PerformingAction = true
	c.state.ActionMessage = "Stopping service…"
	snap := c.state.Clone()
	c.mu.Unlock()
	c.broadcaster.Publish(snap)

	err := c.stopRuntimeInternal(ctx)

	c.mu.Lock()
	c.state.PerformingAction = false
	c.state.ServiceEnabled = false
	c.state.DegradedReason = DegradedNone
	c.state.MFADestination = ""
	c.state.OAuthLoginURL = ""
	c.state.ActionMessage = ""
	if c.state.Configured {
		c.setScenarioLocked(ScenarioStopped)
	} else {
		c.setScenarioLocked(ScenarioSetup)
	}
	c.traffic.ResetCountersKeepHistory(false)
	c.state.Traffic = c.traffic.View()
	doneSnap := c.state.Clone()
	c.mu.Unlock()
	c.broadcaster.Publish(doneSnap)
	return err
}

// ForgetSession runs `nju-connect account forget --session`.
func (c *CLIController) ForgetSession(ctx context.Context) error {
	_, code, errText, _ := c.runCapture(ctx, 10*time.Second, "account", "forget", "--session")
	if code != 0 {
		if errText == "" {
			errText = "Unable to forget saved aTrust session."
		}
		return errors.New(errText)
	}
	c.refreshMetadata(ctx)
	c.mu.Lock()
	c.state.ATrustSessionState = "missing"
	c.state.ActionMessage = "Saved aTrust session cleared. Reconnect to sign in fresh."
	snap := c.state.Clone()
	c.mu.Unlock()
	c.broadcaster.Publish(snap)
	return nil
}

func (c *CLIController) loadSpeedTestInitial(ctx context.Context) {
	if out, _, _, err := c.runCapture(ctx, 5*time.Second, "speedtest", "component", "status", "--json"); err == nil || len(out) > 0 {
		if comp, decErr := DecodeComponentStatus(out); decErr == nil {
			c.mu.Lock()
			c.state.SpeedTest.ComponentInstalled = comp.Installed
			c.state.SpeedTest.ComponentVersion = comp.HelperVersion
			c.state.SpeedTest.ComponentReady = comp.DownloadReady
			c.mu.Unlock()
		}
	}
	if out, code, _, _ := c.runCapture(ctx, 5*time.Second, "speedtest", "last", "--json"); code == 0 {
		if res, err := DecodeSpeedTestResult(out); err == nil {
			c.mu.Lock()
			c.applySpeedTestResultLocked(res)
			snap := c.state.Clone()
			c.mu.Unlock()
			c.broadcaster.Publish(snap)
		}
	}
}

func (c *CLIController) applySpeedTestResultLocked(res CampusSpeedTestResult) {
	c.state.SpeedTest.Route = res.Route
	c.state.SpeedTest.DownloadMbps = cloneFloatPtr(res.DownloadMbps)
	c.state.SpeedTest.UploadMbps = cloneFloatPtr(res.UploadMbps)
	c.state.SpeedTest.PingMs = cloneFloatPtr(res.PingMs)
	c.state.SpeedTest.JitterMs = cloneFloatPtr(res.JitterMs)
	if res.DownloadMbps != nil && len(c.state.SpeedTest.DownloadSamples) == 0 {
		c.state.SpeedTest.DownloadSamples = []float64{*res.DownloadMbps}
	}
	if res.UploadMbps != nil && len(c.state.SpeedTest.UploadSamples) == 0 {
		c.state.SpeedTest.UploadSamples = []float64{*res.UploadMbps}
	}
	if res.Status == "success" {
		c.state.SpeedTest.Phase = "completed"
		c.state.SpeedTest.Reachability = "reachable"
		c.state.SpeedTest.Message = "Campus speed test complete."
	} else {
		c.state.SpeedTest.Phase = "failed"
		if res.Failure != nil && res.Failure.Message != "" {
			c.state.SpeedTest.Message = res.Failure.Message
		} else {
			c.state.SpeedTest.Message = "Campus speed test failed."
		}
	}
}

// ProbeCampusSpeed samples HTTP latency to `speed.nju.edu.cn` (3 rounds).
func (c *CLIController) ProbeCampusSpeed(ctx context.Context) error {
	c.mu.Lock()
	if c.probing || c.speedRunning || !c.state.HelperAvailable {
		c.mu.Unlock()
		return nil
	}
	c.probing = true
	route := "auto"
	if c.state.Scenario == ScenarioConnected {
		route = "nju-connect"
	}
	if len(c.state.SpeedTest.LatencySamples) == 0 {
		c.state.SpeedTest.Reachability = "probing"
	}
	snap := c.state.Clone()
	c.mu.Unlock()
	c.broadcaster.Publish(snap)

	defer func() {
		c.mu.Lock()
		c.probing = false
		c.mu.Unlock()
	}()

	var okCount int
	for i := 0; i < 3; i++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		out, code, _, _ := c.runCapture(ctx, 8*time.Second, "speedtest", "probe", "--route", route, "--json")
		if code == 0 {
			if probe, err := DecodeCampusProbe(out); err == nil && probe.Target == "speed.nju.edu.cn" {
				okCount++
				c.mu.Lock()
				if c.state.SpeedTest.Route != "" && c.state.SpeedTest.Route != probe.Route {
					c.state.SpeedTest.LatencySamples = nil
				}
				c.state.SpeedTest.Route = probe.Route
				c.state.SpeedTest.LatencySamples = appendBounded(c.state.SpeedTest.LatencySamples, probe.LatencyMs, MaxLatencySamples)
				med, minV, maxV := ComputeLatencyStats(c.state.SpeedTest.LatencySamples)
				c.state.SpeedTest.LatencyMs = med
				c.state.SpeedTest.LatencyMedianMs = med
				c.state.SpeedTest.LatencyMinMs = minV
				c.state.SpeedTest.LatencyMaxMs = maxV
				if med != nil && *med >= 750 {
					c.state.SpeedTest.Reachability = "slow"
				} else {
					c.state.SpeedTest.Reachability = "reachable"
				}
				pSnap := c.state.Clone()
				c.mu.Unlock()
				c.broadcaster.Publish(pSnap)
			}
		}
		if i < 2 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(400 * time.Millisecond):
			}
		}
	}

	if okCount == 0 {
		c.mu.Lock()
		c.state.SpeedTest.Reachability = "failed"
		if route == "nju-connect" {
			c.state.SpeedTest.Message = "speed.nju.edu.cn is unreachable through nju-connect."
		} else {
			c.state.SpeedTest.Message = "Direct campus route unavailable; connect VPN to test."
		}
		failSnap := c.state.Clone()
		c.mu.Unlock()
		c.broadcaster.Publish(failSnap)
	}
	return nil
}

// StartCampusSpeedTest runs `speedtest campus --route auto --json-events`.
func (c *CLIController) StartCampusSpeedTest(ctx context.Context) error {
	c.mu.Lock()
	if c.speedRunning {
		c.mu.Unlock()
		return errors.New("speed test is already running")
	}
	c.mu.Unlock()

	out, _, _, err := c.runCapture(ctx, 5*time.Second, "speedtest", "component", "status", "--json")
	if len(bytes.TrimSpace(out)) == 0 && err != nil {
		return err
	}
	comp, decErr := DecodeComponentStatus(out)
	if decErr != nil {
		return decErr
	}
	if !comp.Installed {
		c.mu.Lock()
		c.state.SpeedTest.ComponentInstalled = false
		c.state.SpeedTest.ComponentVersion = comp.HelperVersion
		c.state.SpeedTest.ComponentReady = comp.DownloadReady
		c.state.SpeedTest.Phase = "component_required"
		if comp.DownloadReady {
			c.state.SpeedTest.Message = "Speed-test helper required; click Install Helper to download."
		} else {
			c.state.SpeedTest.Message = "Install librespeed-cli-nju-connect helper to run bandwidth tests."
		}
		snap := c.state.Clone()
		c.mu.Unlock()
		c.broadcaster.Publish(snap)
		return nil
	}

	return c.launchSpeedTestStream("probing", "speedtest", "campus", "--route", "auto", "--json-events")
}

// InstallSpeedTestComponent runs `speedtest component install --yes --json-events` and starts the test.
func (c *CLIController) InstallSpeedTestComponent(_ context.Context) error {
	return c.launchSpeedTestStream("downloading", "speedtest", "component", "install", "--yes", "--json-events")
}

func (c *CLIController) launchSpeedTestStream(initialPhase string, args ...string) error {
	helper, err := c.helper()
	if err != nil {
		return err
	}
	runCtx, cancel := context.WithCancel(c.rootCtx)
	cmd := exec.CommandContext(runCtx, helper, args...)
	configureChildCommand(cmd)
	cmd.Env = c.childEnv()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return err
	}
	cmd.Stderr = io.Discard

	c.mu.Lock()
	if c.speedRunning {
		c.mu.Unlock()
		cancel()
		return errors.New("speed test already running")
	}
	c.speedRunning = true
	c.speedCmd = cmd
	c.speedCancel = cancel
	c.state.SpeedTest.Phase = initialPhase
	c.state.SpeedTest.ActiveTest = ""
	if initialPhase == "probing" {
		c.state.SpeedTest.DownloadSamples = []float64{}
		c.state.SpeedTest.UploadSamples = []float64{}
		c.state.SpeedTest.DownloadMbps = nil
		c.state.SpeedTest.UploadMbps = nil
		c.state.SpeedTest.Message = "Probing campus speed-test route…"
	} else {
		c.state.SpeedTest.ComponentProgress = 0
		c.state.SpeedTest.Message = "Downloading speed-test helper…"
	}
	snap := c.state.Clone()
	c.mu.Unlock()
	c.broadcaster.Publish(snap)

	if err := cmd.Start(); err != nil {
		cancel()
		c.mu.Lock()
		c.speedRunning = false
		c.speedCmd = nil
		c.speedCancel = nil
		c.state.SpeedTest.Phase = "failed"
		c.state.SpeedTest.Message = "Unable to start speed-test helper."
		failSnap := c.state.Clone()
		c.mu.Unlock()
		c.broadcaster.Publish(failSnap)
		return err
	}

	isInstall := initialPhase == "downloading"
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 0, 16*1024), 256*1024)
		for scanner.Scan() {
			ev, decErr := DecodeSpeedTestEvent(scanner.Bytes())
			if decErr != nil {
				continue
			}
			c.applySpeedTestEvent(ev)
		}
		waitErr := cmd.Wait()
		cancel()

		var chainRun bool
		c.mu.Lock()
		wasCancelled := runCtx.Err() != nil
		c.speedRunning = false
		c.speedCmd = nil
		c.speedCancel = nil
		if wasCancelled {
			c.state.SpeedTest.Phase = "idle"
			c.state.SpeedTest.ActiveTest = ""
			c.state.SpeedTest.Message = "Speed test cancelled."
		} else if isInstall && waitErr == nil {
			c.state.SpeedTest.ComponentInstalled = true
			chainRun = true
		} else if waitErr != nil && c.state.SpeedTest.Phase != "completed" && c.state.SpeedTest.Phase != "connection_required" {
			c.state.SpeedTest.Phase = "failed"
			if c.state.SpeedTest.Message == "" {
				c.state.SpeedTest.Message = "Campus speed test did not complete."
			}
		}
		endSnap := c.state.Clone()
		c.mu.Unlock()
		c.broadcaster.Publish(endSnap)

		if chainRun {
			_ = c.launchSpeedTestStream("probing", "speedtest", "campus", "--route", "auto", "--json-events")
		}
	}()
	return nil
}

func (c *CLIController) applySpeedTestEvent(ev CampusSpeedTestEvent) {
	c.mu.Lock()
	switch ev.Type {
	case "component_progress":
		c.state.SpeedTest.Phase = "downloading"
		if ev.Progress != nil {
			c.state.SpeedTest.ComponentProgress = *ev.Progress
		}
		if ev.Phase == "installing" {
			c.state.SpeedTest.Message = "Installing speed-test component…"
		} else {
			c.state.SpeedTest.Message = "Downloading speed-test component…"
		}
	case "measurement_progress":
		if ev.Route != "" {
			c.state.SpeedTest.Route = ev.Route
		}
		switch ev.Phase {
		case "probing", "route_selected":
			c.state.SpeedTest.Phase = "probing"
			c.state.SpeedTest.ActiveTest = ""
			c.state.SpeedTest.Message = "Probing campus route…"
		case "download":
			c.state.SpeedTest.Phase = "measuring"
			c.state.SpeedTest.Reachability = "reachable"
			c.state.SpeedTest.ActiveTest = "download"
			if ev.Mbps != nil {
				c.state.SpeedTest.DownloadMbps = cloneFloatPtr(ev.Mbps)
				c.state.SpeedTest.DownloadSamples = appendBounded(c.state.SpeedTest.DownloadSamples, *ev.Mbps, MaxTrafficSamples)
			}
			c.state.SpeedTest.Message = "Measuring download bandwidth…"
		case "upload":
			c.state.SpeedTest.Phase = "measuring"
			c.state.SpeedTest.Reachability = "reachable"
			c.state.SpeedTest.ActiveTest = "upload"
			if ev.Mbps != nil {
				c.state.SpeedTest.UploadMbps = cloneFloatPtr(ev.Mbps)
				c.state.SpeedTest.UploadSamples = appendBounded(c.state.SpeedTest.UploadSamples, *ev.Mbps, MaxTrafficSamples)
			}
			c.state.SpeedTest.Message = "Measuring upload bandwidth…"
		default:
			c.state.SpeedTest.Phase = "measuring"
		}
	case "result":
		if ev.Result != nil {
			c.state.SpeedTest.ActiveTest = ""
			c.applySpeedTestResultLocked(*ev.Result)
		}
	case "error":
		c.state.SpeedTest.ActiveTest = ""
		c.state.SpeedTest.Reachability = "failed"
		if ev.Error != nil && ev.Error.Code == "nju_connect_required" {
			c.state.SpeedTest.Phase = "connection_required"
			c.state.SpeedTest.Message = "Direct route unavailable; connect nju-connect first."
		} else {
			c.state.SpeedTest.Phase = "failed"
			if ev.Error != nil && ev.Error.Message != "" {
				c.state.SpeedTest.Message = ev.Error.Message
			} else {
				c.state.SpeedTest.Message = "Campus speed test failed."
			}
		}
	}
	snap := c.state.Clone()
	c.mu.Unlock()
	c.broadcaster.Publish(snap)
}

// CancelCampusSpeedTest interrupts an in-progress speedtest run.
func (c *CLIController) CancelCampusSpeedTest() error {
	c.mu.Lock()
	cmd := c.speedCmd
	cancel := c.speedCancel
	running := c.speedRunning
	c.mu.Unlock()
	if !running {
		return nil
	}
	if cmd != nil && cmd.Process != nil {
		_ = interruptOrTerminateProcess(cmd.Process)
	}
	if cancel != nil {
		cancel()
	}
	return nil
}
