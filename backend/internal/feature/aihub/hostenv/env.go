package hostenv

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"mote/backend/internal/core/foundation"
	"mote/backend/internal/core/logging"
	"mote/backend/internal/core/persistence"
)

// Env 统一封装 AIHub 对操作系统目录、凭据库、进程控制、密钥库、HTTP 客户端、并发锁与日志广播的可注入依赖。
// 所有子包均通过 Env 交互宿主能力，确保 isolatedHost 单测绝不触碰真实本机状态。
type Env struct {
	Paths        foundation.AppPaths
	HomeDir      string
	AppDataDir   string
	LocalAppDir  string
	IsolatedHost bool
	Creds        CredentialStore
	Launcher     ClientLauncher
	Vault        *persistence.SecretVault
	Logger       *logging.Logger
	HTTPClient   *http.Client
	OnBroadcast  func(topic string, payload any)

	RefreshFlight *AccountRefreshFlight
	RiskGuard     *RiskGuardState

	accountLocks        sync.Map // string(platform:id) -> *sync.Mutex
	platformSwitchLocks sync.Map // string(switch:platform) -> *sync.Mutex
}

// LockForAccount 获取指定平台+账号的细粒度互斥锁（禁止并发刷新或切号互相覆盖 Token）。
func (e *Env) LockForAccount(platformID, accountID string) *sync.Mutex {
	key := strings.ToLower(strings.TrimSpace(platformID)) + ":" + strings.TrimSpace(accountID)
	val, _ := e.accountLocks.LoadOrStore(key, &sync.Mutex{})
	return val.(*sync.Mutex)
}

// LockForPlatformSwitch 获取平台级全局切号互斥锁（固定加锁序：先平台切号锁，再单账号锁）。
func (e *Env) LockForPlatformSwitch(platformID string) *sync.Mutex {
	key := "switch:" + strings.ToLower(strings.TrimSpace(platformID))
	val, _ := e.platformSwitchLocks.LoadOrStore(key, &sync.Mutex{})
	return val.(*sync.Mutex)
}

func (e *Env) SealSecret(plain string) (string, error) {
	if plain == "" || e == nil || e.Vault == nil {
		return plain, nil
	}
	return e.Vault.Seal(plain)
}

func (e *Env) OpenSecret(sealed string) string {
	if sealed == "" || e == nil || e.Vault == nil {
		return sealed
	}
	plain, err := e.Vault.Open(sealed)
	if err != nil {
		return ""
	}
	return plain
}

func (e *Env) ReadWinCred(target string) ([]byte, bool, error) {
	if e == nil || e.Creds == nil {
		return nil, false, nil
	}
	return e.Creds.Read(target)
}

func (e *Env) WriteWinCred(target, userName string, secret []byte) error {
	if e == nil || e.Creds == nil {
		return nil
	}
	return e.Creds.Write(target, userName, secret)
}

func (e *Env) DeleteWinCred(target string) error {
	if e == nil || e.Creds == nil {
		return nil
	}
	return e.Creds.Delete(target)
}

func (e *Env) SleepWithJitter(ctx context.Context, minMs, maxMs int) bool {
	isolated := true
	if e != nil {
		isolated = e.IsolatedHost
	}
	return SleepWithJitter(ctx, isolated, minMs, maxMs)
}

func (e *Env) Broadcast(topic string, payload any) {
	if e != nil && e.OnBroadcast != nil {
		e.OnBroadcast(topic, payload)
	}
}

func FileExistsRegular(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func CopyFileSimple(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err = os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func CopyDirIfMissing(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	for _, entry := range entries {
		sPath := filepath.Join(src, entry.Name())
		dPath := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			if err = CopyDirIfMissing(sPath, dPath); err != nil {
				return err
			}
			continue
		}
		if !FileExistsRegular(dPath) {
			if err = CopyFileSimple(sPath, dPath); err != nil {
				return err
			}
		}
	}
	return nil
}
