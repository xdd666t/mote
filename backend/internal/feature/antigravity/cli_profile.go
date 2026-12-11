package antigravity

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"mote/backend/internal/ai/spi"
)

func safeAGProfileDirKey(acc spi.StoredAccount) string {
	seed := strings.TrimSpace(spi.NonEmptyOr(acc.ID, acc.Identity))
	if seed == "" {
		return "default"
	}
	sum := sha256.Sum256([]byte(strings.ToLower(seed)))
	return hex.EncodeToString(sum[:16])
}

func (p *Plugin) lockCLIProfile(key string) func() {
	p.cliProfileMu.Lock()
	if p.cliProfileLocks == nil {
		p.cliProfileLocks = make(map[string]*sync.Mutex)
	}
	mu, ok := p.cliProfileLocks[key]
	if !ok {
		mu = &sync.Mutex{}
		p.cliProfileLocks[key] = mu
	}
	p.cliProfileMu.Unlock()
	mu.Lock()
	return mu.Unlock
}

// prepareCLIHome 为指定账号分配持久化隔离 HOME 目录（<DataDir>/agy_profiles/<hash>），
// 保留 agy 本地状态避免每次请求伪装成“全新设备”；若无 DataDir 则回落为临时目录。
func (p *Plugin) prepareCLIHome(acc spi.StoredAccount) (string, func(), error) {
	if p.svc.Host != nil && strings.TrimSpace(p.svc.Host.Paths().DataDir) != "" {
		key := safeAGProfileDirKey(acc)
		unlock := p.lockCLIProfile(key)
		home := filepath.Join(p.svc.Host.Paths().DataDir, "agy_profiles", key)
		if err := os.MkdirAll(home, 0o700); err != nil {
			unlock()
			return "", nil, err
		}
		_ = os.Chmod(home, 0o700)
		return home, unlock, nil
	}
	tmpHome, err := os.MkdirTemp("", "mote-agy-*")
	if err != nil {
		return "", nil, err
	}
	_ = os.Chmod(tmpHome, 0o700)
	return tmpHome, func() { _ = os.RemoveAll(tmpHome) }, nil
}

// resetRunCLILog 在每次执行 agy 前清理旧 cli.log，既避免日志文件无限膨胀，
// 也保证 verifyAgyCLIProfileIdentity 严格校验本次执行的隔离身份日志。
func resetRunCLILog(profileDir string) {
	if strings.TrimSpace(profileDir) == "" {
		return
	}
	_ = os.Remove(filepath.Join(profileDir, "cli.log"))
}
