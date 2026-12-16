package pure

import (
	"fmt"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Coverage for the error/edge arms of the `unpack` destructuring word
// (unpack.go): bad selector/source types, the module-unpack string/atom
// guards, the record source branch, the check-mode lenient getter, and the
// per-name validation rejects.

// wantErrText fails t unless err is an error whose text contains sub.
func wantErrText(t *testing.T, err error, sub string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error containing %q, got nil", sub)
	}
	if !strings.Contains(err.Error(), sub) {
		t.Fatalf("error %q does not contain %q", err.Error(), sub)
	}
}

func TestUnpackExportMapArms(t *testing.T) {
	r := opsReg(t)

	// nil export map is a no-op (guard).
	unpackExportMap(r, nil)

	// Capitalised (type) and $-prefixed keys are skipped; only the plain
	// lowercase key binds.
	em := core.NewOrderedMap()
	em.Set("Foo", core.NewInteger(1)) // capitalised → skipped
	em.Set("$name", core.NewInteger(2))
	em.Set("bar", core.NewInteger(3)) // plain → bound
	unpackExportMap(r, em)

	if _, ok := r.Defs.Top("Foo"); ok {
		t.Fatalf("capitalised key Foo should not have been bound")
	}
	if v, ok := r.Defs.Top("bar"); !ok {
		t.Fatalf("plain key bar should have been bound")
	} else if got, _ := core.AsInteger(v); got != 3 {
		t.Fatalf("bar = %d, want 3", got)
	}
}

func TestUnpackModuleHandlerArms(t *testing.T) {
	r := opsReg(t)

	// unpack 'mod': non-concrete string arg rejected.
	_, err := unpackModuleHandler([]core.Value{core.NewTypeLiteral(core.TString)}, nil, nil, r)
	wantErrText(t, err, "module name must be a string")

	// unpack ExportName 'mod': first arg must be an atom.
	_, err = unpackModuleExportHandler([]core.Value{core.NewInteger(5), core.NewString("boru:x")}, nil, nil, r)
	wantErrText(t, err, "export name must be a word/atom")

	// unpack ExportName 'mod': second arg must be a concrete string.
	_, err = unpackModuleExportHandler([]core.Value{core.NewAtom("Foo"), core.NewTypeLiteral(core.TString)}, nil, nil, r)
	wantErrText(t, err, "module name must be a string")
}

func TestUnpackSourceArms(t *testing.T) {
	r := opsReg(t)

	// Record source: AsMap fails but IsRecordType is true → field getter.
	fields := core.NewOrderedMap()
	fields.Set("a", core.NewInteger(1))
	rec := core.NewRecordType(fields)
	get, keys, proven, err := unpackSource(rec, r)
	if err != nil {
		t.Fatalf("record source: %v", err)
	}
	if len(keys) != 1 || keys[0] != "a" {
		t.Fatalf("record keys = %v, want [a]", keys)
	}
	if v, ok := get("a"); !ok {
		t.Fatalf("record getter missing key a")
	} else if n, _ := core.AsInteger(v); n != 1 {
		t.Fatalf("record a = %d, want 1", n)
	}
	if !proven {
		t.Fatalf("record source getter should be proven (concrete)")
	}

	// Concrete non-map/non-record source is rejected.
	_, _, _, err = unpackSource(core.NewInteger(5), r)
	wantErrText(t, err, "source must be a map or record")

	// Non-concrete source out of check mode is rejected.
	_, _, _, err = unpackSource(core.NewTypeLiteral(core.TMap), r)
	wantErrText(t, err, "not a concrete map")
}

func TestUnpackSourceCheckModeLenient(t *testing.T) {
	r := opsReg(t)
	restore := r.Check.Begin()
	defer restore()

	// In check mode a non-concrete source yields an empty getter and no
	// error so static analysis can continue.
	get, keys, proven, err := unpackSource(core.NewTypeLiteral(core.TMap), r)
	if err != nil {
		t.Fatalf("check-mode source: unexpected error %v", err)
	}
	if keys != nil {
		t.Fatalf("check-mode source keys = %v, want nil", keys)
	}
	if _, ok := get("anything"); ok {
		t.Fatalf("check-mode empty getter should report missing")
	}
	if proven {
		t.Fatalf("check-mode stub getter must NOT be proven — its misses are not static evidence")
	}
}

func TestBindUnpackEntryRejects(t *testing.T) {
	r := opsReg(t)
	get := func(string) (core.Value, bool) { return core.NewInteger(1), true }

	// Invalid word name (leading digit) is rejected by ValidateWordName.
	err := bindUnpackEntry(r, "1bad", "1bad", get, true, core.SrcPos{})
	wantErrText(t, err, "must begin with")

	// Name clash with an existing (lowercase) type binding. A lowercase
	// type cannot arise through def/InstallType (which require a capital),
	// so force the DefTable state directly to exercise the guard.
	r.Defs.PushType("lc_type", core.TInteger, core.NewTypeLiteral(core.TInteger))
	err = bindUnpackEntry(r, "lc_type", "lc_type", get, true, core.SrcPos{})
	wantErrText(t, err, "name clash")
}

func TestUnpackAllRenameArms(t *testing.T) {
	r := opsReg(t)

	// unpack all <bad source>: unpackSource error propagates.
	_, err := unpackAllHandler([]core.Value{core.NewAtom("all"), core.NewInteger(5)}, nil, nil, r)
	wantErrText(t, err, "source must be a map or record")

	// unpack all {Foo:1}: binding a capitalised source key is rejected.
	_, err = unpackAllHandler([]core.Value{core.NewAtom("all"), mapOf("Foo", core.NewInteger(1))}, nil, nil, r)
	wantErrText(t, err, "capitalised")

	// unpack {a:x} <bad source>: unpackSource error propagates.
	rmap := mapOf("a", core.NewAtom("x"))
	_, err = unpackRenameHandler([]core.Value{rmap, core.NewInteger(5)}, nil, nil, r)
	wantErrText(t, err, "source must be a map or record")
}

func TestUnpackPositive(t *testing.T) {
	r := opsReg(t)
	if got := evalOn(t, r, "unpack [a] {a:1 b:2}\na"); got != "1" {
		t.Fatalf("unpack positive: a = %s, want 1", got)
	}
}

// A record source's keys are its fields, and its getter is proven: a
// miss in it is static evidence.
func TestUnpackSourceProvenRecord(t *testing.T) {
	r := mirrorReg(t)
	fields := core.NewOrderedMap()
	fields.Set("k", core.NewInteger(9))
	_, keys, proven, err := unpackSource(core.NewRecordType(fields), r)
	if err != nil || !proven || len(keys) != 1 || !strings.Contains(keys[0], "k") {
		t.Fatalf("record source: keys=%v proven=%v err=%v", keys, proven, err)
	}
}

// TestUnpackHandlerNoPanic feeds the handler type-literal args directly and
// asserts it returns an error rather than panicking (per the Panic Prevention
// rule). It mirrors lang's TestTypeLiteralNoPanicNative discipline for words
// that have no entry in a central table.
func TestUnpackHandlerNoPanic(t *testing.T) {
	r := opsReg(t)
	cases := [][2]core.Value{
		{core.NewTypeLiteral(core.TList), core.NewTypeLiteral(core.TMap)},               // both type literals
		{core.NewList([]core.Value{core.NewAtom("x")}), core.NewTypeLiteral(core.TMap)}, // type-literal map
		{core.NewTypeLiteral(core.TList), core.NewMap(core.NewOrderedMap())},            // type-literal names
	}
	handlers := map[string]func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error){
		"names":  unpackHandler,
		"all":    unpackAllHandler,
		"rename": unpackRenameHandler,
	}
	for name, h := range handlers {
		for i, c := range cases {
			func() {
				defer func() {
					if rec := recover(); rec != nil {
						t.Fatalf("%s case %d: handler panicked: %v", name, i, rec)
					}
				}()
				if _, err := h(c[:], nil, nil, r); err == nil {
					t.Errorf("%s case %d: expected an error, got nil", name, i)
				}
			}()
		}
	}
}

// The three selector forms over a literal source: the names bound, every
// key, or each key under a name of its own; a capitalised name is refused
// in each, and only the keyword all selects every key.
func TestUnpackForms(t *testing.T) {
	for src, want := range map[string]string{
		"unpack [a b] {a:1 b:2}  a add b":       "3",
		"unpack all {a:1 b:2}  a add b":         "3",
		"unpack {a: x b: y} {a:1 b:2}  x add y": "3",
		"unpack [X] {X:1}":                      "ERROR: capitalised",
		"unpack all {X:1}":                      "ERROR: capitalised",
		"unpack {a: X} {a:1}":                   "ERROR: capitalised",
		"unpack everything {a:1}":               "ERROR: got everything",
		"unpack [z] {a:1}":                      "ERROR: key z not found in source",
	} {
		got := evalOn(t, opsReg(t), src)
		if text, refused := strings.CutPrefix(want, "ERROR: "); refused {
			if !strings.HasPrefix(got, "ERROR: ") || !strings.Contains(got, text) {
				t.Errorf("%s = %s, want an error containing %q", src, got, text)
			}
		} else if got != want {
			t.Errorf("%s = %s, want %s", src, got, want)
		}
	}
}

// bindUnpackEntry refuses a name that is no word. A key the source does
// not hold is refused at run time; in check mode it binds an Any carrier
// instead — a gradual one when the source is not proven, and, when it is,
// a miss the pass flags at the top level.
func TestBindUnpackEntryMisses(t *testing.T) {
	missing := func(string) (core.Value, bool) { return core.Value{}, false }
	r := opsReg(t)
	wantErrText(t, bindUnpackEntry(r, "", "k", missing, true, core.SrcPos{}), "names must be words, atoms, or strings")
	wantErrText(t, bindUnpackEntry(r, "k", "k", missing, true, core.SrcPos{}), "key k not found in source")

	m := mirrorReg(t)
	if err := bindUnpackEntry(m, "u", "u", missing, false, core.SrcPos{}); err != nil {
		t.Fatalf("unproven miss in check mode: %v", err)
	}
	if v, ok := m.Defs.Top("u"); !ok || core.IsConcrete(&v) || !core.IsDynamic(&v) {
		t.Fatalf("unproven miss binds %v (bound %v), want a gradual carrier", v, ok)
	}
	if len(m.Check.Diagnostics) != 0 {
		t.Fatalf("an unproven miss is flagged: %+v", m.Check.Diagnostics)
	}
	if err := bindUnpackEntry(m, "p", "p", missing, true, core.SrcPos{Row: 3, Col: 4}); err != nil {
		t.Fatalf("proven miss in check mode: %v", err)
	}
	if v, ok := m.Defs.Top("p"); !ok || core.IsConcrete(&v) || core.IsDynamic(&v) {
		t.Fatalf("proven miss binds %v (bound %v), want a strict carrier", v, ok)
	}
	if d := m.Check.Diagnostics; len(d) != 1 || d[0].Code != "unpack_error" || d[0].Row != 3 || d[0].Col != 4 {
		t.Fatalf("diagnostics = %+v, want the proven miss at 3:4", d)
	}
}

// demoModules installs a module resolver on r that knows one module, demo,
// whose one export namespace, Demo, holds answer and a type name.
func demoModules(r *core.Registry) {
	r.Modules.Resolver = func(name string, _ *core.Registry) (core.ModuleDesc, error) {
		if name != "demo" {
			return core.ModuleDesc{}, fmt.Errorf("no module %s", name)
		}
		words := core.NewOrderedMap()
		words.Set("answer", core.NewInteger(42))
		words.Set("Answer", core.NewTypeLiteral(core.TInteger))
		return core.ModuleDesc{Exports: map[string]*core.OrderedMap{"Demo": words}}, nil
	}
}

// The module forms resolve through the resolver the host installs, by the
// name with or without its boru: prefix: the module's words, or one export
// namespace's, bound bare, its type names left out. An empty name, a module
// the resolver does not know, and an export the module does not have are
// refused.
func TestUnpackModuleForms(t *testing.T) {
	for src, want := range map[string]string{
		"unpack 'boru:demo'  answer":      "42",
		"unpack 'demo'  answer":           "42",
		"unpack Demo 'boru:demo'  answer": "42",
		"unpack 'boru:demo'  Answer":      "ERROR: undefined word: Answer",
		"unpack Nope 'boru:demo'":         `ERROR: export "Nope" not found in module "boru:demo"`,
		"unpack 'boru:other'":             "ERROR: unpack: no module other",
		"unpack 'boru:'":                  "ERROR: empty module name",
	} {
		r := opsReg(t)
		demoModules(r)
		got := evalOn(t, r, src)
		if text, refused := strings.CutPrefix(want, "ERROR: "); refused {
			if !strings.HasPrefix(got, "ERROR: ") || !strings.Contains(got, text) {
				t.Errorf("%s = %s, want an error containing %q", src, got, text)
			}
		} else if got != want {
			t.Errorf("%s = %s, want %s", src, got, want)
		}
	}
	r := opsReg(t)
	demoModules(r)
	desc, err := resolveModuleDescForUnpack(r, "boru:demo")
	if err != nil || desc.Ref != "boru:demo" || desc.Kind != "native" {
		t.Fatalf("resolved %+v, %v; want the boru:demo reference, native", desc, err)
	}
}

// A registry whose host installed no resolver has no module to unpack: the
// refusal names the module it could not reach.
func TestUnpackModuleNoResolver(t *testing.T) {
	got := evalOn(t, opsReg(t), "unpack 'boru:demo'")
	if want := "unpack: module resolver not configured (cannot unpack boru:demo)"; !strings.HasPrefix(got, "ERROR: ") || !strings.Contains(got, want) {
		t.Errorf("unpack 'boru:demo' = %s, want an error containing %q", got, want)
	}
}
