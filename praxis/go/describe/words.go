package describe

import (
	"fmt"
	"strings"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
	"github.com/boru-lang/boru/pure/go/help"
)

// Install installs help and describe, the words that write the language's
// documentation to the registry's Output and leave nothing. help writes
// the overview. describe with no argument writes the guide to the words
// by category and the modules; describe with a name, given as a String
// or an Atom (a bare word is quoted), writes what Name writes for it. The
// set is installed once per registry (core's Install), under
// "praxis/describe".
func Install(r *core.Registry) error {
	return r.Install("praxis/describe", func(r *core.Registry) error {
		for _, n := range natives {
			r.RegisterNativeFunc(n)
		}
		return nil
	})
}

// natives are the words help and describe.
var natives = []core.NativeFunc{
	// ---- help (language overview) ----
	{
		Name: "help",

		Signatures: []core.Signature{
			// Prints the overview to r.Output; produces no value.
			{Args: []*core.Type{}, Impl: core.Go(helpOverviewHandler), Returns: []*core.Type{}, BarrierPos: -1},
		},
	},

	// ---- describe (per-word documentation) ----
	{
		Name: "describe",

		Signatures: []core.Signature{
			// Prints the documentation to r.Output; produces no value.
			{Args: []*core.Type{core.TString}, Impl: core.Go(describeWordHandler), Returns: []*core.Type{}, BarrierPos: -1},
			{Args: []*core.Type{core.TAtom}, Impl: core.Go(describeWordHandler), Returns: []*core.Type{}, BarrierPos: -1},
			{
				Args:      []*core.Type{core.TAtom},
				QuoteArgs: map[int]bool{0: true},
				Impl:      core.Go(describeWordHandler),
				Returns:   []*core.Type{}, BarrierPos: -1,
			},
			{Args: []*core.Type{}, Impl: core.Go(describeSelfHandler), Returns: []*core.Type{}, BarrierPos: -1},
		},
	},
}

// ---- help / describe handlers ----

// helpOverviewHandler implements the 0-arg `help` word: a language
// overview plus a pointer at `describe` for per-word docs.
func helpOverviewHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	fmt.Fprint(r.Output, help.Overview())
	return nil, nil
}

// describeSelfHandler implements the 0-arg `describe` word: a categorised
// guide to every built-in word and loadable module (the same guide the CLI
// `boru describe` prints).
func describeSelfHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	Index(r.Output)
	return nil, nil
}

// describeWordHandler implements `describe <name>` for a word, category,
// module, or module word. The full dispatch — including class/surface schema
// views, module resolution, and load-if-unknown — lives in Name so the
// `/describe` meta-command shares one implementation. See describe.go.
func describeWordHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	Name(r, r.Output, core.ValToString(args[0]))
	return nil, nil
}

// formatTypeSchema renders the `describe <Class>` schema view for a
// name def'd to a class or object type. Field rule mirrors make: a
// type-valued constraint declares a required field, a concrete value
// declares a default (whose own type then constrains the field).
// Inherited fields from the refine chain are listed and marked.
func formatTypeSchema(name string, v core.Value) string {
	info, _ := core.AsClassType(v)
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
		if core.IsConcrete(&c) {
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
func formatSurfaceSchema(name string, v core.Value) string {
	info, err := core.AsSurfaceType(v)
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
		if undef, ok := shape.Data().(core.FnUndefInfo); ok {
			var parts []string
			for _, spec := range undef.Sigs {
				parts = append(parts, pure.RenderSpec(spec))
			}
			shapeStr = strings.Join(parts, ", ")
		}
		fmt.Fprintf(&b, "  %-*s : %s\n", w, k, shapeStr)
	}
	fmt.Fprintf(&b, "\nConformance: <Type> exposes %s — explicit, checked loudly at declaration.\n", name)
	return b.String()
}
