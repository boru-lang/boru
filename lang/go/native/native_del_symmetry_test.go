package native

import (
	"sort"
	"strings"
	"testing"
)

// NUR022: `del` covered a fraction of `set`'s containers — Map and
// FlexMap out of eleven — so most receivers failed dispatch with an
// opaque no_signature rather than either working or saying why not.
//
// The gate below is the record's actual resolution: it does not merely
// check the containers that exist today, it asserts the two words carry
// the SAME container set, so the next container added to `set` cannot
// silently reopen the gap.

// delSetContainers extracts the receiver type name of every signature of
// a word, deduplicated. The receiver is the LAST arg for both words:
// `set` is [key value container], `del` is [key container].
func delSetContainers(t *testing.T, name string) []string {
	t.Helper()
	r := w9Reg(t)
	fn := r.Lookup(name)
	if fn == nil {
		t.Fatalf("%s is not registered", name)
	}
	seen := map[string]bool{}
	for _, sig := range fn.Signatures {
		if len(sig.Args) == 0 {
			t.Fatalf("%s: a zero-arg signature has no receiver", name)
		}
		seen[sig.Args[len(sig.Args)-1].String()] = true
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// TestDelCoversEverySetContainer is the NUR022 gate. It fails in BOTH
// directions: a container `set` gains and `del` does not is the original
// defect returning, and a container `del` carries that `set` does not is
// equally wrong — `del` removes a slot only some other word could have
// written, which is a gap in the opposite direction.
func TestDelCoversEverySetContainer(t *testing.T) {
	setC := delSetContainers(t, "set")
	delC := delSetContainers(t, "del")

	inDel := map[string]bool{}
	for _, c := range delC {
		inDel[c] = true
	}
	for _, c := range setC {
		if !inDel[c] {
			t.Errorf("`set` dispatches over %s but `del` does not (NUR022).\n"+
				"Add a del signature for it: either a real removal, or a "+
				"registered refusal that names why — an absent signature "+
				"raises an opaque dispatch failure instead.", c)
		}
	}

	inSet := map[string]bool{}
	for _, c := range setC {
		inSet[c] = true
	}
	for _, c := range delC {
		if !inSet[c] {
			t.Errorf("`del` dispatches over %s but `set` does not — the column "+
				"rule is symmetric, so a removable slot must be a writable one.", c)
		}
	}
	t.Logf("set and del both dispatch over %d containers: %s",
		len(setC), strings.Join(setC, " "))
}

// TestDelKeyShapesMatchSet pins the finer half of the symmetry: for each
// container, the KEY types del accepts must match set's. Covering the
// same container with only the String form (and not the Atom form) would
// pass the container gate while `m del a/q` still failed.
func TestDelKeyShapesMatchSet(t *testing.T) {
	r := w9Reg(t)
	shapes := func(name string) map[string]bool {
		fn := r.Lookup(name)
		if fn == nil {
			t.Fatalf("%s is not registered", name)
		}
		out := map[string]bool{}
		for _, sig := range fn.Signatures {
			// key type + receiver type, ignoring set's middle value slot.
			out[sig.Args[0].String()+" -> "+sig.Args[len(sig.Args)-1].String()] = true
		}
		return out
	}
	setS, delS := shapes("set"), shapes("del")
	for k := range setS {
		if !delS[k] {
			t.Errorf("set accepts %q but del does not (NUR022)", k)
		}
	}
	for k := range delS {
		if !setS[k] {
			t.Errorf("del accepts %q but set does not (NUR022)", k)
		}
	}
}

// del over a Micron is refused as set is — a Micron is immutable — and its
// check-mode mirror is total: the Micron rows are lang's (micronNatives),
// the other receivers' del is pure's (pure/go/storage_del_test.go).
func TestDelMicronRefusal(t *testing.T) {
	r := w9Reg(t)
	_, err := delMicronHandler([]Value{NewString("kind"), NewTypeLiteral(TMicron)}, nil, nil, r)
	w9wantErr(t, err, "immutable")
	if got := delMicronDetail(nil); !strings.Contains(got, "Micron values are immutable") {
		t.Errorf("delMicronDetail fallback = %q, want the bare Micron name", got)
	}
	// Arity guard: a short arg list must not panic and must not mirror.
	if got := delMicronReturns(nil, r); len(got) != 0 {
		t.Errorf("delMicronReturns(nil) = %v, want empty", got)
	}
}
