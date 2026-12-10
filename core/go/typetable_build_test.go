package core

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// formatFixedID writes an ID as "%s%012x" writes it: by hand for the IDs
// twelve hex digits hold, through fmt for the rest (a negative one, and on
// a 64-bit platform one of 1<<48 or more).
func TestFormatFixedIDWritesWhatFmtWrites(t *testing.T) {
	var edge uint64 = 1 << 48 // a variable: int(edge) truncates on 32-bit
	nums := []int{0, 1, 0xab, 255, 256, 0xfff, 1<<31 - 1, int(edge - 1), int(edge), -1, -0xabc, math.MinInt, math.MaxInt}
	prefixes := map[string]string{
		"Any": "T_", "Scalar/Number/Integer": "S_", "Node": "N_", "Word/__OP": "W_", "Type/Function": "T_",
	}
	for path, prefix := range prefixes {
		for _, n := range nums {
			if got, want := formatFixedID(path, n), fmt.Sprintf("%s%012x", prefix, n); got != want {
				t.Errorf("formatFixedID(%q, %d) = %q, want %q", path, n, got, want)
			}
		}
	}
}

// Every builtin is the node its declaration describes: its leaf name, its
// parent (the declared one, or its path's prefix), its depth, its ID and
// its rank, and its metadata names the node itself.
func TestBuiltinNodesAreTheirDeclarations(t *testing.T) {
	for _, d := range builtinDecls {
		ty := Builtin.Lookup(d.Path)
		if ty == nil {
			t.Fatalf("%s: not registered", d.Path)
		}
		leaf := d.Path[strings.LastIndexByte(d.Path, '/')+1:]
		parentPath := d.ParentPath
		if parentPath == "" {
			if i := strings.LastIndexByte(d.Path, '/'); i >= 0 {
				parentPath = d.Path[:i]
			}
		}
		var parent *Type
		if parentPath != "" {
			parent = Builtin.Lookup(parentPath)
		}
		switch {
		case ty.Name() != leaf:
			t.Errorf("%s: name %q, want %q", d.Path, ty.Name(), leaf)
		case ty.Parent() != parent:
			t.Errorf("%s: parent %v, want %q", d.Path, ty.Parent(), parentPath)
		case ty.Depth() != depthOf(parent):
			t.Errorf("%s: depth %d, want %d", d.Path, ty.Depth(), depthOf(parent))
		case IDOf(ty) != formatFixedID(d.Path, d.FixedID) || Builtin.LookupByID(IDOf(ty)) != ty:
			t.Errorf("%s: ID %q, want %q", d.Path, IDOf(ty), formatFixedID(d.Path, d.FixedID))
		case ty.Rank() != d.Rank || ty.IsInternal() != d.IsInternal || ty.Origin() != OriginBuiltin:
			t.Errorf("%s: rank, internal or origin differ from the declaration", d.Path)
		case ty.d.tmeta.node != ty:
			t.Errorf("%s: its metadata does not name the node", d.Path)
		}
	}
}
