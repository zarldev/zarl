package taskrunner_test

import (
	"testing"

	"github.com/zarldev/zarl/taskrunner"
)

func TestCoalesceStr(t *testing.T) {
	cases := []struct {
		name string
		vals []string
		want string
	}{
		{"first non-empty wins", []string{"", "b", "c"}, "b"},
		{"all empty returns empty", []string{"", "", ""}, ""},
		{"single value passthrough", []string{"only"}, "only"},
		{"nil slice returns empty", nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := taskrunner.CoalesceStr(tc.vals...)
			if got != tc.want {
				t.Errorf("CoalesceStr(%v) = %q, want %q", tc.vals, got, tc.want)
			}
		})
	}
}

func TestDeref(t *testing.T) {
	t.Run("string non-nil", func(t *testing.T) {
		s := "hello"
		if got := taskrunner.Deref(&s); got != "hello" {
			t.Errorf("Deref(&\"hello\") = %q, want %q", got, "hello")
		}
	})
	t.Run("string nil returns zero", func(t *testing.T) {
		if got := taskrunner.Deref[string](nil); got != "" {
			t.Errorf("Deref[string](nil) = %q, want empty", got)
		}
	})
	t.Run("int32 non-nil", func(t *testing.T) {
		n := int32(42)
		if got := taskrunner.Deref(&n); got != 42 {
			t.Errorf("Deref(&42) = %d, want 42", got)
		}
	})
	t.Run("int32 nil returns zero", func(t *testing.T) {
		if got := taskrunner.Deref[int32](nil); got != 0 {
			t.Errorf("Deref[int32](nil) = %d, want 0", got)
		}
	})
}

func TestClampDown(t *testing.T) {
	cases := []struct {
		name      string
		requested int32
		cap       int
		want      int
	}{
		{"zero requested uses cap", 0, 20, 20},
		{"under cap passes through", 5, 20, 5},
		{"equal to cap passes through", 20, 20, 20},
		{"over cap clamps", 50, 20, 20},
		{"negative treated as zero", -3, 20, 20},
		{"invalid cap (zero) returns zero", 5, 0, 0},
		{"invalid cap (negative) returns zero", 5, -1, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := taskrunner.ClampDown(tc.requested, tc.cap)
			if got != tc.want {
				t.Errorf("ClampDown(%d, %d) = %d, want %d", tc.requested, tc.cap, got, tc.want)
			}
		})
	}
}
