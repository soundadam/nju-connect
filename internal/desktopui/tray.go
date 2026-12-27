package desktopui

import "context"

// trayStatusWord is the status word shared with the panel header.
func trayStatusWord(s Scenario) string {
	switch s {
	case ScenarioSetup:
		return "未配置"
	case ScenarioConnecting:
		return "连接中"
	case ScenarioWaitingMFA, ScenarioWaitingOAuth:
		return "待验证"
	case ScenarioConnected:
		return "已连接"
	case ScenarioReconnecting:
		return "重连中"
	case ScenarioCredentialRejected:
		return "认证失败"
	case ScenarioTransportFailed:
		return "已断开"
	default:
		return "未连接"
	}
}

// trayStatusText is the one status line every tray surface shows. The backend
// is named only while it says something: not when off or not set up.
func trayStatusText(snap PanelSnapshot) string {
	word := trayStatusWord(snap.Scenario)
	if snap.Phase == PhaseStopped || snap.Phase == "" {
		return word
	}
	return snap.Backend.Title() + " · " + word
}

// trayTooltipBody adds the SOCKS5 address to the status line once it is usable.
func trayTooltipBody(snap PanelSnapshot) string {
	if snap.Scenario == ScenarioConnected {
		return trayStatusText(snap) + "\nSOCKS5 " + snap.SOCKSListen
	}
	return trayStatusText(snap)
}

// HostOptions configures the desktop system tray and app-window lifecycle.
type HostOptions struct {
	Controller  Controller
	Server      *Server
	StateDir    string
	NoTray      bool
	OpenOnStart bool
}

// RunDesktopHost starts the platform system tray (unless NoTray is true),
// optionally opens the Control Panel window, and blocks until ctx is cancelled
// or the user selects Quit from the tray menu.
func RunDesktopHost(ctx context.Context, opts HostOptions) error {
	return runPlatformDesktopHost(ctx, opts)
}

// AcquireSingleInstance enforces a per-user single desktop UI instance when
// demoMode is false. If an instance is already running, it signals/opens that
// instance's Control Panel and returns alreadyRunning=true.
func AcquireSingleInstance(stateDir string, demoMode bool) (alreadyRunning bool, release func(), err error) {
	if demoMode {
		return false, func() {}, nil
	}
	return acquirePlatformSingleInstance(stateDir)
}
