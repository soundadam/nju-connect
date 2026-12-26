package desktopui

import "context"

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
