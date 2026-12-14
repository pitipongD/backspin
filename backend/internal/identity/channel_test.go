package identity

import (
	"errors"
	"testing"
)

// @T1-AC-001
func TestNewLocalSink_RefusesNonLocal(t *testing.T) {
	for _, env := range []string{"staging", "production", "", "prod", "Production"} {
		if _, err := NewLocalSink(env); !errors.Is(err, ErrNotLocal) {
			t.Errorf("%q: want ErrNotLocal, got %v", env, err)
		}
	}
	for _, env := range []string{"local", "test"} {
		if _, err := NewLocalSink(env); err != nil {
			t.Errorf("%q: %v", env, err)
		}
	}
}
