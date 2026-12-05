package aihub

import (
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func (r *Runtime) resolveNewPlatformExecutableCandidates(platformID, localApp, progFiles, progFiles86 string) []string {
	var c []string
	switch runtime.GOOS {
	case "windows":
		add := func(sub ...string) {
			if localApp != "" {
				c = append(c, filepath.Join(append([]string{localApp, "Programs"}, sub...)...))
				c = append(c, filepath.Join(append([]string{localApp}, sub...)...))
			}
			if progFiles != "" {
				c = append(c, filepath.Join(append([]string{progFiles}, sub...)...))
			}
			if progFiles86 != "" {
				c = append(c, filepath.Join(append([]string{progFiles86}, sub...)...))
			}
		}
		switch platformID {
		case PlatformTrae:
			add("Trae CN", "Trae CN.exe")
			add("Trae", "Trae.exe")
			add("TRAE SOLO CN", "TRAE SOLO CN.exe")
			add("TRAE SOLO", "TRAE SOLO.exe")
		case TraeVariantCN:
			add("Trae CN", "Trae CN.exe")
		case TraeVariantSoloCN:
			add("TRAE SOLO CN", "TRAE SOLO CN.exe")
		case TraeVariantSolo:
			add("TRAE SOLO", "TRAE SOLO.exe")
		case PlatformQoder, QoderChannelCN:
			add("Qoder CN", "Qoder CN.exe")
			add("Qoder", "Qoder.exe")
		case PlatformKiro:
			add("Kiro", "Kiro.exe")
		case PlatformCursor:
			add("cursor", "Cursor.exe")
			add("Cursor", "Cursor.exe")
		}
	case "darwin":
		switch platformID {
		case PlatformTrae:
			c = []string{"/Applications/Trae CN.app/Contents/MacOS/Electron", "/Applications/Trae.app/Contents/MacOS/Electron"}
		case TraeVariantCN:
			c = []string{"/Applications/Trae CN.app/Contents/MacOS/Electron"}
		case TraeVariantSoloCN:
			c = []string{"/Applications/TRAE SOLO CN.app/Contents/MacOS/Electron"}
		case TraeVariantSolo:
			c = []string{"/Applications/TRAE SOLO.app/Contents/MacOS/Electron"}
		case PlatformQoder, QoderChannelCN:
			c = []string{"/Applications/Qoder CN.app/Contents/MacOS/Electron", "/Applications/Qoder.app/Contents/MacOS/Electron"}
		case PlatformKiro:
			c = []string{"/Applications/Kiro.app/Contents/MacOS/Electron"}
		case PlatformCursor:
			c = []string{"/Applications/Cursor.app/Contents/MacOS/Cursor"}
		}
	default:
		switch platformID {
		case PlatformTrae, TraeVariantCN:
			c = []string{"/usr/bin/trae", "/opt/trae/trae"}
		case PlatformQoder, QoderChannelCN:
			c = []string{"/usr/bin/qoder", "/opt/qoder/qoder"}
		case PlatformKiro:
			c = []string{"/usr/bin/kiro", "/opt/kiro/kiro"}
		case PlatformCursor:
			c = []string{"/usr/bin/cursor", "/opt/cursor/cursor"}
		}
	}
	return c
}

func (r *Runtime) stopNewPlatformClient(ctx context.Context, platformID string) error {
	var names []string
	switch strings.ToLower(strings.TrimSpace(platformID)) {
	case PlatformTrae:
		names = []string{"Trae CN.exe", "Trae.exe", "TRAE SOLO CN.exe", "TRAE SOLO.exe"}
	case TraeVariantCN:
		names = []string{"Trae CN.exe"}
	case TraeVariantSoloCN:
		names = []string{"TRAE SOLO CN.exe", "Trae Solo CN.exe"}
	case TraeVariantSolo:
		names = []string{"TRAE SOLO.exe", "Trae Solo.exe"}
	case PlatformQoder:
		names = []string{"Qoder CN.exe", "QoderCN.exe", "Qoder.exe"}
	case QoderChannelCN:
		names = []string{"Qoder CN.exe", "QoderCN.exe"}
	case PlatformKiro:
		names = []string{"Kiro.exe"}
	case PlatformCursor:
		names = []string{"Cursor.exe"}
	default:
		return nil
	}
	return r.launcher().StopProcessTree(ctx, names, nil, 8*time.Second)
}
