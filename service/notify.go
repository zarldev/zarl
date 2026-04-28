package service

import (
	"context"
	"sync"
)

type ContextKey string

const (
	CtxPersonName ContextKey = "person_name"
	CtxSessionID  ContextKey = "session_id"
)

func PersonNameFromCtx(ctx context.Context) string {
	v, _ := ctx.Value(CtxPersonName).(string)
	return v
}

func SessionIDFromCtx(ctx context.Context) string {
	v, _ := ctx.Value(CtxSessionID).(string)
	return v
}

type Notification struct {
	SessionID string
	ToolName  string
	Content   string
	// Broadcast marks a notification as "any active frontend should see this"
	// — set for lifecycle/UI events (task complete, findings panel, gesture
	// cues) that originate from a long-lived session the user may no longer
	// have open. Push fans these out to every subscriber.
	Broadcast bool
}

type NotificationStore struct {
	mu          sync.Mutex
	pending     map[string][]Notification
	subscribers map[string][]chan Notification
}

func NewNotificationStore() *NotificationStore {
	return &NotificationStore{
		pending:     make(map[string][]Notification),
		subscribers: make(map[string][]chan Notification),
	}
}

// Push delivers a notification to subscribers or queues it for Drain.
// Broadcast notifications are fanned out to every active subscriber so
// lifecycle events from a stale session still reach the active frontend.
func (s *NotificationStore) Push(n Notification) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if n.Broadcast {
		for sid, subs := range s.subscribers {
			if sid == "" {
				continue
			}
			copy := n
			copy.SessionID = sid
			for _, ch := range subs {
				select {
				case ch <- copy:
				default:
				}
			}
		}
		// Also queue on the originating session so its next Drain sees it
		// (keeps the text log consistent for context-reconstruction paths).
		// Returning unconditionally here matters: the regular path below
		// would otherwise re-queue the same notification under
		// pending[SessionID] when no live subscribers were reached.
		if n.SessionID != "" {
			s.pending[n.SessionID] = append(s.pending[n.SessionID], n)
		}
		return
	}

	// Try live subscribers first
	subs := s.subscribers[n.SessionID]
	if len(subs) > 0 {
		for _, ch := range subs {
			select {
			case ch <- n:
			default:
				// subscriber buffer full, skip
			}
		}
		return
	}

	// No subscribers — queue for Drain
	s.pending[n.SessionID] = append(s.pending[n.SessionID], n)
}

// Broadcast delivers a notification to every active subscriber AND queues a
// copy on every known session's pending list so the next Converse call picks
// it up as context. Use for system-wide events like "tool X was just installed".
func (s *NotificationStore) Broadcast(n Notification) {
	s.mu.Lock()
	defer s.mu.Unlock()
	reached := make(map[string]bool)
	for sid, subs := range s.subscribers {
		if sid == "" {
			continue
		}
		copy := n
		copy.SessionID = sid
		for _, ch := range subs {
			select {
			case ch <- copy:
			default:
			}
		}
		s.pending[sid] = append(s.pending[sid], copy)
		reached[sid] = true
	}
	// Also queue on any session with existing pending work so next drain sees it.
	for sid := range s.pending {
		if sid == "" || reached[sid] {
			continue
		}
		copy := n
		copy.SessionID = sid
		s.pending[sid] = append(s.pending[sid], copy)
	}
}

// Drain returns and clears all pending notifications for a session.
func (s *NotificationStore) Drain(sessionID string) []Notification {
	s.mu.Lock()
	defer s.mu.Unlock()
	ns := s.pending[sessionID]
	delete(s.pending, sessionID)
	return ns
}

// Subscribe returns a channel that receives notifications for the session.
// Call Unsubscribe with the returned channel when done.
func (s *NotificationStore) Subscribe(sessionID string) chan Notification {
	ch := make(chan Notification, 16)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.subscribers[sessionID] = append(s.subscribers[sessionID], ch)
	return ch
}

// Unsubscribe removes a subscription channel.
func (s *NotificationStore) Unsubscribe(sessionID string, ch chan Notification) {
	s.mu.Lock()
	defer s.mu.Unlock()
	subs := s.subscribers[sessionID]
	for i, sub := range subs {
		if sub == ch {
			s.subscribers[sessionID] = append(subs[:i], subs[i+1:]...)
			break
		}
	}
	if len(s.subscribers[sessionID]) == 0 {
		delete(s.subscribers, sessionID)
	}
	close(ch)
}
