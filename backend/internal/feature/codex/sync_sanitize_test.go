package codex

import (
	"encoding/json"
	"testing"
)

func TestSanitizeSyncedSettingsAlwaysStripsRemoteMachinePaths(t *testing.T) {
	p := &Plugin{}
	incoming, _ := json.Marshal(Settings{
		SyncWSL:              true,
		WSLConfigDir:         `\\wsl$\Ubuntu\home\dev\.codex`,
		SpecifiedAppPath:     `C:\Users\dev\AppData\Local\Programs\Codex\Codex.exe`,
		SyncOpenCodeOnSwitch: true,
	})

	// 1. 导出或目标机无本机路径配置时（local 为空），绝不继承远端 Windows 路径
	outRaw := p.SanitizeSyncedSettings(incoming, nil)
	var out Settings
	if err := json.Unmarshal(outRaw, &out); err != nil {
		t.Fatalf("unmarshal sanitized: %v", err)
	}
	if out.WSLConfigDir != "" || out.SpecifiedAppPath != "" {
		t.Fatalf("expected remote machine paths stripped when local empty, got wsl=%q app=%q", out.WSLConfigDir, out.SpecifiedAppPath)
	}
	if !out.SyncOpenCodeOnSwitch {
		t.Fatalf("expected portable settings preserved")
	}

	// 2. 目标机已有本机路径时保留目标机路径
	local, _ := json.Marshal(Settings{
		WSLConfigDir:     "",
		SpecifiedAppPath: "/Applications/Codex.app",
	})
	outRaw2 := p.SanitizeSyncedSettings(incoming, local)
	var out2 Settings
	if err := json.Unmarshal(outRaw2, &out2); err != nil {
		t.Fatalf("unmarshal sanitized2: %v", err)
	}
	if out2.SpecifiedAppPath != "/Applications/Codex.app" || out2.WSLConfigDir != "" {
		t.Fatalf("expected local macOS path preserved and remote WSL stripped, got app=%q wsl=%q", out2.SpecifiedAppPath, out2.WSLConfigDir)
	}
}
