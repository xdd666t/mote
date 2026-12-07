package freebies

import (
	"fmt"
	"strings"

	"mote/backend/internal/core/persistence"
)

func sealString(vault *persistence.SecretVault, plain string) (string, error) {
	if strings.TrimSpace(plain) == "" {
		return "", nil
	}
	if vault == nil {
		return "", fmt.Errorf("加密保险库未初始化")
	}
	return vault.Seal(plain)
}

func openString(vault *persistence.SecretVault, sealed string) (string, error) {
	if strings.TrimSpace(sealed) == "" {
		return "", nil
	}
	if vault == nil {
		return "", fmt.Errorf("加密保险库未初始化")
	}
	return vault.Open(sealed)
}

func maskSecretKey(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	runes := []rune(s)
	n := len(runes)
	if n <= 8 {
		return "****"
	}
	head := 4
	if strings.HasPrefix(s, "sk-") && n >= 12 {
		head = 6
	}
	return string(runes[:head]) + "••••" + string(runes[n-4:])
}

func scrubLogMessage(msg string) string {
	clean := strings.TrimSpace(msg)
	if len(clean) > 400 {
		clean = clean[:400] + "..."
	}
	return clean
}
