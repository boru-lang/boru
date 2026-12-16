package modules

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/pure/go/formatter"
)

// TestFmtTreeStructure drives Fmt.tree over source exercising every node kind
// and checks the bridge shape: each node is a `$kind`-tagged Map carrying
// `text` and `children`, and every NodeKind maps to its stable dispatch name.
// The rich source hits all 16 NodeKindName arms.
func TestFmtTreeStructure(t *testing.T) {
	src := "def x \"hi\"  # c\n[1, 2]\n{a:1}\n(f a)\nm . k\nx?\n!y\na|b\na; b\n"
	out, err := fmtTreeHandler([]core.Value{core.NewString(src)}, nil, nil, nil)
	if err != nil {
		t.Fatalf("Fmt.tree: %v", err)
	}
	root, merr := core.AsMap(out[0])
	if merr != nil {
		t.Fatalf("Fmt.tree result not a map: %v", merr)
	}
	// The root node reports kind `root` and carries the three uniform keys.
	if k, _ := root.Get("$kind"); func() bool { a, _ := k.AsConcreteAtom(); return a != "root" }() {
		t.Errorf("root $kind is not 'root'")
	}
	for _, key := range []string{"$kind", "text", "children"} {
		if _, ok := root.Get(key); !ok {
			t.Errorf("node missing uniform key %q", key)
		}
	}

	// Collect every $kind reachable in the bridged tree.
	seen := map[string]bool{}
	var walk func(core.Value)
	walk = func(v core.Value) {
		m, e := core.AsMap(v)
		if e != nil {
			return
		}
		if kv, ok := m.Get("$kind"); ok {
			if a, ae := kv.AsConcreteAtom(); ae == nil {
				seen[a] = true
			}
		}
		if cv, ok := m.Get("children"); ok {
			if lst, le := core.AsList(cv); le == nil {
				for i := 0; i < lst.Len(); i++ {
					walk(lst.Get(i))
				}
			}
		}
	}
	walk(out[0])

	want := []string{
		"root", "word", "string", "number", "comment", "list", "map",
		"paren", "comma", "colon", "semicolon", "dot", "question", "bang",
		"pipe", "newline",
	}
	for _, k := range want {
		if !seen[k] {
			t.Errorf("bridged tree missing node kind %q", k)
		}
	}
}

// TestFmtTreeRejectsNonConcrete pins the panic-prevention guard: a type
// literal in the source slot is declined with an error, never dereferenced.
func TestFmtTreeRejectsNonConcrete(t *testing.T) {
	if _, err := fmtTreeHandler([]core.Value{core.NewTypeLiteral(core.TString)}, nil, nil, nil); err == nil {
		t.Fatal("Fmt.tree accepted a non-concrete (type-literal) argument; want error")
	}
}

// TestNodeKindNameUnknown covers the closed-enum fallthrough: an out-of-range
// NodeKind (never built by the tokeniser) names as "unknown".
func TestNodeKindNameUnknown(t *testing.T) {
	if got := formatter.NodeKindName(formatter.NodeKind(9999)); got != "unknown" {
		t.Errorf("NodeKindName(out-of-range) = %q, want unknown", got)
	}
}
