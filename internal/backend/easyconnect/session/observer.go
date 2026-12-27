//go:build easyconnect

package nativeapp

import (
	"net"
	"net/netip"
	"strconv"
	"sync"

	"github.com/soundadam/nju-connect/internal/runtime"
	"github.com/soundadam/nju-connect/internal/traffic"
)

type State = runtime.State

const (
	StateConnecting   State = runtime.StateConnecting
	StateConnected    State = runtime.StateConnected
	StateReconnecting State = runtime.StateReconnecting
)

type CommandFailureStage = runtime.CommandFailureStage

const (
	CommandUpstreamConnectFailed        CommandFailureStage = runtime.CommandUpstreamConnectFailed
	CommandProtocolTLSHandshakeFailed   CommandFailureStage = runtime.CommandProtocolTLSHandshakeFailed
	CommandProtocolTLSCertificateFailed CommandFailureStage = runtime.CommandProtocolTLSCertificateFailed
	CommandProtocolPrefaceFailed        CommandFailureStage = runtime.CommandProtocolPrefaceFailed
	CommandSendIPWriteFailed            CommandFailureStage = runtime.CommandSendIPWriteFailed
	CommandSendIPReadFailed             CommandFailureStage = runtime.CommandSendIPReadFailed
	CommandSendIPRejected               CommandFailureStage = runtime.CommandSendIPRejected
)

type CommandFailure = runtime.SanitizedCommandFailure

type DataFailureStage = runtime.DataFailureStage

const (
	DataRXHandshakeFailed DataFailureStage = runtime.DataRXHandshakeFailed
	DataTXHandshakeFailed DataFailureStage = runtime.DataTXHandshakeFailed
	DataRXStreamClosed    DataFailureStage = runtime.DataRXStreamClosed
	DataRXInvalidIPv4     DataFailureStage = runtime.DataRXInvalidIPv4
	DataTXStreamClosed    DataFailureStage = runtime.DataTXStreamClosed
)

type TrafficSnapshot = runtime.TrafficSnapshot

type Observer = runtime.Observer

type ObserverFuncs = runtime.ObserverFuncs

type serializedObserver struct {
	mu       sync.Mutex
	observer Observer
}

func newSerializedObserver(observer Observer) *serializedObserver {
	return &serializedObserver{observer: observer}
}

func (observer *serializedObserver) state(runtimeState runtime.State) {
	state, valid := sanitizedState(runtimeState)
	if !valid || observer.observer == nil {
		return
	}
	observer.mu.Lock()
	defer observer.mu.Unlock()
	observer.observer.StateChanged(state)
}

func (observer *serializedObserver) commandFailure(runtimeFailure runtime.CommandFailure) {
	stage, valid := sanitizedCommandFailureStage(runtimeFailure.Stage)
	if !valid || runtimeFailure.Attempt == 0 || runtimeFailure.At.IsZero() || observer.observer == nil {
		return
	}
	observer.mu.Lock()
	defer observer.mu.Unlock()
	observer.observer.CommandFailed(CommandFailure{
		Attempt: runtimeFailure.Attempt,
		Stage:   stage,
		At:      runtimeFailure.At.UTC(),
	})
}

func (observer *serializedObserver) dataFailure(runtimeStage runtime.FailureStage) {
	stage, valid := sanitizedDataFailureStage(runtimeStage)
	if !valid || observer.observer == nil {
		return
	}
	observer.mu.Lock()
	defer observer.mu.Unlock()
	observer.observer.DataFailed(stage)
}

func (observer *serializedObserver) listen(address net.Addr) {
	listen, valid := sanitizedLoopbackAddress(address)
	if !valid || observer.observer == nil {
		return
	}
	observer.mu.Lock()
	defer observer.mu.Unlock()
	observer.observer.SOCKSListening(listen)
}

func (observer *serializedObserver) trafficSnapshot(snapshot traffic.Snapshot) {
	if observer.observer == nil {
		return
	}
	observer.mu.Lock()
	defer observer.mu.Unlock()
	observer.observer.TrafficChanged(sanitizedRuntimeTraffic(snapshot))
}

func (observer *serializedObserver) accessEvidence(available bool) {
	if observer.observer == nil {
		return
	}
	observer.mu.Lock()
	defer observer.mu.Unlock()
	observer.observer.AccessEvidence(available)
}

func sanitizedState(state runtime.State) (State, bool) {
	switch state {
	case runtime.StateConnecting:
		return StateConnecting, true
	case runtime.StateConnected:
		return StateConnected, true
	case runtime.StateReconnecting:
		return StateReconnecting, true
	default:
		return "", false
	}
}

func sanitizedCommandFailureStage(stage runtime.FailureStage) (CommandFailureStage, bool) {
	switch stage {
	case runtime.StageUpstreamConnectFailed:
		return CommandUpstreamConnectFailed, true
	case runtime.StageProtocolTLSHandshakeFailed:
		return CommandProtocolTLSHandshakeFailed, true
	case runtime.StageProtocolTLSCertificateFailed:
		return CommandProtocolTLSCertificateFailed, true
	case runtime.StageProtocolPrefaceFailed:
		return CommandProtocolPrefaceFailed, true
	case runtime.StageSendIPWriteFailed:
		return CommandSendIPWriteFailed, true
	case runtime.StageSendIPReadFailed:
		return CommandSendIPReadFailed, true
	case runtime.StageSendIPRejected:
		return CommandSendIPRejected, true
	default:
		return "", false
	}
}

func sanitizedDataFailureStage(stage runtime.FailureStage) (DataFailureStage, bool) {
	switch stage {
	case runtime.StageRXHandshakeFailed:
		return DataRXHandshakeFailed, true
	case runtime.StageTXHandshakeFailed:
		return DataTXHandshakeFailed, true
	case runtime.StageRXStreamClosed:
		return DataRXStreamClosed, true
	case runtime.StageRXInvalidIPv4:
		return DataRXInvalidIPv4, true
	case runtime.StageTXStreamClosed:
		return DataTXStreamClosed, true
	default:
		return "", false
	}
}

func sanitizedLoopbackAddress(address net.Addr) (string, bool) {
	if address == nil {
		return "", false
	}
	host, portText, err := net.SplitHostPort(address.String())
	if err != nil {
		return "", false
	}
	parsed, err := netip.ParseAddr(host)
	if err != nil || !parsed.IsLoopback() {
		return "", false
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil || port == 0 {
		return "", false
	}
	return net.JoinHostPort(parsed.String(), strconv.FormatUint(port, 10)), true
}

func sanitizedRuntimeTraffic(snapshot traffic.Snapshot) TrafficSnapshot {
	return TrafficSnapshot{
		SessionStartedAt:  snapshot.SessionStartedAt,
		UploadBytes:       snapshot.UploadBytes,
		DownloadBytes:     snapshot.DownloadBytes,
		ActiveConnections: snapshot.ActiveConnections,
		TotalConnections:  snapshot.TotalConnections,
	}
}
