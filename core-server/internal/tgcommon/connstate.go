package tgcommon

import (
	"sync"
	"time"

	"github.com/cenkalti/backoff/v4"
	"github.com/gotd/td/telegram"
)

// ReconnectMaxElapsed 是断线重连的总时长上限；超过后客户端放弃重连，
// 会话进入 unavailable 状态（需要重建会话才能恢复）。
const ReconnectMaxElapsed = 1 * time.Minute

// ReconnectionBackoff 返回带总时长上限的指数退避策略。
func ReconnectionBackoff() backoff.BackOff {
	b := backoff.NewExponentialBackOff()
	b.InitialInterval = 100 * time.Millisecond
	b.MaxInterval = 5 * time.Second
	b.MaxElapsedTime = ReconnectMaxElapsed
	return b
}

// ConnState 记录会话主连接状态，用于对外暴露可用性。
type ConnState struct {
	mu     sync.RWMutex
	state  string
	since  time.Time
	downAt time.Time
}

// Update 是 OnConnectionState 回调，更新连接状态机。
func (s *ConnState) Update(connState telegram.ConnectionState) {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = connState.String()
	s.since = now
	if connState == telegram.ConnectionStateReady {
		s.downAt = time.Time{}
	} else if connState == telegram.ConnectionStateDisconnected && s.downAt.IsZero() {
		s.downAt = now
	}
}

// Status 返回 (状态名, 是否可用)。断线超过 ReconnectMaxElapsed 视为不可用。
func (s *ConnState) Status() (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	switch s.state {
	case "ready":
		return "ready", true
	case "connecting":
		return "connecting", s.downAt.IsZero() || time.Since(s.downAt) <= ReconnectMaxElapsed
	default:
		if s.downAt.IsZero() {
			return s.state, true
		}
		if time.Since(s.downAt) > ReconnectMaxElapsed {
			return "unavailable", false
		}
		return "reconnecting", true
	}
}

// ResetAfterProxyChange 在切换网络出口后把状态重置为 connecting，
// 相当于给一次新的重连窗口（否则已判定的 unavailable 无法自愈）。
func (s *ConnState) ResetAfterProxyChange() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = "connecting"
	s.since = time.Now()
	s.downAt = time.Time{}
}

// MarkReady 直接把会话标成 ready。
// 切换出口后 ping 成功时用它收尾：旧连接没断的话客户端不会再发 ready 事件，
// 否则 state 会永远停在 ResetAfterProxyChange 设的 connecting。
func (s *ConnState) MarkReady() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state = "ready"
	s.since = time.Now()
	s.downAt = time.Time{}
}

// BackdateDisconnect 把断线时间往前拨，供测试验证超时判定。
func (s *ConnState) BackdateDisconnect(at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.downAt = at
}

// ConnRegistry 保存 sessionID -> *ConnState。
type ConnRegistry struct {
	m sync.Map
}

// Register 为会话新建并登记状态（初始 connecting）。
func (r *ConnRegistry) Register(sessionID string) *ConnState {
	state := &ConnState{state: "connecting", since: time.Now()}
	r.m.Store(sessionID, state)
	return state
}

func (r *ConnRegistry) lookup(sessionID string) *ConnState {
	value, ok := r.m.Load(sessionID)
	if !ok {
		return nil
	}
	state, ok := value.(*ConnState)
	if !ok {
		return nil
	}
	return state
}

// Status 返回某个会话的状态；未登记时返回 ("unknown", true)。
func (r *ConnRegistry) Status(sessionID string) (string, bool) {
	state := r.lookup(sessionID)
	if state == nil {
		return "unknown", true
	}
	return state.Status()
}

// Reset 给某个会话一次新的重连窗口。
func (r *ConnRegistry) Reset(sessionID string) {
	if state := r.lookup(sessionID); state != nil {
		state.ResetAfterProxyChange()
	}
}

// MarkReady 把某个会话直接标记为 ready。
func (r *ConnRegistry) MarkReady(sessionID string) {
	if state := r.lookup(sessionID); state != nil {
		state.MarkReady()
	}
}

// Delete 移除某个会话的状态。
func (r *ConnRegistry) Delete(sessionID string) {
	r.m.Delete(sessionID)
}
