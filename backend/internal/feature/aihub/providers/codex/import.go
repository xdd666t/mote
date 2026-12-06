package codex

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"filippo.io/age"

	"mote/backend/internal/core/persistence"
)

const codexAuthSecretKey = "global/CODEX_AUTH"

var codexSecretAuthFalseRe = regexp.MustCompile(`(?m)^\s*secret_auth_storage\s*=\s*false\b`)

// isCodexDirectKeyringStore 检查 config.toml 中 [features] 是否显式关闭了 secret_auth_storage（与 cockpit-tools 对齐）。
func isCodexDirectKeyringStore(baseDir string) bool {
	raw, err := os.ReadFile(filepath.Join(baseDir, "config.toml"))
	if err != nil {
		return false
	}
	inFeatures := false
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if idx := strings.IndexByte(trimmed, '#'); idx >= 0 {
			trimmed = strings.TrimSpace(trimmed[:idx])
		}
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			sec := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
			inFeatures = sec == "features"
			continue
		}
		if inFeatures && codexSecretAuthFalseRe.MatchString(trimmed) {
			return true
		}
	}
	return false
}

func codexKeyringTargetNames(baseDir, service, prefix string) (string, string) {
	resolved, err := filepath.EvalSymlinks(baseDir)
	if err != nil {
		resolved = baseDir
	}
	sum := sha256.Sum256([]byte(resolved))
	user := fmt.Sprintf("%s|%s", prefix, hex.EncodeToString(sum[:])[:16])
	return user + "." + service, user
}

func (d *Driver) readCodexWindowsDirectAuth(baseDir string) ([]byte, error) {
	target, _ := codexKeyringTargetNames(baseDir, "Codex Auth", "cli")
	raw, found, err := d.deps.Host.CredStore().Read(target)
	if err != nil || !found || len(bytes.TrimSpace(raw)) == 0 {
		return nil, errors.New("未找到 Codex Auth 直接凭据")
	}
	return bytes.TrimSpace(raw), nil
}

func (d *Driver) writeCodexWindowsDirectAuth(baseDir string, payload map[string]any) error {
	target, user := codexKeyringTargetNames(baseDir, "Codex Auth", "cli")
	serialized, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return d.deps.Host.CredStore().Write(target, user, serialized)
}

func (d *Driver) readCodexWindowsAgeAuth(baseDir, agePath string) ([]byte, error) {
	cipherBytes, err := os.ReadFile(agePath)
	if err != nil {
		return nil, err
	}
	target, _ := codexKeyringTargetNames(baseDir, "codex", "secrets")
	passBytes, found, err := d.deps.Host.CredStore().Read(target)
	if err != nil || !found {
		return nil, errors.New("未找到 codex_auth.age 对应的 Windows 凭据密钥")
	}
	passphrase := strings.TrimSpace(string(passBytes))
	ident, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return nil, err
	}
	reader, err := age.Decrypt(bytes.NewReader(cipherBytes), ident)
	if err != nil {
		return nil, err
	}
	plain, err := io.ReadAll(io.LimitReader(reader, 8*1024*1024))
	if err != nil {
		return nil, err
	}
	var doc struct {
		Version int               `json:"version"`
		Secrets map[string]string `json:"secrets"`
	}
	if err = json.Unmarshal(plain, &doc); err != nil {
		return nil, err
	}
	authStr := strings.TrimSpace(doc.Secrets[codexAuthSecretKey])
	if authStr == "" {
		return nil, errors.New("codex_auth.age 缺少 global/CODEX_AUTH")
	}
	return []byte(authStr), nil
}

func (d *Driver) writeCodexWindowsAgeAuth(baseDir, agePath string, payload map[string]any) error {
	target, user := codexKeyringTargetNames(baseDir, "codex", "secrets")
	passBytes, found, err := d.deps.Host.CredStore().Read(target)
	if err != nil {
		return err
	}
	var passphrase string
	if found && len(bytes.TrimSpace(passBytes)) > 0 {
		passphrase = strings.TrimSpace(string(passBytes))
	} else {
		buf := make([]byte, 32)
		_, _ = rand.Read(buf)
		passphrase = base64.StdEncoding.EncodeToString(buf)
		if wErr := d.deps.Host.CredStore().Write(target, user, []byte(passphrase)); wErr != nil {
			return wErr
		}
	}
	doc := map[string]any{"version": 1, "secrets": map[string]string{}}
	if existing, rErr := os.ReadFile(agePath); rErr == nil {
		if ident, iErr := age.NewScryptIdentity(passphrase); iErr == nil {
			if rdr, dErr := age.Decrypt(bytes.NewReader(existing), ident); dErr == nil {
				if plain, pErr := io.ReadAll(io.LimitReader(rdr, 8*1024*1024)); pErr == nil {
					_ = json.Unmarshal(plain, &doc)
				}
			}
		}
	}
	serialized, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	secretsMap, _ := doc["secrets"].(map[string]any)
	if secretsMap == nil {
		secretsMap = map[string]any{}
	}
	secretsMap[codexAuthSecretKey] = string(serialized)
	doc["secrets"] = secretsMap
	docBytes, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	recipient, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return err
	}
	var out bytes.Buffer
	w, err := age.Encrypt(&out, recipient)
	if err != nil {
		return err
	}
	if _, err = w.Write(docBytes); err != nil {
		return err
	}
	if err = w.Close(); err != nil {
		return err
	}
	return persistence.AtomicWriteFile(agePath, out.Bytes(), 0o600)
}

func mergeCodexAuthJSON(authPath string, next map[string]any) map[string]any {
	merged := make(map[string]any)
	if raw, err := os.ReadFile(authPath); err == nil {
		_ = json.Unmarshal(raw, &merged)
	}
	drop := map[string]bool{
		"auth_mode": true, "openai_api_key": true, "tokens": true, "personal_access_token": true,
		"agent_identity": true, "last_refresh": true, "access_token": true, "refresh_token": true,
		"id_token": true, "base_url": true, "api_base_url": true,
	}
	for k := range merged {
		if drop[strings.ToLower(k)] {
			delete(merged, k)
		}
	}
	for k, v := range next {
		merged[k] = v
	}
	return merged
}

var (
	codexTOMLBaseRe  = regexp.MustCompile(`(?m)^\s*base_url\s*=\s*"([^"]+)"`)
	codexTOMLModelRe = regexp.MustCompile(`(?m)^\s*model\s*=\s*"([^"]+)"`)
)

func parseCodexConfigTOML(path string) (baseURL, model string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", ""
	}
	text := string(raw)
	if m := codexTOMLBaseRe.FindStringSubmatch(text); len(m) > 1 {
		baseURL = m[1]
	}
	if m := codexTOMLModelRe.FindStringSubmatch(text); len(m) > 1 {
		model = m[1]
	}
	return baseURL, model
}

func patchCodexConfigTOML(path, baseURL, model string) error {
	raw, _ := os.ReadFile(path)
	text := string(raw)
	if model != "" {
		line := fmt.Sprintf("model = %q", model)
		if codexTOMLModelRe.MatchString(text) {
			text = codexTOMLModelRe.ReplaceAllString(text, line)
		} else {
			text = line + "\n" + text
		}
	}
	if baseURL != "" {
		line := fmt.Sprintf("base_url = %q", baseURL)
		if codexTOMLBaseRe.MatchString(text) {
			text = codexTOMLBaseRe.ReplaceAllString(text, line)
		} else {
			text = strings.TrimRight(text, "\n") + "\n" + line + "\n"
		}
	}
	return persistence.AtomicWriteFile(path, []byte(text), 0o600)
}
