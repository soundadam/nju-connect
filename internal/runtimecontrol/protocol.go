package runtimecontrol

import (
	"net"
	"net/netip"

	"github.com/soundadam/nju-connect/internal/runtime"
)

const (
	maximumRuntimeStatus  = 16 << 10
	maximumRuntimeControl = 1024
)

type runtimeControlRequest struct {
	Token   string `json:"token,omitempty"`
	Command string `json:"command"`
}

type runtimeControlResponse struct {
	OK bool `json:"ok"`
}

func validRuntimeStatusSnapshot(snapshot Snapshot) bool {
	if snapshot.SchemaVersion != SchemaVersion || !snapshot.Running || !validRuntimeStatusState(snapshot.State) ||
		!validRuntimeStatusProfile(snapshot.Profile) || !validAccessEvidence(snapshot.AccessEvidence) ||
		!validStatusSOCKSListen(snapshot.SOCKSListen) || !validCommandFailure(snapshot.LastCommandFailure) ||
		!validDataFailure(snapshot.LastDataFailure) {
		return false
	}
	return true
}

func validRuntimeStatusProfile(profile runtime.ProtocolProfileID) bool {
	return profile == runtime.ProfileCommunityUTLSCompat || profile == runtime.ProfileATrustTCP
}

func validAccessEvidence(value string) bool {
	return value == "unknown" || value == "available" || value == "unavailable"
}

func validStatusSOCKSListen(address string) bool {
	if address == "" {
		return true
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil || port == "" {
		return false
	}
	parsed, err := netip.ParseAddr(host)
	return err == nil && parsed.IsLoopback()
}

func validCommandFailure(stage string) bool {
	switch stage {
	case "", "upstream_connect_failed", "protocol_tls_handshake_failed", "protocol_tls_certificate_failed",
		"protocol_preface_failed", "send_ip_write_failed", "send_ip_read_failed", "send_ip_rejected":
		return true
	default:
		return false
	}
}

func validDataFailure(stage string) bool {
	switch stage {
	case "", "rx_handshake_failed", "tx_handshake_failed", "rx_stream_closed", "rx_invalid_ipv4", "tx_stream_closed":
		return true
	default:
		return false
	}
}

func validRuntimeStatusState(state string) bool {
	return state == "connecting" || state == "connected" || state == "reconnecting"
}
