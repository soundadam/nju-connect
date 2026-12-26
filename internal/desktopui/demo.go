package desktopui

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"strings"
	"sync"
	"time"
)

// DemoController implements Controller with deterministic, realistic campus traffic
// and lifecycle simulation (`nju-connect-desktop --demo`), mirroring `make macos-preview`.
type DemoController struct {
	mu          sync.Mutex
	broadcaster *Broadcaster
	pacURL      string
	state       PanelSnapshot
	traffic     TrafficTracker
	tickIndex   int

	rootCtx     context.Context
	rootCancel  context.CancelFunc
	speedCancel context.CancelFunc
	wg          sync.WaitGroup
}

// NewDemoController creates an interactive simulated desktop controller.
func NewDemoController(version string) *DemoController {
	if strings.TrimSpace(version) == "" {
		version = "dev"
	}
	ctx, cancel := context.WithCancel(context.Background())
	d := &DemoController{
		broadcaster: newBroadcaster(),
		rootCtx:     ctx,
		rootCancel:  cancel,
	}
	d.state = PanelSnapshot{
		Version:            version,
		Platform:           runtime.GOOS + "/" + runtime.GOARCH,
		DemoMode:           true,
		DemoScenario:       "connected",
		HelperAvailable:    true,
		HelperStatus:       "demo-simulator",
		Configured:         true,
		Scenario:           ScenarioConnected,
		Phase:              PhaseConnected,
		IconState:          IconConnected,
		ServiceEnabled:     true,
		Backend:            BackendEasyConnect,
		GatewayServer:      "vpn.nju.edu.cn",
		Username:           "221250001",
		AuthType:           "auth/psw",
		PasswordState:      "saved",
		ATrustSessionState: "saved",
		SOCKSListen:        DefaultSOCKSListen,
		AccessEvidence:     "available",
		Catalog:            DefaultBackendCatalog(),
		Ecosystem:          GenerateEcosystemSnippets(DefaultSOCKSListen, ""),
	}
	d.seedConnectedDemoDataLocked(BackendEasyConnect)
	return d
}

func (d *DemoController) seedConnectedDemoDataLocked(backend BackendID) {
	d.state.Backend = backend
	d.state.Configured = true
	d.state.ServiceEnabled = true
	d.state.PerformingAction = false
	d.state.DegradedReason = DegradedNone
	d.state.MFADestination = ""
	d.state.OAuthLoginURL = ""
	d.state.ActionMessage = ""
	d.state.Scenario = ScenarioConnected
	d.state.Phase = PhaseConnected
	d.state.IconState = IconConnected

	d.traffic.ResetCountersKeepHistory(false)
	for i := 0; i < MaxTrafficSamples; i++ {
		dl, ul := demoWaveSample(i)
		d.traffic.AppendRates(ul, dl)
	}
	d.tickIndex = MaxTrafficSamples
	d.traffic.uploadBytes = 4_812_880
	d.traffic.downloadBytes = 86_243_521
	d.traffic.activeConns = 4
	d.state.Traffic = d.traffic.View()

	latSamples := []float64{18, 16, 15, 14, 15, 14, 16, 15, 14, 15}
	med, minV, maxV := ComputeLatencyStats(latSamples)
	dlSamples := []float64{580, 690, 760, 812, 834, 842}
	ulSamples := []float64{420, 515, 575, 604, 615, 618}
	d.state.SpeedTest = SpeedTestView{
		Phase:              "completed",
		Reachability:       "reachable",
		Route:              "nju-connect",
		Message:            "Campus speed test complete.",
		ComponentInstalled: true,
		ComponentVersion:   "v1.0.13-campus.1",
		ComponentReady:     true,
		LatencyMs:          med,
		LatencyMedianMs:    med,
		LatencyMinMs:       minV,
		LatencyMaxMs:       maxV,
		LatencySamples:     latSamples,
		DownloadMbps:       floatPtr(842.1),
		UploadMbps:         floatPtr(617.8),
		PingMs:             floatPtr(14.6),
		JitterMs:           floatPtr(1.2),
		DownloadSamples:    dlSamples,
		UploadSamples:      ulSamples,
	}
}

func demoWaveSample(index int) (downloadBps, uploadBps float64) {
	x := float64(index)
	dl := 1_260_000 * (0.62 + 0.28*math.Sin(x*0.55) + 0.12*math.Cos(x*1.7))
	ul := 152_000 * (0.58 + 0.25*math.Cos(x*0.62) + 0.14*math.Sin(x*1.9))
	return dl, ul
}

func (d *DemoController) Start(ctx context.Context) {
	if ctx != nil {
		go func() {
			select {
			case <-ctx.Done():
				_ = d.Close()
			case <-d.rootCtx.Done():
			}
		}()
	}
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-d.rootCtx.Done():
				return
			case <-ticker.C:
				d.stepLiveTraffic()
			}
		}
	}()
}

func (d *DemoController) Close() error {
	d.rootCancel()
	d.mu.Lock()
	if d.speedCancel != nil {
		d.speedCancel()
	}
	d.mu.Unlock()
	d.wg.Wait()
	return nil
}

func (d *DemoController) stepLiveTraffic() {
	d.mu.Lock()
	if d.state.Scenario != ScenarioConnected {
		d.mu.Unlock()
		return
	}
	dl, ul := demoWaveSample(d.tickIndex)
	d.tickIndex++
	d.traffic.AppendRates(ul, dl)
	d.traffic.downloadBytes += uint64(dl)
	d.traffic.uploadBytes += uint64(ul)
	d.traffic.activeConns = 3 + (d.tickIndex % 3)
	d.state.Traffic = d.traffic.View()
	snap := d.state.Clone()
	d.mu.Unlock()
	d.broadcaster.Publish(snap)
}

func (d *DemoController) SetPACURL(pacURL string) {
	d.mu.Lock()
	d.pacURL = pacURL
	d.state.Ecosystem = GenerateEcosystemSnippets(d.state.SOCKSListen, d.pacURL)
	snap := d.state.Clone()
	d.mu.Unlock()
	d.broadcaster.Publish(snap)
}

func (d *DemoController) Snapshot() PanelSnapshot {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.state.Clone()
}

func (d *DemoController) Subscribe() (<-chan PanelSnapshot, func()) {
	return d.broadcaster.Subscribe(d.Snapshot())
}

func (d *DemoController) SetDemoScenario(name string) error {
	d.mu.Lock()
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "connected", "easyconnect":
		d.state.DemoScenario = "connected"
		d.seedConnectedDemoDataLocked(BackendEasyConnect)
	case "atrust", "connected_atrust":
		d.state.DemoScenario = "connected_atrust"
		d.seedConnectedDemoDataLocked(BackendATrust)
	case "stopped", "off":
		d.state.DemoScenario = "stopped"
		d.state.ServiceEnabled = false
		d.state.PerformingAction = false
		d.state.DegradedReason = DegradedNone
		d.state.ActionMessage = ""
		d.state.Scenario = ScenarioStopped
		d.state.Phase = PhaseStopped
		d.state.IconState = IconInactive
		d.traffic.ResetCountersKeepHistory(false)
		d.state.Traffic = d.traffic.View()
	case "waiting_mfa", "mfa":
		d.state.DemoScenario = "waiting_mfa"
		d.state.ServiceEnabled = true
		d.state.PerformingAction = false
		d.state.DegradedReason = DegradedNone
		d.state.MFADestination = "+86 138****5021"
		d.state.OAuthLoginURL = ""
		d.state.ActionMessage = "Enter the one-time verification code sent by the gateway."
		d.state.Scenario = ScenarioWaitingMFA
		d.state.Phase = PhaseWaitingMFA
		d.state.IconState = IconInProgress
	case "waiting_oauth", "oauth":
		d.state.DemoScenario = "waiting_oauth"
		d.state.Backend = BackendATrust
		d.state.ServiceEnabled = true
		d.state.PerformingAction = false
		d.state.DegradedReason = DegradedNone
		d.state.MFADestination = ""
		d.state.OAuthLoginURL = "https://authserver.nju.edu.cn/authserver/login?service=https%3A%2F%2Fvpn.nju.edu.cn%2Fpassport%2Fv1%2Fauth%2FhttpsOauth2"
		d.state.ActionMessage = "Complete NJU Unified Authentication and paste the callback URL."
		d.state.Scenario = ScenarioWaitingOAuth
		d.state.Phase = PhaseWaitingAuth
		d.state.IconState = IconInProgress
	case "forced_disconnect", "transport_failed":
		d.state.DemoScenario = "forced_disconnect"
		d.state.ServiceEnabled = false
		d.state.PerformingAction = false
		d.state.MFADestination = ""
		d.state.OAuthLoginURL = ""
		d.state.DegradedReason = DegradedUnexpectedDisconnect
		d.state.ActionMessage = "VPN session ended unexpectedly (peer gateway reset). Reconnect to restore campus SOCKS5 routing."
		d.state.Scenario = ScenarioTransportFailed
		d.state.Phase = PhaseDegraded
		d.state.IconState = IconNeedsAttention
		d.traffic.ResetCountersKeepHistory(false)
		d.state.Traffic = d.traffic.View()
	case "credential_rejected":
		d.state.DemoScenario = "credential_rejected"
		d.state.ServiceEnabled = false
		d.state.PerformingAction = false
		d.state.MFADestination = ""
		d.state.OAuthLoginURL = ""
		d.state.DegradedReason = DegradedCredentialRejected
		d.state.ActionMessage = `credential_rejected: gateway rejected the username or password; run "nju-connect account set-password"`
		d.state.Scenario = ScenarioCredentialRejected
		d.state.Phase = PhaseDegraded
		d.state.IconState = IconNeedsAttention
		d.traffic.ResetCountersKeepHistory(false)
		d.state.Traffic = d.traffic.View()
	case "setup":
		d.state.DemoScenario = "setup"
		d.state.Configured = false
		d.state.ServiceEnabled = false
		d.state.PerformingAction = false
		d.state.DegradedReason = DegradedNone
		d.state.ActionMessage = ""
		d.state.Scenario = ScenarioSetup
		d.state.Phase = PhaseStopped
		d.state.IconState = IconNeedsAttention
		d.traffic.ResetCountersKeepHistory(false)
		d.state.Traffic = d.traffic.View()
	default:
		d.mu.Unlock()
		return fmt.Errorf("unknown demo scenario %q", name)
	}
	snap := d.state.Clone()
	d.mu.Unlock()
	d.broadcaster.Publish(snap)
	return nil
}

func (d *DemoController) ActivateBackend(_ context.Context, backend BackendID) error {
	if !backend.Valid() {
		return errors.New("unknown backend")
	}
	d.mu.Lock()
	d.state.Backend = backend
	d.state.PerformingAction = true
	d.state.ServiceEnabled = true
	d.state.DegradedReason = DegradedNone
	d.state.ActionMessage = fmt.Sprintf("Starting %s…", backend.Title())
	d.state.Scenario = ScenarioConnecting
	d.state.Phase = PhaseConnecting
	d.state.IconState = IconInProgress
	snap := d.state.Clone()
	d.mu.Unlock()
	d.broadcaster.Publish(snap)

	go func() {
		select {
		case <-d.rootCtx.Done():
			return
		case <-time.After(350 * time.Millisecond):
		}
		d.mu.Lock()
		d.state.DemoScenario = "connected"
		if backend == BackendATrust {
			d.state.DemoScenario = "connected_atrust"
		}
		d.seedConnectedDemoDataLocked(backend)
		doneSnap := d.state.Clone()
		d.mu.Unlock()
		d.broadcaster.Publish(doneSnap)
	}()
	return nil
}

func (d *DemoController) Disconnect(_ context.Context) error {
	return d.SetDemoScenario("stopped")
}

func (d *DemoController) Retry(ctx context.Context) error {
	d.mu.Lock()
	b := d.state.Backend
	d.mu.Unlock()
	return d.ActivateBackend(ctx, b)
}

func (d *DemoController) SaveSetup(ctx context.Context, req SetupRequest) error {
	defer req.Clear()
	if !req.Backend.Valid() {
		return errors.New("unknown backend")
	}
	d.mu.Lock()
	if strings.TrimSpace(req.Username) != "" {
		d.state.Username = strings.TrimSpace(req.Username)
	}
	if strings.TrimSpace(req.Server) != "" {
		d.state.GatewayServer = strings.TrimSpace(req.Server)
	}
	d.state.PasswordState = "saved"
	d.state.Configured = true
	d.mu.Unlock()
	return d.ActivateBackend(ctx, req.Backend)
}

func (d *DemoController) SubmitVerificationCode(code []byte) error {
	defer func() {
		if len(code) > 0 {
			clear(code)
		}
	}()
	if len(strings.TrimSpace(string(code))) == 0 {
		return errors.New("verification code is required")
	}
	d.mu.Lock()
	b := d.state.Backend
	d.mu.Unlock()
	return d.ActivateBackend(d.rootCtx, b)
}

func (d *DemoController) SubmitOAuthCallback(callbackURL string) error {
	if strings.TrimSpace(callbackURL) == "" {
		return errors.New("callback URL is required")
	}
	return d.ActivateBackend(d.rootCtx, BackendATrust)
}

func (d *DemoController) ForgetSession(_ context.Context) error {
	d.mu.Lock()
	d.state.ATrustSessionState = "missing"
	d.state.ActionMessage = "Saved aTrust session cleared. Next connection signs in fresh."
	snap := d.state.Clone()
	d.mu.Unlock()
	d.broadcaster.Publish(snap)
	return nil
}

func (d *DemoController) ProbeCampusSpeed(_ context.Context) error {
	d.mu.Lock()
	d.state.SpeedTest.LatencySamples = appendBounded(d.state.SpeedTest.LatencySamples, 14.0+float64(d.tickIndex%4), MaxLatencySamples)
	med, minV, maxV := ComputeLatencyStats(d.state.SpeedTest.LatencySamples)
	d.state.SpeedTest.LatencyMs = med
	d.state.SpeedTest.LatencyMedianMs = med
	d.state.SpeedTest.LatencyMinMs = minV
	d.state.SpeedTest.LatencyMaxMs = maxV
	d.state.SpeedTest.Reachability = "reachable"
	snap := d.state.Clone()
	d.mu.Unlock()
	d.broadcaster.Publish(snap)
	return nil
}

func (d *DemoController) InstallSpeedTestComponent(ctx context.Context) error {
	return d.StartCampusSpeedTest(ctx)
}

func (d *DemoController) StartCampusSpeedTest(_ context.Context) error {
	runCtx, cancel := context.WithCancel(d.rootCtx)
	d.mu.Lock()
	if d.speedCancel != nil {
		d.speedCancel()
	}
	d.speedCancel = cancel
	d.state.SpeedTest.Phase = "probing"
	d.state.SpeedTest.ActiveTest = ""
	d.state.SpeedTest.DownloadSamples = []float64{}
	d.state.SpeedTest.UploadSamples = []float64{}
	d.state.SpeedTest.Message = "Probing campus route…"
	snap := d.state.Clone()
	d.mu.Unlock()
	d.broadcaster.Publish(snap)

	go func() {
		defer cancel()
		dlSteps := []float64{420, 610, 745, 818, 846}
		for _, val := range dlSteps {
			select {
			case <-runCtx.Done():
				return
			case <-time.After(220 * time.Millisecond):
			}
			d.mu.Lock()
			d.state.SpeedTest.Phase = "measuring"
			d.state.SpeedTest.ActiveTest = "download"
			d.state.SpeedTest.DownloadMbps = floatPtr(val)
			d.state.SpeedTest.DownloadSamples = appendBounded(d.state.SpeedTest.DownloadSamples, val, MaxTrafficSamples)
			d.state.SpeedTest.Message = "Measuring download bandwidth…"
			s := d.state.Clone()
			d.mu.Unlock()
			d.broadcaster.Publish(s)
		}
		ulSteps := []float64{310, 485, 572, 609, 622}
		for _, val := range ulSteps {
			select {
			case <-runCtx.Done():
				return
			case <-time.After(220 * time.Millisecond):
			}
			d.mu.Lock()
			d.state.SpeedTest.Phase = "measuring"
			d.state.SpeedTest.ActiveTest = "upload"
			d.state.SpeedTest.UploadMbps = floatPtr(val)
			d.state.SpeedTest.UploadSamples = appendBounded(d.state.SpeedTest.UploadSamples, val, MaxTrafficSamples)
			d.state.SpeedTest.Message = "Measuring upload bandwidth…"
			s := d.state.Clone()
			d.mu.Unlock()
			d.broadcaster.Publish(s)
		}
		d.mu.Lock()
		d.state.SpeedTest.Phase = "completed"
		d.state.SpeedTest.ActiveTest = ""
		d.state.SpeedTest.PingMs = floatPtr(14.2)
		d.state.SpeedTest.Message = "Campus speed test complete."
		done := d.state.Clone()
		d.mu.Unlock()
		d.broadcaster.Publish(done)
	}()
	return nil
}

func (d *DemoController) CancelCampusSpeedTest() error {
	d.mu.Lock()
	cancel := d.speedCancel
	d.speedCancel = nil
	d.state.SpeedTest.Phase = "idle"
	d.state.SpeedTest.ActiveTest = ""
	d.state.SpeedTest.Message = "Speed test cancelled."
	snap := d.state.Clone()
	d.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	d.broadcaster.Publish(snap)
	return nil
}
