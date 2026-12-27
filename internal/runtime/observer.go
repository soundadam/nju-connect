package runtime

import (
	"time"
)

// CommandFailureStage is a fixed, secret-free stage name for command failures.
type CommandFailureStage string

const (
	CommandUpstreamConnectFailed        CommandFailureStage = CommandFailureStage(StageUpstreamConnectFailed)
	CommandProtocolTLSHandshakeFailed   CommandFailureStage = CommandFailureStage(StageProtocolTLSHandshakeFailed)
	CommandProtocolTLSCertificateFailed CommandFailureStage = CommandFailureStage(StageProtocolTLSCertificateFailed)
	CommandProtocolPrefaceFailed        CommandFailureStage = CommandFailureStage(StageProtocolPrefaceFailed)
	CommandSendIPWriteFailed            CommandFailureStage = CommandFailureStage(StageSendIPWriteFailed)
	CommandSendIPReadFailed             CommandFailureStage = CommandFailureStage(StageSendIPReadFailed)
	CommandSendIPRejected               CommandFailureStage = CommandFailureStage(StageSendIPRejected)
)

// SanitizedCommandFailure is safe to publish to CLI and UI observers.
type SanitizedCommandFailure struct {
	Attempt uint64
	Stage   CommandFailureStage
	At      time.Time
}

// DataFailureStage is a fixed, secret-free stage name for data stream failures.
type DataFailureStage string

const (
	DataRXHandshakeFailed DataFailureStage = DataFailureStage(StageRXHandshakeFailed)
	DataTXHandshakeFailed DataFailureStage = DataFailureStage(StageTXHandshakeFailed)
	DataRXStreamClosed    DataFailureStage = DataFailureStage(StageRXStreamClosed)
	DataRXInvalidIPv4     DataFailureStage = DataFailureStage(StageRXInvalidIPv4)
	DataTXStreamClosed    DataFailureStage = DataFailureStage(StageTXStreamClosed)
)

// TrafficSnapshot is deliberately limited to application payload and SOCKS
// connection counters. It cannot carry gateway identities or wire data.
type TrafficSnapshot struct {
	SessionStartedAt  time.Time
	UploadBytes       uint64
	DownloadBytes     uint64
	ActiveConnections int64
	TotalConnections  uint64
}

// Observer is the minimal sanitized bridge the CLI reports runtime state through.
// Implementations must tolerate callbacks from runtime-owned goroutines.
type Observer interface {
	StateChanged(State)
	CommandFailed(SanitizedCommandFailure)
	DataFailed(DataFailureStage)
	SOCKSListening(string)
	TrafficChanged(TrafficSnapshot)
	AccessEvidence(bool)
}

// ObserverFuncs adapts optional callbacks to Observer.
type ObserverFuncs struct {
	OnState          func(State)
	OnCommandFailure func(SanitizedCommandFailure)
	OnDataFailure    func(DataFailureStage)
	OnSOCKSListen    func(string)
	OnTraffic        func(TrafficSnapshot)
	OnAccessEvidence func(bool)
}

func (observer ObserverFuncs) StateChanged(state State) {
	if observer.OnState != nil {
		observer.OnState(state)
	}
}

func (observer ObserverFuncs) CommandFailed(failure SanitizedCommandFailure) {
	if failure.Attempt != 0 && !failure.At.IsZero() && validCommandFailureStage(failure.Stage) && observer.OnCommandFailure != nil {
		observer.OnCommandFailure(failure)
	}
}

func (observer ObserverFuncs) DataFailed(stage DataFailureStage) {
	if validDataFailureStage(stage) && observer.OnDataFailure != nil {
		observer.OnDataFailure(stage)
	}
}

func (observer ObserverFuncs) SOCKSListening(address string) {
	if observer.OnSOCKSListen != nil {
		observer.OnSOCKSListen(address)
	}
}

func (observer ObserverFuncs) TrafficChanged(snapshot TrafficSnapshot) {
	if observer.OnTraffic != nil {
		observer.OnTraffic(snapshot)
	}
}

func (observer ObserverFuncs) AccessEvidence(available bool) {
	if observer.OnAccessEvidence != nil {
		observer.OnAccessEvidence(available)
	}
}

func validCommandFailureStage(stage CommandFailureStage) bool {
	switch stage {
	case CommandUpstreamConnectFailed,
		CommandProtocolTLSHandshakeFailed,
		CommandProtocolTLSCertificateFailed,
		CommandProtocolPrefaceFailed,
		CommandSendIPWriteFailed,
		CommandSendIPReadFailed,
		CommandSendIPRejected:
		return true
	default:
		return false
	}
}

func validDataFailureStage(stage DataFailureStage) bool {
	return stage == DataRXHandshakeFailed || stage == DataTXHandshakeFailed ||
		stage == DataRXStreamClosed || stage == DataRXInvalidIPv4 || stage == DataTXStreamClosed
}
