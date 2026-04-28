package service_test

import (
	"context"
	"testing"

	"github.com/zarldev/zarl/service"
)

func TestContextKeys(t *testing.T) {
	ctx := t.Context()

	// Test empty context
	if name := service.PersonNameFromCtx(ctx); name != "" {
		t.Errorf("PersonNameFromCtx with empty context = %q, want empty string", name)
	}
	if sid := service.SessionIDFromCtx(ctx); sid != "" {
		t.Errorf("SessionIDFromCtx with empty context = %q, want empty string", sid)
	}

	// Test with values set
	ctx = context.WithValue(ctx, service.CtxPersonName, "Alice")
	ctx = context.WithValue(ctx, service.CtxSessionID, "session-123")

	if name := service.PersonNameFromCtx(ctx); name != "Alice" {
		t.Errorf("PersonNameFromCtx = %q, want Alice", name)
	}
	if sid := service.SessionIDFromCtx(ctx); sid != "session-123" {
		t.Errorf("SessionIDFromCtx = %q, want session-123", sid)
	}
}

func TestNotificationStore(t *testing.T) {
	store := service.NewNotificationStore()

	n1 := service.Notification{SessionID: "session-1", ToolName: "tool-a", Content: "message 1"}
	n2 := service.Notification{SessionID: "session-1", ToolName: "tool-b", Content: "message 2"}
	n3 := service.Notification{SessionID: "session-2", ToolName: "tool-a", Content: "message 3"}

	// Push notifications
	store.Push(n1)
	store.Push(n2)
	store.Push(n3)

	// Drain session-1
	drained := store.Drain("session-1")
	if len(drained) != 2 {
		t.Fatalf("Drain session-1 = %d items, want 2", len(drained))
	}
	if drained[0] != n1 {
		t.Errorf("first notification = %+v, want %+v", drained[0], n1)
	}
	if drained[1] != n2 {
		t.Errorf("second notification = %+v, want %+v", drained[1], n2)
	}

	// Second drain of session-1 should be empty
	drained2 := store.Drain("session-1")
	if len(drained2) != 0 {
		t.Fatalf("second Drain session-1 = %d items, want 0", len(drained2))
	}

	// Drain session-2 should only have n3
	drained3 := store.Drain("session-2")
	if len(drained3) != 1 {
		t.Fatalf("Drain session-2 = %d items, want 1", len(drained3))
	}
	if drained3[0] != n3 {
		t.Errorf("notification = %+v, want %+v", drained3[0], n3)
	}
}
