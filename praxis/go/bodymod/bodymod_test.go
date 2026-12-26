package bodymod

import (
	"errors"
	"slices"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// A module's exported function runs on its home: it reads a definition
// the body made, which the importing program has not got, and the
// program calls it as Namespace.word.
func TestBuildExportsFunctionsThatRunOnTheHome(t *testing.T) {
	h, _ := testHost()
	m := &Module{Name: "m", Body: `
		def secret 41
		def next fn [[] [Integer] [secret add 1]]
		export "M" {next: next/v}
	`}
	parent := newParent(t, native(m, h))
	if got := mustRun(t, parent, `import "boru:m"  M.next`); got != "42" {
		t.Errorf("M.next = %s, want 42", got)
	}
	if _, _, err := run(parent, `secret`); err == nil {
		t.Error("the body's definition reached the importing program")
	}
}

// The descriptor names the home as the module's own registry, draws its
// id from the importer's counter, and carries each namespace the body
// exported, whether named by a string or an atom.
func TestBuildDescriptor(t *testing.T) {
	h, l := testHost()
	m := &Module{Name: "m", Body: `export "S" {a: 1}  export A/q {b: 2}`}
	parent := newParent(t)
	desc, err := m.Build(h, parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.homes) != 1 || desc.Src != l.homes[0] {
		t.Errorf("Src is not the home the host built (%d built)", len(l.homes))
	}
	if desc.ID == "" {
		t.Error("the descriptor has no id")
	}
	again, err := m.Build(h, parent)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID == desc.ID {
		t.Errorf("two imports share the id %q", desc.ID)
	}
	if again.Src == desc.Src {
		t.Error("two imports share a home")
	}
	for ns, key := range map[string]string{"S": "a", "A": "b"} {
		exp, ok := desc.Exports[ns]
		if !ok {
			t.Errorf("no namespace %s: %v", ns, desc.Exports)
			continue
		}
		if _, ok := exp.Get(key); !ok {
			t.Errorf("%s has no %s", ns, key)
		}
	}
}

// A body runs as a program does on a home with the importer's streams,
// base directory, parser and module configuration: what it prints is the
// importer's output, and it imports what the importer may import.
func TestBuildHomeTakesTheImportersSetting(t *testing.T) {
	h, l := testHost()
	base := h.NewRegistry
	h.NewRegistry = func(parent *core.Registry) (*core.Registry, error) {
		r, err := base(parent)
		if err == nil {
			r.ParseFunc = nil // the home parses with the importer's parser
			r.BaseDir = "/elsewhere"
		}
		return r, err
	}
	inner := &Module{Name: "inner", Body: `export "In" {v: 7}`}
	outer := &Module{Name: "outer", Body: `
		print "hello from the body"
		import "boru:inner"
		export "Out" {v: In.v}
	`}
	parent := newParent(t, native(inner, h), native(outer, h))
	parent.BaseDir = "/the/program"
	res, out, err := run(parent, `import "boru:outer"  Out.v`)
	if err != nil {
		t.Fatal(err)
	}
	if res != "7" {
		t.Errorf("Out.v = %s, want 7", res)
	}
	if !strings.Contains(out, "hello from the body") {
		t.Errorf("the body's print did not reach the importer's output: %q", out)
	}
	// l.homes[0] is outer's home (its import is the program's), [1] inner's.
	if len(l.homes) != 2 {
		t.Fatalf("%d homes built, want 2", len(l.homes))
	}
	for _, home := range l.homes {
		if home.ParseFunc == nil {
			t.Error("a home has no parser")
		}
		if home.BaseDir != "/the/program" {
			t.Errorf("a home's base directory is %q, want the importer's", home.BaseDir)
		}
	}
}

// A body is parsed once, by the language's parser as it is: no importer's
// parser is handed the body, and later imports run what the first parsed.
func TestBuildParsesTheBodyOnce(t *testing.T) {
	h, _ := testHost()
	m := &Module{Name: "m", Body: `export "M" {v: 1}`}
	count := func(r *core.Registry) *int {
		n := 0
		r.ParseFunc = func(src string) ([]core.Value, error) {
			if src == m.Body {
				n++
			}
			return parser.Parse(src)
		}
		return &n
	}
	first, second := newParent(t), newParent(t)
	n1, n2 := count(first), count(second)
	var parsed *core.Value
	for i, parent := range []*core.Registry{first, first, second} {
		if _, err := m.Build(h, parent); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			parsed = &m.parsed[0]
		} else if &m.parsed[0] != parsed {
			t.Errorf("import %d parsed the body again", i+1)
		}
	}
	if *n1 != 0 || *n2 != 0 {
		t.Errorf("the importers' parsers were handed the body %d and %d times, want never", *n1, *n2)
	}
}

// An importer's parser may refuse what the body is — a host's parser
// refuses a source past the size it sets for a program's — and the module
// is built for that importer all the same, and for the ones after it: the
// body is the host's text, and the one parse is not any importer's. What
// the module's words are handed is read by the importer's parser, which
// the home has.
func TestBuildReadsTheBodyWhateverTheImportersParserRefuses(t *testing.T) {
	h, l := testHost()
	m := &Module{Name: "m", Body: `export "M" {v: 1}`}
	errTooLong := errors.New("too long for this host")
	limited := newParent(t, native(m, h))
	limited.ParseFunc = func(src string) ([]core.Value, error) {
		if len(src) > 8 {
			return nil, errTooLong
		}
		return parser.Parse(src)
	}
	if _, err := limited.ParseFunc(m.Body); !errors.Is(err, errTooLong) {
		t.Fatalf("the limited importer's parser reads the body: %v", err)
	}
	free := newParent(t, native(m, h))
	// The limited importer comes first: its parser's refusal is not kept.
	for _, c := range []struct {
		name   string
		parent *core.Registry
	}{{"limited", limited}, {"free", free}} {
		if got := mustRun(t, c.parent, `import "boru:m"  M.v`); got != "1" {
			t.Errorf("the %s importer: M.v = %s, want 1", c.name, got)
		}
	}
	// The limited importer's home parses with the importer's parser.
	home := l.homes[slices.Index(l.builtFor, limited)]
	if _, err := home.ParseFunc("1 add 2 add 3"); !errors.Is(err, errTooLong) {
		t.Errorf("the home of the limited importer read a long source: %v", err)
	}
	if _, err := home.ParseFunc("1 add 2"); err != nil {
		t.Errorf("the home of the limited importer refused a short source: %v", err)
	}
}

// Build refuses an importer with no parser, a body that does not parse
// (every time, from the one parse), a home the host cannot build and a
// body that fails as it runs; each refusal names the module.
func TestBuildRefusals(t *testing.T) {
	h, _ := testHost()

	noParser := newParent(t)
	noParser.ParseFunc = nil
	m := &Module{Name: "m", Body: `export "M" {v: 1}`}
	if _, err := m.Build(h, noParser); err == nil || err.Error() != "m: parser not configured" {
		t.Errorf("no parser: %v", err)
	}

	bad := &Module{Name: "bad", Body: `[1 2`}
	for range 2 {
		if _, err := bad.Build(h, newParent(t)); err == nil || !strings.HasPrefix(err.Error(), "bad: parse preamble: ") {
			t.Errorf("unparseable body: %v", err)
		}
	}

	if _, err := m.Build(failingHost(), newParent(t)); !errors.Is(err, errNoHome) ||
		!strings.HasPrefix(err.Error(), "m: init: ") {
		t.Errorf("no home: %v", err)
	}

	failing := &Module{Name: "failing", Body: `no-such-word-anywhere`}
	if _, err := failing.Build(h, newParent(t)); err == nil || !strings.HasPrefix(err.Error(), "failing: run preamble: ") {
		t.Errorf("failing body: %v", err)
	}

	// The importer sees the refusal as its import's.
	parent := newParent(t, native(failing, h))
	if _, _, err := run(parent, `import "boru:failing"`); err == nil || !strings.Contains(err.Error(), "failing: run preamble") {
		t.Errorf("import of a failing body: %v", err)
	}
}

// The language a home gets: the importer's module InitFunc when it has
// one, the host's Install when not, and neither when the host has none.
func TestBuildInstallsTheLanguage(t *testing.T) {
	m := &Module{Name: "m", Body: `export "M" {v: 1}`}

	h, l := testHost()
	parent := newParent(t)
	var inited []*core.Registry
	parent.Modules.InitFunc = func(r *core.Registry) { inited = append(inited, r) }
	if _, err := m.Build(h, parent); err != nil {
		t.Fatal(err)
	}
	if len(inited) != 1 || inited[0] != l.homes[0] || len(l.installed) != 0 {
		t.Errorf("with an InitFunc: %d inits (on the home: %v), %d installs; want the InitFunc alone",
			len(inited), len(inited) == 1 && inited[0] == l.homes[0], len(l.installed))
	}

	h, l = testHost()
	if _, err := m.Build(h, newParent(t)); err != nil {
		t.Fatal(err)
	}
	if len(l.installed) != 1 || l.installed[0] != l.homes[0] {
		t.Errorf("with no InitFunc: %d installs, want the host's one on the home", len(l.installed))
	}

	h, _ = testHost()
	h.Install = nil
	if _, err := m.Build(h, newParent(t)); err != nil {
		t.Errorf("with neither: %v", err)
	}
}

// A home is built for the registry that imports its module: the host's
// builder is given the importer, which is how the home comes to hold the
// importer's policy and capabilities (the host's part: praxis/go/loader's
// Host.Body). A module imported by two registries has a home built for
// each.
func TestBuildBuildsTheHomeForItsImporter(t *testing.T) {
	h, l := testHost()
	m := &Module{Name: "m", Body: `export "M" {v: 1}`}
	first, second := newParent(t), newParent(t)
	for _, p := range []*core.Registry{first, second} {
		if _, err := m.Build(h, p); err != nil {
			t.Fatal(err)
		}
	}
	if len(l.builtFor) != 2 || l.builtFor[0] != first || l.builtFor[1] != second {
		t.Errorf("homes were built for %p, want one for each importer (%p, %p)", l.builtFor, first, second)
	}
}

// A slot the host names is the home's only as its importer's: what the
// host's registry came with under that name — a backend of its own, which
// the importing program has not — is removed from a home whose module
// does not inherit, and from one whose importer has no such slot.
func TestBuildHomeKeepsNoNamedSlotOfItsOwn(t *testing.T) {
	type slot struct{ name string }
	own, theirs := &slot{"the host registry's own"}, &slot{"the importer's"}
	build := func(t *testing.T, inherit bool, parent *core.Registry) *core.Registry {
		t.Helper()
		h, l := testHost("slot")
		base := h.NewRegistry
		h.NewRegistry = func(p *core.Registry) (*core.Registry, error) {
			r, err := base(p)
			if err == nil {
				err = r.Capabilities.Set("slot", own)
			}
			return r, err
		}
		if _, err := (&Module{Name: "m", Body: `export "M" {v: 1}`, Inherit: inherit}).Build(h, parent); err != nil {
			t.Fatal(err)
		}
		return l.homes[0]
	}
	with := newParent(t)
	if err := with.Capabilities.Set("slot", theirs); err != nil {
		t.Fatal(err)
	}

	if v, ok, _ := build(t, false, with).Capabilities.Get("slot"); ok {
		t.Errorf("a home that does not inherit kept the slot: %v", v)
	}
	if v, ok, _ := build(t, true, newParent(t)).Capabilities.Get("slot"); ok {
		t.Errorf("a home whose importer has no such slot kept the host registry's own: %v", v)
	}
	if v, _, _ := build(t, true, with).Capabilities.Get("slot"); v != theirs {
		t.Errorf("an inheriting home holds %v, want the importer's", v)
	}
}

// The host brackets the load of a body: Loading is given the home before
// the body runs, and what it answers is called once the run is over —
// when the body fails too, so that what the bracket sets does not outlast
// a load. A host with no Loading loads the body as it is.
func TestBuildBracketsTheLoad(t *testing.T) {
	const marked = "the-load-is-on"
	h, l := testHost()
	var trace []string
	h.Loading = func(home *core.Registry) func() {
		if home != l.homes[len(l.homes)-1] {
			t.Error("Loading was not given the home")
		}
		trace = append(trace, "loading")
		_ = home.Capabilities.Set(marked, true)
		return func() {
			trace = append(trace, "done")
			_, _ = home.Capabilities.Delete(marked)
		}
	}
	// during reports, from inside the body's run, whether the bracket is
	// open.
	during := func(*core.Registry) []core.NativeFunc {
		return []core.NativeFunc{{
			Name: "bracket-open",
			Signatures: []core.Signature{{
				Returns: []*core.Type{core.TBoolean}, BarrierPos: -1,
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					_, open, _ := r.Capabilities.Get(marked)
					trace = append(trace, "body")
					return []core.Value{core.NewBoolean(open)}, nil
				}),
			}},
		}}
	}

	m := &Module{Name: "m", Body: `export "M" {open: (bracket-open)}`, Natives: during}
	p := newParent(t, native(m, h))
	if got := mustRun(t, p, `import "boru:m"  M.open`); got != "true" {
		t.Errorf("inside the body the bracket was open: %s, want true", got)
	}
	if !slices.Equal(trace, []string{"loading", "body", "done"}) {
		t.Errorf("the load ran as %v, want loading, body, done", trace)
	}
	if _, open, _ := l.homes[0].Capabilities.Get(marked); open {
		t.Error("the bracket outlasted the load")
	}

	trace = nil
	failing := &Module{Name: "f", Body: `bracket-open drop  raise "no"`, Natives: during}
	if _, err := failing.Build(h, newParent(t)); err == nil {
		t.Fatal("a failing body built a module")
	}
	if !slices.Equal(trace, []string{"loading", "body", "done"}) {
		t.Errorf("a failing load ran as %v, want loading, body, done", trace)
	}
}

// A module that inherits takes the importer's capability slots the host
// names, before the language is installed; one that does not, or a host
// that names none, takes none; a missing slot and an importer with no
// capability store give nothing.
func TestBuildInheritsTheNamedSlots(t *testing.T) {
	type slot struct{ name string }
	a, b, c := &slot{"a"}, &slot{"b"}, &slot{"c"}
	parent := func(t *testing.T) *core.Registry {
		r := newParent(t)
		for name, v := range map[string]any{"slot-a": a, "slot-b": b, "slot-c": c} {
			if err := r.Capabilities.Set(name, v); err != nil {
				t.Fatal(err)
			}
		}
		return r
	}
	held := func(home *core.Registry) []string {
		var names []string
		for _, name := range []string{"slot-a", "slot-b", "slot-c"} {
			if _, ok, _ := home.Capabilities.Get(name); ok {
				names = append(names, name)
			}
		}
		return names
	}
	body := `export "M" {v: 1}`

	h, l := testHost("slot-a", "slot-b", "slot-missing")
	p := parent(t)
	var atInit []string
	p.Modules.InitFunc = func(r *core.Registry) { atInit = held(r) }
	if _, err := (&Module{Name: "m", Body: body, Inherit: true}).Build(h, p); err != nil {
		t.Fatal(err)
	}
	if got := held(l.homes[0]); !slices.Equal(got, []string{"slot-a", "slot-b"}) {
		t.Errorf("inherited %v, want slot-a and slot-b", got)
	}
	if v, _, _ := l.homes[0].Capabilities.Get("slot-a"); v != a {
		t.Error("the slot is not the importer's own")
	}
	if !slices.Equal(atInit, []string{"slot-a", "slot-b"}) {
		t.Errorf("at the InitFunc the home held %v, want the inherited slots", atInit)
	}

	h, l = testHost("slot-a")
	if _, err := (&Module{Name: "m", Body: body}).Build(h, parent(t)); err != nil {
		t.Fatal(err)
	}
	if got := held(l.homes[0]); len(got) != 0 {
		t.Errorf("a module that does not inherit took %v", got)
	}

	h, l = testHost()
	h.Inherited = nil
	if _, err := (&Module{Name: "m", Body: body, Inherit: true}).Build(h, parent(t)); err != nil {
		t.Fatal(err)
	}
	if got := held(l.homes[0]); len(got) != 0 {
		t.Errorf("a host that names no slots gave %v", got)
	}

	h, l = testHost("slot-a")
	bare := parent(t)
	bare.Capabilities = nil
	if _, err := (&Module{Name: "m", Body: body, Inherit: true}).Build(h, bare); err != nil {
		t.Fatal(err)
	}
	if got := held(l.homes[0]); len(got) != 0 {
		t.Errorf("an importer with no capability store gave %v", got)
	}
}

// A covered module tags its home as the coverage source boru:<Name> and
// registers its body as that source's text on the importer; one that is
// not covered does neither.
func TestBuildCover(t *testing.T) {
	h, l := testHost()
	body := `export "M" {v: 1}`
	parent := newParent(t)
	if _, err := (&Module{Name: "cov", Body: body, Cover: true}).Build(h, parent); err != nil {
		t.Fatal(err)
	}
	if id := l.homes[0].CoverID(); id != "boru:cov" {
		t.Errorf("the home's coverage id is %q, want boru:cov", id)
	}
	if src, ok := parent.CoverSource("boru:cov"); !ok || src != body {
		t.Errorf("the importer's source for boru:cov is %q (%v), want the body", src, ok)
	}

	h, l = testHost()
	parent = newParent(t)
	if _, err := (&Module{Name: "plain", Body: body}).Build(h, parent); err != nil {
		t.Fatal(err)
	}
	if id := l.homes[0].CoverID(); id != "" {
		t.Errorf("an uncovered home's coverage id is %q", id)
	}
	if _, ok := parent.CoverSource("boru:plain"); ok {
		t.Error("an uncovered module registered its source")
	}
}

// A coverage run armed on the importer sees a covered module's rows, as
// its body runs and as its exported functions run, under boru:<Name>.
func TestBuildCoverageRunSeesTheBodysRows(t *testing.T) {
	h, _ := testHost()
	m := &Module{Name: "rows", Cover: true, Body: "def one 1\n" +
		"def two fn [[] [Integer] [one add 1]]\n" +
		"export \"R\" {two: two/v}\n"}
	parent := newParent(t, native(m, h))
	rows := map[int]bool{}
	disarm := parent.ArmCoverageHook(func(id string, row int) {
		if id == "boru:rows" {
			rows[row] = true
		}
	})
	defer disarm()
	if got := mustRun(t, parent, `import "boru:rows"  R.two`); got != "2" {
		t.Errorf("R.two = %s, want 2", got)
	}
	for _, row := range []int{1, 2, 3} {
		if !rows[row] {
			t.Errorf("row %d of the body was not seen (saw %v)", row, rows)
		}
	}
}

// A module's own words, written in Go, are on its home beside the
// language when its body runs; Natives is given the importer.
func TestBuildNatives(t *testing.T) {
	h, _ := testHost()
	var given *core.Registry
	m := &Module{
		Name: "nat",
		Body: `def twice fn [[] [Integer] [nat-answer mul 2]]  export "N" {twice: twice/v}`,
		Natives: func(parent *core.Registry) []core.NativeFunc {
			given = parent
			return []core.NativeFunc{{
				Name: "nat-answer",
				Signatures: []core.Signature{{
					Args: []*core.Type{},
					Impl: core.Go(func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
						return []core.Value{core.NewInteger(21)}, nil
					}),
					Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
				}},
			}}
		},
	}
	parent := newParent(t, native(m, h))
	if got := mustRun(t, parent, `import "boru:nat"  N.twice`); got != "42" {
		t.Errorf("N.twice = %s, want 42", got)
	}
	if given != parent {
		t.Error("Natives was not given the importer")
	}
}

// The home's export collects; a value that is not a concrete map is
// refused, naming the module's export.
func TestCollectRefusesANonConcreteMap(t *testing.T) {
	home, err := language()
	if err != nil {
		t.Fatal(err)
	}
	exports := map[string]*core.OrderedMap{}
	err = collect("m", home, exports, "X", core.NewTypeLiteral(core.TMap))
	if err == nil || err.Error() != "m/export: value must be a concrete map" {
		t.Errorf("collect of a type literal: %v", err)
	}
	if _, ok := exports["X"]; ok {
		t.Error("a refused namespace was recorded")
	}
}

// What an exported value names on the home: a function value homed
// there; for a word, a string or an atom, the type body or the value the
// home binds to that name (a function homed there); an unbound name, and
// anything else, as it is.
func TestResolve(t *testing.T) {
	home, err := language()
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(home, `
		def Count Integer
		def bump fn [[n:Integer] [Integer] [n add 1]]
		def seven 7
	`); err != nil {
		t.Fatal(err)
	}
	homed := func(v core.Value) bool {
		fd, ok := core.FnDefOf(v.Data())
		return ok && fd.Registry.SameHome(home)
	}

	// A function value without a home is homed on the home.
	if out := resolve(home, core.NewFunction(core.FnDefInfo{Name: "f"})); !homed(out) {
		t.Errorf("a function value resolved to %s, not homed", out.String())
	}

	// A function value homed elsewhere passes through.
	other, err := language()
	if err != nil {
		t.Fatal(err)
	}
	away := core.NewFunction(core.FnDefInfo{Name: "g", Registry: other})
	if out := resolve(home, away); homed(out) {
		t.Error("a function homed elsewhere was rehomed")
	}

	// A name bound to a function value: word, string and atom alike.
	for _, name := range []core.Value{core.NewWord("bump"), core.NewString("bump"), core.NewAtom("bump")} {
		if out := resolve(home, name); !homed(out) {
			t.Errorf("%s resolved to %s, not the homed function", name.String(), out.String())
		}
	}

	// A name bound to a plain value answers the value.
	if out := resolve(home, core.NewWord("seven")); out.String() != "7" {
		t.Errorf("seven resolved to %s", out.String())
	}

	// A name bound to a type answers its type body.
	if out := resolve(home, core.NewWord("Count")); !core.IsBareTypeNode(&out) {
		t.Errorf("Count resolved to %s, not a type body", out.String())
	}

	// A type whose body is a function value answers the function homed.
	def := home.Types.MintType("FnType", core.TIdeal)
	home.Defs.PushType("FnType", def, core.NewFunction(core.FnDefInfo{Name: "ft"}))
	if out := resolve(home, core.NewWord("FnType")); !homed(out) {
		t.Errorf("FnType resolved to %s, not the homed function", out.String())
	}

	// Unbound names and other values pass through.
	for _, v := range []core.Value{
		core.NewWord("nope-w"), core.NewString("nope-s"), core.NewAtom("nope-a"), core.NewInteger(5),
	} {
		if out := resolve(home, v); out.String() != v.String() {
			t.Errorf("%s resolved to %s, want it as it is", v.String(), out.String())
		}
	}
}

// The module is a pure.NativeModule as a host offers one, resolved by
// name like any other.
func TestModuleResolvesThroughANativeResolver(t *testing.T) {
	h, _ := testHost()
	m := &Module{Name: "via", Body: `export "Via" {v: 3}`}
	resolver := pure.NativeResolver(native(m, h))
	desc, err := resolver("via", newParent(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := desc.Exports["Via"]; !ok {
		t.Errorf("exports %v, want Via", desc.Exports)
	}
}
