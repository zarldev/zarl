// Package taskrunnertest provides shared test fakes for taskrunner consumers.
package taskrunnertest

import (
	"context"

	"github.com/zarldev/zarl/service"
	"github.com/zarldev/zarl/taskrunner"
)

// FakeOverrideStore is an in-memory ProfileOverrideStore for tests.
type FakeOverrideStore struct {
	Rows map[taskrunner.ProfileName]taskrunner.Override
	Err  error // injected error, returned by Get when non-nil
}

// NewFakeOverrideStore constructs an empty store.
func NewFakeOverrideStore() *FakeOverrideStore {
	return &FakeOverrideStore{Rows: map[taskrunner.ProfileName]taskrunner.Override{}}
}

// Get returns the override or zero-value + nil.
func (f *FakeOverrideStore) Get(ctx context.Context, name taskrunner.ProfileName) (taskrunner.Override, error) {
	if f.Err != nil {
		return taskrunner.Override{}, f.Err
	}
	return f.Rows[name], nil
}

// FakeProfileRegistry is a deterministic ProfileRegistry for Runner tests.
type FakeProfileRegistry struct {
	ByName map[taskrunner.ProfileName]taskrunner.ResolvedProfile
	Err    error
}

func NewFakeProfileRegistry() *FakeProfileRegistry {
	return &FakeProfileRegistry{ByName: map[taskrunner.ProfileName]taskrunner.ResolvedProfile{}}
}

func (f *FakeProfileRegistry) Resolve(ctx context.Context, name taskrunner.ProfileName) (taskrunner.ResolvedProfile, error) {
	if f.Err != nil {
		return taskrunner.ResolvedProfile{}, f.Err
	}
	if rp, ok := f.ByName[name]; ok {
		return rp, nil
	}
	if rp, ok := f.ByName[taskrunner.ProfileDefault]; ok {
		return rp, nil
	}
	return taskrunner.ResolvedProfile{}, taskrunner.ErrProfileNotFound
}

func (f *FakeProfileRegistry) List(ctx context.Context) ([]taskrunner.Profile, error) {
	return taskrunner.BuiltinProfiles(), nil
}

// FakeChatClientFactory records the model it was called with.
type FakeChatClientFactory struct {
	Calls  []string
	Client service.ChatClient
}

func (f *FakeChatClientFactory) Build(model string) service.ChatClient {
	f.Calls = append(f.Calls, model)
	return f.Client
}
