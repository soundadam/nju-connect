package desktopui

import (
	"math"
	"slices"
)

// MaxTrafficSamples is the 30-second sliding window matching macOS DesignModel.
const MaxTrafficSamples = 30

// MaxLatencySamples is the 10-probe sliding window matching macOS SpeedTestController.
const MaxLatencySamples = 10

// Scenario names the user-visible state of the Desktop Control Panel.
type Scenario string

const (
	ScenarioSetup              Scenario = "setup"
	ScenarioStopped            Scenario = "stopped"
	ScenarioConnecting         Scenario = "connecting"
	ScenarioWaitingMFA         Scenario = "waiting_mfa"
	ScenarioWaitingOAuth       Scenario = "waiting_oauth"
	ScenarioConnected          Scenario = "connected"
	ScenarioReconnecting       Scenario = "reconnecting"
	ScenarioCredentialRejected Scenario = "credential_rejected"
	ScenarioTransportFailed    Scenario = "transport_failed"
)

// Phase groups Scenario values into high-level operational phases.
type Phase string

const (
	PhaseStopped     Phase = "stopped"
	PhaseConnecting  Phase = "connecting"
	PhaseWaitingMFA  Phase = "waiting_mfa"
	PhaseWaitingAuth Phase = "waiting_oauth"
	PhaseConnected   Phase = "connected"
	PhaseReconnect   Phase = "reconnecting"
	PhaseDegraded    Phase = "degraded"
)

// PhaseForScenario maps s to its operational Phase.
func PhaseForScenario(s Scenario) Phase {
	switch s {
	case ScenarioSetup, ScenarioStopped:
		return PhaseStopped
	case ScenarioConnecting:
		return PhaseConnecting
	case ScenarioWaitingMFA:
		return PhaseWaitingMFA
	case ScenarioWaitingOAuth:
		return PhaseWaitingAuth
	case ScenarioConnected:
		return PhaseConnected
	case ScenarioReconnecting:
		return PhaseReconnect
	case ScenarioCredentialRejected, ScenarioTransportFailed:
		return PhaseDegraded
	default:
		return PhaseStopped
	}
}

// IconStateForScenario maps s to its system tray icon state.
func IconStateForScenario(s Scenario) IconState {
	switch s {
	case ScenarioConnected:
		return IconConnected
	case ScenarioConnecting, ScenarioWaitingMFA, ScenarioWaitingOAuth, ScenarioReconnecting:
		return IconInProgress
	case ScenarioSetup, ScenarioCredentialRejected, ScenarioTransportFailed:
		return IconNeedsAttention
	default:
		return IconInactive
	}
}

// DegradedReason classifies why the runtime entered a degraded state.
type DegradedReason string

const (
	DegradedNone                 DegradedReason = ""
	DegradedCredentialRejected   DegradedReason = "credential_rejected"
	DegradedSessionExpired       DegradedReason = "session_expired"
	DegradedUnexpectedDisconnect DegradedReason = "unexpected_disconnect"
	DegradedConnectFailed        DegradedReason = "connect_failed"
)

// TrafficView is the sanitized live traffic projection sent to the UI.
type TrafficView struct {
	UploadBytes       uint64    `json:"upload_bytes"`
	DownloadBytes     uint64    `json:"download_bytes"`
	ActiveConnections int       `json:"active_connections"`
	UploadBps         float64   `json:"upload_bps"`
	DownloadBps       float64   `json:"download_bps"`
	UploadSamples     []float64 `json:"upload_samples"`
	DownloadSamples   []float64 `json:"download_samples"`
}

// SpeedTestView is the sanitized campus speed inspector state sent to the UI.
type SpeedTestView struct {
	Phase              string    `json:"phase"`
	Reachability       string    `json:"reachability"`
	Route              string    `json:"route"`
	Message            string    `json:"message"`
	ActiveTest         string    `json:"active_test"`
	ComponentInstalled bool      `json:"component_installed"`
	ComponentVersion   string    `json:"component_version"`
	ComponentReady     bool      `json:"component_ready"`
	ComponentProgress  float64   `json:"component_progress"`
	LatencyMs          *float64  `json:"latency_ms"`
	LatencyMedianMs    *float64  `json:"latency_median_ms"`
	LatencyMinMs       *float64  `json:"latency_min_ms"`
	LatencyMaxMs       *float64  `json:"latency_max_ms"`
	LatencySamples     []float64 `json:"latency_samples"`
	DownloadMbps       *float64  `json:"download_mbps"`
	UploadMbps         *float64  `json:"upload_mbps"`
	PingMs             *float64  `json:"ping_ms"`
	JitterMs           *float64  `json:"jitter_ms"`
	DownloadSamples    []float64 `json:"download_samples"`
	UploadSamples      []float64 `json:"upload_samples"`
}

// PanelSnapshot is the complete non-secret UI projection streamed over SSE.
type PanelSnapshot struct {
	Version            string            `json:"version"`
	Platform           string            `json:"platform"`
	DemoMode           bool              `json:"demo_mode"`
	DemoScenario       string            `json:"demo_scenario,omitempty"`
	HelperAvailable    bool              `json:"helper_available"`
	HelperStatus       string            `json:"helper_status"`
	Configured         bool              `json:"configured"`
	Scenario           Scenario          `json:"scenario"`
	Phase              Phase             `json:"phase"`
	IconState          IconState         `json:"icon_state"`
	ServiceEnabled     bool              `json:"service_enabled"`
	PerformingAction   bool              `json:"performing_action"`
	Backend            BackendID         `json:"backend"`
	GatewayServer      string            `json:"gateway_server"`
	Username           string            `json:"username"`
	AuthType           string            `json:"auth_type"`
	PasswordState      string            `json:"password_state"`
	ATrustSessionState string            `json:"atrust_session_state"`
	SOCKSListen        string            `json:"socks_listen"`
	AccessEvidence     string            `json:"access_evidence"`
	ActionMessage      string            `json:"action_message"`
	DegradedReason     DegradedReason    `json:"degraded_reason"`
	MFADestination     string            `json:"mfa_destination,omitempty"`
	OAuthLoginURL      string            `json:"oauth_login_url,omitempty"`
	Catalog            BackendCatalog    `json:"catalog"`
	Traffic            TrafficView       `json:"traffic"`
	SpeedTest          SpeedTestView     `json:"speedtest"`
	Ecosystem          EcosystemSnippets `json:"ecosystem"`
}

// Clone deep-copies slice and pointer fields so subscribers never race.
func (p PanelSnapshot) Clone() PanelSnapshot {
	out := p
	out.Catalog.Backends = slices.Clone(p.Catalog.Backends)
	out.Traffic.UploadSamples = nonNilFloats(p.Traffic.UploadSamples)
	out.Traffic.DownloadSamples = nonNilFloats(p.Traffic.DownloadSamples)
	out.SpeedTest.LatencySamples = nonNilFloats(p.SpeedTest.LatencySamples)
	out.SpeedTest.DownloadSamples = nonNilFloats(p.SpeedTest.DownloadSamples)
	out.SpeedTest.UploadSamples = nonNilFloats(p.SpeedTest.UploadSamples)
	out.SpeedTest.LatencyMs = cloneFloatPtr(p.SpeedTest.LatencyMs)
	out.SpeedTest.LatencyMedianMs = cloneFloatPtr(p.SpeedTest.LatencyMedianMs)
	out.SpeedTest.LatencyMinMs = cloneFloatPtr(p.SpeedTest.LatencyMinMs)
	out.SpeedTest.LatencyMaxMs = cloneFloatPtr(p.SpeedTest.LatencyMaxMs)
	out.SpeedTest.DownloadMbps = cloneFloatPtr(p.SpeedTest.DownloadMbps)
	out.SpeedTest.UploadMbps = cloneFloatPtr(p.SpeedTest.UploadMbps)
	out.SpeedTest.PingMs = cloneFloatPtr(p.SpeedTest.PingMs)
	out.SpeedTest.JitterMs = cloneFloatPtr(p.SpeedTest.JitterMs)
	return out
}

func nonNilFloats(in []float64) []float64 {
	if len(in) == 0 {
		return []float64{}
	}
	return slices.Clone(in)
}

func cloneFloatPtr(p *float64) *float64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func floatPtr(v float64) *float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return &v
}

// ComputeLatencyStats computes median, min and max from samples.
func ComputeLatencyStats(samples []float64) (median, minVal, maxVal *float64) {
	valid := make([]float64, 0, len(samples))
	for _, s := range samples {
		if !math.IsNaN(s) && !math.IsInf(s, 0) && s >= 0 {
			valid = append(valid, s)
		}
	}
	if len(valid) == 0 {
		return nil, nil, nil
	}
	slices.Sort(valid)
	minV := valid[0]
	maxV := valid[len(valid)-1]
	var medV float64
	mid := len(valid) / 2
	if len(valid)%2 == 0 {
		medV = (valid[mid-1] + valid[mid]) / 2.0
	} else {
		medV = valid[mid]
	}
	return floatPtr(medV), floatPtr(minV), floatPtr(maxV)
}

// TrafficTracker maintains live rate calculations and 30-second sliding buffers
// without wiping buffers across UI reconnects while the session remains active.
type TrafficTracker struct {
	hasLast         bool
	lastAtUnixMilli int64
	lastUpload      uint64
	lastDownload    uint64
	uploadBps       float64
	downloadBps     float64
	uploadBytes     uint64
	downloadBytes   uint64
	activeConns     int
	uploadSamples   []float64
	downloadSamples []float64
}

// Update ingests a CLI status traffic sample.
func (t *TrafficTracker) Update(sample *TrafficPayload, nowUnixMilli int64) {
	if sample == nil {
		t.ResetCountersKeepHistory(false)
		return
	}
	t.uploadBytes = sample.UploadBytes
	t.downloadBytes = sample.DownloadBytes
	t.activeConns = sample.ActiveConnections

	at := sample.SampledAtUnixMilli
	if at <= 0 {
		at = nowUnixMilli
	}
	if t.hasLast {
		elapsedSec := float64(at-t.lastAtUnixMilli) / 1000.0
		if elapsedSec > 0.05 && sample.UploadBytes >= t.lastUpload && sample.DownloadBytes >= t.lastDownload {
			t.uploadBps = float64(sample.UploadBytes-t.lastUpload) / elapsedSec
			t.downloadBps = float64(sample.DownloadBytes-t.lastDownload) / elapsedSec
			t.AppendRates(t.uploadBps, t.downloadBps)
		}
	}
	t.hasLast = true
	t.lastAtUnixMilli = at
	t.lastUpload = sample.UploadBytes
	t.lastDownload = sample.DownloadBytes
}

// AppendRates appends one (uploadBps, downloadBps) sample pair to the 30s ring buffer.
func (t *TrafficTracker) AppendRates(uploadBps, downloadBps float64) {
	if math.IsNaN(uploadBps) || math.IsInf(uploadBps, 0) || uploadBps < 0 {
		uploadBps = 0
	}
	if math.IsNaN(downloadBps) || math.IsInf(downloadBps, 0) || downloadBps < 0 {
		downloadBps = 0
	}
	t.uploadBps = uploadBps
	t.downloadBps = downloadBps
	t.uploadSamples = appendBounded(t.uploadSamples, uploadBps, MaxTrafficSamples)
	t.downloadSamples = appendBounded(t.downloadSamples, downloadBps, MaxTrafficSamples)
}

// ResetCountersKeepHistory zeroes live rates and counters; when keepHistory is false
// (new connection or explicit user stop), sample history is cleared too.
func (t *TrafficTracker) ResetCountersKeepHistory(keepHistory bool) {
	t.hasLast = false
	t.lastAtUnixMilli = 0
	t.lastUpload = 0
	t.lastDownload = 0
	t.uploadBps = 0
	t.downloadBps = 0
	if !keepHistory {
		t.uploadBytes = 0
		t.downloadBytes = 0
		t.activeConns = 0
		t.uploadSamples = nil
		t.downloadSamples = nil
	} else {
		t.activeConns = 0
	}
}

// View returns an immutable TrafficView snapshot.
func (t *TrafficTracker) View() TrafficView {
	return TrafficView{
		UploadBytes:       t.uploadBytes,
		DownloadBytes:     t.downloadBytes,
		ActiveConnections: t.activeConns,
		UploadBps:         t.uploadBps,
		DownloadBps:       t.downloadBps,
		UploadSamples:     nonNilFloats(t.uploadSamples),
		DownloadSamples:   nonNilFloats(t.downloadSamples),
	}
}

func appendBounded(slice []float64, val float64, maxLen int) []float64 {
	if math.IsNaN(val) || math.IsInf(val, 0) || val < 0 {
		val = 0
	}
	slice = append(slice, val)
	if len(slice) > maxLen {
		slice = append([]float64(nil), slice[len(slice)-maxLen:]...)
	}
	return slice
}
