package core

// The sites where a unification is one test among others answered no for a
// pair nested past MaxValueDepth, and went on as if the pair did not match
// (NUR535): a declared return was a type error that named the marker on both
// sides, and `is` read a container it had been handed back unchanged to its
// end, so a flex map that holds itself was no member of `{:Any}`. A test
// whose answer is the program's takes the refusal (IsStrict, UnifyExplain),
// and `is` compares only what its unification rebuilt (UnifiedAsIsStrict).

import "testing"

// refusedOnce asserts that run is refused, as the error IsValueTooDeep reads,
// and that the refusal is counted once.
func refusedOnce(t *testing.T, name string, run func() error) {
	t.Helper()
	before := ValueDepthRefusals()
	if err := run(); !IsValueTooDeep(err) {
		t.Errorf("%s: %v, want the refusal", name, err)
	}
	if n := ValueDepthRefusals() - before; n != 1 {
		t.Errorf("%s: %d refusals counted, want 1", name, n)
	}
}

func TestUnifiedAsIsStrict(t *testing.T) {
	self, _ := unionFlexPair()
	// The very container is equal without being read: no refusal.
	before := ValueDepthRefusals()
	if eq, err := UnifiedAsIsStrict(self, self); !eq || err != nil {
		t.Errorf("a container and itself: %v, %v; want true", eq, err)
	}
	// So is a level a unification rebuilt over the same container: the list
	// is read, its element is not.
	rebuilt, given := NewList([]Value{NewInteger(1), self}), NewList([]Value{NewInteger(1), self})
	if eq, err := UnifiedAsIsStrict(rebuilt, given); !eq || err != nil {
		t.Errorf("a rebuilt list over the same container: %v, %v; want true", eq, err)
	}
	if n := ValueDepthRefusals() - before; n != 0 {
		t.Errorf("%d refusals counted for containers handed back as they stand, want 0", n)
	}
	// The equality with no such rule reads the container and is refused.
	refusedOnce(t, "ValuesEqualStrict over the same container", func() error {
		_, err := ValuesEqualStrict(rebuilt, given)
		return err
	})
	// What was rebuilt is compared: a level that differs is no member, read
	// before the container is reached.
	if eq, err := UnifiedAsIsStrict(NewList([]Value{NewInteger(2), self}), given); eq || err != nil {
		t.Errorf("a rebuilt list that differs: %v, %v; want false", eq, err)
	}
	// Two containers built apart are read: equal at the bound, refused past.
	if eq, err := UnifiedAsIsStrict(depthList(MaxValueDepth), depthList(MaxValueDepth)); !eq || err != nil {
		t.Errorf("two equal lists at the bound: %v, %v; want true", eq, err)
	}
	if eq, err := UnifiedAsIsStrict(unionLeafList(MaxValueDepth, 1), unionLeafList(MaxValueDepth, 2)); eq || err != nil {
		t.Errorf("two lists that differ at the bottom of the bound: %v, %v; want false", eq, err)
	}
	refusedOnce(t, "two lists built apart past the bound", func() error {
		_, err := UnifiedAsIsStrict(depthList(MaxValueDepth+1), depthList(MaxValueDepth+1))
		return err
	})
}

// installDeepType binds name to a type whose body is body (a binding body,
// which the unifier reads as a step of the chain that asks).
func installDeepType(t *testing.T, r *Registry, name string, body Value) *Type {
	t.Helper()
	if err := InstallType(r, name, body); err != nil {
		t.Fatalf("install %s: %v", name, err)
	}
	node := r.LookupTypeName(name)
	if _, ok := node.Behavior().(*BindingBodyUnifier); !ok {
		t.Fatalf("%s carries %T, want a binding body", name, node.Behavior())
	}
	return node
}

func TestIsStrict(t *testing.T) {
	r := newTestRegistry(t)
	deep := installDeepType(t, r, "Ul0Deep", depthList(MaxValueDepth+1))
	shallow := installDeepType(t, r, "Ul0Shallow", depthList(2))
	// A routed Behavior answers for a shallow pair, either way.
	if ok, err := IsStrict(depthList(2), shallow); !ok || err != nil {
		t.Errorf("[[1]] is Ul0Shallow: %v, %v; want true", ok, err)
	}
	if ok, err := IsStrict(unionLeafList(2, 2), shallow); ok || err != nil {
		t.Errorf("[[2]] is Ul0Shallow: %v, %v; want false", ok, err)
	}
	// Past the bound IsStrict refuses, where Is answers no; each counts once.
	refusedOnce(t, "IsStrict past the bound", func() error {
		_, err := IsStrict(depthList(MaxValueDepth+1), deep)
		return err
	})
	before := ValueDepthRefusals()
	if addrOf(depthList(MaxValueDepth + 1)).Is(deep) {
		t.Error("Is answers yes for a pair past the bound")
	}
	if n := ValueDepthRefusals() - before; n != 1 {
		t.Errorf("Is past the bound: %d refusals counted, want 1", n)
	}
	// A Behavior that is not routed is asked as Is.
	if ok, err := IsStrict(NewInteger(1), TInteger); !ok || err != nil {
		t.Errorf("1 is Integer: %v, %v; want true", ok, err)
	}
	if ok, err := IsStrict(NewString("a"), TInteger); ok || err != nil {
		t.Errorf("'a' is Integer: %v, %v; want false", ok, err)
	}
}

// A declared return the check cannot read to its end is refused at the
// return's place, through the type and through the pattern; a return that
// does not conform is still the type error.
func TestReturnCheckRefusedPastBound(t *testing.T) {
	r := newTestRegistry(t)
	deep := installDeepType(t, r, "Ul0Ret", depthList(MaxValueDepth+1))
	pos := SrcPos{Row: 2, Col: 3, Src: "f"}
	pattern := depthList(MaxValueDepth + 1)
	for _, c := range []struct {
		name string
		rc   ReturnCheckInfo
	}{
		{"through the type", ReturnCheckInfo{FuncName: "f", Returns: []*Type{deep}, Pos: pos}},
		{"through the pattern", ReturnCheckInfo{FuncName: "f", Returns: []*Type{TAny}, ReturnPatterns: []*Value{&pattern}, Pos: pos}},
	} {
		var err error
		refusedOnce(t, c.name, func() error {
			err = validateReturnTypesIn(r, c.rc, []Value{depthList(MaxValueDepth + 1)}, 0, "")
			return err
		})
		if be, ok := err.(*BoruError); !ok || be.Row != 2 || be.Col != 3 || be.Src != "f" {
			t.Errorf("%s: %#v, want the refusal at the return's place", c.name, err)
		}
	}
	// A shallow mismatch is the type error, through either.
	one := NewInteger(1)
	for name, rc := range map[string]ReturnCheckInfo{
		"the type":    {FuncName: "f", Returns: []*Type{TInteger}, Pos: pos},
		"the pattern": {FuncName: "f", Returns: []*Type{TAny}, ReturnPatterns: []*Value{&one}, Pos: pos},
	} {
		err := validateReturnTypesIn(r, rc, []Value{NewString("a")}, 0, "")
		if be, ok := err.(*BoruError); !ok || be.Code != "type_error" {
			t.Errorf("a shallow mismatch through %s: %v, want the type error", name, err)
		}
		if err := validateReturnTypesIn(r, rc, []Value{NewInteger(1)}, 0, ""); err != nil {
			t.Errorf("a return that conforms through %s: %v", name, err)
		}
	}
}
