package modules

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// scryRegistry is testRegistry offering m as boru:scry, and having
// imported it.
func scryRegistry(t *testing.T, m pure.NativeModule) *core.Registry {
	t.Helper()
	r := testRegistry(t)
	r.Modules.Resolver = pure.NativeResolver(m)
	if err := installExports(r, m); err != nil {
		t.Fatal(err)
	}
	return r
}

// scryCanon runs src on r and answers its result stack in canonical form;
// an error fails the test.
func scryCanon(t *testing.T, r *core.Registry, src string) string {
	t.Helper()
	out, err := runSrc(t, r, src)
	if err != nil {
		t.Fatalf("%s: %v", src, err)
	}
	return core.Canon(out)
}

// hostModules is a host's list of its native modules, out of order.
func hostModules() []string { return []string{"zeta", "alpha", "mid"} }

// Scry offers the six self-knowledge words that need nothing of the host,
// and documents those six; ScryWith offers the seventh, modules, and
// documents it too. Each is exported under its own name, in the census →
// per-word → value order Natives answers.
func TestScryExports(t *testing.T) {
	six := []string{"words", "defs", "sig", "body", "deps", "shape"}
	seven := []string{"words", "defs", "modules", "sig", "body", "deps", "shape"}
	for _, c := range []struct {
		name string
		m    pure.NativeModule
		want []string
	}{
		{"Scry()", Scry(), six},
		{"ScryWith(nil)", ScryWith(nil), six},
		{"ScryWith(names)", ScryWith(hostModules), seven},
	} {
		desc, err := c.m.Resolve(testRegistry(t))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := slices.Sorted(maps.Keys(desc.Exports)); !slices.Equal(got, []string{"Scry"}) {
			t.Fatalf("%s exports %v, want [Scry]", c.name, got)
		}
		if got := desc.Exports["Scry"].Keys(); !slices.Equal(got, c.want) {
			t.Errorf("%s exports %v, want %v", c.name, got, c.want)
		}
		if got, want := slices.Sorted(maps.Keys(c.m.Docs)), slices.Sorted(slices.Values(c.want)); !slices.Equal(got, want) {
			t.Errorf("%s documents %v, want %v", c.name, got, want)
		}
	}
}

// SelfKnowledge names each word Prefix-<word>, in the order of
// design/BORU-SCRY.0.md §4, with modules only when the host gives its
// list; each word's errors name Namespace.<word>.
func TestSelfKnowledgeNatives(t *testing.T) {
	names := func(sk SelfKnowledge) []string {
		var out []string
		for _, n := range sk.Natives() {
			out = append(out, n.Name)
		}
		return out
	}
	sk := SelfKnowledge{Prefix: "dbg", Namespace: "Dbg", Code: "dbg_error"}
	if got, want := names(sk), []string{"dbg-words", "dbg-defs", "dbg-sig", "dbg-body", "dbg-deps", "dbg-shape"}; !slices.Equal(got, want) {
		t.Errorf("without a module list: %v, want %v", got, want)
	}
	sk.ModuleNames = hostModules
	if got, want := names(sk), []string{"dbg-words", "dbg-defs", "dbg-modules", "dbg-sig", "dbg-body", "dbg-deps", "dbg-shape"}; !slices.Equal(got, want) {
		t.Errorf("with a module list: %v, want %v", got, want)
	}
	for _, n := range sk.Natives() {
		if got := sk.exportName(n.Name); "dbg-"+got != n.Name {
			t.Errorf("exportName(%s) = %s", n.Name, got)
		}
	}
	r := testRegistry(t)
	_, err := w4Handler(t, sk.Sig(), 0, r, core.NewString("no-such-word"))
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "dbg_error" || !strings.HasPrefix(be.Detail, `Dbg.sig: no such word "no-such-word"`) {
		t.Errorf("Dbg.sig of an unknown word: %v, want dbg_error naming Dbg.sig", err)
	}
}

// Scry.modules lists the host's modules, sorted, each as boru:<name>, and
// leaves the host's slice as it was: it sorts a copy. Without the host's
// list, the word SelfKnowledge makes lists none, and a module built from
// Natives has no such word.
func TestScryModules(t *testing.T) {
	list := hostModules()
	r := scryRegistry(t, ScryWith(func() []string { return list }))
	if got, want := scryCanon(t, r, `Scry.modules`), `['boru:alpha' 'boru:mid' 'boru:zeta']`; got != want {
		t.Errorf("Scry.modules = %s, want %s", got, want)
	}
	if !slices.Equal(list, hostModules()) {
		t.Errorf("Scry.modules sorted the host's slice: %v", list)
	}
	if got := scryCanon(t, scryRegistry(t, ScryWith(func() []string { return nil })), `Scry.modules`); got != `[]` {
		t.Errorf("Scry.modules of a host with no modules = %s, want []", got)
	}

	out, err := w4Handler(t, SelfKnowledge{Prefix: "scry", Namespace: "Scry"}.Modules(), 0, testRegistry(t))
	if err != nil || core.Canon(out) != `[]` {
		t.Errorf("the modules word without a list = %v (%v), want an empty list", out, err)
	}
}

// The census words answer what the calling program can see: its words,
// including a name it binds, and its bindings, sorted by name (here pure's
// words are bindings too).
func TestScryCensus(t *testing.T) {
	r := scryRegistry(t, Scry())
	bindSrc(t, r, "kb", `5`)
	bindSrc(t, r, "ka", `"x"`)
	if got := scryCanon(t, r, `(Scry.defs get "ka") (Scry.defs get "kb")`); got != `'x' 5` {
		t.Errorf("Scry.defs ka and kb = %s, want 'x' 5", got)
	}
	defs, err := runSrc(t, r, `Scry.defs`)
	if err != nil || len(defs) != 1 {
		t.Fatalf("Scry.defs = %v (%v)", defs, err)
	}
	m, err := core.AsMap(defs[0])
	if err != nil {
		t.Fatal(err)
	}
	if keys := m.Keys(); !slices.IsSorted(keys) || !slices.Contains(keys, "ka") {
		t.Errorf("Scry.defs keys %v, want them sorted, with ka", keys)
	}
	out, err := runSrc(t, r, `Scry.words`)
	if err != nil || len(out) != 1 {
		t.Fatalf("Scry.words = %v (%v)", out, err)
	}
	words, err := core.AsList(out[0])
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, w := range words.Elems() {
		s, _ := w.AsConcreteString()
		seen[s] = true
	}
	for _, w := range []string{"add", "kb", "Scry"} {
		if !seen[w] {
			t.Errorf("Scry.words has no %s", w)
		}
	}
}

// Scry.sig answers each signature's argument and result types; Scry.body
// a boru-defined word's quoted body, and the atom native for a Go word;
// both refuse a word the program cannot find, with scry_unknown_word.
func TestScryWordWords(t *testing.T) {
	r := scryRegistry(t, Scry())
	if got := scryCanon(t, r, `Scry.sig "size"`); got != `[{args:['Any'] returns:['Integer']}]` {
		t.Errorf("Scry.sig size = %s, want its one signature", got)
	}
	if got := scryCanon(t, r, `Scry.body "add"`); got != `native/q` {
		t.Errorf("Scry.body add = %s, want native/q", got)
	}
	f := fnOf(t, r, `[[x:Integer] [Integer] [x add 1]]`)
	core.InstallDef(r, "inc", f)
	out, err := runSrc(t, r, `Scry.body "inc"`)
	if err != nil || len(out) != 1 || !core.IsQuoted(&out[0]) || core.Canon(out) != "(quote [x add 1])" {
		t.Errorf("Scry.body inc = %s (%v), want the quoted body [x add 1]", core.Canon(out), err)
	}
	for _, src := range []string{`Scry.sig "no-such-word-xyz"`, `Scry.body "no-such-word-xyz"`} {
		_, err := runSrc(t, r, src)
		var be *core.BoruError
		if !errors.As(err, &be) || be.Code != "scry_unknown_word" {
			t.Errorf("%s: %v, want scry_unknown_word", src, err)
		}
	}
	for _, n := range []core.NativeFunc{SelfKnowledge{Prefix: "scry", Namespace: "Scry"}.Sig(), SelfKnowledge{Prefix: "scry", Namespace: "Scry"}.Body()} {
		if _, err := w4Handler(t, n, 0, r, core.NewTypeLiteral(core.TString)); err == nil {
			t.Errorf("%s of a String type literal: no error", n.Name)
		}
	}
}

// typeLeavesToList passes over a nil type.
func TestTypeLeavesToList(t *testing.T) {
	if got := typeLeavesToList([]*core.Type{nil, core.TInteger, nil, core.TString}).String(); got != "['Integer' 'String']" {
		t.Errorf("typeLeavesToList = %s, want ['Integer' 'String']", got)
	}
}

// Scry.deps answers the distinct words a body names, sorted, and refuses
// a body that is not a concrete list.
func TestScryDeps(t *testing.T) {
	r := scryRegistry(t, Scry())
	for src, want := range map[string]string{
		`Scry.deps [mul 1 add 2 mul]`:   `['add' 'mul']`,
		`Scry.deps [1 2 3]`:             `[]`,
		`Scry.deps [[sub 1] [neg sub]]`: `['neg' 'sub']`,
	} {
		if got := scryCanon(t, r, src); got != want {
			t.Errorf("%s = %s, want %s", src, got, want)
		}
	}
	if _, err := w4Handler(t, SelfKnowledge{Prefix: "scry", Namespace: "Scry"}.Deps(), 0, r, core.NewTypeLiteral(core.TList)); err == nil {
		t.Error("Scry.deps of a List type literal: no error")
	}
}

// depthBody is the word w inside levels lists: a body whose word is levels
// deep.
func depthBody(levels int) core.Value {
	v := core.NewList([]core.Value{core.NewWord("w")})
	for i := 1; i < levels; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// nestList is a list levels deep around 0.
func nestList(levels int) core.Value {
	v := core.NewInteger(0)
	for range levels {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// selfMap is a flex map that holds itself under "self".
func selfMap() core.Value {
	om := core.NewOrderedMap()
	self := core.NewFlexMap(om)
	om.Set("self", self)
	return self
}

// Scry.deps answers the names a body references, so a body nested past
// the bound, which the walk cannot read to its end, is refused: the names
// of the part it read are not the body's. One a level shallower is read
// whole.
func TestScryDepsDepth(t *testing.T) {
	r := testRegistry(t)
	n := SelfKnowledge{Prefix: "scry", Namespace: "Scry", Code: "scry_unknown_word"}.Deps()
	// The body's own tokens are at the walk's first level, so a body whose
	// word is MaxValueDepth lists deep is read to its end.
	out, err := w4Handler(t, n, 0, r, core.NewList([]core.Value{depthBody(core.MaxValueDepth)}))
	if err != nil || len(out) != 1 || out[0].String() != "['w']" {
		t.Fatalf("Scry.deps at the bound = %v, %v; want ['w']", out, err)
	}
	before := core.ValueDepthRefusals()
	out, err = w4Handler(t, n, 0, r, core.NewList([]core.Value{depthBody(core.MaxValueDepth + 1)}))
	if len(out) != 0 || !core.IsValueTooDeep(err) || core.ValueDepthRefusals() != before+1 {
		t.Fatalf("Scry.deps past the bound = %v, %v; want one depth refusal", out, err)
	}
}

// Scry.shape counts a value's nodes by kind and its depth; it classifies
// a literal subtype as its kind, and a type literal, which is not
// concrete, as a scalar it never opens.
func TestScryShape(t *testing.T) {
	r := scryRegistry(t, Scry())
	for src, want := range map[string]string{
		`Scry.shape [1 "a" [2] {k:"v"}]`: `{nodes:7 lists:2 maps:1 strings:2 scalars:2 max-depth:2}`,
		`Scry.shape 5`:                   `{nodes:1 lists:0 maps:0 strings:0 scalars:1 max-depth:0}`,
		`Scry.shape Map`:                 `{nodes:1 lists:0 maps:0 strings:0 scalars:1 max-depth:0}`,
		`Scry.shape List`:                `{nodes:1 lists:0 maps:0 strings:0 scalars:1 max-depth:0}`,
	} {
		if got := scryCanon(t, r, src); got != want {
			t.Errorf("%s = %s, want %s", src, got, want)
		}
	}
}

// The census of a value that ends at the bound is whole; one a level
// deeper, and one that holds itself, stop it, and Scry.shape refuses them.
func TestScryShapeDepth(t *testing.T) {
	var c shapeCensus
	c.walk(nestList(core.MaxValueDepth), 0)
	if c.w.Over() || c.maxDepth != core.MaxValueDepth {
		t.Fatalf("shape at the bound: over %v, max depth %d", c.w.Over(), c.maxDepth)
	}
	r := testRegistry(t)
	n := SelfKnowledge{Prefix: "scry", Namespace: "Scry"}.Shape()
	for name, v := range map[string]core.Value{
		"a list a level past the bound": nestList(core.MaxValueDepth + 1),
		"a map that holds itself":       selfMap(),
	} {
		var c shapeCensus
		c.walk(v, 0)
		if !c.w.Over() {
			t.Fatalf("%s: the census must stop", name)
		}
		before := core.ValueDepthRefusals()
		out, err := w4Handler(t, n, 0, r, v)
		if len(out) != 0 || !core.IsValueTooDeep(err) || core.ValueDepthRefusals() != before+1 {
			t.Errorf("Scry.shape of %s = %v, %v; want one depth refusal", name, out, err)
		}
	}
}
