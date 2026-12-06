package hostenv

import (
	"sync"

	"mote/backend/internal/core/platform"
)

// CredentialStore 抽象操作系统通用凭据库（如 Windows Credential Manager）。
// 生产运行时使用 OSCredentialStore，隔离/测试运行时默认注入内存实现，严禁污染宿主真实凭据。
type CredentialStore interface {
	Read(target string) ([]byte, bool, error)
	Write(target, userName string, secret []byte) error
	Delete(target string) error
}

// OSCredentialStore 访问真实操作系统凭据库（仅非隔离生产运行时使用）。
type OSCredentialStore struct{}

func (OSCredentialStore) Read(target string) ([]byte, bool, error) {
	return platform.ReadGenericCredential(target)
}

func (OSCredentialStore) Write(target, userName string, secret []byte) error {
	return platform.WriteGenericCredential(target, userName, secret)
}

func (OSCredentialStore) Delete(target string) error {
	return platform.DeleteGenericCredential(target)
}

// MemoryCredentialStore 用于沙盒与单元测试的纯内存凭据库实现。
type MemoryCredentialStore struct {
	mu      sync.RWMutex
	items   map[string][]byte
	failErr error
}

func NewMemoryCredentialStore() *MemoryCredentialStore {
	return &MemoryCredentialStore{items: make(map[string][]byte)}
}

func (m *MemoryCredentialStore) SetFailErr(err error) {
	m.mu.Lock()
	m.failErr = err
	m.mu.Unlock()
}

func (m *MemoryCredentialStore) Read(target string) ([]byte, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.failErr != nil {
		return nil, false, m.failErr
	}
	raw, ok := m.items[target]
	if !ok {
		return nil, false, nil
	}
	return append([]byte(nil), raw...), true, nil
}

func (m *MemoryCredentialStore) Write(target, _ string, secret []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failErr != nil {
		return m.failErr
	}
	m.items[target] = append([]byte(nil), secret...)
	return nil
}

func (m *MemoryCredentialStore) Delete(target string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failErr != nil {
		return m.failErr
	}
	delete(m.items, target)
	return nil
}
