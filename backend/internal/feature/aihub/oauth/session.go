package oauth

import (
	"context"
	"sync"

	"mote/backend/internal/feature/aihub/model"
)

// SessionManager 统一托管单活动 OAuth 授权会话的取消上下文、状态更新与平台 pending 状态槽。
type SessionManager struct {
	mu          sync.Mutex
	session     *model.OAuthSessionView
	cancel      context.CancelFunc
	pending     map[string]any
	onBroadcast func()
}

func NewSessionManager(onBroadcast func()) *SessionManager {
	return &SessionManager{
		pending:     make(map[string]any),
		onBroadcast: onBroadcast,
	}
}

func (m *SessionManager) Begin(parentCtx context.Context, view model.OAuthSessionView) context.Context {
	m.mu.Lock()
	if m.cancel != nil {
		m.cancel()
	}
	ctx, cancel := context.WithCancel(parentCtx)
	m.cancel = cancel
	cp := view
	m.session = &cp
	m.mu.Unlock()
	if m.onBroadcast != nil {
		m.onBroadcast()
	}
	return ctx
}

func (m *SessionManager) FinishWithNotice(loginID, status, errMsg, warning, validationURL, callbackHint string) {
	m.mu.Lock()
	if m.session != nil && m.session.LoginID == loginID {
		m.session.Status = status
		m.session.Error = errMsg
		m.session.Warning = warning
		m.session.ValidationURL = validationURL
		if callbackHint != "" || status == "completed" {
			m.session.CallbackHint = callbackHint
		}
		if status == "completed" {
			for k := range m.pending {
				delete(m.pending, k)
			}
		}
	}
	m.mu.Unlock()
	if m.onBroadcast != nil {
		m.onBroadcast()
	}
}

func (m *SessionManager) Cancel(loginID string) {
	m.mu.Lock()
	if m.session != nil && (loginID == "" || m.session.LoginID == loginID) {
		if m.cancel != nil {
			m.cancel()
			m.cancel = nil
		}
		m.session = nil
		for k := range m.pending {
			delete(m.pending, k)
		}
	}
	m.mu.Unlock()
	if m.onBroadcast != nil {
		m.onBroadcast()
	}
}

func (m *SessionManager) Snapshot() *model.OAuthSessionView {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.session == nil {
		return nil
	}
	cp := *m.session
	return &cp
}

func (m *SessionManager) SetPending(platform string, state any) {
	m.mu.Lock()
	if state == nil {
		delete(m.pending, platform)
	} else {
		m.pending[platform] = state
	}
	m.mu.Unlock()
}

func (m *SessionManager) GetPending(platform string) any {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pending[platform]
}

func (m *SessionManager) Finish(loginID, status, errMsg string) {
	m.FinishWithNotice(loginID, status, errMsg, "", "", "")
}

func (m *SessionManager) Update(loginID string, fn func(s *model.OAuthSessionView)) {
	m.mu.Lock()
	updated := false
	if m.session != nil && m.session.LoginID == loginID {
		fn(m.session)
		updated = true
	}
	m.mu.Unlock()
	if updated && m.onBroadcast != nil {
		m.onBroadcast()
	}
}

func (m *SessionManager) IsActive(loginID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.session != nil && m.session.LoginID == loginID
}
