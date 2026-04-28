package taskrunner_test

import (
	"context"
	"testing"

	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/taskrunner"
	"github.com/zarldev/zarl/taskrunner/taskrunnertest"
)

func TestConversationLock(t *testing.T) {
	t.Run("starts inactive", func(t *testing.T) {
		lock := taskrunner.NewConversationLock()
		if lock.IsActive() {
			t.Fatal("expected lock to be inactive on creation")
		}
	})

	t.Run("active after acquire", func(t *testing.T) {
		lock := taskrunner.NewConversationLock()
		lock.Acquire()
		if !lock.IsActive() {
			t.Fatal("expected lock to be active after Acquire")
		}
	})

	t.Run("inactive after release", func(t *testing.T) {
		lock := taskrunner.NewConversationLock()
		lock.Acquire()
		lock.Release()
		if lock.IsActive() {
			t.Fatal("expected lock to be inactive after Release")
		}
	})

	t.Run("multiple acquire release cycles", func(t *testing.T) {
		lock := taskrunner.NewConversationLock()
		for range 3 {
			lock.Acquire()
			if !lock.IsActive() {
				t.Fatal("expected lock to be active after Acquire")
			}
			lock.Release()
			if lock.IsActive() {
				t.Fatal("expected lock to be inactive after Release")
			}
		}
	})
}

// stubChatClient satisfies service.ChatClient for Runner construction tests.
type stubChatClient struct{}

func (s stubChatClient) Chat(_ context.Context, _ []service.Message, _ []service.ToolSpec) (service.ChatResult, error) {
	return service.ChatResult{}, nil
}

func TestNewRunner_accepts_profile_registry_and_factory(t *testing.T) {
	reg := taskrunnertest.NewFakeProfileRegistry()
	reg.ByName[taskrunner.ProfileDefault] = taskrunner.ResolvedProfile{
		Name:          taskrunner.ProfileDefault,
		MaxIterations: 5,
		Tools:         []service.Tool{},
	}

	factory := &taskrunnertest.FakeChatClientFactory{Client: stubChatClient{}}

	runner := taskrunner.NewRunner(
		taskrunner.Config{
			Notifications: service.NewNotificationStore(),
			ConvLock:      taskrunner.NewConversationLock(),
		},
		taskrunner.WithChatClient(stubChatClient{}),
		taskrunner.WithRegistry(service.NewRegistry()),
		taskrunner.WithContextBudget(8192),
		taskrunner.WithProfiles(reg),
		taskrunner.WithChatFactory(factory.Build),
	)
	if runner == nil {
		t.Fatal("NewRunner returned nil")
	}
}

func TestChatClientFactory_records_model(t *testing.T) {
	factory := &taskrunnertest.FakeChatClientFactory{Client: stubChatClient{}}

	// Simulate what executeTask does when it picks up a profile model.
	model := "gemma4:31b"
	got := factory.Build(model)
	if got == nil {
		t.Fatal("factory.Build returned nil client")
	}
	if len(factory.Calls) != 1 || factory.Calls[0] != model {
		t.Errorf("factory.Calls = %v, want [%q]", factory.Calls, model)
	}
}

func TestFakeProfileRegistry_resolves_named_profile(t *testing.T) {
	reg := taskrunnertest.NewFakeProfileRegistry()
	reg.ByName[taskrunner.ProfileResearcher] = taskrunner.ResolvedProfile{
		Name:          taskrunner.ProfileResearcher,
		Model:         "gemma4:31b",
		PromptPrefix:  "you are a researcher",
		MaxIterations: 1,
		Tools:         []service.Tool{},
	}
	reg.ByName[taskrunner.ProfileDefault] = taskrunner.ResolvedProfile{
		Name:          taskrunner.ProfileDefault,
		MaxIterations: 5,
		Tools:         []service.Tool{},
	}

	resolved, err := reg.Resolve(t.Context(), taskrunner.ProfileResearcher)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if resolved.Model != "gemma4:31b" {
		t.Errorf("Model = %q, want %q", resolved.Model, "gemma4:31b")
	}
	if resolved.PromptPrefix != "you are a researcher" {
		t.Errorf("PromptPrefix = %q, want %q", resolved.PromptPrefix, "you are a researcher")
	}
	if resolved.MaxIterations != 1 {
		t.Errorf("MaxIterations = %d, want 1", resolved.MaxIterations)
	}
}
