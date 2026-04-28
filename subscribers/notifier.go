package subscribers

import (
	"context"
	"fmt"

	"github.com/zarldev/zarl/events"
	"github.com/zarldev/zarl/service"
)

// Notifier pushes frontend notifications for self-improvement events.
type Notifier struct {
	store *service.NotificationStore
}

func NewNotifier(store *service.NotificationStore) *Notifier {
	return &Notifier{store: store}
}

func (n *Notifier) Handle(_ context.Context, e events.Event) error {
	switch p := e.Payload.(type) {
	case events.ToolProposedPayload:
		n.store.Push(service.Notification{
			ToolName: "self_improvement",
			Content:  fmt.Sprintf("New tool proposed: %s — %s", p.ToolName, p.Rationale),
		})
	default:
		return fmt.Errorf("notifier: unexpected payload type %T", e.Payload)
	}
	return nil
}
