package desktopui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// BackendID identifies a VPN gateway protocol owned by the nju-connect CLI.
type BackendID string

const (
	BackendEasyConnect BackendID = "easyconnect"
	BackendATrust      BackendID = "atrust"
)

// Valid reports whether b is a known strong-contract backend identifier.
func (b BackendID) Valid() bool {
	return b == BackendEasyConnect || b == BackendATrust
}

// Title returns the display name of b.
func (b BackendID) Title() string {
	switch b {
	case BackendEasyConnect:
		return "EasyConnect"
	case BackendATrust:
		return "aTrust"
	default:
		return string(b)
	}
}

// BackendDescriptor matches one item in `nju-connect backends --json`.
type BackendDescriptor struct {
	ID             BackendID `json:"id"`
	DisplayName    string    `json:"display_name"`
	ShortName      string    `json:"short_name"`
	DefaultGateway string    `json:"default_gateway"`
	Authentication []string  `json:"authentication"`
}

// BackendCatalog matches `nju-connect backends --json`.
type BackendCatalog struct {
	SchemaVersion int                 `json:"schema_version"`
	SOCKSListen   string              `json:"socks_listen"`
	Backends      []BackendDescriptor `json:"backends"`
}

// DefaultBackendCatalog returns the fallback catalog before the CLI responds.
func DefaultBackendCatalog() BackendCatalog {
	return BackendCatalog{
		SchemaVersion: 1,
		SOCKSListen:   DefaultSOCKSListen,
		Backends: []BackendDescriptor{
			{
				ID:             BackendATrust,
				DisplayName:    "aTrust",
				ShortName:      "aTrust",
				DefaultGateway: "vpn.nju.edu.cn",
				Authentication: []string{"shared_password", "verification_code", "oauth"},
			},
		},
	}
}

// Descriptor returns the descriptor for id, if present.
func (c BackendCatalog) Descriptor(id BackendID) (BackendDescriptor, bool) {
	for _, item := range c.Backends {
		if item.ID == id {
			return item, true
		}
	}
	return BackendDescriptor{}, false
}

// Has reports whether id is advertised by the CLI backend catalog.
func (c BackendCatalog) Has(id BackendID) bool {
	_, ok := c.Descriptor(id)
	return ok
}

// DefaultBackend returns the preferred backend in the catalog (aTrust when
// present, otherwise the first entry).
func (c BackendCatalog) DefaultBackend() BackendID {
	if c.Has(BackendATrust) {
		return BackendATrust
	}
	if len(c.Backends) > 0 {
		return c.Backends[0].ID
	}
	return BackendATrust
}

// TrafficPayload matches the `traffic` object in `nju-connect status --json`.
type TrafficPayload struct {
	SessionStartedAt   string `json:"session_started_at,omitempty"`
	SampledAtUnixMilli int64  `json:"sampled_at_unix_milli,omitempty"`
	UploadBytes        uint64 `json:"upload_bytes"`
	DownloadBytes      uint64 `json:"download_bytes"`
	ActiveConnections  int    `json:"active_connections"`
	TotalConnections   uint64 `json:"total_connections,omitempty"`
}

// RuntimeStatusPayload matches `nju-connect status --json` and `--watch` lines.
type RuntimeStatusPayload struct {
	SchemaVersion  int             `json:"schema_version"`
	Running        bool            `json:"running"`
	State          string          `json:"state"`
	StartedAt      string          `json:"started_at,omitempty"`
	Profile        string          `json:"profile,omitempty"`
	SOCKSListen    string          `json:"socks_listen,omitempty"`
	AccessEvidence string          `json:"access_evidence,omitempty"`
	Traffic        *TrafficPayload `json:"traffic,omitempty"`
}

// Backend derives the owning backend from the runtime status profile.
func (s RuntimeStatusPayload) Backend() (BackendID, bool) {
	return BackendFromProfile(s.Profile)
}

// BackendFromProfile maps CLI status profiles to BackendIDs.
func BackendFromProfile(profile string) (BackendID, bool) {
	switch profile {
	case "community-utls", "easyconnect-7.6.7":
		return BackendEasyConnect, true
	case "atrust-tcp":
		return BackendATrust, true
	default:
		return "", false
	}
}

// DoctorPayload matches `nju-connect doctor --json`.
type DoctorPayload struct {
	Ready           bool   `json:"ready"`
	Configuration   string `json:"configuration"`
	CredentialStore string `json:"credential_store"`
	UpstreamProxy   string `json:"upstream_proxy"`
	NextStep        string `json:"next_step"`
}

// AccountInfoPayload matches `nju-connect account show --json`.
// It never contains secrets, only saved-secret states.
type AccountInfoPayload struct {
	SchemaVersion int    `json:"schema_version"`
	Configuration string `json:"configuration"`
	Backend       string `json:"backend,omitempty"`
	Server        string `json:"server,omitempty"`
	Username      string `json:"username,omitempty"`
	AuthType      string `json:"auth_type,omitempty"`
	Password      string `json:"password"`
	ATrustSession string `json:"atrust_session"`
}

// ComponentStatusPayload matches `nju-connect speedtest component status --json`.
type ComponentStatusPayload struct {
	Installed     bool   `json:"installed"`
	Version       string `json:"version"`
	HelperVersion string `json:"helper_version"`
	Architecture  string `json:"architecture"`
	Path          string `json:"path"`
	DownloadSize  int64  `json:"download_size"`
	DownloadReady bool   `json:"download_ready"`
	InstallSource string `json:"install_source,omitempty"`
}

// CampusProbePayload matches `nju-connect speedtest probe --json`.
type CampusProbePayload struct {
	SchemaVersion int     `json:"schema_version"`
	Target        string  `json:"target"`
	Route         string  `json:"route"`
	LatencyMs     float64 `json:"latency_ms"`
}

// CampusSpeedTestFailure matches failure details in speedtest results.
type CampusSpeedTestFailure struct {
	Stage   string `json:"stage"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// CampusSpeedTestResult matches `nju-connect speedtest last --json` and result events.
type CampusSpeedTestResult struct {
	SchemaVersion int                     `json:"schema_version"`
	Status        string                  `json:"status"`
	StartedAt     time.Time               `json:"started_at"`
	EndedAt       time.Time               `json:"ended_at"`
	Target        string                  `json:"target"`
	Family        string                  `json:"family"`
	Route         string                  `json:"route"`
	Server        string                  `json:"server,omitempty"`
	PingMs        *float64                `json:"ping_ms,omitempty"`
	JitterMs      *float64                `json:"jitter_ms,omitempty"`
	DownloadMbps  *float64                `json:"download_mbps,omitempty"`
	UploadMbps    *float64                `json:"upload_mbps,omitempty"`
	HelperVersion string                  `json:"helper_version,omitempty"`
	Failure       *CampusSpeedTestFailure `json:"failure,omitempty"`
}

// CampusEventError matches error objects in NDJSON speedtest events.
type CampusEventError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// CampusSpeedTestEvent matches NDJSON lines from `speedtest campus --json-events`
// and `speedtest component install --yes --json-events`.
type CampusSpeedTestEvent struct {
	SchemaVersion int                    `json:"schema_version"`
	Type          string                 `json:"type"`
	Phase         string                 `json:"phase,omitempty"`
	Test          string                 `json:"test,omitempty"`
	Mbps          *float64               `json:"mbps,omitempty"`
	Progress      *float64               `json:"progress,omitempty"`
	Message       string                 `json:"message,omitempty"`
	Route         string                 `json:"route,omitempty"`
	Result        *CampusSpeedTestResult `json:"result,omitempty"`
	Error         *CampusEventError      `json:"error,omitempty"`
}

func decodeStrictJSON[T any](data []byte) (T, error) {
	var zero T
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return zero, fmt.Errorf("empty JSON output")
	}
	var out T
	if err := json.Unmarshal(trimmed, &out); err != nil {
		return zero, err
	}
	return out, nil
}

// DecodeBackendCatalog decodes `backends --json`.
func DecodeBackendCatalog(data []byte) (BackendCatalog, error) {
	cat, err := decodeStrictJSON[BackendCatalog](data)
	if err != nil {
		return BackendCatalog{}, err
	}
	if cat.SchemaVersion != 1 {
		return BackendCatalog{}, fmt.Errorf("unsupported backend catalog schema_version %d", cat.SchemaVersion)
	}
	return cat, nil
}

// DecodeRuntimeStatus decodes `status --json` or one line of `status --json --watch`.
func DecodeRuntimeStatus(data []byte) (RuntimeStatusPayload, error) {
	return decodeStrictJSON[RuntimeStatusPayload](data)
}

// DecodeDoctor decodes `doctor --json`.
func DecodeDoctor(data []byte) (DoctorPayload, error) {
	return decodeStrictJSON[DoctorPayload](data)
}

// DecodeAccountInfo decodes `account show --json`.
func DecodeAccountInfo(data []byte) (AccountInfoPayload, error) {
	return decodeStrictJSON[AccountInfoPayload](data)
}

// DecodeComponentStatus decodes `speedtest component status --json`.
func DecodeComponentStatus(data []byte) (ComponentStatusPayload, error) {
	return decodeStrictJSON[ComponentStatusPayload](data)
}

// DecodeCampusProbe decodes `speedtest probe --json`.
func DecodeCampusProbe(data []byte) (CampusProbePayload, error) {
	probe, err := decodeStrictJSON[CampusProbePayload](data)
	if err != nil {
		return CampusProbePayload{}, err
	}
	if probe.SchemaVersion != 1 {
		return CampusProbePayload{}, fmt.Errorf("unsupported probe schema_version %d", probe.SchemaVersion)
	}
	return probe, nil
}

// DecodeSpeedTestResult decodes `speedtest last --json`.
func DecodeSpeedTestResult(data []byte) (CampusSpeedTestResult, error) {
	res, err := decodeStrictJSON[CampusSpeedTestResult](data)
	if err != nil {
		return CampusSpeedTestResult{}, err
	}
	if res.SchemaVersion != 1 {
		return CampusSpeedTestResult{}, fmt.Errorf("unsupported speedtest result schema_version %d", res.SchemaVersion)
	}
	return res, nil
}

// DecodeSpeedTestEvent decodes one NDJSON line of `speedtest ... --json-events`.
func DecodeSpeedTestEvent(line []byte) (CampusSpeedTestEvent, error) {
	ev, err := decodeStrictJSON[CampusSpeedTestEvent](line)
	if err != nil {
		return CampusSpeedTestEvent{}, err
	}
	if ev.SchemaVersion != 1 {
		return CampusSpeedTestEvent{}, fmt.Errorf("unsupported speedtest event schema_version %d", ev.SchemaVersion)
	}
	return ev, nil
}

// IsCredentialFailure reports whether CLI stderr marks a rejected username/password
// or missing saved password per docs/cli-contract.md.
func IsCredentialFailure(message string) bool {
	return strings.Contains(message, "credential_rejected:") ||
		strings.Contains(message, "no saved VPN password")
}

// IsSessionExpiredFailure reports whether CLI stderr indicates an expired aTrust session.
func IsSessionExpiredFailure(message string) bool {
	lower := strings.ToLower(message)
	return strings.Contains(lower, "session expired") ||
		strings.Contains(message, "ErrSessionExpired") ||
		strings.Contains(lower, "re-authenticate")
}

var (
	mfaDestinationPattern = regexp.MustCompile(`A verification code was sent to ([^\r\n]+?)\.?[\r\n]`)
	oauthVisitURLPattern  = regexp.MustCompile(`Visit (https://[^\s\r\n]+) to sign in\.`)
)

// DetectVerificationPrompt inspects connect stderr output for the verification
// code prompt and optional masked destination hint.
func DetectVerificationPrompt(stderrText string) (prompted bool, destination string) {
	if !strings.Contains(strings.ToLower(stderrText), "verification code") {
		return false, ""
	}
	if match := mfaDestinationPattern.FindStringSubmatch(stderrText); len(match) == 2 {
		destination = strings.TrimSpace(match[1])
	}
	return true, destination
}

// DetectOAuthPrompt inspects connect stderr output for an aTrust OAuth login URL
// and callback URL prompt. Only validated https:// URLs are returned.
func DetectOAuthPrompt(stderrText string) (prompted bool, loginURL string) {
	if !strings.Contains(stderrText, "Callback URL:") {
		return false, ""
	}
	match := oauthVisitURLPattern.FindStringSubmatch(stderrText)
	if len(match) != 2 {
		return true, ""
	}
	candidate := strings.TrimSpace(match[1])
	parsed, err := url.Parse(candidate)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Host == "" {
		return true, ""
	}
	return true, parsed.String()
}
