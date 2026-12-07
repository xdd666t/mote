package hostenv

import (
	"sync"

	"mote/backend/internal/ai/spi"
	"mote/backend/internal/core/platform"
)

type OSCredentialStore struct{}

var _ spi.CredentialStore = OSCredentialStore{}

func (OSCredentialStore) Read(target string) ([]byte, bool, error) {
	return platform.ReadGenericCredential(target)
}

func (OSCredentialStore) ReadWithUser(target string) (string, []byte, bool, error) {
	return platform.ReadGenericCredentialWithUser(target)
}

func (OSCredentialStore) Write(target, userName string, secret []byte) error {
	return platform.WriteGenericCredential(target, userName, secret)
}

func (OSCredentialStore) Delete(target string) error {
	return platform.DeleteGenericCredential(target)
}

type memoryCredEntry struct {
	userName string
	secret   []byte
}

type MemoryCredentialStore struct {
	mu      sync.RWMutex
	items   map[string]memoryCredEntry
	failErr error
}

var _ spi.CredentialStore = (*MemoryCredentialStore)(nil)

func NewMemoryCredentialStore() *MemoryCredentialStore {
	return &MemoryCredentialStore{items: make(map[string]memoryCredEntry)}
}

func (m *MemoryCredentialStore) SetFailErr(err error) {
	m.mu.Lock()
	m.failErr = err
	m.mu.Unlock()
}

func (m *MemoryCredentialStore) Read(target string) ([]byte, bool, error) {
	_, raw, ok, err := m.ReadWithUser(target)
	return raw, ok, err
}

func (m *MemoryCredentialStore) ReadWithUser(target string) (string, []byte, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.failErr != nil {
		return "", nil, false, m.failErr
	}
	entry, ok := m.items[target]
	if !ok {
		return "", nil, false, nil
	}
	return entry.userName, append([]byte(nil), entry.secret...), true, nil
}

func (m *MemoryCredentialStore) Write(target, userName string, secret []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failErr != nil {
		return m.failErr
	}
	m.items[target] = memoryCredEntry{
		userName: userName,
		secret:   append([]byte(nil), secret...),
	}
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
