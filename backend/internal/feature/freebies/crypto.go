package freebies

import (
	"encoding/json"
	"fmt"
	"sort"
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

func sealCredentials(vault *persistence.SecretVault, creds *AccountCredentials) (string, string, error) {
	if creds == nil || isEmptyCredentials(*creds) {
		return "", "未配置凭据", nil
	}
	raw, err := json.Marshal(creds)
	if err != nil {
		return "", "", err
	}
	sealed, err := sealString(vault, string(raw))
	if err != nil {
		return "", "", err
	}
	return sealed, summarizeCredentials(*creds), nil
}

func openCredentials(vault *persistence.SecretVault, sealed string) (AccountCredentials, error) {
	var out AccountCredentials
	if strings.TrimSpace(sealed) == "" {
		return out, nil
	}
	plain, err := openString(vault, sealed)
	if err != nil {
		return out, err
	}
	if strings.TrimSpace(plain) == "" {
		return out, nil
	}
	if err = json.Unmarshal([]byte(plain), &out); err != nil {
		return out, err
	}
	return out, nil
}

func isEmptyCredentials(c AccountCredentials) bool {
	return strings.TrimSpace(c.Cookie) == "" &&
		strings.TrimSpace(c.Authorization) == "" &&
		strings.TrimSpace(c.UserID) == "" &&
		len(c.Headers) == 0 &&
		len(c.LocalStorage) == 0 &&
		len(c.Extra) == 0
}

func summarizeCredentials(c AccountCredentials) string {
	var parts []string
	if ck := strings.TrimSpace(c.Cookie); ck != "" {
		cnt := 0
		for _, seg := range strings.Split(ck, ";") {
			if strings.Contains(seg, "=") && strings.TrimSpace(seg) != "" {
				cnt++
			}
		}
		if cnt > 0 {
			parts = append(parts, fmt.Sprintf("Cookie (%d项)", cnt))
		} else {
			parts = append(parts, "Cookie")
		}
	}
	if strings.TrimSpace(c.Authorization) != "" {
		parts = append(parts, "Authorization")
	}
	if strings.TrimSpace(c.UserID) != "" {
		parts = append(parts, "UserID")
	}
	if len(c.Headers) > 0 {
		keys := make([]string, 0, len(c.Headers))
		for k := range c.Headers {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts = append(parts, fmt.Sprintf("自定义头 (%d)", len(keys)))
	}
	if len(c.LocalStorage) > 0 {
		parts = append(parts, fmt.Sprintf("Storage (%d)", len(c.LocalStorage)))
	}
	if len(parts) == 0 {
		return "未配置凭据"
	}
	return strings.Join(parts, " · ")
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

func isSensitiveHeaderName(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	switch low {
	case "cookie", "authorization", "x-api-key", "api-key", "x-auth-token", "x-access-token", "token", "new-api-user", "rix-api-user", "veloera-user", "x-csrf-token", "x-xsrf-token":
		return true
	}
	return strings.Contains(low, "token") || strings.Contains(low, "secret") || strings.Contains(low, "auth") || strings.Contains(low, "cookie")
}

func scrubLogMessage(msg string) string {
	clean := strings.TrimSpace(msg)
	if len(clean) > 400 {
		clean = clean[:400] + "..."
	}
	return clean
}
