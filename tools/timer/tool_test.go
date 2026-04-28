package timer_test

import (
	"context"
	"testing"
	"time"

	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/tools/timer"
)

func sessionCtx(t *testing.T, id string) context.Context {
	t.Helper()
	return context.WithValue(t.Context(), service.CtxSessionID, id)
}

func TestTimerToolSetAndFire(t *testing.T) {
	ns := service.NewNotificationStore()
	tool := timer.NewTimerTool(ns)

	ctx := sessionCtx(t, "sess-1")
	result := tool.Execute(ctx, service.Arguments{
		"duration": "100ms",
		"label":    "tea",
	})

	if result.Error != nil {
		t.Fatalf("unexpected error: %v", result.Error)
	}
	if result.Content == "" {
		t.Fatal("expected non-empty content")
	}

	for _, want := range []string{"Timer set", "tea"} {
		if !contains(result.Content, want) {
			t.Errorf("result.Content = %q, want substring %q", result.Content, want)
		}
	}

	time.Sleep(200 * time.Millisecond)

	notifications := ns.Drain("sess-1")
	if len(notifications) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(notifications))
	}

	n := notifications[0]
	for _, want := range []string{"Timer complete", "tea"} {
		if !contains(n.Content, want) {
			t.Errorf("notification.Content = %q, want substring %q", n.Content, want)
		}
	}
}

// TestTimerToolFiresOnDifferentSubscriber covers the failure mode the
// user reported: a timer set in session A fires after the user has
// reloaded the page (now subscribed under session B). With Broadcast,
// the live subscriber on B receives the notification — without it, the
// notification only landed in pending[A] and the user never heard it.
func TestTimerToolFiresOnDifferentSubscriber(t *testing.T) {
	ns := service.NewNotificationStore()
	tool := timer.NewTimerTool(ns)

	originalCtx := sessionCtx(t, "sess-original")
	if r := tool.Execute(originalCtx, service.Arguments{
		"duration": "50ms",
		"label":    "tea",
	}); r.Error != nil {
		t.Fatalf("set timer: %v", r.Error)
	}

	// User reloaded the page — original session is no longer
	// subscribed; a new session subscribes instead.
	freshCh := ns.Subscribe("sess-fresh")
	t.Cleanup(func() { ns.Unsubscribe("sess-fresh", freshCh) })

	select {
	case n := <-freshCh:
		if !contains(n.Content, "Timer complete") {
			t.Errorf("notification.Content = %q, want 'Timer complete'", n.Content)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("fresh subscriber did not receive timer notification within 500ms")
	}
}

func TestStatusToolShowsRemaining(t *testing.T) {
	ns := service.NewNotificationStore()
	tt := timer.NewTimerTool(ns)
	status := timer.NewStatusTool(tt)

	ctx := sessionCtx(t, "sess-1")

	// No timers
	result := status.Execute(ctx, nil)
	if result.Error != nil {
		t.Fatalf("unexpected error: %v", result.Error)
	}
	if !contains(result.Content, "No active timers") {
		t.Errorf("expected no timers message, got %q", result.Content)
	}

	// Set a timer
	tt.Execute(ctx, service.Arguments{"duration": "10s", "label": "eggs"})

	result = status.Execute(ctx, nil)
	if result.Error != nil {
		t.Fatalf("unexpected error: %v", result.Error)
	}
	if !contains(result.Content, "eggs") {
		t.Errorf("expected label in status, got %q", result.Content)
	}
	if !contains(result.Content, "remaining") {
		t.Errorf("expected 'remaining' in status, got %q", result.Content)
	}
}

func TestTimerToolInvalidDuration(t *testing.T) {
	ns := service.NewNotificationStore()
	tool := timer.NewTimerTool(ns)

	result := tool.Execute(t.Context(), service.Arguments{
		"duration": "not-a-duration",
	})

	if result.Error == nil {
		t.Fatal("expected error for invalid duration")
	}
}

func TestTimerToolNegativeDuration(t *testing.T) {
	ns := service.NewNotificationStore()
	tool := timer.NewTimerTool(ns)

	result := tool.Execute(t.Context(), service.Arguments{
		"duration": "-5s",
	})

	if result.Error == nil {
		t.Fatal("expected error for negative duration")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexString(s, sub) >= 0)
}

func indexString(s, sub string) int {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
