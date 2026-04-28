package sensor_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zarldev/zarl/sensor"
)

func TestFuncEmitsOnlyOnChange(t *testing.T) {
	var polls atomic.Int32
	values := []string{"a", "a", "b", "b", "c"}
	s := sensor.NewFunc("test", time.Second, func(context.Context) (sensor.Observation, error) {
		idx := int(polls.Add(1) - 1)
		if idx >= len(values) {
			return sensor.Observation{}, sensor.ErrNoChange
		}
		return sensor.Observation{Value: values[idx]}, nil
	})

	var got []string
	for range values {
		obs, err := s.Poll(t.Context())
		if errors.Is(err, sensor.ErrNoChange) {
			continue
		}
		if err != nil {
			t.Fatalf("poll: %v", err)
		}
		got = append(got, obs.Value)
	}
	want := []string{"a", "b", "c"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got[%d]=%q, want %q", i, got[i], want[i])
		}
	}
}

func TestRunnerFiresHandlerOnChange(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	var tick atomic.Int32
	s := sensor.NewFunc("t", 10*time.Millisecond, func(context.Context) (sensor.Observation, error) {
		n := tick.Add(1)
		if n > 3 {
			return sensor.Observation{}, sensor.ErrNoChange
		}
		return sensor.Observation{Value: "v" + string(rune('0'+n))}, nil
	})

	r := sensor.New()
	r.Register(s)
	var mu sync.Mutex
	var seen []string
	r.OnChange(func(_ context.Context, _ string, o sensor.Observation) {
		mu.Lock()
		seen = append(seen, o.Value)
		mu.Unlock()
	})
	r.Start(ctx)
	defer r.Stop()

	deadline := time.Now().Add(2 * time.Second)
	for {
		mu.Lock()
		n := len(seen)
		mu.Unlock()
		if n >= 3 || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(seen) < 3 {
		t.Fatalf("handler saw %v, want 3 distinct values", seen)
	}
}
