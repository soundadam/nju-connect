package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/soundadam/nju-connect/internal/desktopui"
)

// version is injected by release builds with -ldflags "-X main.version=<ver>".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("nju-connect-desktop", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		openPanel   = fs.Bool("open", true, "open the Desktop Control Panel window on startup")
		noBrowser   = fs.Bool("no-browser", false, "do not open a browser/app window on startup")
		noTray      = fs.Bool("no-tray", false, "run loopback control server without OS system tray")
		demoMode    = fs.Bool("demo", false, "run interactive simulated states, live traffic, and speedtest preview")
		listenAddr  = fs.String("listen", "127.0.0.1:0", "loopback address to bind (127.0.0.1:<port>)")
		portFlag    = fs.Int("port", 0, "shorthand loopback port on 127.0.0.1 (overrides --listen when > 0)")
		helperPath  = fs.String("helper", "", "explicit path to the nju-connect CLI binary")
		showVersion = fs.Bool("version", false, "print version and exit")
	)

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if *showVersion {
		fmt.Fprintf(stdout, "nju-connect-desktop %s\n", version)
		return 0
	}

	addr := *listenAddr
	if *portFlag > 0 {
		addr = "127.0.0.1:" + strconv.Itoa(*portFlag)
	}
	shouldOpen := *openPanel && !*noBrowser

	var stateDir string
	if !*demoMode {
		if dir, err := desktopui.StateDir(); err == nil {
			stateDir = dir
		}
	}

	alreadyRunning, releaseLock, lockErr := desktopui.AcquireSingleInstance(stateDir, *demoMode)
	if lockErr != nil {
		fmt.Fprintf(stderr, "nju-connect-desktop: single-instance check: %v\n", lockErr)
		return 1
	}
	defer releaseLock()
	if alreadyRunning {
		return 0
	}

	var ctrl desktopui.Controller
	if *demoMode {
		ctrl = desktopui.NewDemoController(version)
	} else {
		ctrl = desktopui.NewCLIController(desktopui.CLIControllerOptions{
			Version:    version,
			HelperPath: *helperPath,
		})
	}

	srv, err := desktopui.NewServer(desktopui.ServerOptions{
		ListenAddr: addr,
		Controller: ctrl,
	})
	if err != nil {
		_ = ctrl.Close()
		fmt.Fprintf(stderr, "nju-connect-desktop: %v\n", err)
		return 1
	}

	ctx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	ctrl.Start(ctx)
	defer func() { _ = ctrl.Close() }()

	serverErrCh := make(chan error, 1)
	go func() {
		serverErrCh <- srv.Serve()
	}()

	// Print loopback panel and Auto-PAC endpoints when stdout is attached (e.g. --no-tray / CLI launch).
	fmt.Fprintf(stdout, "nju-connect-desktop %s listening on %s\n", version, srv.BaseURL())
	fmt.Fprintf(stdout, "control_panel: %s\n", srv.LaunchURL())
	fmt.Fprintf(stdout, "auto_pac: %s\n", srv.PACURL())

	hostDone := make(chan error, 1)
	go func() {
		hostDone <- desktopui.RunDesktopHost(ctx, desktopui.HostOptions{
			Controller:  ctrl,
			Server:      srv,
			StateDir:    stateDir,
			NoTray:      *noTray,
			OpenOnStart: shouldOpen,
		})
	}()

	var exitCode int
	select {
	case srvErr := <-serverErrCh:
		if srvErr != nil {
			fmt.Fprintf(stderr, "nju-connect-desktop: server error: %v\n", srvErr)
			exitCode = 1
		}
		stopSignals()
	case hostErr := <-hostDone:
		if hostErr != nil {
			fmt.Fprintf(stderr, "nju-connect-desktop: %v\n", hostErr)
			exitCode = 1
		}
		stopSignals()
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	return exitCode
}
