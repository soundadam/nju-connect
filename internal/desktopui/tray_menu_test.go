package desktopui

import (
	"bytes"
	"testing"
)

func TestTrayStatusText(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		scenario Scenario
		want     string
	}{
		{ScenarioSetup, "Not set up"},
		{ScenarioStopped, "Off"},
		{ScenarioConnecting, "aTrust · Connecting"},
		{ScenarioWaitingMFA, "aTrust · Verify"},
		{ScenarioWaitingOAuth, "aTrust · Verify"},
		{ScenarioConnected, "aTrust · Connected"},
		{ScenarioReconnecting, "aTrust · Reconnecting"},
		{ScenarioCredentialRejected, "aTrust · Auth failed"},
		{ScenarioTransportFailed, "aTrust · Disconnected"},
	} {
		snap := PanelSnapshot{
			Scenario:    tc.scenario,
			Phase:       PhaseForScenario(tc.scenario),
			Backend:     BackendATrust,
			SOCKSListen: "127.0.0.1:1081",
		}
		if got := trayStatusText(snap); got != tc.want {
			t.Errorf("%s: status = %q, want %q", tc.scenario, got, tc.want)
		}
		wantTip := tc.want
		if tc.scenario == ScenarioConnected {
			wantTip += "\nSOCKS5 127.0.0.1:1081"
		}
		if got := trayTooltipBody(snap); got != wantTip {
			t.Errorf("%s: tooltip = %q, want %q", tc.scenario, got, wantTip)
		}
	}
	if got := trayStatusText(PanelSnapshot{}); got != "Off" {
		t.Errorf("zero snapshot = %q, want Off", got)
	}
}

func TestSNIMenuFollowsCatalog(t *testing.T) {
	t.Parallel()

	aTrust := BackendDescriptor{ID: BackendATrust, DisplayName: "aTrust"}
	easy := BackendDescriptor{ID: BackendEasyConnect, DisplayName: "EasyConnect"}
	for _, tc := range []struct {
		name             string
		backends         []BackendDescriptor
		wantATrust, want bool // want: EasyConnect
	}{
		{"aTrust only", []BackendDescriptor{aTrust}, true, false},
		{"both", []BackendDescriptor{aTrust, easy}, true, true},
		{"EasyConnect only", []BackendDescriptor{easy}, false, true},
		{"empty catalog", nil, true, false},
	} {
		c := &SNIClient{menuRev: 1, snap: PanelSnapshot{
			Scenario: ScenarioStopped,
			Phase:    PhaseStopped,
			Backend:  BackendATrust,
			Catalog:  BackendCatalog{Backends: tc.backends},
		}}
		var w dbusWriter
		c.writeMenuLayout(&w)

		has := func(label string) bool {
			var enc dbusWriter
			enc.writeString(label) // length-prefixed, so only whole labels match
			return bytes.Contains(w.bytes(), enc.bytes())
		}
		if got := has("aTrust"); got != tc.wantATrust {
			t.Errorf("%s: aTrust listed = %v, want %v", tc.name, got, tc.wantATrust)
		}
		if got := has("EasyConnect"); got != tc.want {
			t.Errorf("%s: EasyConnect listed = %v, want %v", tc.name, got, tc.want)
		}
		for _, label := range []string{"Off", "Open", "Disconnect", "Quit"} {
			if !has(label) {
				t.Errorf("%s: menu lacks %q", tc.name, label)
			}
		}
	}
}
