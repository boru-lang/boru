package native

import (
	"fmt"
	"strings"

	"github.com/boru-lang/boru/pure/go/help"
)

// miscNatives covers the smaller engine word groupings: help, describe
// and referent. The file I/O and stream words moved to boru:io
// (praxis/go/modules/io), the temporal words to boru:time-util
// (praxis/go/modules/timeutil) and the module words to pure.
var miscNatives = []NativeFunc{
	// ---- help (language overview) ----
	{
		Name: "help",

		Signatures: []Signature{
			// Prints the overview to r.Output; produces no value.
			{Args: []*Type{}, Impl: Go(helpOverviewHandler), Returns: []*Type{}, BarrierPos: -1},
		},
	},

	// ---- describe (per-word documentation) ----
	{
		Name: "describe",

		Signatures: []Signature{
			// Prints the documentation to r.Output; produces no value.
			{Args: []*Type{TString}, Impl: Go(describeWordHandler), Returns: []*Type{}, BarrierPos: -1},
			{Args: []*Type{TAtom}, Impl: Go(describeWordHandler), Returns: []*Type{}, BarrierPos: -1},
			{
				Args:      []*Type{TAtom},
				QuoteArgs: map[int]bool{0: true},
				Impl:      Go(describeWordHandler),
				Returns:   []*Type{}, BarrierPos: -1,
			},
			{Args: []*Type{}, Impl: Go(describeSelfHandler), Returns: []*Type{}, BarrierPos: -1},
		},
	},

	// ---- referent (what a quoted atom refers to) ----
	{
		Name: "referent",

		Signatures: []Signature{
			{Args: []*Type{TAtom}, Impl: Go(referentHandler), Returns: []*Type{TAny}, BarrierPos: -1},
		},
	},

	// timeout / await moved to the boru:time-util module — see
	// praxis/go/modules/timeutil.
}

// ---- help / describe handlers ----

// helpOverviewHandler implements the 0-arg `help` word: a language
// overview plus a pointer at `describe` for per-word docs.
func helpOverviewHandler(_ []Value, _ map[string]Value, _ []Value, r *Registry) ([]Value, error) {
	fmt.Fprint(r.Output, help.Overview())
	return nil, nil
}

// describeSelfHandler implements the 0-arg `describe` word: a categorised
// guide to every built-in word and loadable module (the same guide the CLI
// `boru describe` prints).
func describeSelfHandler(_ []Value, _ map[string]Value, _ []Value, r *Registry) ([]Value, error) {
	DescribeIndex(r.Output)
	return nil, nil
}

// describeWordHandler implements `describe <name>` for a word, category,
// module, or module word. The full dispatch — including class/surface schema
// views, module resolution, and load-if-unknown — lives in DescribeName so the
// `/describe` meta-command shares one implementation. See describe.go.
func describeWordHandler(args []Value, _ map[string]Value, _ []Value, r *Registry) ([]Value, error) {
	DescribeName(r, r.Output, ValToString(args[0]))
	return nil, nil
}

// formatTypeSchema renders the `describe <Class>` schema view for a
// name def'd to a class or object type. Field rule mirrors make: a
// type-valued constraint declares a required field, a concrete value
// declares a default (whose own type then constrains the field).
// Inherited fields from the refine chain are listed and marked.
func formatTypeSchema(name string, v Value) string {
	info, _ := AsClassType(v)
	var b strings.Builder
	fmt.Fprintf(&b, "%s — %s", name, "class")
	if info.Name != "" {
		fmt.Fprintf(&b, " (%s)", info.Name)
	}
	b.WriteString("\n")
	if info.Parent != nil {
		fmt.Fprintf(&b, "\nRefines: %s\n", info.Parent.Name)
	}
	b.WriteString("\nFields:\n")
	all := info.AllFields()
	w := 0
	for _, k := range all.Keys() {
		if len(k) > w {
			w = len(k)
		}
	}
	for _, k := range all.Keys() {
		c, _ := all.Get(k)
		_, own := info.Fields.Get(k)
		inherited := ""
		if !own {
			inherited = "  (inherited)"
		}
		if IsConcrete(&c) {
			fmt.Fprintf(&b, "  %-*s : %s = %s  (default)%s\n", w, k, c.Parent().Name(), c.String(), inherited)
		} else {
			fmt.Fprintf(&b, "  %-*s : %s  (required)%s\n", w, k, c.String(), inherited)
		}
	}
	fmt.Fprintf(&b, "\nInstances: make %s {…} — sealed (typed set of existing fields only).\n", name)
	return b.String()
}

// formatSurfaceSchema renders the `describe <Surface>` contract view:
// the required operation shapes and how to declare conformance.
func formatSurfaceSchema(name string, v Value) string {
	info, err := AsSurfaceType(v)
	if err != nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s — surface", name)
	if info.Name != "" {
		fmt.Fprintf(&b, " (%s)", info.Name)
	}
	b.WriteString("\n\nRequired operations:\n")
	w := 0
	for _, k := range info.Required.Keys() {
		if len(k) > w {
			w = len(k)
		}
	}
	for _, k := range info.Required.Keys() {
		shape, _ := info.Required.Get(k)
		shapeStr := shape.String()
		if undef, ok := shape.Data().(FnUndefInfo); ok {
			var parts []string
			for _, spec := range undef.Sigs {
				parts = append(parts, renderSpec(spec))
			}
			shapeStr = strings.Join(parts, ", ")
		}
		fmt.Fprintf(&b, "  %-*s : %s\n", w, k, shapeStr)
	}
	fmt.Fprintf(&b, "\nConformance: <Type> exposes %s — explicit, checked loudly at declaration.\n", name)
	return b.String()
}

// referentHandler implements `referent`: given an atom, return what its name
// refers to. A captured snapshot (from `quote` or the load-time resolution
// pass) is returned as-is; otherwise the atom's name is resolved against the
// current bindings (the lazy fallback, which covers a bare `name/q` whose
// binding was made at runtime). An atom whose name is unbound is an error.
func referentHandler(args []Value, _ map[string]Value, _ []Value, r *Registry) ([]Value, error) {
	v := args[0]
	if ref, ok := AtomReferent(v); ok {
		return []Value{ref}, nil
	}
	name, err := AsAtom(v)
	if err != nil {
		return nil, r.BoruError("referent_error", "referent: expected an atom", "referent")
	}
	if bound, ok := r.Defs.Top(name); ok {
		return []Value{bound}, nil
	}
	return nil, r.BoruError("referent_error",
		fmt.Sprintf("referent: atom %q has no referent (name is unbound)", name), "referent")
}
