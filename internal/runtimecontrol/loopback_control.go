//go:build linux || darwin || windows

package runtimecontrol

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/soundadam/nju-connect/internal/owneronly"
)

const loopbackTokenBytes = 32

type loopbackMetadata struct {
	Addr  string `json:"addr"`
	Token string `json:"token"`
}

// loopbackServer serves authenticated status and disconnect commands over a
// loopback TCP listener and records its endpoint in an owner-only metadata
// file. It backs control_windows.go and is unit-tested across all platforms.
type loopbackServer struct {
	listener  net.Listener
	path      string
	token     string
	fileInfo  os.FileInfo
	snapshot  func() Snapshot
	done      chan struct{}
	once      sync.Once
	controlMu sync.RWMutex
	stop      func()
}

func (server *loopbackServer) setStop(stop func()) {
	if server == nil {
		return
	}
	server.controlMu.Lock()
	server.stop = stop
	server.controlMu.Unlock()
}

func serveLoopback(path string, snapshot func() Snapshot) (*loopbackServer, error) {
	if snapshot == nil {
		return nil, errors.New("runtime status source is unavailable")
	}
	dir := filepath.Dir(path)
	if err := ensureLoopbackDirectory(dir); err != nil {
		return nil, err
	}
	if err := prepareLoopbackFile(path); err != nil {
		return nil, err
	}

	var tokenRaw [loopbackTokenBytes]byte
	if _, err := rand.Read(tokenRaw[:]); err != nil {
		return nil, errors.New("generate runtime status control token")
	}
	token := hex.EncodeToString(tokenRaw[:])

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, errors.New("listen on loopback runtime status socket")
	}

	server := &loopbackServer{
		listener: listener,
		path:     path,
		token:    token,
		snapshot: snapshot,
		done:     make(chan struct{}),
	}
	go server.serve()

	info, err := writeLoopbackMetadataAtomically(path, loopbackMetadata{
		Addr:  listener.Addr().String(),
		Token: token,
	})
	if err != nil {
		_ = listener.Close()
		<-server.done
		return nil, err
	}
	server.fileInfo = info
	return server, nil
}

func (server *loopbackServer) close() error {
	if server == nil {
		return nil
	}
	var closeErr error
	server.once.Do(func() {
		closeErr = server.listener.Close()
		<-server.done
		if server.fileInfo != nil {
			if current, err := os.Lstat(server.path); err == nil && os.SameFile(current, server.fileInfo) {
				_ = os.Remove(server.path)
			}
		}
	})
	return closeErr
}

func (server *loopbackServer) serve() {
	defer close(server.done)
	for {
		connection, err := server.listener.Accept()
		if err != nil {
			return
		}
		go server.handleConnection(connection)
	}
}

func (server *loopbackServer) handleConnection(connection net.Conn) {
	defer connection.Close()
	_ = connection.SetDeadline(time.Now().Add(2 * time.Second))

	var request runtimeControlRequest
	decoder := json.NewDecoder(io.LimitReader(connection, maximumRuntimeControl))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		return
	}
	if len(request.Token) != len(server.token) ||
		subtle.ConstantTimeCompare([]byte(request.Token), []byte(server.token)) != 1 {
		return
	}

	switch request.Command {
	case "status":
		_ = json.NewEncoder(connection).Encode(server.snapshot())
	case "disconnect":
		server.controlMu.RLock()
		stop := server.stop
		server.controlMu.RUnlock()
		if stop != nil {
			_ = json.NewEncoder(connection).Encode(runtimeControlResponse{OK: true})
			_ = connection.Close()
			stop()
		} else {
			_ = json.NewEncoder(connection).Encode(runtimeControlResponse{OK: false})
		}
	}
}

func queryLoopback(path string) (Snapshot, error) {
	meta, err := loadLoopbackMetadataForClient(path)
	if err != nil {
		return Snapshot{}, err
	}
	payload, dialed, err := exchangeLoopback(meta, "status", 2*time.Second)
	if !dialed {
		return Snapshot{}, ErrNotRunning
	}
	if err != nil || len(payload) == 0 || len(payload) > maximumRuntimeStatus {
		return Snapshot{}, errors.New("runtime status response is invalid")
	}
	var snapshot Snapshot
	if err := json.Unmarshal(payload, &snapshot); err != nil {
		return Snapshot{}, errors.New("runtime status response is invalid")
	}
	if !validRuntimeStatusSnapshot(snapshot) {
		return Snapshot{}, errors.New("runtime status response is invalid")
	}
	return snapshot, nil
}

func requestLoopbackDisconnect(path string) error {
	meta, err := loadLoopbackMetadataForClient(path)
	if err != nil {
		if errors.Is(err, ErrNotRunning) {
			return ErrNotRunning
		}
		return errors.New("inspect runtime status socket")
	}
	payload, dialed, err := exchangeLoopback(meta, "disconnect", 2*time.Second)
	if !dialed {
		return ErrNotRunning
	}
	if err != nil || len(payload) == 0 || len(payload) > maximumRuntimeControl {
		return errors.New("runtime rejected disconnect request")
	}
	var response runtimeControlResponse
	if err := json.Unmarshal(payload, &response); err != nil || !response.OK {
		return errors.New("runtime rejected disconnect request")
	}
	return nil
}

func exchangeLoopback(meta loopbackMetadata, command string, timeout time.Duration) ([]byte, bool, error) {
	connection, err := net.DialTimeout("tcp", meta.Addr, timeout)
	if err != nil {
		return nil, false, err
	}
	defer connection.Close()
	_ = connection.SetDeadline(time.Now().Add(timeout))
	if err := json.NewEncoder(connection).Encode(runtimeControlRequest{
		Token:   meta.Token,
		Command: command,
	}); err != nil {
		return nil, true, errors.New("send runtime control request")
	}
	limit := maximumRuntimeStatus
	if command == "disconnect" {
		limit = maximumRuntimeControl
	}
	payload, err := io.ReadAll(io.LimitReader(connection, int64(limit+1)))
	if err != nil {
		return nil, true, err
	}
	return payload, true, nil
}

func ensureLoopbackDirectory(dir string) error {
	if err := owneronly.MkdirAll(dir); err != nil {
		return errors.New("create private runtime status directory")
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return errors.New("inspect runtime status directory")
	}
	return validateLoopbackDirectory(dir, info)
}

func validateLoopbackDirectory(dir string, info os.FileInfo) error {
	if !info.IsDir() || owneronly.Restricted(dir, info, 0o700) != nil {
		return errors.New("runtime status directory is unsafe")
	}
	if !owneronly.Owned(dir, info) {
		return errors.New("runtime status directory has the wrong owner")
	}
	return nil
}

func validateLoopbackFile(path string, info os.FileInfo) error {
	if !info.Mode().IsRegular() {
		return errors.New("runtime status path is not a regular control file")
	}
	if err := owneronly.Restricted(path, info, 0o600); err != nil {
		return errors.New("runtime status socket permissions are unsafe")
	}
	if !owneronly.Owned(path, info) {
		return errors.New("runtime status socket has the wrong owner")
	}
	if info.Size() <= 0 || info.Size() > maximumRuntimeControl {
		return errors.New("runtime status metadata has invalid size")
	}
	return nil
}

func readAndValidateLoopbackMetadata(path string, expectedInfo os.FileInfo) (loopbackMetadata, error) {
	file, err := os.Open(path)
	if err != nil {
		return loopbackMetadata{}, errors.New("open runtime status control file")
	}
	defer file.Close()
	openedInfo, err := file.Stat()
	if err != nil || !os.SameFile(expectedInfo, openedInfo) {
		return loopbackMetadata{}, errors.New("runtime status control file changed while opening")
	}
	data, err := io.ReadAll(io.LimitReader(file, maximumRuntimeControl+1))
	if err != nil || len(data) == 0 || len(data) > maximumRuntimeControl {
		return loopbackMetadata{}, errors.New("read runtime status control file")
	}
	var meta loopbackMetadata
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&meta); err != nil {
		return loopbackMetadata{}, errors.New("runtime status path is not a valid control file")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return loopbackMetadata{}, errors.New("runtime status path is not a valid control file")
	}
	if !validLoopbackAddr(meta.Addr) || !validLoopbackToken(meta.Token) {
		return loopbackMetadata{}, errors.New("runtime status control metadata is invalid")
	}
	return meta, nil
}

func loadLoopbackMetadataForClient(path string) (loopbackMetadata, error) {
	dir := filepath.Dir(path)
	directoryInfo, err := os.Lstat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return loopbackMetadata{}, ErrNotRunning
	}
	if err != nil {
		return loopbackMetadata{}, errors.New("inspect runtime status directory")
	}
	if err := validateLoopbackDirectory(dir, directoryInfo); err != nil {
		return loopbackMetadata{}, err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return loopbackMetadata{}, ErrNotRunning
	}
	if err != nil {
		return loopbackMetadata{}, errors.New("inspect runtime status socket")
	}
	if err := validateLoopbackFile(path, info); err != nil {
		return loopbackMetadata{}, err
	}
	return readAndValidateLoopbackMetadata(path, info)
}

func prepareLoopbackFile(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return errors.New("inspect runtime status socket")
	}
	if err := validateLoopbackFile(path, info); err != nil {
		return err
	}
	meta, err := readAndValidateLoopbackMetadata(path, info)
	if err != nil {
		return err
	}
	if loopbackRuntimeAlive(meta) {
		return ErrAlreadyActive
	}
	current, err := os.Lstat(path)
	if err != nil || !os.SameFile(current, info) {
		return errors.New("runtime status socket changed while checking liveness")
	}
	if err := os.Remove(path); err != nil {
		return errors.New("remove stale runtime status socket")
	}
	return nil
}

func loopbackRuntimeAlive(meta loopbackMetadata) bool {
	payload, dialed, err := exchangeLoopback(meta, "status", 250*time.Millisecond)
	if !dialed || err != nil || len(payload) == 0 || len(payload) > maximumRuntimeStatus {
		return false
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(payload, &raw); err != nil {
		return false
	}
	_, hasSchema := raw["schema_version"]
	_, hasRunning := raw["running"]
	_, hasState := raw["state"]
	return hasSchema && hasRunning && hasState
}

func writeLoopbackMetadataAtomically(path string, meta loopbackMetadata) (os.FileInfo, error) {
	payload, err := json.Marshal(meta)
	if err != nil {
		return nil, errors.New("encode runtime status metadata")
	}
	payload = append(payload, '\n')
	dir := filepath.Dir(path)
	temporary, err := os.CreateTemp(dir, ".nju-connect-runtime-*")
	if err != nil {
		return nil, errors.New("create runtime status metadata")
	}
	temporaryPath := temporary.Name()
	removeTemporary := true
	defer func() {
		if removeTemporary {
			_ = os.Remove(temporaryPath)
		}
	}()

	if err := owneronly.Restrict(temporary, 0o600); err != nil {
		_ = temporary.Close()
		return nil, errors.New("protect runtime status socket")
	}
	written, err := temporary.Write(payload)
	if err != nil || written != len(payload) {
		_ = temporary.Close()
		return nil, errors.New("write runtime status metadata")
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return nil, errors.New("sync runtime status metadata")
	}
	if err := temporary.Close(); err != nil {
		return nil, errors.New("close runtime status metadata")
	}
	if _, err := os.Lstat(path); err == nil {
		return nil, ErrAlreadyActive
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("inspect runtime status socket")
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return nil, errors.New("publish runtime status socket")
	}
	removeTemporary = false
	info, err := os.Lstat(path)
	if err != nil {
		_ = os.Remove(path)
		return nil, errors.New("inspect runtime status socket")
	}
	return info, nil
}

func validLoopbackAddr(address string) bool {
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return false
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 {
		return false
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.Is4() && addr.IsLoopback()
}

func validLoopbackToken(token string) bool {
	if len(token) != loopbackTokenBytes*2 {
		return false
	}
	decoded, err := hex.DecodeString(token)
	return err == nil && len(decoded) == loopbackTokenBytes
}
