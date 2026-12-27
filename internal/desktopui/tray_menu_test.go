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
		{ScenarioSetup, "未配置"},
		{ScenarioStopped, "未连接"},
		{ScenarioConnecting, "aTrust · 连接中"},
		{ScenarioWaitingMFA, "aTrust · 待验证"},
		{ScenarioWaitingOAuth, "aTrust · 待验证"},
		{ScenarioConnected, "aTrust · 已连接"},
		{ScenarioReconnecting, "aTrust · 重连中"},
		{ScenarioCredentialRejected, "aTrust · 认证失败"},
		{ScenarioTransportFailed, "aTrust · 已断开"},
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
	if got := trayStatusText(PanelSnapshot{}); got != "未连接" {
		t.Errorf("zero snapshot = %q, want 未连接", got)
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
		for _, label := range []string{"未连接", "打开面板", "断开连接", "退出"} {
			if !has(label) {
				t.Errorf("%s: menu lacks %q", tc.name, label)
			}
		}
	}
}
