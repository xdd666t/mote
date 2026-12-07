package main

import (
	"path/filepath"
	"testing"
)

func TestStaticFSCandidatesIncludesMacOSResourcesAndLinuxOpt(t *testing.T) {
	cands := staticFSCandidates("", filepath.FromSlash("/Applications/Mote.app/Contents/MacOS/Mote"))
	wantMacRes := filepath.Clean(filepath.FromSlash("/Applications/Mote.app/Contents/Resources/web-dist"))
	foundMac := false
	foundOpt := false
	for _, c := range cands {
		if filepath.Clean(c) == wantMacRes {
			foundMac = true
		}
		if c == "/opt/mote/web-dist" {
			foundOpt = true
		}
	}
	if !foundMac {
		t.Fatalf("expected macOS Resources/web-dist candidate %q in %v", wantMacRes, cands)
	}
	if !foundOpt {
		t.Fatalf("expected Linux /opt/mote/web-dist candidate in %v", cands)
	}
}
