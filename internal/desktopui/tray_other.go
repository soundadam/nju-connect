//go:build !windows && !linux

package desktopui

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"
)

func acquirePlatformSingleInstance(stateDir string) (bool, func(), error) {
	if stateDir == "" {
		return false, func() {}, nil
	}
	if TryOpenExistingInstance(stateDir) {
		return true, func() {}, nil
	}
	var once sync.Once
	release := func() {
		once.Do(func() {
			_ = os.Remove(filepath.Join(stateDir, "desktop-ui.json"))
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
	<-ctx.Done()
	return nil
}
