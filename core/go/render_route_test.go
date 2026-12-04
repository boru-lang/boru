package core

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strings"
	"testing"
)

// A render or a comparison counts its depth only where it runs the kernel's
// own renderer or comparison: calling a Behavior's Format or Equal starts a
// count again, and a value that holds itself through such a call is walked
// with nothing counting (render.go). So every Behavior the kernel defines is
// NAMED in the two routes — formatRouteOf, equalRouteOf — by its exact type,
// or is a leaf for a stated reason.
//
// This holds the two lists to the package: a Behavior added to the kernel
// and named in neither fails here, as does a name that is no longer a
// Behavior.

// routeFormatLeaves are the kernel Behaviors whose Format renders no value
// inside the one it is given, and so is called as it is.
var routeFormatLeaves = map[string]string{
	"moduleTypeBehavior": "prints the descriptor's reference, `Module(name)`: no value of the module's is rendered",
}

// routeEqualLeaves are the kernel Behaviors whose Equal compares no value
// inside the two it is given.
var routeEqualLeaves = map[string]string{}

// routeDelegations are the interfaces a route names besides the kernel's
// Behaviors: a Behavior from outside the kernel that says its method is
// another Behavior's, followed to that one.
var routeDelegations = map[string]bool{"FormatDelegating": true, "EqualDelegating": true}

func TestKernelBehaviorsAreRouted(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read the package directory: %v", err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		files = append(files, file)
	}

	methods := map[string]map[string]bool{} // type → its own methods
	embeds := map[string][]string{}         // struct type → the types it embeds
	routed := map[string]map[string]bool{}  // route function → the types its switch names
	typeName := func(e ast.Expr) string {
		if star, ok := e.(*ast.StarExpr); ok {
			e = star.X
		}
		if id, ok := e.(*ast.Ident); ok {
			return id.Name
		}
		return ""
	}
	for _, file := range files {
		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv != nil && len(d.Recv.List) == 1 {
					recv := typeName(d.Recv.List[0].Type)
					if methods[recv] == nil {
						methods[recv] = map[string]bool{}
					}
					methods[recv][d.Name.Name] = true
					continue
				}
				if d.Name.Name != "formatRouteOf" && d.Name.Name != "equalRouteOf" {
					continue
				}
				names := map[string]bool{}
				ast.Inspect(d.Body, func(n ast.Node) bool {
					if cc, ok := n.(*ast.CaseClause); ok {
						for _, e := range cc.List {
							if name := typeName(e); name != "" {
								names[name] = true
							}
						}
					}
					return true
				})
				routed[d.Name.Name] = names
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					st, ok := ts.Type.(*ast.StructType)
					if !ok {
						continue
					}
					for _, f := range st.Fields.List {
						if len(f.Names) == 0 {
							embeds[ts.Name.Name] = append(embeds[ts.Name.Name], typeName(f.Type))
						}
					}
				}
			}
		}
	}

	// has reports whether a type has the method, its own or one promoted
	// from a type it embeds.
	var has func(typ, method string) bool
	has = func(typ, method string) bool {
		if methods[typ][method] {
			return true
		}
		for _, e := range embeds[typ] {
			if has(e, method) {
				return true
			}
		}
		return false
	}
	var behaviors []string
	seen := map[string]bool{}
	for typ := range methods {
		seen[typ] = true
	}
	for typ := range embeds {
		seen[typ] = true
	}
	for typ := range seen {
		if has(typ, "Match") && has(typ, "Format") && has(typ, "Equal") {
			behaviors = append(behaviors, typ)
		}
	}
	sort.Strings(behaviors)
	if len(behaviors) < 20 {
		t.Fatalf("found %d kernel Behaviors (%v): the scan is not reading the package", len(behaviors), behaviors)
	}

	check := func(route string, leaves map[string]string) {
		names := routed[route]
		if len(names) == 0 {
			t.Fatalf("%s: no type switch found", route)
		}
		isBehavior := map[string]bool{}
		for _, b := range behaviors {
			isBehavior[b] = true
			_, leaf := leaves[b]
			switch {
			case names[b] && leaf:
				t.Errorf("%s names %s, which is also listed as a leaf", route, b)
			case !names[b] && !leaf:
				t.Errorf("%s does not name the kernel Behavior %s: name it, or list it as a leaf with the reason its method walks no value", route, b)
			}
		}
		for name := range names {
			if !isBehavior[name] && !routeDelegations[name] {
				t.Errorf("%s names %s, which is not a kernel Behavior", route, name)
			}
		}
		for name, reason := range leaves {
			if !isBehavior[name] {
				t.Errorf("%s: the leaf %s is not a kernel Behavior", route, name)
			}
			if reason == "" {
				t.Errorf("%s: the leaf %s has no reason", route, name)
			}
		}
	}
	check("formatRouteOf", routeFormatLeaves)
	check("equalRouteOf", routeEqualLeaves)
}

// routeOutsider is a Behavior the kernel does not know: a host's.
type routeOutsider struct{ equal bool }

func (routeOutsider) Match(Value, *Type) bool     { return true }
func (routeOutsider) Format(Value) string         { return "<outsider>" }
func (o routeOutsider) Equal(_, _ Value) bool     { return o.equal }
func routeWrap(prev TypeBehavior) behaviorWrapper { return behaviorWrapper{prev: prev} }

// routeDelegator is a host's wrapper that says its Format and Equal are
// another Behavior's (FormatDelegating, EqualDelegating) — or, with nothing
// to name, its own.
type routeDelegator struct{ to TypeBehavior }

func (routeDelegator) Match(Value, *Type) bool           { return true }
func (routeDelegator) Format(Value) string               { return "<delegator>" }
func (routeDelegator) Equal(_, _ Value) bool             { return false }
func (d routeDelegator) DelegatesFormatTo() TypeBehavior { return d.to }
func (d routeDelegator) DelegatesEqualTo() TypeBehavior  { return d.to }

// The routes themselves: each kernel Behavior to its renderer and its
// comparison, a wrapper to what it wraps, and anything else — a host's
// Behavior — to a leaf, whose own method is what runs.
func TestFormatAndEqualRoutes(t *testing.T) {
	list := NewList([]Value{NewInteger(1)})
	node := NewTypeLiteral(TInteger)
	surface := NewSurfaceType(TAny, &SurfaceInfo{Name: "S", Required: NewOrderedMap(), Conform: map[string]bool{}})
	schema := NewTypeSchema(TAny, &TypeSchemaInfo{Name: "B"})

	formats := []struct {
		name string
		b    TypeBehavior
		v    Value
		want formatKind
	}{
		{"default", defaultBehavior{}, list, formatDefault},
		{"ideal root", idealRootBehavior{}, list, formatDefault},
		{"store", storeConvertBehavior{}, list, formatDefault},
		{"number", numberCompareBehavior{}, list, formatDefault},
		{"list", listFormatBehavior{}, list, formatList},
		{"map", mapFormatBehavior{}, list, formatMap},
		{"xml", xmlBehavior{}, list, formatXml},
		{"reach", reachConvertBehavior{}, list, formatReach},
		{"module", moduleTypeBehavior{}, list, formatLeaf},
		{"outsider", routeOutsider{}, list, formatLeaf},
		{"nil", nil, list, formatLeaf},

		// The three wrappers with a spelling of their own: a leaf where
		// their Format has one for the value, else what they wrap.
		{"type parameter, on its node", &genParamUnifier{behaviorWrapper: routeWrap(listFormatBehavior{})}, node, formatLeaf},
		{"type parameter, on a value", &genParamUnifier{behaviorWrapper: routeWrap(listFormatBehavior{})}, list, formatList},
		{"schema, on a schema", &schemaUnifier{behaviorWrapper: routeWrap(mapFormatBehavior{})}, schema, formatLeaf},
		{"schema, on a value", &schemaUnifier{behaviorWrapper: routeWrap(mapFormatBehavior{})}, list, formatMap},
		{"surface, on a surface", &surfaceUnifier{behaviorWrapper: routeWrap(xmlBehavior{})}, surface, formatLeaf},
		{"surface, on a value", &surfaceUnifier{behaviorWrapper: routeWrap(xmlBehavior{})}, list, formatXml},

		// The wrappers with none: always what they wrap — the default's
		// where they wrap nothing, a leaf where they wrap a host's.
		{"binding body", &BindingBodyUnifier{behaviorWrapper: routeWrap(mapFormatBehavior{})}, list, formatMap},
		{"dependent scalar", &DepScalarUnifier{behaviorWrapper: routeWrap(nil)}, list, formatDefault},
		{"disjunct", &DisjunctUnifier{behaviorWrapper: routeWrap(listFormatBehavior{})}, list, formatList},
		{"fn undef", &FnUndefUnifier{behaviorWrapper: routeWrap(routeOutsider{})}, list, formatLeaf},
		{"negation", &NegationUnifier{behaviorWrapper: routeWrap(xmlBehavior{})}, list, formatXml},
		{"predicate", &PredicateUnifier{behaviorWrapper: routeWrap(reachConvertBehavior{})}, list, formatReach},
		{"bare refine", &bareRefineUnifier{behaviorWrapper: routeWrap(&bareRefineUnifier{behaviorWrapper: routeWrap(mapFormatBehavior{})})}, list, formatMap},
	}
	for _, c := range formats {
		if got, _ := formatRouteOf(c.b, c.v); got != c.want {
			t.Errorf("formatRouteOf(%s) = %d, want %d", c.name, got, c.want)
		}
	}

	equals := []struct {
		name string
		b    TypeBehavior
		want equalKind
	}{
		{"default", defaultBehavior{}, equalDefault},
		{"module", moduleTypeBehavior{}, equalDefault},
		{"list", listFormatBehavior{}, equalDefault},
		{"map", mapFormatBehavior{}, equalDefault},
		{"reach", reachConvertBehavior{}, equalDefault},
		{"xml", xmlBehavior{}, equalXml},
		{"outsider", routeOutsider{}, equalLeaf},
		{"nil", nil, equalLeaf},
		{"type parameter", &genParamUnifier{behaviorWrapper: routeWrap(xmlBehavior{})}, equalXml},
		{"schema", &schemaUnifier{behaviorWrapper: routeWrap(nil)}, equalDefault},
		{"surface", &surfaceUnifier{behaviorWrapper: routeWrap(routeOutsider{})}, equalLeaf},
		{"bare refine", &bareRefineUnifier{behaviorWrapper: routeWrap(xmlBehavior{})}, equalXml},
	}
	for _, c := range equals {
		if got, _ := equalRouteOf(c.b); got != c.want {
			t.Errorf("equalRouteOf(%s) = %d, want %d", c.name, got, c.want)
		}
	}

	// A leaf's own method is what the walk calls.
	var w render
	if got := w.strBy(routeOutsider{}, list); got != "<outsider>" {
		t.Errorf("strBy(outsider) = %q, want its own Format", got)
	}
	var e eqWalk
	if !e.equalBy(routeOutsider{equal: true}, list, node) || e.equalBy(routeOutsider{equal: false}, list, list) {
		t.Error("equalBy(outsider) is not its own Equal")
	}
}

// A kernel Behavior's Format and Equal, called as a host calls them — from
// outside any walk — are the walk's own renderer and comparison, started at
// the value: the same text and the same answer, and a refusal past the
// limit instead of a walk with no end.
func TestKernelBehaviorMethodsStartAWalk(t *testing.T) {
	list := NewList([]Value{NewInteger(1), NewString("a")})
	m := NewOrderedMap()
	m.Set("k", NewInteger(1))
	mv := NewMap(m)
	reach := NewReach(ReachInfo{Receiver: []Value{NewWord("m")}, Segments: []ReachSeg{{KeyLit: NewString("a")}}})

	if got, want := (listFormatBehavior{}).Format(list), list.String(); got != want {
		t.Errorf("listFormatBehavior.Format = %q, want %q", got, want)
	}
	if got, want := (mapFormatBehavior{}).Format(mv), mv.String(); got != want {
		t.Errorf("mapFormatBehavior.Format = %q, want %q", got, want)
	}
	if got, want := (reachConvertBehavior{}).Format(reach), CanonValue(reach); got != want || !strings.HasPrefix(got, "m.") {
		t.Errorf("reachConvertBehavior.Format = %q, want the reach's canon %q", got, want)
	}
	if got := (listFormatBehavior{}).Format(depthSelfList()); got != ValueTooDeepText() {
		t.Errorf("listFormatBehavior.Format of a list that holds itself = %.60q", got)
	}
	if got := (mapFormatBehavior{}).Format(depthSelfMap()); got != ValueTooDeepText() {
		t.Errorf("mapFormatBehavior.Format of a map that holds itself = %.60q", got)
	}

	if !(listFormatBehavior{}).Equal(list, NewList([]Value{NewInteger(1), NewString("a")})) {
		t.Error("listFormatBehavior.Equal: equal lists differ")
	}
	if (listFormatBehavior{}).Equal(list, NewList([]Value{NewInteger(2)})) {
		t.Error("listFormatBehavior.Equal: different lists are equal")
	}
	if (listFormatBehavior{}).Equal(depthList(MaxValueDepth+1), depthList(MaxValueDepth+1)) {
		t.Error("listFormatBehavior.Equal: lists nested past the limit are equal")
	}
	m2 := NewOrderedMap()
	m2.Set("k", NewInteger(1))
	if !(mapFormatBehavior{}).Equal(mv, NewMap(m2)) {
		t.Error("mapFormatBehavior.Equal: equal maps differ")
	}
	m2.Set("k", NewInteger(2))
	if (mapFormatBehavior{}).Equal(mv, NewMap(m2)) {
		t.Error("mapFormatBehavior.Equal: different maps are equal")
	}
	if (mapFormatBehavior{}).Equal(depthMap(MaxValueDepth+1), depthMap(MaxValueDepth+1)) {
		t.Error("mapFormatBehavior.Equal: maps nested past the limit are equal")
	}
}

// A host's wrapper that delegates is followed to the Behavior it names —
// itself a kernel renderer or comparison, or a leaf — and the Behavior a
// leaf route calls is the one that renders or compares the value: under a
// kernel wrapper, the host's Behavior itself, not the wrapper whose method
// would call it with a count of its own.
func TestRoutesFollowDelegation(t *testing.T) {
	list := NewList([]Value{NewInteger(1)})
	outsider := routeOutsider{equal: true}

	formats := []struct {
		name     string
		b        TypeBehavior
		want     formatKind
		wantLeaf TypeBehavior
	}{
		{"delegator to a list", routeDelegator{to: listFormatBehavior{}}, formatList, listFormatBehavior{}},
		{"delegator to nothing", routeDelegator{}, formatLeaf, routeDelegator{}},
		{"delegator to a host's", routeDelegator{to: outsider}, formatLeaf, outsider},
		{"delegator to a delegator", routeDelegator{to: routeDelegator{to: mapFormatBehavior{}}}, formatMap, mapFormatBehavior{}},
		{"wrapper over a delegator", &bareRefineUnifier{behaviorWrapper: routeWrap(routeDelegator{to: xmlBehavior{}})}, formatXml, xmlBehavior{}},
		{"wrapper over a host's", &bareRefineUnifier{behaviorWrapper: routeWrap(outsider)}, formatLeaf, outsider},
		{"wrapper on its own node", &genParamUnifier{behaviorWrapper: routeWrap(outsider)}, formatLeaf, nil},
	}
	for _, c := range formats {
		v := list
		if c.wantLeaf == nil {
			v = NewTypeLiteral(TInteger)
			c.wantLeaf = c.b
		}
		kind, leaf := formatRouteOf(c.b, v)
		if kind != c.want || leaf != c.wantLeaf {
			t.Errorf("formatRouteOf(%s) = %d, %T; want %d, %T", c.name, kind, leaf, c.want, c.wantLeaf)
		}
	}

	equals := []struct {
		name     string
		b        TypeBehavior
		want     equalKind
		wantLeaf TypeBehavior
	}{
		{"delegator to a list", routeDelegator{to: listFormatBehavior{}}, equalDefault, listFormatBehavior{}},
		{"delegator to nothing", routeDelegator{}, equalLeaf, routeDelegator{}},
		{"delegator to xml", routeDelegator{to: xmlBehavior{}}, equalXml, xmlBehavior{}},
		{"wrapper over a host's", &bareRefineUnifier{behaviorWrapper: routeWrap(outsider)}, equalLeaf, outsider},
	}
	for _, c := range equals {
		kind, leaf := equalRouteOf(c.b)
		if kind != c.want || leaf != c.wantLeaf {
			t.Errorf("equalRouteOf(%s) = %d, %T; want %d, %T", c.name, kind, leaf, c.want, c.wantLeaf)
		}
	}

	// The leaf a route finds is the one called.
	var w render
	wrapped := &bareRefineUnifier{behaviorWrapper: routeWrap(routeOutsider{})}
	if got := w.strBy(wrapped, list); got != "<outsider>" {
		t.Errorf("strBy(wrapper over a host's) = %q, want the host's own Format", got)
	}
	var e eqWalk
	if !e.equalBy(&bareRefineUnifier{behaviorWrapper: routeWrap(outsider)}, list, list) {
		t.Error("equalBy(wrapper over a host's) is not the host's own Equal")
	}
}
