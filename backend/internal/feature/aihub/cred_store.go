package aihub

import (
	"sync"

	"mote/backend/internal/core/platform"
)

// genericCredentialStore 抽象操作系统通用凭据库（如 Windows Credential Manager）。
// 生产运行时使用 osCredentialStore，隔离/测试运行时默认注入内存实现，严禁污染宿主真实凭据。
type genericCredentialStore interface {
	Read(target string) ([]byte, bool, error)
	Write(target, userName string, secret []byte) error
	Delete(target string) error
}

type osCredentialStore struct{}

func (osCredentialStore) Read(target string) ([]byte, bool, error) {
	return platform.ReadGenericCredential(target)
}

func (osCredentialStore) Write(target, userName string, secret []byte) error {
	return platform.WriteGenericCredential(target, userName, secret)
}

func (osCredentialStore) Delete(target string) error {
	return platform.DeleteGenericCredential(target)
}

type memoryCredentialStore struct {
	mu      sync.RWMutex
	items   map[string][]byte
	failErr error
}

func newMemoryCredentialStore() *memoryCredentialStore {
	return &memoryCredentialStore{items: make(map[string][]byte)}
}

func (m *memoryCredentialStore) Read(target string) ([]byte, bool, error) {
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

func (m *memoryCredentialStore) Write(target, _ string, secret []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failErr != nil {
		return m.failErr
	}
	m.items[target] = append([]byte(nil), secret...)
	return nil
}

func (m *memoryCredentialStore) Delete(target string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failErr != nil {
		return m.failErr
	}
	delete(m.items, target)
	return nil
}
