package hostenv

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestUpsertOpenCodeAuthEntryMergeAndFailClosed(t *testing.T) {
	home := t.TempDir()
	path := ResolveOpenCodeAuthPath(home, "", true)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"existing":{"type":"api","key":"keep"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	written, err := UpsertOpenCodeAuthEntry(home, "", true, "provider_a", map[string]any{
		"type":    "oauth",
		"access":  "tok_1",
		"refresh": "rt_1",
		"expires": int64(1800000000000),
	})
	if err != nil || written != path {
		t.Fatalf("UpsertOpenCodeAuthEntry failed: written=%q err=%v", written, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if _, ok := doc["existing"]; !ok {
		t.Fatalf("existing provider entry lost: %+v", doc)
	}
	pa, _ := doc["provider_a"].(map[string]any)
	if pa["access"] != "tok_1" {
		t.Fatalf("unexpected provider_a: %+v", pa)
	}

	// 畸形 JSON 必须 fail-closed
	if err := os.WriteFile(path, []byte("{bad-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := UpsertOpenCodeAuthEntry(home, "", true, "provider_a", map[string]any{"type": "api", "key": "x"}); err == nil {
		t.Fatal("expected fail-closed error on invalid JSON")
	}
}

func TestUpsertOpenClawAuthProfileMerge(t *testing.T) {
	home := t.TempDir()
	path := ResolveOpenClawAuthProfilesPath(home, true)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	seed := `{"version":1,"customMeta":"preserve","profiles":{"other:default":{"type":"api","key":"k"}}}`
	if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
		t.Fatal(err)
	}

	written, err := UpsertOpenClawAuthProfile(home, true, "acct:default", map[string]any{
		"type":    "oauth",
		"access":  "acc_tok",
		"refresh": "ref_tok",
		"expires": int64(1800000000000),
	})
	if err != nil || written != path {
		t.Fatalf("UpsertOpenClawAuthProfile failed: written=%q err=%v", written, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["customMeta"] != "preserve" {
		t.Fatalf("customMeta lost: %+v", doc)
	}
	profiles, _ := doc["profiles"].(map[string]any)
	if _, ok := profiles["other:default"]; !ok {
		t.Fatalf("other profile lost: %+v", profiles)
	}
	if _, ok := profiles["acct:default"]; !ok {
		t.Fatalf("acct profile missing: %+v", profiles)
	}
}
