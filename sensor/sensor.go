// Package sensor runs periodic probes that push broadcast notifications into
// the session notification bus when their observed value changes. Sensors let
// the assistant react to ambient data (weather, home state, metrics) without
// the user having to ask.
package sensor

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"
)

// ErrNoChange signals that the sensor polled successfully but the observation
// is unchanged since the last tick. The runner uses this to suppress spammy
// "still the same" notifications.
var ErrNoChange = errors.New("sensor: no change")

// Sensor is a periodic observer. Key is used for logging and change-detection
// — it must be stable across ticks. Interval controls polling cadence; values
// under 100ms are clamped up to 100ms so a misconfigured sensor can't burn the
// CPU. Poll returns the human-readable rendering of the new observation on
// change, ErrNoChange when unchanged, or a wrapped error on failure.
type Sensor interface {
	Key() string
	Interval() time.Duration
	Poll(ctx context.Context) (Observation, error)
}

// Observation is what a sensor reports on each successful tick.
type Observation struct {
	// Value is a short human-readable summary ("21°C", "garage open"). Used
	// as the notification Content and for change detection (string compare).
	Value string
	// Detail is optional richer context appended to the notification for the
	// LLM. Empty is fine.
	Detail string
}

// Handler is invoked when a sensor reports a changed observation. The runner
// dispatches to Handlers on a per-sensor goroutine; keep them quick (push to
// a bus, don't block on IO).
type Handler func(ctx context.Context, key string, obs Observation)

// Runner owns the goroutines that poll each registered sensor on its own
// schedule and fan changed observations out to handlers.
type Runner struct {
	mu        sync.Mutex
	sensors   []Sensor
	reactives []Reactive
	running   map[string]bool // keys of sensors currently registered (poll + reactive)
	handlers  []Handler
	stop      chan struct{}
	stopped   bool
}

// New creates a Runner.
func New() *Runner {
	return &Runner{stop: make(chan struct{}), running: map[string]bool{}}
}

// Register adds a poll sensor. Must be called before Start, or via
// RegisterReactive/Register after Start for hot-activation.
func (r *Runner) Register(s Sensor) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sensors = append(r.sensors, s)
	r.running[s.Key()] = true
}

// RegisterReactive adds an event-driven sensor and kicks off its Start
// goroutine immediately. Unlike poll sensors, reactives hold long-lived
// subscriptions so they begin running the moment they're registered.
func (r *Runner) RegisterReactive(rc Reactive) {
	r.mu.Lock()
	r.reactives = append(r.reactives, rc)
	r.running[rc.Key()] = true
	r.mu.Unlock()
	go r.loopReactive(context.Background(), rc)
}

// IsRunning reports whether a sensor with the given key is currently
// registered (poll or reactive). Used by the controller to short-circuit
// redundant activations.
func (r *Runner) IsRunning(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running[key]
}

// Remove unregisters a sensor by key. For reactive sensors, Stop is
// invoked so the subscription tears down. Returns true when something
// was actually removed.
func (r *Runner) Remove(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.running[key] {
		return false
	}
	delete(r.running, key)
	// Drop from poll list.
	filtered := r.sensors[:0]
	for _, s := range r.sensors {
		if s.Key() != key {
			filtered = append(filtered, s)
		}
	}
	r.sensors = filtered
	// Drop from reactive list + stop the goroutine.
	remaining := r.reactives[:0]
	for _, rc := range r.reactives {
		if rc.Key() != key {
			remaining = append(remaining, rc)
			continue
		}
		rc.Stop()
	}
	r.reactives = remaining
	return true
}

func (r *Runner) loopReactive(ctx context.Context, rc Reactive) {
	emit := func(obs Observation) {
		r.mu.Lock()
		handlers := append([]Handler{}, r.handlers...)
		r.mu.Unlock()
		for _, h := range handlers {
			h(ctx, rc.Key(), obs)
		}
	}
	if err := rc.Start(ctx, emit); err != nil {
		slog.Warn("reactive sensor exited", "key", rc.Key(), "err", err)
	}
}

// OnChange installs a handler invoked when any sensor reports a change.
func (r *Runner) OnChange(h Handler) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handlers = append(r.handlers, h)
}

// Start begins polling each sensor on its own goroutine. Safe to call once.
// Cancel ctx or call Stop to shut down.
func (r *Runner) Start(ctx context.Context) {
	r.mu.Lock()
	sensors := append([]Sensor{}, r.sensors...)
	r.mu.Unlock()
	for _, s := range sensors {
		go r.loop(ctx, s)
	}
}

// Stop terminates all goroutines started by Start.
func (r *Runner) Stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return
	}
	close(r.stop)
	r.stopped = true
}

func (r *Runner) loop(ctx context.Context, s Sensor) {
	interval := max(s.Interval(), 100*time.Millisecond)
	// Slight jitter on the first tick so a fleet of sensors doesn't all fire
	// the instant Start returns. Cap the jitter at the interval itself so
	// sub-second test sensors aren't starved.
	initialDelay := 200 * time.Millisecond
	if initialDelay > interval {
		initialDelay = interval / 2
	}
	time.Sleep(initialDelay)
	r.tick(ctx, s)
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.stop:
			return
		case <-t.C:
			r.tick(ctx, s)
		}
	}
}

func (r *Runner) tick(ctx context.Context, s Sensor) {
	obs, err := s.Poll(ctx)
	if errors.Is(err, ErrNoChange) {
		return
	}
	if err != nil {
		slog.Warn("sensor poll failed", "key", s.Key(), "err", err)
		return
	}
	r.mu.Lock()
	handlers := append([]Handler{}, r.handlers...)
	r.mu.Unlock()
	for _, h := range handlers {
		h(ctx, s.Key(), obs)
	}
}
