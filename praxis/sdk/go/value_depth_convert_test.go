package sdk

// The SDK words' conversion of an options Map to Go data counts its depth
// (NUR535): valueToMap goes down to core.MaxValueDepth and refuses the next
// level with the `evaluation_limit` error, counted once. Before the count a
// walk with a Go frame for each level ran the Go stack out on a value deep
// enough, which ends the process. The conversions a host's words share are
// pure's, and are tested there (pure/go/godata_test.go); valueToMap takes
// pure's as its step (value_map.go).

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// depthMapOf is the map {k: v}.
func depthMapOf(v core.Value) core.Value {
	m := core.NewOrderedMap()
	m.Set("k", v)
	return core.NewMap(m)
}

// refusedOnce runs f and reports whether the process counted exactly one
// refusal while it ran.
func refusedOnce(f func()) bool {
	before := core.ValueDepthRefusals()
	f()
	return core.ValueDepthRefusals()-before == 1
}

// A value to Go data: an SDK call's map answers for a value at the bound
// and refuses one a level past it.
func TestValueToGoDepth(t *testing.T) {
	// A map's members are a level below it.
	if m, err := valueToMap(depthMapOf(depthList(core.MaxValueDepth-1)), "test"); err != nil || len(m) != 1 {
		t.Errorf("valueToMap at the bound = %v, %v", m, err)
	}
	if _, err := valueToMap(depthMapOf(depthList(core.MaxValueDepth)), "test"); !core.IsValueTooDeep(err) {
		t.Errorf("valueToMap one past the bound: %v; want the refusal", err)
	}

	// The walk stops at the first member past the bound: a member after it
	// is not converted (its level is refused at once), and the refusal is
	// counted once.
	two := core.NewOrderedMap()
	two.Set("a", depthList(core.MaxValueDepth))
	two.Set("b", core.NewInteger(1))
	var err error
	if !refusedOnce(func() { _, err = valueToMap(core.NewMap(two), "test") }) || !core.IsValueTooDeep(err) {
		t.Errorf("valueToMap past the bound, then a member: %v; want one refusal", err)
	}
}
