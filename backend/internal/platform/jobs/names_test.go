package jobs

import (
	"context"
	"reflect"
	"testing"
)

// Slice 39: the names of the registered jobs can be read from outside the package.
func TestRegistry_NamesAreSortedAndACopy(t *testing.T) {
	r := NewRegistry()
	noop := func(context.Context) error { return nil }
	for _, n := range []string{"b.job", "a.job"} {
		if err := r.Register(n, noop); err != nil {
			t.Fatal(err)
		}
	}
	got := r.Names()
	if !reflect.DeepEqual(got, []string{"a.job", "b.job"}) {
		t.Fatalf("names: %v", got)
	}
	got[0] = "changed"
	if again := r.Names(); !reflect.DeepEqual(again, []string{"a.job", "b.job"}) {
		t.Errorf("a caller changed the registry through Names: %v", again)
	}
	if len(NewRegistry().Names()) != 0 {
		t.Error("an empty registry has names")
	}
}
