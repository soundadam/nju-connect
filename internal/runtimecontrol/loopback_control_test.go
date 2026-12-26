//go:build linux || darwin || windows

package runtimecontrol

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func loopbackTestPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "runtime", "test.sock")
}

func TestLoopbackServeQueryDisconnectAndClose(t *testing.T) {
	path := loopbackTestPath(t)
	if _, err := queryLoopback(path); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("queryLoopback() before Serve = %v", err)
	}
	if err := requestLoopbackDisconnect(path); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("requestLoopbackDisconnect() before Serve = %v", err)
	}

	server, err := serveLoopback(path, liveSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := serveLoopback(path, liveSnapshot); !errors.Is(err, ErrAlreadyActive) {
		t.Fatalf("second serveLoopback() = %v", err)
	}

	got, err := queryLoopback(path)
	if err != nil || got != liveSnapshot() {
		t.Fatalf("queryLoopback() = %+v, %v", got, err)
	}

	if err := requestLoopbackDisconnect(path); err == nil {
		t.Fatal("disconnect succeeded before stop callback was installed")
	}
	var stopped atomic.Bool
	server.setStop(func() { stopped.Store(true) })
	if err := requestLoopbackDisconnect(path); err != nil {
		t.Fatalf("requestLoopbackDisconnect() = %v", err)
	}
	if !stopped.Load() {
		t.Fatal("stop callback was not invoked")
	}

	if err := server.close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("metadata file remained after close: %v", err)
	}
	if _, err := queryLoopback(path); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("queryLoopback() after close = %v", err)
	}
}

func TestLoopbackRejectsBadTokens(t *testing.T) {
	path := loopbackTestPath(t)
	server, err := serveLoopback(path, liveSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	defer server.close()

	var stopped atomic.Bool
	server.setStop(func() { stopped.Store(true) })

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var meta loopbackMetadata
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatal(err)
	}

	for _, badToken := range []string{
		"",
		"short",
		strings.Repeat("0", len(meta.Token)),
	} {
		for _, command := range []string{"status", "disconnect"} {
			conn, err := net.DialTimeout("tcp", meta.Addr, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			_ = conn.SetDeadline(time.Now().Add(time.Second))
			if err := json.NewEncoder(conn).Encode(runtimeControlRequest{
				Token:   badToken,
				Command: command,
			}); err != nil {
				_ = conn.Close()
				t.Fatal(err)
			}
			reply, _ := io.ReadAll(conn)
			_ = conn.Close()
			if len(reply) != 0 {
				t.Fatalf("bad token %q for %s returned %q", badToken, command, reply)
			}
			if stopped.Load() {
				t.Fatalf("bad token %q triggered stop callback", badToken)
			}
		}
	}
}

func TestLoopbackCleansUpStaleMetadataAndReportsNotRunning(t *testing.T) {
	path := loopbackTestPath(t)
	first, err := serveLoopback(path, liveSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an abrupt crash: close the listener without removing path.
	_ = first.listener.Close()
	<-first.done

	if _, err := queryLoopback(path); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("queryLoopback() on stale file = %v", err)
	}
	if err := requestLoopbackDisconnect(path); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("requestLoopbackDisconnect() on stale file = %v", err)
	}

	// Re-write stale content in case anything touched it and verify serveLoopback replaces it.
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	second, err := serveLoopback(path, liveSnapshot)
	if err != nil {
		t.Fatalf("serveLoopback() over stale metadata failed: %v", err)
	}
	defer second.close()

	got, err := queryLoopback(path)
	if err != nil || got != liveSnapshot() {
		t.Fatalf("queryLoopback() on replacement server = %+v, %v", got, err)
	}
}

func TestLoopbackPreservesUnrelatedFileAndRejectsPermissiveMetadata(t *testing.T) {
	path := loopbackTestPath(t)
	if err := ensureLoopbackDirectory(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("unrelated user content"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := serveLoopback(path, liveSnapshot); err == nil {
		t.Fatal("serveLoopback() overwrote an unrelated regular file")
	}
	kept, err := os.ReadFile(path)
	if err != nil || string(kept) != "unrelated user content" {
		t.Fatalf("unrelated file altered: %q, %v", kept, err)
	}

	if goruntime.GOOS != "windows" {
		validPath := loopbackTestPath(t)
		server, err := serveLoopback(validPath, liveSnapshot)
		if err != nil {
			t.Fatal(err)
		}
		defer server.close()
		if err := os.Chmod(validPath, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := queryLoopback(validPath); err == nil || errors.Is(err, ErrNotRunning) {
			t.Fatalf("queryLoopback() accepted permissive metadata file: %v", err)
		}
	}
}
