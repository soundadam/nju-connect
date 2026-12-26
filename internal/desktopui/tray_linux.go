//go:build linux

package desktopui

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

func acquirePlatformSingleInstance(stateDir string) (bool, func(), error) {
	if stateDir == "" {
		return false, func() {}, nil
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return false, nil, err
	}
	lockPath := filepath.Join(stateDir, "desktop-ui.lock")
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return false, nil, err
	}
	if err := unix.Flock(int(lockFile.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = lockFile.Close()
		// Another instance holds the exclusive lock; bring up its Control Panel!
		_ = TryOpenExistingInstance(stateDir)
		return true, func() {}, nil
	}

	var once sync.Once
	release := func() {
		once.Do(func() {
			_ = os.Remove(filepath.Join(stateDir, "desktop-ui.json"))
			_ = unix.Flock(int(lockFile.Fd()), unix.LOCK_UN)
			_ = lockFile.Close()
		})
	}
	return false, release, nil
}

func runPlatformDesktopHost(ctx context.Context, opts HostOptions) error {
	if opts.StateDir != "" {
		_, _ = WriteInstanceRecord(opts.StateDir, InstanceRecord{
			PID:       os.Getpid(),
			BaseURL:   opts.Server.BaseURL(),
			LaunchURL: opts.Server.LaunchURL(),
		})
	}
	if opts.OpenOnStart {
		go func() {
			time.Sleep(100 * time.Millisecond)
			_ = OpenAppWindow(opts.Server.LaunchURL())
		}()
	}
	if opts.NoTray {
		<-ctx.Done()
		return nil
	}

	hostCtx, cancelHost := context.WithCancel(ctx)
	defer cancelHost()

	// Attempt pure-Go D-Bus StatusNotifierItem registration when a session bus
	// and StatusNotifierWatcher are available; fall back cleanly on WSLg / bare WMs.
	var sni *SNIClient
	if network, sockAddr, err := ParseDBusSessionAddress(os.Getenv("DBUS_SESSION_BUS_ADDRESS")); err == nil {
		dialer := net.Dialer{Timeout: 1500 * time.Millisecond}
		if conn, dErr := dialer.DialContext(hostCtx, network, sockAddr); dErr == nil {
			client, sErr := StartSNIOverConn(hostCtx, conn, opts.Controller.Snapshot(), SNICallbacks{
				OnOpenPanel: func() {
					_ = OpenAppWindow(opts.Server.LaunchURL())
				},
				OnConnect: func(b BackendID) {
					_ = opts.Controller.ActivateBackend(context.Background(), b)
				},
				OnDisconnect: func() {
					_ = opts.Controller.Disconnect(context.Background())
				},
				OnQuit: func() {
					cancelHost()
				},
			})
			if sErr == nil {
				sni = client
				defer func() { _ = sni.Close() }()
			}
		}
	}

	if sni != nil {
		subCh, unsub := opts.Controller.Subscribe()
		defer unsub()
		for {
			select {
			case <-hostCtx.Done():
				return nil
			case snap, ok := <-subCh:
				if !ok {
					return nil
				}
				sni.UpdateSnapshot(snap)
			}
		}
	}

	<-hostCtx.Done()
	return nil
}
