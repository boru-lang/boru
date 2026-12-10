package core

// The Go half of the core-level parity corpus (core/spec/*.tsv).
//
// core/ts/src/corespec.test.ts is the other half. The two runners share NO
// code — they read the same files and each implements the tiny expression
// notation independently, which is the point: a bug in one runner cannot
// hide a bug in the other engine, the way shared scaffolding would.
//
// This is a SPEC, not a differential. The `expected` column is written from
// the documented contract (REFERENCE.md, design/TYPES.10.md), so a row can
// legitimately fail on BOTH engines — which is exactly the class of defect
// the engine-level agreement corpus is structurally blind to
// (design/legacy/CORE-GO-TS-DEFECTS.0.ignore).

import (
	"bufio"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode"

	apd "github.com/cockroachdb/apd/v3"
)

const coreSpecDir = "../spec"

type coreSpecRow struct {
	file     string
	line     int
	expr     string
	expected string
	note     string
}

// coreSpecUnescape decodes a `strx` row's argument — `\\`, `\n`, `\t`,
// `\r` and `\uXXXX` — so a row can hold a character a TSV line cannot
// carry raw. Any other escape is a broken row.
func coreSpecUnescape(t *testing.T, s string) string {
	t.Helper()
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		if i+1 == len(s) {
			t.Fatalf("strx %q: a backslash ends the row", s)
		}
		i++
		switch s[i] {
		case '\\':
			b.WriteByte('\\')
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case 'u':
			if i+5 > len(s) {
				t.Fatalf("strx %q: \\u needs four hex digits", s)
			}
			n, err := strconv.ParseUint(s[i+1:i+5], 16, 32)
			if err != nil {
				t.Fatalf("strx %q: \\u needs four hex digits: %v", s, err)
			}
			b.WriteRune(rune(n))
			i += 4
		default:
			t.Fatalf("strx %q: unknown escape \\%c", s, s[i])
		}
	}
	return b.String()
}

// parseCoreSpec reads one TSV, skipping comments and blank lines.
func parseCoreSpec(t *testing.T, path string) []coreSpecRow {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()

	var rows []coreSpecRow
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			t.Fatalf("%s:%d: want at least 2 tab-separated columns, got %d", path, n, len(parts))
		}
		row := coreSpecRow{file: filepath.Base(path), line: n, expr: parts[0], expected: parts[1]}
		if len(parts) > 2 {
			row.note = parts[2]
		}
		rows = append(rows, row)
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return rows
}

// coreSpecTypeLit maps a builtin type name to its literal value. Kept
// deliberately short — the corpus only names types every engine must have.
func coreSpecTypeLit(name string) (Value, bool) {
	switch name {
	case "Integer":
		return NewTypeLiteral(TInteger), true
	case "String":
		return NewTypeLiteral(TString), true
	case "Boolean":
		return NewTypeLiteral(TBoolean), true
	case "List":
		return NewTypeLiteral(TList), true
	case "Map":
		return NewTypeLiteral(TMap), true
	case "Any":
		return NewTypeLiteral(TAny), true
	case "None":
		return NewTypeLiteral(TNone), true
	}
	return Value{}, false
}

// coreSpecFnType names a type a `fn(` parameter or return declares: the
// seven the notation spells as literals, and the two nodes between Any and
// Integer, so a row can declare a chain of three.
func coreSpecFnType(name string) (*Type, bool) {
	switch name {
	case "Number":
		return TNumber, true
	case "Scalar":
		return TScalar, true
	}
	if lit, ok := coreSpecTypeLit(name); ok {
		return TypeNodeOf(lit), true
	}
	return nil, false
}

// coreSpecToken builds one `run` token: a decimal is an Integer, '…' is a
// String, a known builtin type name is that type's literal, anything else is
// a Word.
// coreSpecFnScratch is the throwaway name fn( installs under before the
// caller's def clause rebinds the value under its own name.
const coreSpecFnScratch = "__corespec_fn"

// coreSpecFloatToken is the shape of a Float token in a `run` row: digits,
// a point, digits — `1.5`, `-0.25`.
var coreSpecFloatToken = regexp.MustCompile(`^-?[0-9]+\.[0-9]+$`)

func coreSpecToken(tok string) Value {
	if strings.HasPrefix(tok, "'") && strings.HasSuffix(tok, "'") && len(tok) >= 2 {
		return NewString(tok[1 : len(tok)-1])
	}
	if n, err := strconv.ParseInt(tok, 10, 64); err == nil {
		return NewInteger(n)
	}
	// A decimal with a point is a Float, as the parser reads one.
	if coreSpecFloatToken.MatchString(tok) {
		f, _ := strconv.ParseFloat(tok, 64)
		return NewFloat(f)
	}
	if tl, ok := coreSpecTypeLit(tok); ok {
		return tl
	}
	switch tok {
	case "(":
		return NewOpenParen()
	case ")":
		return NewCloseParen()
	case ";":
		// The END marker. `end` is its word spelling and `;` its synonym
		// (REFERENCE.md:415); the corpus uses the punctuation so a row can
		// still name a WORD called end.
		return NewEnd()
	case "/v", "/q":
		// A DISPATCH-MODIFIER MARKER (`Word/__DM`) on its own: what the
		// parser leaves after a GROUP written with the suffix — `(f)/v`,
		// `m.f/v` — where a word carries its modifier itself. It says the
		// value before it is the reference, not a call.
		return NewDispatchMod(DispatchModInfo{Val: tok == "/v", Quote: tok == "/q"})
	}
	// `name/q` is the ATOM `name`, as the parser reads the suffix (it hands
	// over the atom, not a word that makes one). A token with a colon —
	// `n:Atom/q`, the word a tokenizer without pairs hands a function's
	// specification — stays the word it is.
	if name, ok := strings.CutSuffix(tok, "/q"); ok && name != "" && !strings.Contains(tok, ":") {
		return NewAtom(name)
	}
	// A word with call-site modifiers, as the parser would hand it over, in
	// their one written order: `name/` then an optional forced arity N, at
	// most one of `s` (stack only) or `f` (forward only), `u` (the bound
	// function with its argument order reversed) and `v` (the bound VALUE,
	// never a call). A slash whose suffix is not a modifier
	// (`Scalar/String`) leaves the token a plain word.
	if i := strings.LastIndexByte(tok, '/'); i > 0 && i < len(tok)-1 {
		if w, ok := coreSpecModifiers(tok[:i], tok[i+1:]); ok {
			return NewValueRaw(TWord, w)
		}
	}
	return NewWord(tok)
}

// coreSpecModifiers reads a modifier suffix — digits, then `s` or `f`,
// then `u`, then `v`, each optional but at least one present — into the
// word it modifies.
func coreSpecModifiers(name, mods string) (WordInfo, bool) {
	w := WordInfo{Name: name, ArgCount: -1}
	digits := 0
	for digits < len(mods) && mods[digits] >= '0' && mods[digits] <= '9' {
		digits++
	}
	if digits > 0 {
		n, err := strconv.ParseInt(mods[:digits], 10, 64)
		if err != nil {
			return WordInfo{}, false
		}
		w.ArgCount = n
	}
	rest := mods[digits:]
	if strings.HasPrefix(rest, "s") {
		w.ForceStack, rest = true, rest[1:]
	} else if strings.HasPrefix(rest, "f") {
		w.ForceForward, rest = true, rest[1:]
	}
	if strings.HasPrefix(rest, "u") {
		w.ForceUsurp, rest = true, rest[1:]
	}
	if strings.HasPrefix(rest, "v") {
		w.ForceVal, rest = true, rest[1:]
	}
	return w, rest == ""
}

// coreSpecMacro is macq's handler: the macro function lang's macroHandler
// builds, from `[[params] [body]]`.
func coreSpecMacro(specV Value, reg *Registry) ([]Value, error) {
	bad := func(detail string) ([]Value, error) {
		return nil, &BoruError{Code: "macro_error", Detail: "macq: " + detail}
	}
	spec, err := AsList(specV)
	if err != nil {
		return nil, coreSpecNotAList("macq", specV)
	}
	elems := spec.Slice()
	if len(elems) != 2 {
		return bad("expected [[params] [body]]")
	}
	if !elems[0].Parent().Equal(TList) || !IsConcrete(&elems[0]) {
		return bad("params must be a list of names")
	}
	pl, _ := AsList(elems[0])
	params := make([]FnParam, 0, pl.Len())
	form := map[int]bool{}
	for i := 0; i < pl.Len(); i++ {
		el := pl.Get(i)
		if !IsWord(&el) {
			return bad("each param must be a bare name")
		}
		w, _ := AsWord(&el)
		params = append(params, FnParam{Name: w.Name, Type: TAny})
		form[i] = true
	}
	if len(params) == 0 {
		return bad("needs at least one parameter")
	}
	body := []Value{elems[1]}
	if elems[1].Parent().Equal(TList) && IsConcrete(&elems[1]) {
		bl, _ := AsList(elems[1])
		body = bl.Slice()
	}
	sig := Signature{
		Params:        params,
		Returns:       []*Type{TAny},
		Impl:          Boru(body),
		BarrierPos:    len(params),
		FormArgs:      form,
		NoEvalArgs:    form,
		NoEvalMapArgs: form,
	}
	// (re)constructing a macro forgets the memoized expansions, as
	// the definer does
	reg.MacroCacheClear()
	return []Value{NewFunction(FnDefInfo{
		Signatures: []Signature{sig},
		Macro:      true,
		Captured:   capturesOf(reg, &sig),
		Registry:   reg,
	})}, nil
}

// coreSpecNotAList is a fixture's refusal of a List-typed argument with no
// elements to read: a TYPED list that retains none (`[: Integer ]`) is
// list-shaped to dispatch — it fills a List slot — and is a type, not a
// sequence, to the handler. A coded error, so the corpus can pin it: a raw
// Go error would surface as no boru error at all.
func coreSpecNotAList(word string, v Value) error {
	return &BoruError{Code: "fixture_not_a_list", Detail: word + ": no elements to read in " + CanonValue(v)}
}

// coreSpecEach is eachq's driver: an iteration per element, the element as
// the region's inert input, every residual value kept.
type coreSpecEach struct {
	elems []Value
	body  Value
	out   []Value
}

func (d *coreSpecEach) Next(it int) ([]Value, Value, bool, error) {
	if it >= len(d.elems) {
		return nil, Value{}, false, nil
	}
	return []Value{d.elems[it]}, d.body, true, nil
}

func (d *coreSpecEach) Collect(_ int, residual []Value) error {
	// The residual is valid only for the call: keep copies.
	d.out = append(d.out, residual...)
	return nil
}

func (d *coreSpecEach) Finish() ([]Value, error) { return []Value{NewList(d.out)}, nil }
func (d *coreSpecEach) Describe() string         { return "eachq" }

// A body's error is reported as the body's: the corpus reads error CODES.
func (d *coreSpecEach) WrapError(_ int, err error) error { return err }

// coreSpecFor builds a counted loop's first round — the index bound, then
// `mark body… move` — as basic's RunForLoop does: an empty range runs
// nothing, a zero step is refused, and the move's Loop counts from there.
func coreSpecFor(r *Registry, word string, start, end, step int64, body Value) ([]Value, error) {
	bl, err := AsList(body)
	if err != nil {
		return nil, coreSpecNotAList(word, body)
	}
	if step == 0 {
		return nil, &BoruError{Code: "fixture_zero_step", Detail: word + ": the step cannot be zero"}
	}
	if (step > 0 && start >= end) || (step < 0 && start <= end) {
		return nil, nil
	}
	InstallDef(r, "i", NewInteger(start))
	lp := &Loop{
		Registry: r, Word: word, Iter: 1, Count: -1,
		IterName: "i", Current: start, End: end, Step: step,
		Body: bl.Slice(), IterDepth: r.Defs.Depth("i"),
	}
	id := NextMarkID()
	toks := append([]Value{NewMark(id)}, lp.Body...)
	return append(toks, NewMoveCont(id, word+" loop", lp)), nil
}

func coreSpecFields(s string) []string {
	var out []string
	for _, f := range strings.Split(s, " ") {
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// coreSpecAssemble folds the flat token list into VALUES, building the
// bracket forms the corpus README describes: `[ … ]` an eval list, `[q … ]`
// a quoted one, `{ k: v … }` a map. So a row can hand the step loop the
// containers a parser would have built, without a parser.
//
// Deliberately NOT shared with core/ts/src/corespec.test.ts's copy: shared
// scaffolding hides the same bug from both engines, which is the whole
// reason this corpus has two runners.
func coreSpecAssemble(t *testing.T, r *Registry, toks []string) []Value {
	t.Helper()
	var out []Value
	pos := 0
	for pos < len(toks) {
		var v Value
		v, pos = coreSpecItem(t, r, toks, pos)
		out = append(out, v)
	}
	return out
}

// coreSpecItem reads ONE item starting at pos, returning it and the index
// just past it. Recursive because the bracket forms nest.
func coreSpecItem(t *testing.T, r *Registry, toks []string, pos int) (Value, int) {
	t.Helper()
	switch toks[pos] {
	case "[", "[q":
		open := toks[pos]
		pos++
		elems := []Value{}
		for pos < len(toks) && toks[pos] != "]" {
			var v Value
			v, pos = coreSpecItem(t, r, toks, pos)
			elems = append(elems, v)
		}
		if pos >= len(toks) {
			t.Fatalf("unclosed %s in %s", open, strings.Join(toks, " "))
		}
		pos++ // the "]"
		if open == "[" {
			return NewEvalList(elems), pos
		}
		return NewList(elems), pos
	case "fn(":
		// fn( NAME PTYPE … RTYPE [ body ] ) — the parameters in signature
		// order, one return, a boru body. INSTALLED through
		// InstallFnDef, never assembled by hand — only installation builds
		// each Signature's body-splicing Handler (buildFnBodyHandler), and
		// the engine calls that handler unconditionally, so a hand-built
		// FnDefInfo panics into internal_error.
		pos++
		head := pos
		for pos < len(toks) && toks[pos] != "[" && toks[pos] != "[q" {
			pos++
		}
		spec := toks[head:pos]
		// `fn( RTYPE [ body ] )` — the return alone — is a function of NO
		// parameters.
		if len(spec)%2 == 0 {
			t.Fatalf("fn( wants NAME PTYPE … RTYPE before its body, got %q", spec)
		}
		// The NAMED type itself, as core/ts's runner declares it. A type
		// literal IS its lattice node, so Parent() here would be the node's
		// PARENT — Number for Integer, and nil for Any, which no slot
		// matches (found by spec/tools/diff-fuzz.py).
		params := make([]FnParam, 0, len(spec)/2)
		for i := 0; i+1 < len(spec); i += 2 {
			pt, ok := coreSpecFnType(spec[i+1])
			if !ok {
				t.Fatalf("fn( %s: %q is not a corpus-known type name", spec[i], spec[i+1])
			}
			// `_` declares an UNNAMED parameter: its argument is not bound,
			// it is spliced at the head of the call frame as stack data
			name := spec[i]
			if name == "_" {
				name = ""
			}
			params = append(params, FnParam{Name: name, Type: pt})
		}
		rtype, ok := coreSpecFnType(spec[len(spec)-1])
		if !ok {
			t.Fatalf("fn( return: %q is not a corpus-known type name", spec[len(spec)-1])
		}
		var body Value
		body, pos = coreSpecItem(t, r, toks, pos)
		if pos >= len(toks) || toks[pos] != ")" {
			t.Fatalf("unclosed fn( in %s", strings.Join(toks, " "))
		}
		pos++
		bl, err := AsList(body)
		if err != nil {
			t.Fatalf("fn( body must be a list: %v", err)
		}
		// InstallFnDef pushes the binding itself, under a scratch name the
		// caller's `def` clause then rebinds; the VALUE is what the clause
		// wants, so read it back off the def stack.
		InstallFnDef(r, coreSpecFnScratch, FnDefInfo{Signatures: []Signature{{
			Params:     params,
			Returns:    []*Type{rtype},
			Impl:       Boru(bl.Slice()),
			BarrierPos: len(params),
		}}})
		fnVal, _ := r.Defs.Top(coreSpecFnScratch)
		return fnVal, pos
	case "d(":
		// `d( … )` — a DISJUNCT of the listed items. The corpus could
		// name seven builtin type literals and nothing else, so the
		// whole type-CONSTRUCTOR surface — the part of unification that
		// actually differs between the ports — had no expression. Three
		// forms open it: this one, and the two typed containers below.
		pos++
		alts := []Value{}
		for pos < len(toks) && toks[pos] != ")" {
			var v Value
			v, pos = coreSpecItem(t, r, toks, pos)
			alts = append(alts, v)
		}
		if pos >= len(toks) {
			t.Fatalf("unclosed d( in %s", strings.Join(toks, " "))
		}
		pos++
		return NewDisjunct(alts), pos
	case "[:":
		// `[: T e1 e2 … ]` — a typed list: the child constraint, then any
		// retained elements. `[: T ]` alone is the bare carrier.
		pos++
		var child Value
		child, pos = coreSpecItem(t, r, toks, pos)
		elems := []Value{}
		for pos < len(toks) && toks[pos] != "]" {
			var v Value
			v, pos = coreSpecItem(t, r, toks, pos)
			elems = append(elems, v)
		}
		if pos >= len(toks) {
			t.Fatalf("unclosed [: in %s", strings.Join(toks, " "))
		}
		pos++
		if len(elems) == 0 {
			return NewTypedList(child), pos
		}
		return NewTypedListWithElements(child, elems), pos
	case "{:":
		// `{: T k: v … }` — a typed map: the child constraint, then any
		// retained entries.
		pos++
		var child Value
		child, pos = coreSpecItem(t, r, toks, pos)
		entries := []ChildEntry{}
		for pos < len(toks) && toks[pos] != "}" {
			key := toks[pos]
			if !strings.HasSuffix(key, ":") {
				t.Fatalf("typed-map key %q must end with ':'", key)
			}
			pos++
			var v Value
			v, pos = coreSpecItem(t, r, toks, pos)
			entries = append(entries, ChildEntry{Key: strings.TrimSuffix(key, ":"), Value: v})
		}
		if pos >= len(toks) {
			t.Fatalf("unclosed {: in %s", strings.Join(toks, " "))
		}
		pos++
		if len(entries) == 0 {
			return NewTypedMap(child), pos
		}
		return NewTypedMapWithEntries(child, entries), pos
	case "p(":
		pos++
		items := []Value{}
		for pos < len(toks) && toks[pos] != ")" {
			var v Value
			v, pos = coreSpecItem(t, r, toks, pos)
			items = append(items, v)
		}
		if pos >= len(toks) {
			t.Fatalf("unclosed p( in %s", strings.Join(toks, " "))
		}
		pos++ // the ")"
		return NewParenExpr(items), pos
	case "r(", "rq(":
		return coreSpecReach(t, r, toks, pos)
	case "g(":
		return coreSpecSugar(t, r, toks, pos)
	case "i(":
		return coreSpecInterp(t, r, toks, pos)
	case "x(":
		tmpl, holes, next := coreSpecXml(t, r, toks, pos)
		if holes {
			return NewXmlInterp(tmpl), next
		}
		return coreSpecXmlConst(tmpl), next
	case "s(":
		// `s( item )` — a SPLICE MARKER (`__SP`) wrapping one item: stepped
		// with nothing waiting for it, it is replaced by its payload — a
		// plain list's elements, any other value itself.
		pos++
		var payload Value
		payload, pos = coreSpecItem(t, r, toks, pos)
		if pos >= len(toks) || toks[pos] != ")" {
			t.Fatalf("s( wants one item and a closing ) in %s", strings.Join(toks, " "))
		}
		pos++
		return NewSplice(payload), pos
	case "{", "{q":
		open := toks[pos]
		pos++
		m := NewOrderedMap()
		for pos < len(toks) && toks[pos] != "}" {
			key := toks[pos]
			if !strings.HasSuffix(key, ":") {
				t.Fatalf("map key %q must end with ':'", key)
			}
			pos++
			if pos >= len(toks) {
				t.Fatalf("map key %s has no value", key)
			}
			var v Value
			v, pos = coreSpecItem(t, r, toks, pos)
			m.Set(strings.TrimSuffix(key, ":"), v)
		}
		if pos >= len(toks) {
			t.Fatalf("unclosed { in %s", strings.Join(toks, " "))
		}
		pos++ // the "}"
		if open == "{" {
			return NewEvalMap(m), pos
		}
		return NewMap(m), pos
	}
	// `name: ITEM`, outside a map, is an IMPLICIT PAIR: the one-key map the
	// parser makes of `name:Type` written in a list (NewImplicitMap). It is
	// the kernel's own form of a named parameter — the word `name:Type` is
	// the spelling a tokenizer without pairs hands the reader — and the
	// only one whose type may be more than a name: a typed container, a map
	// shape, an expression that is run.
	// (a `name:` with nothing after it but a closing bracket is the word it
	// was before)
	if tok := toks[pos]; len(tok) > 1 && strings.HasSuffix(tok, ":") && pos+1 < len(toks) &&
		toks[pos+1] != "]" && toks[pos+1] != "}" && toks[pos+1] != ")" {
		v, next := coreSpecItem(t, r, toks, pos+1)
		m := NewOrderedMap()
		m.Set(strings.TrimSuffix(tok, ":"), v)
		return NewImplicitMap(m), next
	}
	return coreSpecToken(toks[pos]), pos + 1
}

// coreSpecReach reads `r( RECEIVER… . key !. key … )` — a REACH (`Ideal/Reach`), the
// dot-access node the parser makes of `m.a!.b`: the receiver's
// tokens, then one segment per `.` (lenient) or `!.` (strict), each
// followed by ONE item — its key as written, or a `p( … )` whose
// tokens are a COMPUTED key, run when the reach is. `r(` is the
// parser's reach, which evaluates where it is stepped; `rq(` the
// inert one a constructor builds — a lens, data until applied.
func coreSpecReach(t *testing.T, r *Registry, toks []string, pos int) (Value, int) {
	t.Helper()
	open := toks[pos]
	pos++
	info := ReachInfo{Eval: open == "r("}
	for pos < len(toks) && toks[pos] != ")" && toks[pos] != "." && toks[pos] != "!." {
		var v Value
		v, pos = coreSpecItem(t, r, toks, pos)
		info.Receiver = append(info.Receiver, v)
	}
	for pos < len(toks) && (toks[pos] == "." || toks[pos] == "!.") {
		seg := ReachSeg{Getr: toks[pos] == "!."}
		pos++
		if pos >= len(toks) || toks[pos] == ")" {
			t.Fatalf("%s segment has no key in %s", open, strings.Join(toks, " "))
		}
		var key Value
		key, pos = coreSpecItem(t, r, toks, pos)
		if IsParenExpr(&key) {
			seg.Computed = true
			seg.KeyExpr, _ = AsParenExpr(&key)
		} else {
			seg.KeyLit = key
		}
		info.Segments = append(info.Segments, seg)
	}
	if pos >= len(toks) || toks[pos] != ")" {
		t.Fatalf("unclosed %s in %s", open, strings.Join(toks, " "))
	}
	pos++ // the ")"
	return NewReach(info), pos
}

// coreSpecInterp reads `i( PART… )` — an INTERPOLATED STRING (`Word/__IS`),
// the template the parser makes of a backtick string: its parts in order,
// each a string — literal text — or a `p( … )`, a HOLE whose tokens are run
// when the template is, and whose results are written into the string.
func coreSpecInterp(t *testing.T, r *Registry, toks []string, pos int) (Value, int) {
	t.Helper()
	pos++
	parts := []InterpPart{}
	for pos < len(toks) && toks[pos] != ")" {
		var v Value
		v, pos = coreSpecItem(t, r, toks, pos)
		switch {
		case IsParenExpr(&v):
			expr, _ := AsParenExpr(&v)
			if expr == nil {
				expr = []Value{}
			}
			parts = append(parts, InterpPart{Expr: expr})
		case IsConcrete(&v) && v.Is(TString):
			lit, _ := AsString(v)
			parts = append(parts, InterpPart{Lit: lit})
		default:
			t.Fatalf("i( takes strings and p( … ) holes in %s", strings.Join(toks, " "))
		}
	}
	if pos >= len(toks) {
		t.Fatalf("unclosed i( in %s", strings.Join(toks, " "))
	}
	pos++ // the ")"
	return NewInterpString(parts), pos
}

// coreSpecXml reads `x( TAG name: ITEM … CHILD … )` — an XML LITERAL, as the
// parser makes one of `<tag name="v">…</tag>`. After the tag come the
// attributes, each `name:` and one item — a string, or an `i( … )` whose
// parts are the attribute's literal text and holes — and then the
// children: a string is literal text, an `x( … )` a child element, a
// `p( … )` a HOLE. It answers the template and whether anything in it is
// a hole: the parser hands the engine a skeleton (`Word/__XI`) only for a
// literal that interpolates, and a constant element (`Node/Xml`) for one
// that does not.
func coreSpecXml(t *testing.T, r *Registry, toks []string, pos int) (XmlTmpl, bool, int) {
	t.Helper()
	pos++
	if pos >= len(toks) || toks[pos] == ")" {
		t.Fatalf("x( wants a tag in %s", strings.Join(toks, " "))
	}
	tmpl := XmlTmpl{Tag: toks[pos]}
	holes := false
	pos++
	for pos < len(toks) && toks[pos] != ")" {
		tok := toks[pos]
		switch {
		case strings.HasSuffix(tok, ":") && len(tok) > 1:
			var v Value
			v, pos = coreSpecItem(t, r, toks, pos+1)
			parts, partHoles := coreSpecXmlAttr(t, v, toks)
			holes = holes || partHoles
			tmpl.Attr = append(tmpl.Attr, XmlAttrTmpl{Name: tok[:len(tok)-1], Parts: parts})
		case tok == "x(":
			child, childHoles, next := coreSpecXml(t, r, toks, pos)
			holes = holes || childHoles
			tmpl.Cren = append(tmpl.Cren, XmlCren{Kind: XmlCrenChild, Child: &child})
			pos = next
		default:
			var v Value
			v, pos = coreSpecItem(t, r, toks, pos)
			switch {
			case IsParenExpr(&v):
				expr, _ := AsParenExpr(&v)
				if expr == nil {
					expr = []Value{}
				}
				holes = true
				tmpl.Cren = append(tmpl.Cren, XmlCren{Kind: XmlCrenExpr, Expr: expr})
			case IsConcrete(&v) && v.Is(TString):
				lit, _ := AsString(v)
				tmpl.Cren = append(tmpl.Cren, XmlCren{Kind: XmlCrenLit, Lit: lit})
			default:
				t.Fatalf("x( takes attributes, strings, x( … ) children and p( … ) holes in %s", strings.Join(toks, " "))
			}
		}
	}
	if pos >= len(toks) {
		t.Fatalf("unclosed x( in %s", strings.Join(toks, " "))
	}
	return tmpl, holes, pos + 1
}

// coreSpecXmlAttr reads one attribute's value: a string is its literal
// text, an interpolated string its parts.
func coreSpecXmlAttr(t *testing.T, v Value, toks []string) ([]InterpPart, bool) {
	t.Helper()
	if IsInterpString(&v) {
		parts, _ := AsInterpString(v)
		holes := false
		for _, p := range parts {
			holes = holes || p.Expr != nil
		}
		return parts, holes
	}
	if IsConcrete(&v) && v.Is(TString) {
		lit, _ := AsString(v)
		return []InterpPart{{Lit: lit}}, false
	}
	t.Fatalf("an x( attribute takes a string or an i( … ) in %s", strings.Join(toks, " "))
	return nil, false
}

// coreSpecXmlConst builds the constant element of a template with no
// hole: each attribute its text, each child its text or its element.
func coreSpecXmlConst(tmpl XmlTmpl) Value {
	attr := NewOrderedMap()
	for _, a := range tmpl.Attr {
		var b strings.Builder
		for _, p := range a.Parts {
			b.WriteString(p.Lit)
		}
		attr.Set(a.Name, NewString(b.String()))
	}
	// (adjacent text is one text node and empty text none, as the engine
	// builds an element from a template)
	var cren []Value
	text := ""
	flush := func() {
		if text != "" {
			cren = append(cren, NewString(text))
			text = ""
		}
	}
	for _, c := range tmpl.Cren {
		if c.Kind == XmlCrenChild {
			flush()
			cren = append(cren, coreSpecXmlConst(*c.Child))
			continue
		}
		text += c.Lit
	}
	flush()
	return NewXmlElement(tmpl.Tag, attr, cren)
}

// coreSpecSugar reads `g( KIND item… )` — a SUGAR MARKER (`Word/__SG`), the structural
// token the parser leaves for syntax that has no word of its own:
// stepped, it is replaced by the word the registry binds to its
// role. What follows the kind is the marker's payload, as the
// parser fills it: `force-arity N`; `mini NAME 'src'`; `type-bound
// item…`; `angle NAME HEAD item…`, where HEAD is the head form's
// parameter list, or a string — the reason there is none.
func coreSpecSugar(t *testing.T, r *Registry, toks []string, pos int) (Value, int) {
	t.Helper()
	pos++
	if pos >= len(toks) {
		t.Fatalf("g( wants a kind in %s", strings.Join(toks, " "))
	}
	info := SugarInfo{Kind: SugarKind(toks[pos])}
	pos++
	if info.Kind == SugarMini || info.Kind == SugarAngle {
		if pos >= len(toks) || toks[pos] == ")" {
			t.Fatalf("g( %s wants a name in %s", info.Kind, strings.Join(toks, " "))
		}
		info.Name = toks[pos]
		pos++
	}
	items := []Value{}
	for pos < len(toks) && toks[pos] != ")" {
		var v Value
		v, pos = coreSpecItem(t, r, toks, pos)
		items = append(items, v)
	}
	if pos >= len(toks) {
		t.Fatalf("unclosed g( in %s", strings.Join(toks, " "))
	}
	pos++ // the ")"
	if err := coreSpecSugarPayload(&info, items); err != nil {
		t.Fatalf("%v in %s", err, strings.Join(toks, " "))
	}
	return NewSugar(info), pos
}

// coreSpecCompareWords registers the EQUALITY AND ORDER words over the
// kernel's own handlers — `eqq` and `neqq` (`EqHandler`, `NeqHandler`:
// exact equality), `deqq` (`DeqHandler`: deep equality), `cmpq`
// (`CmpHandler`: the three-way comparison within one family) and `tcmpq`
// (`TcmpHandler`: the total order over every value) — each with the
// shipped word's signature: two operands of any type, both collectable
// forward. The handlers are core's; only the words are the language
// layer's.
func coreSpecCompareWords(r *Registry) {
	for name, handler := range map[string]Handler{
		"eqq": EqHandler, "neqq": NeqHandler, "deqq": DeqHandler, "cmpq": CmpHandler, "tcmpq": TcmpHandler,
	} {
		ret := TBoolean
		if name == "cmpq" || name == "tcmpq" {
			ret = TInteger
		}
		r.Register(name, Signature{
			Params:     []FnParam{{Name: "b", Type: TAny}, {Name: "a", Type: TAny}},
			Returns:    []*Type{ret},
			Impl:       Go(handler),
			BarrierPos: BarrierAllForward,
		})
	}
}

// coreSpecEnumWord registers `enumq` — `enum [a b c]` (lang's `enumHandler`,
// which is the kernel's `NewEnum` over a list's elements): the alternatives
// in the order they were written, a word among them read as the atom of its
// name, and — where the list carries a child constraint — each checked
// against it first.
func coreSpecEnumWord(r *Registry) {
	r.Register("enumq", Signature{
		Params:  []FnParam{{Name: "members", Type: TList}},
		Returns: []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			list := a[0]
			if !IsConcrete(&list) {
				return nil, &BoruError{Code: "type_error", Detail: "enum: argument must be a concrete list"}
			}
			var child Value
			hasChild := false
			if IsTypedList(&list) {
				ci, _ := AsChildType(list)
				child = ci.Child
				hasChild = child.Parent() != nil
			}
			elems, _ := AsList(list)
			alts := make([]Value, 0, elems.Len())
			for i := 0; i < elems.Len(); i++ {
				e := elems.Get(i)
				if IsWord(&e) {
					w, _ := AsWord(&e)
					e = NewAtom(w.Name)
				}
				if hasChild && !IsValueOfType(e, child) {
					return nil, &BoruError{Code: "type_error", Detail: "enum: element does not satisfy the child type"}
				}
				alts = append(alts, e)
			}
			return []Value{NewEnum(alts)}, nil
		}),
		BarrierPos: 1,
	})
}

// coreSpecDotWords registers `dot` and `dotr` — the two words a REACH lowers
// to, by the names the kernel itself writes (`lowerReach`): `m.a` is `( m dot
// a )`, `m!.a` is `( m dotr a )`. The shipped words are the language
// layer's; these are the smallest with their shape — the key forward, a
// bare word there taken as the NAME it is, the receiver from the stack —
// over the two containers a bare kernel has: a map read by name, a list by
// index, and an INSTANCE's field by name. `dot` answers `none` for what is
// not there, and `dotr` refuses.
func coreSpecDotWords(r *Registry) {
	for _, strict := range []bool{false, true} {
		name := "dot"
		if strict {
			name = "dotr"
		}
		handler := func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return coreSpecDot(name, a[0], a[1], strict)
		}
		r.Register(name, Signature{
			Params:     []FnParam{{Name: "key", Type: TAtom, Quote: true}, {Name: "recv", Type: TMap}},
			Returns:    []*Type{TAny},
			Impl:       Go(handler),
			BarrierPos: 1,
		}, Signature{
			Params:     []FnParam{{Name: "key", Type: TString}, {Name: "recv", Type: TMap}},
			Returns:    []*Type{TAny},
			Impl:       Go(handler),
			BarrierPos: 1,
		}, Signature{
			Params:     []FnParam{{Name: "key", Type: TInteger}, {Name: "recv", Type: TList}},
			Returns:    []*Type{TAny},
			Impl:       Go(handler),
			BarrierPos: 1,
		}, Signature{
			// an INSTANCE's field by name: a class's, a resource's
			Params:     []FnParam{{Name: "key", Type: TAtom, Quote: true}, {Name: "recv", Type: TIdeal}},
			Returns:    []*Type{TAny},
			Impl:       Go(handler),
			BarrierPos: 1,
		}, Signature{
			Params:     []FnParam{{Name: "key", Type: TString}, {Name: "recv", Type: TIdeal}},
			Returns:    []*Type{TAny},
			Impl:       Go(handler),
			BarrierPos: 1,
		})
	}
}

// coreSpecDot reads one key of a receiver: a map's member by name, a list's
// element by index. What is not there is `none`, or — strict — a refusal.
func coreSpecDot(word string, key, recv Value, strict bool) ([]Value, error) {
	missing := func() ([]Value, error) {
		if strict {
			return nil, &BoruError{Code: "fixture_no_key", Detail: word + ": nothing at " + CanonValue(key)}
		}
		return []Value{NewNone()}, nil
	}
	if recv.Is(TList) {
		xs, err := AsList(recv)
		if err != nil {
			return missing()
		}
		i, _ := AsInteger(key)
		if i < 0 || i >= int64(xs.Len()) {
			return missing()
		}
		return []Value{xs.Get(int(i))}, nil
	}
	var m ReadMap
	if fields, _, ok := FlatInstanceParts(recv); ok && fields != nil {
		m = fields
	} else if rm, err := AsMap(recv); err == nil && rm != nil {
		m = rm
	} else {
		return missing()
	}
	name, aerr := AsAtom(key)
	if aerr != nil {
		name, _ = AsString(key)
	}
	v, ok := m.Get(name)
	if !ok {
		return missing()
	}
	return []Value{v}, nil
}

// coreSpecSugarRoles binds the SUGAR ROLES — which word a marker of each
// kind lowers to is the host's to say, and a bare kernel says nothing. The
// generic roles and the lambda are bound to the fixture's twins of the
// shipped words; the modifier roles and the minilang literal to words whose
// shape lets a row read the lowering off — a stack-form word, a forward-form
// one, a one-argument one (the arity follows it), and a word that hands
// back the word written after it (so the literal's kind is seen to arrive
// as a WORD, its source as a string after it). `stack-args` is left
// UNBOUND, as every role of a bare kernel is.
func coreSpecSugarRoles(r *Registry) {
	r.BindSugarWord(SugarLambda, "afn")
	r.BindSugarWord(SugarGenHead, "genq")
	r.BindSugarWord(SugarGenApply, "ofiq")
	r.BindSugarWord(SugarGenDefault, "defaultq")
	r.BindSugarWord(SugarUsurp, "sumq")
	r.BindSugarWord(SugarForwardArgs, "addq")
	r.BindSugarWord(SugarForceArity, "negq")
	r.BindSugarWord(SugarMini, "qanyq")
}

// coreSpecSugarPayload fills a sugar marker's payload from the items a
// `g( KIND … )` element wrote after its kind (and, for `mini` and `angle`,
// its name): the arity, the literal's source, the bound's tokens, or the
// head form — a parameter list, or the reason there is none — and the
// use-site arguments. A kind with no payload takes no items.
func coreSpecSugarPayload(info *SugarInfo, items []Value) error {
	switch info.Kind {
	case SugarForceArity:
		if len(items) != 1 || !IsConcrete(&items[0]) || !items[0].Is(TInteger) {
			return fmt.Errorf("g( force-arity wants one integer")
		}
		info.N, _ = AsInteger(items[0])
	case SugarMini:
		if len(items) != 1 || !IsConcrete(&items[0]) || !items[0].Is(TString) {
			return fmt.Errorf("g( mini NAME wants one string")
		}
		info.Src, _ = AsString(items[0])
	case SugarTypeBound:
		info.Items = items
	case SugarAngle:
		if len(items) == 0 {
			return fmt.Errorf("g( angle NAME wants a head: a list, or a string")
		}
		if IsConcrete(&items[0]) && items[0].Is(TString) {
			info.HeadErr, _ = AsString(items[0])
		} else {
			info.Head = items[0]
		}
		info.Items = items[1:]
	default:
		if len(items) != 0 {
			return fmt.Errorf("g( %s takes no items", info.Kind)
		}
	}
	return nil
}

// coreSpecMakeErr is a refusal of `make` as the corpus reads it: one that
// carries a taxonomy code is itself, and one that carries none is the
// fixture's `make_error`.
func coreSpecMakeErr(err error) error {
	var be *BoruError
	if errors.As(err, &be) {
		return err
	}
	return &BoruError{Code: "make_error", Detail: err.Error()}
}

// coreSpecFlexWords registers the kernel's two flexible-container
// conversions as the shipped words run them (lang's flexHandler and
// nodeHandler): `flexq v` is `flex` — FlexDeepCopy, a mutable deep copy of a
// map, a list or an element, anything else handed back — and `nodeq v` is
// `node` — NodeDeepCopy, its inverse, which hands back unchanged a value that
// holds no flexible node. Both refuse what is no concrete value.
func coreSpecFlexWords(r *Registry) {
	for name, conv := range map[string]func(Value) (Value, error){"flexq": FlexDeepCopy, "nodeq": NodeDeepCopy} {
		code := name[:len(name)-1] + "_error"
		r.Register(name, Signature{
			Params:  []FnParam{{Name: "v", Type: TAny}},
			Returns: []*Type{TAny},
			Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
				if !IsConcrete(&a[0]) {
					return nil, &BoruError{Code: code, Detail: name + ": expected a concrete map or list"}
				}
				out, err := conv(a[0])
				if err != nil {
					return nil, &BoruError{Code: code, Detail: err.Error()}
				}
				return []Value{out}, nil
			}),
			BarrierPos: BarrierAllForward,
		})
	}
}

// coreSpecStoreWords registers the fixture's door onto the STORES — the
// copy-on-write key/value layers the kernel keeps its scoped context in
// (contextstack.go, StoreInstanceInfo, CowSet, CowDel). They are the
// language layer's words with the kernel's primitives under them:
//
//	ctxq                the current context store (lang's `context`):
//	                    the top of the registry's context stack
//	ssetq key val store a copy-on-write write (lang's `set` on a Store):
//	                    `CowSet` — a new layer over the store, propagated
//	                    up through the stores it is held in and rebound
//	                    in the context stack; nothing is handed back
//	sdelq key store     the copy-on-write delete (`CowDel`)
//	sgetq key store     a key's value, walking the prototype chain
//	                    (`StoreInstanceInfo.Get`); `none` where absent
//	smapq store         the keys a store answers for and their values
//	                    (`storeConvertBehavior.ToMap`, `VisibleEntries`)
//	skeysq store        the keys alone, in order (`VisibleKeys`) — a
//	                    store's own print is the engine's raw dump of its
//	                    layer, addresses and all, which no row can hold
//
// A key is a name (`a/q` or a bare word), a string or an integer
// (`StoreKey`).
func coreSpecStoreWords(r *Registry) {
	keyTypes := []*Type{TAtom, TString, TInteger}
	sig := func(names []string, types []*Type, quote bool, h func(a []Value, reg *Registry) ([]Value, error)) Signature {
		params := make([]FnParam, len(names))
		for i, n := range names {
			params[i] = FnParam{Name: n, Type: types[i]}
		}
		if quote {
			params[0].Quote = true
		}
		return Signature{
			Params:     params,
			Returns:    []*Type{TAny},
			Impl:       Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) { return h(a, reg) }),
			BarrierPos: BarrierAllForward,
		}
	}
	r.Register("ctxq", Signature{
		Params:  []FnParam{},
		Returns: []*Type{TStore},
		Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			top := reg.Contexts.Top()
			if top == nil {
				return nil, &BoruError{Code: "context_error", Detail: "ctxq: no active context"}
			}
			return []Value{NewStoreValue(TStore, top)}, nil
		}),
		BarrierPos: BarrierAllForward,
	})
	var sets, dels, gets []Signature
	for _, kt := range keyTypes {
		quote := kt == TAtom
		sets = append(sets, sig([]string{"key", "val", "store"}, []*Type{kt, TAny, TStore}, quote, func(a []Value, reg *Registry) ([]Value, error) {
			st, _ := AsStore(a[2])
			key, err := StoreKey(a[0])
			if err != nil {
				return nil, err
			}
			return nil, CowSet(st, key, a[1], reg)
		}))
		dels = append(dels, sig([]string{"key", "store"}, []*Type{kt, TStore}, quote, func(a []Value, reg *Registry) ([]Value, error) {
			st, _ := AsStore(a[1])
			key, err := StoreKey(a[0])
			if err != nil {
				return nil, err
			}
			CowDel(st, key, reg)
			return nil, nil
		}))
		gets = append(gets, sig([]string{"key", "store"}, []*Type{kt, TStore}, quote, func(a []Value, _ *Registry) ([]Value, error) {
			st, _ := AsStore(a[1])
			key, err := StoreKey(a[0])
			if err != nil {
				return nil, err
			}
			if v, ok := st.Get(key); ok {
				return []Value{v}, nil
			}
			return []Value{NewNone()}, nil
		}))
	}
	r.Register("ssetq", sets...)
	r.Register("sdelq", dels...)
	r.Register("sgetq", gets...)
	r.Register("smapq", sig([]string{"store"}, []*Type{TStore}, false, func(a []Value, _ *Registry) ([]Value, error) {
		return []Value{NewMap(storeEntryMap(a[0]))}, nil
	}))
	r.Register("skeysq", sig([]string{"store"}, []*Type{TStore}, false, func(a []Value, _ *Registry) ([]Value, error) {
		st, _ := AsStore(a[0])
		keys := st.VisibleKeys()
		out := make([]Value, len(keys))
		for i, k := range keys {
			out[i] = NewString(k)
		}
		return []Value{NewList(out)}, nil
	}))
}

// coreSpecMakeWord registers `makeq` as lang registers `make`
// (lang/go/native/native_make.go): the kernel's SIX handlers, each under the
// signature the shipped word gives it and in the shipped order, so the
// kernel's own dispatch picks the handler — a scalar target with options, an
// Ideal target over a map, a Node target, a scalar target, the three-operand
// form with an options map, and the general two-operand dispatcher. The first
// four take a TYPE in their first slot; the last two take the operands as
// they come. A refusal that carries no taxonomy code is the fixture's
// `make_error`.
func coreSpecMakeWord(r *Registry) {
	wrap := func(h Handler) Handler {
		return func(a []Value, kw map[string]Value, rest []Value, reg *Registry) ([]Value, error) {
			out, err := h(a, kw, rest, reg)
			if err != nil {
				return nil, coreSpecMakeErr(err)
			}
			return out, nil
		}
	}
	p := func(ts ...*Type) []FnParam {
		ps := make([]FnParam, len(ts))
		for i, t := range ts {
			ps[i] = FnParam{Name: "", Type: t}
		}
		return ps
	}
	ta := map[int]bool{0: true}
	for _, sig := range []Signature{
		{Params: p(TScalar, TMap, TAny), TypeArgs: ta, Impl: Go(wrap(MakeScalarOptsHandler)), Returns: []*Type{TAny}, BarrierPos: -1},
		{Params: p(TIdeal, TMap), TypeArgs: ta, Impl: Go(wrap(MakeObjHandler)), Returns: []*Type{TAny}, BarrierPos: -1},
		{Params: p(TNode, TAny), TypeArgs: ta, Impl: Go(wrap(MakeNodeHandler)), Returns: []*Type{TAny}, BarrierPos: -1},
		{Params: p(TScalar, TAny), TypeArgs: ta, Impl: Go(wrap(MakeScalarHandler)), Returns: []*Type{TAny}, BarrierPos: -1},
		{Params: p(TAny, TAny, TMap), Impl: Go(wrap(MakeWithOpts)), Returns: []*Type{TAny}, BarrierPos: -1},
		{Params: p(TAny, TAny), Impl: Go(wrap(MakeHandler)), Returns: []*Type{TAny}, BarrierPos: -1},
	} {
		r.Register("makeq", sig)
	}
}

// coreSpecResources installs the two RESOURCE TYPES the base layer
// predefines — what basic's InstallResourceTypes does for every registry:
// `Resource`, with the field kind:String, and `Entity` under it, which adds
// spec:String and entity:String. The lattice nodes are the kernel's own
// builtins; the schema is bound under a hidden key (ResourceDefKey), so the
// bare name still evaluates to the type, and `make` and the typed bind
// recover the schema from the node's name (ResolveTypeLiteralDef).
func coreSpecResources(r *Registry) {
	fields := NewOrderedMap()
	fields.Set("kind", NewTypeLiteral(TString))
	InstallDef(r, ResourceDefKey("Resource"), NewResourceType(TResource, ResourceTypeInfo{
		Fields: fields, ID: BuiltinIDForPath("Ideal/Resource"), Name: TResource.String(),
	}))
	top, _ := r.Defs.Top(ResourceDefKey("Resource"))
	parent, _ := AsResourceType(top)
	own := NewOrderedMap()
	own.Set("spec", NewTypeLiteral(TString))
	own.Set("entity", NewTypeLiteral(TString))
	InstallDef(r, ResourceDefKey("Entity"), NewResourceType(TResourceEntity, ResourceTypeInfo{
		Fields: own, Parent: &parent, ID: BuiltinIDForPath("Ideal/Resource/Entity"), Name: TResourceEntity.String(),
	}))
}

// coreSpecResourceBind is the typed bind under a RESOURCE TYPE (basic's
// DefTypedHandler, its resource arm): the schema is found by the type's
// name; a map is MADE into an instance, and an instance of that very type
// is bound as it is. Anything else is not this arm's (ok is false), and
// goes on to the arms after it, as it does in the handler.
func coreSpecResourceBind(t, v Value, reg *Registry) (made []Value, ok bool, err error) {
	if !IsBareTypeNode(&t) {
		return nil, false, nil
	}
	top, found := reg.Defs.Top(ResourceDefKey(t.String()))
	if !found || !IsResourceType(top) {
		return nil, false, nil
	}
	info, _ := AsResourceType(top)
	if v.Parent().Equal(TMap) {
		provided, merr := AsMutableMap(v)
		if merr != nil {
			return nil, true, coreSpecMakeErr(merr)
		}
		out, rerr := MakeResource(info, provided, reg)
		if rerr != nil {
			return nil, true, coreSpecMakeErr(rerr)
		}
		return out, true, nil
	}
	if IsResourceInstance(v) {
		if ri, _ := AsResourceInstance(v); ri.TypeRef != nil && ri.TypeRef.ID == info.ID {
			return []Value{v}, true, nil
		}
	}
	return nil, false, nil
}

// coreSpecClassBind is the typed bind under a CLASS (basic's
// DefTypedHandler, its class arm): a plain map is made into an instance,
// an instance of that very class — by the class's identity — is bound as
// it is, and anything else is unified with the class.
func coreSpecClassBind(content, v Value, reg *Registry, refused error) ([]Value, error) {
	info, _ := AsClassType(content)
	if v.Parent().Equal(TMap) {
		made, err := MakeObject(info, v, reg)
		if err != nil {
			return nil, coreSpecMakeErr(err)
		}
		return made, nil
	}
	if IsClassInstance(v) {
		if oi, _ := AsClassInstance(v); oi.TypeRef != nil && oi.TypeRef.ID == info.ID {
			return []Value{v}, nil
		}
	}
	unified, ok := UnifyR(v, content, reg)
	if !ok {
		return nil, refused
	}
	return []Value{unified}, nil
}

// coreSpecSurface builds a SURFACE — what `surface {op: fnsig [...]}` runs
// (lang's surfaceHandler): a map of operation name to the shape a
// conforming type must have a function for, with `Self` where the type
// stands. A member is read as fnsig reads its list; a schema of no
// operations, and a member that is no shape, are `surface_error`.
func coreSpecSurface(schema Value, reg *Registry) ([]Value, error) {
	m, err := AsMap(schema)
	if err != nil || m == nil || m.Len() == 0 {
		return nil, &BoruError{Code: "surface_error", Detail: "surfq: the schema must be a map of at least one operation"}
	}
	required := NewOrderedMap()
	for _, key := range m.Keys() {
		v, _ := m.Get(key)
		if l, lerr := AsList(v); lerr == nil && v.Parent().Equal(TList) {
			elems := l.Slice()
			if len(elems) == 0 || len(elems)%2 != 0 {
				return nil, &BoruError{Code: "fnsig_invalid_spec", Detail: "surfq: list length must be a non-zero multiple of 2"}
			}
			info, perr := ParseFnUndefSpec(reg, elems)
			if perr != nil {
				return nil, &BoruError{Code: "fnsig_invalid_spec", Detail: perr.Error()}
			}
			v = NewFnUndef(info)
		}
		if !v.Parent().Equal(TFnUndef) {
			return nil, &BoruError{Code: "surface_error", Detail: "surfq: operation " + key + " must be a function shape"}
		}
		required.Set(key, v)
	}
	return []Value{NewSurfaceType(TSurface, &SurfaceInfo{Required: required, Conform: map[string]bool{}})}, nil
}

// coreSpecExposes is `Type exposes Surface` (lang's exposesHandler): for
// every operation the surface requires, the word of that name must have a
// signature satisfying the shape with `Self` the candidate type
// (FnDefHasSig); all of them, or `surface_unsatisfied`. Then the type is
// in the surface's conformance set.
func coreSpecExposes(surfVal, candVal Value, reg *Registry) ([]Value, error) {
	if body, ok := TypeContentOf(surfVal); ok && IsBareTypeNode(&surfVal) {
		surfVal = body
	}
	sinfo, err := AsSurfaceType(surfVal)
	if err != nil {
		return nil, &BoruError{Code: "exposes_error", Detail: "exposesq: the first argument must be a surface type"}
	}
	var node *Type
	switch {
	case IsClassType(&candVal):
		info, _ := AsClassType(candVal)
		node = info.Type
	case IsBareTypeNode(&candVal):
		node = NodeOf(&candVal)
	}
	if node == nil {
		return nil, &BoruError{Code: "exposes_error", Detail: "exposesq: the second argument must be a named type"}
	}
	if sinfo.Conform[IDOf(node)] {
		return nil, nil
	}
	for _, op := range sinfo.Required.Keys() {
		shapeVal, _ := sinfo.Required.Get(op)
		undef, ok := shapeVal.Data().(FnUndefInfo)
		if !ok {
			return nil, &BoruError{Code: "surface_unsatisfied", Detail: "exposesq: " + op + ": the required shape is not known"}
		}
		fn := reg.Lookup(op)
		for _, spec := range undef.Sigs {
			if fn == nil || !FnDefHasSig(*fn, SubstituteSelf(spec, node)) {
				return nil, &BoruError{Code: "surface_unsatisfied", Detail: "exposesq: " + op + ": no signature satisfies the shape"}
			}
		}
	}
	sinfo.Conform[IDOf(node)] = true
	return nil, nil
}

// coreSpecRecord builds a record type from a list of field maps (what
// `refine Record [...]` runs).
func coreSpecRecord(spec Value, reg *Registry) ([]Value, error) {
	l, err := AsList(spec)
	if err != nil {
		return nil, coreSpecNotAList("recq", spec)
	}
	if l.Len() == 0 {
		return nil, &BoruError{Code: "recq_invalid_spec", Detail: "recq: list must have at least one field"}
	}
	fields := NewOrderedMap()
	for _, elem := range l.Slice() {
		m, merr := AsMutableMap(elem)
		if !elem.Parent().Equal(TMap) || merr != nil {
			return nil, &BoruError{Code: "recq_invalid_spec", Detail: "recq: each element must be a map of fields"}
		}
		for _, key := range m.Keys() {
			val, _ := m.Get(key)
			fields.Set(key, ResolveFieldType(reg, val))
		}
	}
	return []Value{NewRecordType(fields)}, nil
}

// coreSpecGen finishes a constructor a `genq` came before (basic's
// GenWrapSchema): the placeholders the spec bound are unbound, and what
// the constructor built — with them in it — is wrapped as a GENERIC
// SCHEMA of its kind. With no spec pending the constructor's answer
// stands.
func coreSpecGen(reg *Registry, spec *GenSpecInfo, out []Value, err error, kind SchemaKind) ([]Value, error) {
	if spec == nil {
		return out, err
	}
	PopGenBindings(reg, spec)
	if err != nil {
		return nil, err
	}
	return []Value{NewTypeSchema(TType, &TypeSchemaInfo{Params: spec.Params, Body: out[0], Kind: kind})}, nil
}

// coreSpecGenParams is `gen [...]` (basic's GenHandler): each entry
// declares a TYPE PARAMETER — a placeholder node, bound under its name
// while the constructor that follows builds its body — and the spec is
// left pending for that constructor.
func coreSpecGenParams(params Value, reg *Registry) ([]Value, error) {
	lst, err := AsList(params)
	if err != nil || !IsConcrete(&params) || lst.Len() == 0 {
		return nil, &BoruError{Code: "gen_error", Detail: "genq: a list of at least one type parameter"}
	}
	spec := &GenSpecInfo{}
	seen := map[string]bool{}
	for _, entry := range lst.Elems() {
		p, perr := coreSpecGenParam(entry, seen, spec, reg)
		if perr != nil {
			PopGenBindings(reg, spec)
			return nil, perr
		}
		spec.Params = append(spec.Params, p)
	}
	if serr := reg.SetPendingGen(spec); serr != nil {
		PopGenBindings(reg, spec)
		return nil, serr
	}
	return nil, nil
}

// coreSpecGenParam reads ONE entry of a `gen` list. A bare capitalised
// name is a parameter with no bound and no default. A paren expression
// that BEGINS with such a name — `(T extends C)`, `(T default D)`, `(T
// extends C default D)` — is run with that name's placeholder already
// bound, so it may name itself and every parameter before it; what it
// leaves is the parameter's spec, or the bare placeholder (`(T)`).
func coreSpecGenParam(entry Value, seen map[string]bool, spec *GenSpecInfo, reg *Registry) (GenParam, error) {
	bad := func(detail string) (GenParam, error) {
		return GenParam{}, &BoruError{Code: "gen_error", Detail: "genq: " + detail}
	}
	head, toks := entry, []Value(nil)
	if IsParenExpr(&entry) {
		if toks, _ = AsParenExpr(&entry); len(toks) == 0 {
			return bad("a parenthesised entry begins with the parameter's name")
		}
		head = toks[0]
	}
	w, werr := AsWord(&head)
	if !IsWord(&head) || werr != nil || w.Name == "" || !unicode.IsUpper([]rune(w.Name)[0]) || seen[w.Name] {
		return bad("a type parameter is a capitalised name, written once")
	}
	seen[w.Name] = true
	p := GenParam{Name: w.Name, Pos: entry.Pos()}
	p.Node = MintTypeParam(reg, p)
	reg.Defs.PushType(p.Name, p.Node, NewTypeLiteral(p.Node))
	spec.Bound = append(spec.Bound, p.Name)
	if toks == nil {
		return p, nil
	}
	out, rerr := New(reg).Run(toks)
	if rerr != nil {
		return GenParam{}, fmt.Errorf("genq: parameter %s: %w", w.Name, rerr)
	}
	if len(out) != 1 {
		return bad("a parenthesised entry leaves one parameter spec")
	}
	declared := GenParam{Name: w.Name}
	if IsGenParamValue(out[0]) {
		declared, _ = AsGenParamValue(out[0])
	} else if !IsBareTypeNode(&out[0]) || TypeParamName(&out[0]) != w.Name {
		return bad("a parenthesised entry uses `extends` or `default`")
	}
	declared.Pos = entry.Pos()
	declared.Node = p.Node
	if aerr := AttachGenBound(reg, declared.Node, declared); aerr != nil {
		return GenParam{}, aerr
	}
	return declared, nil
}

// coreSpecExtends is `T extends C` (basic's ExtendsHandler): a parameter
// spec with a BOUND. The left side is a placeholder — so the word means
// something only where `gen` has bound one — and the bound is a type.
func coreSpecExtends(bound, ph Value) ([]Value, error) {
	bound = ResolveWordValue(bound)
	name := TypeParamName(&ph)
	if name == "" {
		return nil, &BoruError{Code: "extends_outside_gen", Detail: "extendsq: the left side is a type parameter"}
	}
	if !IsTypeLiteral(&bound) && !IsTypeBody(&bound) {
		return nil, &BoruError{Code: "extends_error", Detail: "extendsq: the bound is a type"}
	}
	return []Value{NewGenParamValue(GenParam{Name: name, Bound: bound, HasBound: true})}, nil
}

// coreSpecDefault is `T default D` and `T extends C default D` (basic's
// two `default` handlers): a parameter spec with a DEFAULT, from a bare
// placeholder or from the spec `extends` built.
func coreSpecDefault(d, left Value) ([]Value, error) {
	d = ResolveWordValue(d)
	if p, err := AsGenParamValue(left); err == nil {
		p.Default, p.HasDefault = d, true
		return []Value{NewGenParamValue(p)}, nil
	}
	name := TypeParamName(&left)
	if name == "" {
		return nil, &BoruError{Code: "default_outside_gen", Detail: "defaultq: the left side is a type parameter"}
	}
	return []Value{NewGenParamValue(GenParam{Name: name, Default: d, HasDefault: true})}, nil
}

// coreSpecOf is `Schema of [args]` (basic's OfHandler, its schema and
// `Self` arms): each argument is the type its name is bound to, and the
// schema is instantiated with them (InstantiateSchema). `Self of [...]`
// — a schema's body naming the schema it is in — is always DEFERRED, to
// when that schema is instantiated. `Type of [B]` is the type of the
// types under a bound (coreSpecTypeOf). A head that is none of the three
// is refused.
func coreSpecOf(head, args Value, reg *Registry) ([]Value, error) {
	lst, err := AsList(args)
	if err != nil || !IsConcrete(&args) {
		return nil, &BoruError{Code: "type_error", Detail: "ofq: a concrete list of type arguments"}
	}
	argv := make([]Value, lst.Len())
	for i := 0; i < lst.Len(); i++ {
		v := lst.Get(i)
		name := ""
		if IsWord(&v) {
			w, _ := AsWord(&v)
			name = w.Name
		} else if IsAtom(v) {
			name, _ = AsAtom(v)
		}
		if tv, ok := reg.ResolveTypedName(name); name != "" && ok {
			v = tv
		} else {
			v = ResolveWordValue(v)
		}
		argv[i] = v
	}
	head = ResolveWordValue(head)
	if IsBareTypeNode(&head) && IDOf(&head) == IDOf(TSelf) {
		return []Value{NewGenInstRef(GenInstRef{Head: head, Args: argv})}, nil
	}
	if IsBareTypeNode(&head) && IDOf(&head) == IDOf(TType) {
		return coreSpecTypeOf(lst, argv, reg)
	}
	var info *TypeSchemaInfo
	switch {
	case IsTypeSchema(head):
		info, _ = AsTypeSchema(head)
	case IsBareTypeNode(&head):
		if si, ok := SchemaInfoOf(NodeOf(&head)); ok {
			info = si
		}
	}
	if info == nil {
		return nil, &BoruError{Code: "type_error", Detail: "ofq: not a generic schema"}
	}
	inst, ierr := InstantiateSchema(reg, info, argv)
	if ierr != nil {
		var be *BoruError
		if errors.As(ierr, &be) {
			return nil, ierr
		}
		return nil, &BoruError{Code: "of_error", Detail: ierr.Error()}
	}
	return []Value{inst}, nil
}

// coreSpecTypeOf is `Type of [B]` (basic's OfHandler, its `Type` arm): the
// type of the TYPES under a bound — what `Map/t` and `Type<Map>` are. The
// bound denotes ONE node. A NAME is read before it is resolved: a type a
// program defined with content — a union, a predicate — rides as that
// content at its node, so that a type is put to the content; any other
// named type, and a builtin, as the node.
func coreSpecTypeOf(raw ReadList, argv []Value, reg *Registry) ([]Value, error) {
	if len(argv) != 1 {
		return nil, &BoruError{Code: "type_error", Detail: "ofq: Type takes exactly one bound"}
	}
	name := ""
	if first := raw.Get(0); IsAtom(first) {
		name, _ = AsAtom(first)
	} else if IsWord(&first) {
		w, _ := AsWord(&first)
		name = w.Name
	}
	if name != "" {
		if def := reg.LookupTypeName(name); def != nil {
			if body, ok := reg.TopTypeBody(name); ok && !IsBareTypeNode(&body) {
				return []Value{NewBoundedTypeBody(def, body)}, nil
			}
			return []Value{NewBoundedType(def)}, nil
		}
		if bt, ok := ResolveBuiltinTypeName(name); ok && bt != nil {
			return []Value{NewBoundedType(bt)}, nil
		}
	}
	bound := argv[0]
	if !IsBareTypeNode(&bound) {
		return nil, &BoruError{Code: "type_error", Detail: "ofq: Type bound must be a named type"}
	}
	return []Value{NewBoundedType(NodeOf(&bound))}, nil
}

// coreSpecRegistry is the fixture: a bare registry plus ONE word, so the
// registry, signature matching, dispatch and the step loop are all exercised
// without a word library.
func coreSpecRegistry(t *testing.T) *Registry {
	t.Helper()
	r, err := NewRegistry()
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	r.InitRootContext()
	coreSpecResources(r)
	r.Register("addq", Signature{
		Params:  []FnParam{{Name: "a", Type: TInteger}, {Name: "b", Type: TInteger}},
		Returns: []*Type{TInteger},
		Impl: Go(func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			a, _ := AsInteger(args[0])
			b, _ := AsInteger(args[1])
			return []Value{NewInteger(a + b)}, nil
		}),
		BarrierPos: BarrierAllForward,
	})
	// One word reaches only the one dispatch shape. These four add the
	// shapes the step loop actually distinguishes — a STACK-form word, a
	// MULTI-return word, a gradual (Any) slot, and a handler that RAISES —
	// so a corpus row can exercise collection, residual layout, gradual
	// matching and error propagation rather than just forward addition.
	// core/ts/src/corespec.test.ts declares the same five independently;
	// any asymmetry here shows up as a false divergence, which is the
	// failure mode this corpus exists to prevent, so keep them in step.
	r.Register("negq", Signature{
		Params:  []FnParam{{Name: "a", Type: TInteger}},
		Returns: []*Type{TInteger},
		Impl: Go(func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			a, _ := AsInteger(args[0])
			return []Value{NewInteger(-a)}, nil
		}),
		BarrierPos: BarrierAllForward,
	})
	r.Register("pairq", Signature{
		Params:  []FnParam{{Name: "a", Type: TInteger}},
		Returns: []*Type{TInteger, TInteger},
		Impl: Go(func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			a, _ := AsInteger(args[0])
			return []Value{NewInteger(a), NewInteger(a)}, nil
		}),
		BarrierPos: BarrierAllForward,
	})
	r.Register("sumq", Signature{
		Params:  []FnParam{{Name: "a", Type: TInteger}, {Name: "b", Type: TInteger}},
		Returns: []*Type{TInteger},
		Impl: Go(func(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			a, _ := AsInteger(args[0])
			b, _ := AsInteger(args[1])
			return []Value{NewInteger(a + b)}, nil
		}),
		BarrierPos: 0, // STACK form: both operands come off the stack
	})
	r.Register("boomq", Signature{
		Params:  []FnParam{{Name: "a", Type: TAny}},
		Returns: []*Type{TAny},
		Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return nil, &BoruError{Code: "fixture_boom", Detail: "the fixture word always raises"}
		}),
		BarrierPos: BarrierAllForward,
	})
	// patq carries a concrete-scalar PATTERN on its only slot: it matches
	// the Integer 7 and nothing else, so a row can pin that a pattern
	// narrows the overload rather than merely typing it.
	r.Register("patq", Signature{
		// The pattern goes on the PARAM, not the Patterns mirror:
		// NormalizeSig rebuilds Patterns from Params, so a directly-set
		// mirror is discarded. (Found by the probe — the two fixtures
		// disagreed, which is precisely the false divergence the
		// two-runner rule warns a fixture asymmetry produces.)
		Params:  []FnParam{{Name: "n", Type: TInteger, Pattern: patqPattern()}},
		Returns: []*Type{TInteger},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return []Value{NewInteger(1)}, nil
		}),
		BarrierPos: BarrierAllForward,
	})
	// dupq returns its operand TWICE through the identity-returns
	// mechanism (ReturnsIdentity / returnsIdentity): the returns are the
	// ARGS themselves rather than fresh values, which is what lets a
	// duplicating word keep its operand's identity.
	r.Register("dupq", Signature{
		Params:  []FnParam{{Name: "a", Type: TAny}},
		Returns: []*Type{TAny, TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return []Value{a[0], a[0]}, nil
		}),
		ReturnsFn:  ReturnsIdentity(0, 0),
		BarrierPos: BarrierAllForward,
	})
	// __pa pops the per-call args frame. It is NOT a core word — basic/go
	// registers it (native_definition.go). Every boru fn body's frame tail
	// emitted it until 2026-10-08, which is why a bare core registry could
	// not run a boru-bodied fn without the fixture; the frame's DefCleanup
	// marker does the pop itself now (stepDefCleanup), so the fixture is
	// kept for the dispatch rows that use it as an empty-result word
	// (core/spec/dispatch.tsv's `bothq __pa …` block). A fixture rather
	// than a port: the MECHANISM is core's (PopFrameArgs), only the word
	// is basic's.
	r.Register("__pa", Signature{
		Returns: []*Type{},
		Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			return nil, PopFrameArgs(reg)
		}),
		BarrierPos: 0,
	})
	// undef removes a def binding. Like __pa it is a basic-layer word over
	// a mechanism core already owns (DefTable.Pop); the frame tail emitted
	// one `undef name` pair per named param until 2026-10-08 (the marker
	// tears the names down itself now), and the corpus still calls it as
	// a word.
	//
	// The name slot is TAtom, as basic/go's own `undef` declares it
	// (native_definition.go). That is not decoration: /q capture is
	// CONDITIONAL on the slot, and an Any-typed one collects the raw Word
	// instead of an Atom (measured — see core/spec/dispatch.tsv's /q
	// block). A fixture that took Any would be testing a shape no shipped
	// word has, and its handler would need a name-or-word polymorphism the
	// real one does not.
	r.Register("undef", Signature{
		Params:  []FnParam{{Name: "n", Type: TAtom, Quote: true}},
		Returns: []*Type{},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			n, err := AsAtom(a[0])
			if err != nil {
				return nil, err
			}
			reg.Defs.Pop(n)
			return nil, nil
		}),
		BarrierPos: 1,
	})
	// def binds a name AT RUN TIME — `def name value` — which is what a
	// function's body needs to make a definition of its OWN: the leading
	// `def NAME item ;` clauses of a row bind before the program starts, so
	// they can never be inside a frame. The mechanism is core's
	// (InstallDef — the kernel's definition install — and the frame's
	// truncation of what its body bound);
	// the word is basic's, and it carries basic's NAME on purpose, as afn
	// and undef do: the kernel's frame analysis decides by name whether a
	// body can bind (frameStateWords), and a body that cannot gets a frame
	// with no snapshot to truncate to.
	r.Register("def", Signature{
		Params:  []FnParam{{Name: "n", Type: TAtom, Quote: true}, {Name: "v", Type: TAny}},
		Returns: []*Type{},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			n, err := AsAtom(a[0])
			if err != nil {
				return nil, err
			}
			// The kernel's own definition install: a plain value is
			// pushed; a function is compiled under the name — its optional
			// parameters expanded, its body given the frame runner — and
			// an older definition of the name whose parameter types it
			// repeats is taken off first.
			InstallDef(reg, n, a[1])
			return nil, nil
		}),
		BarrierPos: 2,
	})
	// fn is the door onto THE FUNCTION-SPEC READER (ParseFnDef and the
	// readers beneath it): `fn [q [q params ] [q returns ] [q body ] … ]`
	// answers the function the specification describes — triples, one per
	// overload. The value is as the reader leaves it: a function VALUE,
	// applied where it stands, and compiled when `def` binds it. Named as
	// the shipped word is, for the frame analysis (a body that builds a
	// function needs the baseline). The Go runner's and the Lean runner's
	// only: core/ts has no reader, and its rows are in the ledger.
	r.Register("fn", Signature{
		Params:  []FnParam{{Name: "spec", Type: TList}},
		Returns: []*Type{TFunction},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			// TYPE PARAMETERS a `genq` left pending make this a GENERIC
			// function (basic's FnHandler and FnConstruct): the placeholders
			// are bound while the reader resolves the signatures, so `x:T`
			// is typed by the placeholder's node; then they are unbound, and
			// the spec rides the function — each call infers what they stand
			// for from its arguments and binds them for the body.
			spec := reg.TakePendingGen()
			fail := func(err error) ([]Value, error) {
				if spec != nil {
					PopGenBindings(reg, spec)
				}
				return nil, err
			}
			l, err := AsList(a[0])
			if err != nil {
				return fail(coreSpecNotAList("fn", a[0]))
			}
			elems := l.Slice()
			if len(elems) == 0 || len(elems)%3 != 0 {
				return fail(&BoruError{Code: "fn_invalid_spec", Detail: "fn: list length must be a non-zero multiple of 3"})
			}
			info, err := ParseFnDef(reg, elems)
			if err != nil {
				return fail(&BoruError{Code: "fn_invalid_spec", Detail: err.Error()})
			}
			if spec != nil {
				PopGenBindings(reg, spec)
				info.Gen = spec
			}
			return []Value{NewFunction(info)}, nil
		}),
		BarrierPos: 1,
	})
	// fnsig is the FUNCTION-SHAPE constructor — basic's `fnsig` over the
	// kernel's own reader (ParseFnUndefSpec): a list of input/output PAIRS,
	// a function minus its body. The value is a type: its members are the
	// functions with an overload satisfying every pair.
	r.Register("fnsig", Signature{
		Params:  []FnParam{{Name: "spec", Type: TList}},
		Returns: []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			l, err := AsList(a[0])
			if err != nil {
				return nil, coreSpecNotAList("fnsig", a[0])
			}
			elems := l.Slice()
			if len(elems) == 0 || len(elems)%2 != 0 {
				return nil, &BoruError{Code: "fnsig_invalid_spec", Detail: "fnsig: list length must be a non-zero multiple of 2"}
			}
			info, err := ParseFnUndefSpec(reg, elems)
			// Type parameters a `genq` left pending are taken once the
			// shape is read — the placeholders were live while it was —
			// and the shape is wrapped as a generic schema of a function
			// shape (basic's FnsigHandler: `gen [T U] fnsig [[T] [U]]`).
			spec := reg.TakePendingGen()
			if err != nil {
				return coreSpecGen(reg, spec, nil, &BoruError{Code: "fnsig_invalid_spec", Detail: err.Error()}, SchemaFnSig)
			}
			return coreSpecGen(reg, spec, []Value{NewFnUndef(info)}, nil, SchemaFnSig)
		}),
		BarrierPos: 1,
	})
	// recq is the RECORD-TYPE constructor — what `refine Record [...]` runs:
	// a list of field maps, each field's type resolved by the kernel's own
	// rule (ResolveFieldType), the fields kept in the order written.
	r.Register("recq", Signature{
		Params:  []FnParam{{Name: "fields", Type: TList}},
		Returns: []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			spec := reg.TakePendingGen()
			out, err := coreSpecRecord(a[0], reg)
			return coreSpecGen(reg, spec, out, err, SchemaRecord)
		}),
		BarrierPos: 1,
	})
	// classq is the CLASS constructor — what `refine Class {...}` runs: a map
	// of field declarations, each resolved by the kernel's own rule
	// (ResolveFieldType), under a fresh anonymous class node. subq is the
	// same with a PARENT class: a field the parent has may only be
	// narrowed, and the new class is minted under the parent's node.
	coreSpecClass := func(word string, fieldsVal Value, parent *ClassTypeInfo, reg *Registry) ([]Value, error) {
		m, merr := AsMutableMap(fieldsVal)
		if !fieldsVal.Parent().Equal(TMap) || merr != nil {
			return nil, &BoruError{Code: "classq_invalid_spec", Detail: word + ": the fields must be a map"}
		}
		fields := NewOrderedMap()
		for _, key := range m.Keys() {
			val, _ := m.Get(key)
			fields.Set(key, ResolveFieldType(reg, val))
		}
		parentDef := TClass
		if parent != nil {
			inherited := parent.AllFields()
			for _, key := range fields.Keys() {
				child, _ := fields.Get(key)
				if pc, ok := inherited.Get(key); ok {
					if _, uok := Unify(pc, child); !uok {
						return nil, &BoruError{Code: "classq_invalid_spec", Detail: word + ": field " + key + " cannot expand the parent's"}
					}
				}
			}
			if parent.Type != nil {
				parentDef = parent.Type
			}
		}
		id := GenerateObjectTypeID()
		info := ClassTypeInfo{Fields: fields, Parent: parent, ID: id}
		return []Value{NewClassType(reg.Types.MintType(id, parentDef), info)}, nil
	}
	r.Register("classq", Signature{
		Params:  []FnParam{{Name: "fields", Type: TAny}},
		Returns: []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			spec := reg.TakePendingGen()
			out, err := coreSpecClass("classq", a[0], nil, reg)
			return coreSpecGen(reg, spec, out, err, SchemaClass)
		}),
		BarrierPos: 1,
	})
	r.Register("subq", Signature{
		Params:  []FnParam{{Name: "fields", Type: TAny}, {Name: "parent", Type: TAny}},
		Returns: []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			parent := a[1]
			if body, ok := TypeContentOf(parent); ok && IsBareTypeNode(&parent) {
				parent = body
			}
			if !IsClassType(&parent) {
				return nil, &BoruError{Code: "classq_invalid_spec", Detail: "subq: the parent must be a class type"}
			}
			info, _ := AsClassType(parent)
			return coreSpecClass("subq", a[0], &info, reg)
		}),
		BarrierPos: 2,
	})
	// genq declares TYPE PARAMETERS for the constructor that follows it,
	// and ofq instantiates the generic schema that constructor built —
	// `gen [T]` and `Schema of [Integer]` (basic's handlers, which are the
	// kernel's parts put together: coreSpecGenParams, coreSpecOf).
	r.Register("genq", Signature{
		Params:  []FnParam{{Name: "params", Type: TList}},
		Returns: []*Type{},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			return coreSpecGenParams(a[0], reg)
		}),
		BarrierPos: 1,
	})
	// extendsq and defaultq build a parameter's spec inside a `genq`
	// entry — `(T extends C)`, `(T default D)`, `(T extends C default D)`:
	// the bound, or the default, is collected forward and the placeholder,
	// or the spec `extendsq` left, comes from the stack.
	r.Register("extendsq", Signature{
		Params:   []FnParam{{Name: "bound", Type: TAny}, {Name: "param", Type: TType}},
		TypeArgs: map[int]bool{1: true},
		Returns:  []*Type{TGenParam},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return coreSpecExtends(a[0], a[1])
		}),
		BarrierPos: 1,
	})
	r.Register("defaultq", Signature{
		Params:  []FnParam{{Name: "d", Type: TAny}, {Name: "spec", Type: TGenParam}},
		Returns: []*Type{TGenParam},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return coreSpecDefault(a[0], a[1])
		}),
		BarrierPos: 1,
	}, Signature{
		Params:   []FnParam{{Name: "d", Type: TAny}, {Name: "param", Type: TType}},
		TypeArgs: map[int]bool{1: true},
		Returns:  []*Type{TGenParam},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return coreSpecDefault(a[0], a[1])
		}),
		BarrierPos: 1,
	})
	r.Register("ofq", Signature{
		Params:   []FnParam{{Name: "schema", Type: TAny}, {Name: "args", Type: TList}},
		TypeArgs: map[int]bool{0: true},
		Returns:  []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			return coreSpecOf(a[0], a[1], reg)
		}),
		BarrierPos: 2,
	})
	// ofiq is `ofq` in the shipped word's own shape — `Box of [Integer]`:
	// the argument list collected forward, the schema taken from the stack
	// — which is the shape the sugar markers lower to (`Name<Args>` is
	// `( Name of [Args] )`, `X/t` is `( Type of [X] )`).
	r.Register("ofiq", Signature{
		Params:   []FnParam{{Name: "args", Type: TList}, {Name: "schema", Type: TAny}},
		TypeArgs: map[int]bool{1: true},
		Returns:  []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			return coreSpecOf(a[1], a[0], reg)
		}),
		BarrierPos: 1,
	})
	coreSpecSugarRoles(r)
	coreSpecDotWords(r)
	coreSpecCompareWords(r)
	coreSpecEnumWord(r)
	// surfq builds a SURFACE and exposesq declares that a type exposes one
	// — `surface {...}` and `Type exposes Surface` (lang's handlers, which
	// are the kernel's parts put together: coreSpecSurface, coreSpecExposes).
	r.Register("surfq", Signature{
		Params:  []FnParam{{Name: "schema", Type: TAny}},
		Returns: []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			return coreSpecSurface(a[0], reg)
		}),
		BarrierPos: 1,
	})
	r.Register("exposesq", Signature{
		Params:  []FnParam{{Name: "surface", Type: TAny}, {Name: "type", Type: TAny}},
		Returns: []*Type{},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			return coreSpecExposes(a[0], a[1], reg)
		}),
		BarrierPos: 2,
	})
	// tableq is the TABLE-TYPE constructor — what `refine Table Row` runs
	// (lang's tableHandler): a record type's schema, as the type of a list
	// of rows. The argument is a record type, or a name bound to one;
	// anything else is `tableq_invalid_spec`.
	r.Register("tableq", Signature{
		Params:  []FnParam{{Name: "record", Type: TAny}},
		Returns: []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			target := a[0]
			if content, ok := TypeContentOf(target); ok {
				target = content
			}
			if !IsRecordType(target) {
				return nil, &BoruError{Code: "tableq_invalid_spec", Detail: "tableq: argument must be a record type"}
			}
			rec, _ := AsRecordType(target)
			return []Value{NewTableType(rec)}, nil
		}),
		BarrierPos: 1,
	})
	// makeq is `make`: the kernel's own dispatcher (MakeHandler) — the type
	// first, then the source value. Its refusals that are no taxonomy code
	// are the fixture's `make_error`.
	coreSpecMakeWord(r)
	coreSpecFlexWords(r)
	coreSpecStoreWords(r)
	// bindq is def under a name the frame analysis does NOT know. A body
	// that names no binding word is a LEAF — its frame takes no snapshot —
	// so what bindq binds there is not the frame's to truncate, and stays
	// bound after the call. It stands for every word that binds from the
	// host without being on the kernel's list (lang's `unpack` is the
	// shipped one; NUR384).
	//
	// It binds as the kernel's own binders do — through InstallDef. A raw
	// Defs.Push of a FUNCTION value leaves a body with no runner under a
	// name, a state no kernel binder makes at run time: called by that name
	// it is refused as an internal error (execMatch's nil-handler arm). The
	// fixture pushed raw until 2026-11-28, and a fuzzer found the arm.
	r.Register("bindq", Signature{
		Params:  []FnParam{{Name: "n", Type: TAtom, Quote: true}, {Name: "v", Type: TAny}},
		Returns: []*Type{},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			n, err := AsAtom(a[0])
			if err != nil {
				return nil, err
			}
			InstallDef(reg, n, a[1])
			return nil, nil
		}),
		BarrierPos: 2,
	})
	// afn is the door onto CLOSURES: it builds an anonymous one-parameter
	// function AT RUN TIME — `afn n [q body… ]` — so the kernel's capture
	// analysis runs where a function is constructed (ComputeCaptures,
	// against the enclosing frame's baseline), which the `fn(` notation
	// cannot reach: it builds its function before the program starts. A
	// FIXTURE over mechanisms core owns, like __pa and unifyq.
	//
	// It carries the basic word's NAME on purpose. The frame-state analysis
	// keys on the words that can construct an inner function
	// (frameStateWords, fn_capture.go): a body that names none of them is a
	// leaf, enters with no baseline, and so captures nothing. A fixture
	// under another name would construct closures the kernel had been told
	// could not exist.
	r.Register("afn", Signature{
		Params:  []FnParam{{Name: "param", Type: TAtom, Quote: true}, {Name: "body", Type: TList}},
		Returns: []*Type{TFunction},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			name, err := AsAtom(a[0])
			if err != nil {
				return nil, err
			}
			body, err := AsList(a[1])
			if err != nil {
				return nil, coreSpecNotAList("afn", a[1])
			}
			sig := Signature{
				Params:     []FnParam{{Name: name, Type: TAny}},
				Returns:    []*Type{TAny},
				Impl:       Boru(body.Slice()),
				BarrierPos: 1,
			}
			return []Value{NewFunction(FnDefInfo{
				Signatures: []Signature{sig},
				Anonymous:  true,
				Captured:   capturesOf(reg, &sig),
				Registry:   reg,
			})}, nil
		}),
		BarrierPos: 2,
	})
	// macq is the door onto MACROS: `macq [q [q params… ] [q body… ] ]`
	// builds the function the language layer's `macro` definer builds
	// (lang's macroHandler) — one signature of named `Any` parameters, every
	// one of them a raw FORM capture, flagged Macro — over mechanisms core
	// owns: the step loop applies a macro word to the operand forms written
	// after it (execMacro), runs the body for its template, resolves the
	// template's `unquote` and `splice`, and splices the expansion where the
	// call stood. A row binds the value with `def name ( macq … )`.
	r.Register("macq", Signature{
		Params:  []FnParam{{Name: "spec", Type: TList}},
		Returns: []*Type{TFunction},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			return coreSpecMacro(a[0], reg)
		}),
		BarrierPos: 1,
	})
	// mexq is `macroexpand`: the expansion of a `( mac operand… )` form as a
	// list, neither spliced nor run (ExpandMacroForm). The form is written
	// `p( … )`, which is the paren expression the word would capture.
	r.Register("mexq", Signature{
		Params:   []FnParam{{Name: "form", Type: TAny}},
		FormArgs: map[int]bool{0: true},
		Returns:  []*Type{TList},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			toks, err := ExpandMacroForm(reg, a[0])
			if err != nil {
				return nil, err
			}
			out := NewList(toks)
			SetQuoted(&out, true)
			return []Value{out}, nil
		}),
		BarrierPos: 1,
	})
	// typeq is the door onto TYPE INSTALLATION (InstallType, the one entry
	// basic's `def Name body` goes through for a capitalised name): it
	// validates the name and the body, mints the type's lattice node — or,
	// for a bare type, adopts the node it aliases — and binds the name to
	// it. Every refusal of the installer is the installer's own error.
	r.Register("typeq", Signature{
		Params:  []FnParam{{Name: "n", Type: TAtom, Quote: true}, {Name: "body", Type: TAny}},
		Returns: []*Type{},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			n, err := AsAtom(a[0])
			if err != nil {
				return nil, err
			}
			return nil, InstallType(reg, n, a[1])
		}),
		BarrierPos: 2,
	})
	// refineq is the door onto the NOMINAL NEWTYPE: `refineq Base` mints
	// the anonymous subtype a bare `refine Base` makes (MintRefinePrefab) and
	// answers its type literal, which `typeq Name ( refineq Base )` then
	// names — InstallType's rename-and-bind arm. It is the shipped handler's
	// body (lang's refineBareHandler): a base that carries content answers
	// the content, and any other type body answers itself.
	r.Register("refineq", Signature{
		Params:   []FnParam{{Name: "base", Type: TAny}},
		TypeArgs: map[int]bool{0: true},
		Returns:  []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			base := a[0]
			if !IsBareTypeNode(&base) {
				return []Value{base}, nil
			}
			if content, ok := TypeContentOf(base); ok {
				return []Value{content}, nil
			}
			return []Value{NewTypeLiteral(reg.Types.MintRefinePrefab(NodeOf(&base)))}, nil
		}),
		BarrierPos: 1,
	})
	// tagq is the TYPED BIND's construction — what `def x:T v` does to v
	// (basic's defTypedHandler). For a nominal newtype the value is unified
	// with the newtype's nearest BUILTIN ancestor and, where that holds,
	// handed back RETAGGED with the newtype (MintRetagged): the one way a
	// value comes to carry a type a program defined. For a class a map is
	// made into an instance. For any other type the answer is the
	// unification's. A value that does not unify is the fixture's own
	// error.
	r.Register("tagq", Signature{
		Params:   []FnParam{{Name: "t", Type: TAny}, {Name: "v", Type: TAny}},
		TypeArgs: map[int]bool{0: true},
		Returns:  []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			refused := &BoruError{Code: "fixture_not_a_member", Detail: "tagq: the value does not unify with the type"}
			// A CLASS's typed bind (basic's DefTypedHandler, its class arm).
			// The handler reads the class the name is BOUND to — the class
			// itself, not its node — so a class never takes the newtype arm
			// below: a plain map is MADE into an instance (`def x:C {…}` is
			// `def x (make C {…})`), an instance of that very class is bound
			// as it is, and anything else is unified with the class.
			// A GENERIC SCHEMA's typed bind (the same handler, its schema
			// arm, which comes first): the schema's arguments are INFERRED
			// from the value, and the bind is under that instantiation.
			if content, ok := TypeContentOf(a[0]); ok && IsTypeSchema(content) {
				inst, ierr := InferAndInstantiateSchema(reg, content, a[1])
				if ierr != nil {
					var be *BoruError
					if errors.As(ierr, &be) {
						return nil, ierr
					}
					return nil, &BoruError{Code: "of_error", Detail: ierr.Error()}
				}
				a[0] = inst
			}
			if content, ok := TypeContentOf(a[0]); ok && IsClassType(&content) {
				return coreSpecClassBind(content, a[1], reg, refused)
			}
			if made, ok, err := coreSpecResourceBind(a[0], a[1], reg); ok {
				return made, err
			}
			if def := ValueType(a[0]); IsBareTypeNode(&a[0]) && def.Origin() == OriginUserDef && !HasConstraintUnify(def) {
				root := def.Parent()
				for root != nil && root.Origin() == OriginUserDef {
					root = root.Parent()
				}
				if root == nil {
					return nil, refused
				}
				if _, ok := Unify(a[1], NewTypeLiteral(root)); !ok {
					return nil, refused
				}
				return []Value{MintRetagged(&a[1], def)}, nil
			}
			// A DECLARED PREDICATE's typed bind (basic's defFnPredicateBind):
			// the predicate is run over the value, and its OUTPUT is bound —
			// retagged with the predicate type where the predicate declares
			// an input type.
			if IsPredicateTypeNode(a[0]) {
				pred, _ := TypeContentOf(a[0])
				out, matched, err := reg.RunPredicate(pred, a[1])
				if err != nil {
					return nil, fmt.Errorf("tagq: predicate type: %w", err)
				}
				if !matched {
					return nil, refused
				}
				if PredicateInputType(pred) != nil {
					out = MintRetagged(&out, ValueType(a[0]))
				}
				return []Value{out}, nil
			}
			unified, ok := UnifyR(a[1], a[0], reg)
			if !ok {
				return nil, refused
			}
			return []Value{unified}, nil
		}),
		BarrierPos: 2,
	})
	// fnpredq DECLARES a function a predicate — the mark basic's `fnpred`
	// puts on the function it builds (MarkPredicateFn): `typeq Even (
	// fnpredq ( fn [q [q n:Integer ] [q Any ] [q … ] ] ) )` is `def Even
	// fnpred n:Integer […]`. The declared output is `Any`, as `fnpred`
	// supplies it: the body's result is the verdict, whatever its type.
	r.Register("fnpredq", Signature{
		Params:  []FnParam{{Name: "f", Type: TAny}},
		Returns: []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return []Value{MarkPredicateFn(a[0])}, nil
		}),
		BarrierPos: 1,
	})
	// notq is the COMPLEMENT constructor — the kernel's own `tnot` handler
	// (TnotHandler → NegateType), under the signature the shipped word
	// declares: the negation of a type is a type whose members are the
	// values the inner type does not admit. The complement of `Never` is
	// `Any` and of `Any` `Never`; a double negation is the inner type.
	r.Register("notq", Signature{
		Params:     []FnParam{{Name: "t", Type: TAny}},
		Returns:    []*Type{TAny},
		Impl:       Go(TnotHandler),
		BarrierPos: 1,
	})
	// gtq, gteq, ltq and lteq are the BOUNDED-SCALAR constructors — the
	// kernel's own dependent signature (MakeDepScalarSig), the one the
	// shipped `gt`/`gte`/`lt`/`lte` carry beside their comparisons: a bound
	// and a scalar TYPE make the type of the base's values on that side of
	// the bound (`Integer gt 10`). betweenq is BetweenHandler under the
	// shipped `between`'s signature: both bounds, inclusive.
	for _, c := range []struct {
		name string
		kind DepKind
	}{{"gtq", DepGT}, {"gteq", DepGTE}, {"ltq", DepLT}, {"lteq", DepLTE}} {
		sig := MakeDepScalarSig(c.name, c.kind)
		sig.BarrierPos = 2
		r.Register(c.name, sig)
	}
	r.Register("betweenq", Signature{
		Params:     []FnParam{{Name: "lo", Type: TScalar}, {Name: "hi", Type: TScalar}, {Name: "t", Type: TScalar}},
		TypeArgs:   map[int]bool{2: true},
		Returns:    []*Type{TScalar},
		Impl:       Go(BetweenHandler),
		BarrierPos: 3,
	})
	// afn0q builds an anonymous function of NO parameters — `afn0q [q body…
	// ]` — which afn, taking one parameter name, cannot. Such a function is
	// the one value whose call needs nothing beside it, and the kernel
	// treats it as DATA where it stands: only an explicit application calls
	// it. (Under this name the frame-state analysis does not know it as a
	// constructing word: built in a function's body it captures nothing.)
	r.Register("afn0q", Signature{
		Params:  []FnParam{{Name: "body", Type: TList}},
		Returns: []*Type{TFunction},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			body, err := AsList(a[0])
			if err != nil {
				return nil, coreSpecNotAList("afn0q", a[0])
			}
			sig := Signature{
				Params:     []FnParam{},
				Returns:    []*Type{TAny},
				Impl:       Boru(body.Slice()),
				BarrierPos: 0,
			}
			return []Value{NewFunction(FnDefInfo{
				Signatures: []Signature{sig},
				Anonymous:  true,
				Captured:   capturesOf(reg, &sig),
				Registry:   reg,
			})}, nil
		}),
		BarrierPos: 1,
	})
	// applyq is the APPLICATION MARK (MarkApplied, basic's `apply`): it
	// stamps the one-shot signal on an anonymous function whose signatures
	// all take nothing and hands it back — and the re-step, finding the
	// mark, calls it. Any other value is handed back as it is.
	r.Register("applyq", Signature{
		Params:  []FnParam{{Name: "f", Type: TAny}},
		Returns: []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return []Value{MarkApplied(a[0])}, nil
		}),
		BarrierPos: 1,
	})
	// eachq is the door onto DRIVEN LOOPS: the protocol a looping native
	// uses to run its iterations on the tape (LoopDriver, loop.go). Its
	// handler hands StartLoop a driver; the engine splices one sealed
	// region per element — `mark (ₗ element body… ) move` — steps the body
	// where the word stands, and hands each region's residual back.
	//
	// The driver is the simplest that shows the protocol whole: one
	// iteration per element, the element the region's one inert input, and
	// EVERYTHING a region leaves collected, in order, into the one list
	// the loop answers. So a row reads off what a body saw (its input, and
	// nothing beneath it), what it left, and what was never re-stepped.
	r.Register("eachq", Signature{
		Params:  []FnParam{{Name: "xs", Type: TList}, {Name: "body", Type: TList}},
		Returns: []*Type{TList},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			xs, err := AsList(a[0])
			if err != nil {
				return nil, coreSpecNotAList("eachq", a[0])
			}
			// out starts EMPTY, not nil: the list the loop answers is then a
			// list whatever the rounds left. A list built over a nil slice is
			// "no backing data" to a dozen kernel readers (ReadList.IsNil) —
			// as a body it is one token, not none (NUR403) — and the corpus
			// is about lists, not about Go slices.
			return StartLoop(reg, "eachq", &coreSpecEach{elems: xs.Slice(), body: a[1], out: []Value{}})
		}),
		BarrierPos: 2,
	})
	// forq, rangeq and whileq are the doors onto the COUNTED and the
	// CONDITIONAL loop: a mark, a body, and a move whose continuation
	// (core.Loop) replays the body — `mark body… move`, with NO sealing
	// paren, so a body runs on the caller's own stack. The words that build
	// those tokens are basic's (`for`, `while`); the continuation and its
	// stepping are the kernel's.
	//
	// forq n [q body ] runs the body for i = 0 … n-1, the index bound as
	// `i`; rangeq start end step [q body ] counts any range; whileq
	// [q cond ] [q body ] alternates a condition region and a body region.
	// Each leaves, where it stood, every value its completed rounds left.
	r.Register("forq", Signature{
		Params: []FnParam{{Name: "n", Type: TInteger}, {Name: "body", Type: TList}},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			n, _ := AsInteger(a[0])
			return coreSpecFor(reg, "forq", 0, n, 1, a[1])
		}),
		BarrierPos: 2,
	})
	r.Register("rangeq", Signature{
		Params: []FnParam{
			{Name: "start", Type: TInteger}, {Name: "end", Type: TInteger},
			{Name: "step", Type: TInteger}, {Name: "body", Type: TList},
		},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			start, _ := AsInteger(a[0])
			end, _ := AsInteger(a[1])
			step, _ := AsInteger(a[2])
			return coreSpecFor(reg, "rangeq", start, end, step, a[3])
		}),
		BarrierPos: 4,
	})
	r.Register("whileq", Signature{
		Params: []FnParam{{Name: "cond", Type: TList}, {Name: "body", Type: TList}},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			cond, err := AsList(a[0])
			if err != nil {
				return nil, coreSpecNotAList("whileq", a[0])
			}
			body, err := AsList(a[1])
			if err != nil {
				return nil, coreSpecNotAList("whileq", a[1])
			}
			lp := &Loop{Registry: reg, Word: "whileq", Count: -1, Body: body.Slice(), WhileCond: cond.Slice()}
			id := NextMarkID()
			toks := append([]Value{NewMark(id)}, lp.WhileCond...)
			return append(toks, NewMoveCont(id, "whileq loop", lp)), nil
		}),
		BarrierPos: 2,
	})
	// ifq and replayq are the doors onto the two OTHER things a move does.
	//
	// ifq [q cond ] [q then ] [q else ] is the `if` continuation (IfCont): a
	// condition region, whose last value picks the branch that takes the
	// region's place. The branches are laid out as basic's `if` lays them
	// out — each a paren group of its own.
	//
	// replayq [q body ] is the plain mark and move, with no continuation at
	// all: the mark carries the body, the body runs once between the two,
	// and the move puts the mark's body where the region stood — to run
	// again. No shipped word builds one; the step loop still steps it.
	r.Register("ifq", Signature{
		Params: []FnParam{{Name: "cond", Type: TList}, {Name: "then", Type: TList}, {Name: "else", Type: TList}},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			parts := make([][]Value, 3)
			for i := range parts {
				l, err := AsList(a[i])
				if err != nil {
					return nil, coreSpecNotAList("ifq", a[i])
				}
				parts[i] = l.Slice()
			}
			group := func(body []Value) []Value {
				out := append([]Value{NewOpenParen()}, body...)
				return append(out, NewCloseParen())
			}
			id := NextMarkID()
			toks := append([]Value{NewMark(id)}, parts[0]...)
			return append(toks, NewMoveIf(id, "ifq", &IfCont{Then: group(parts[1]), Else: group(parts[2])})), nil
		}),
		BarrierPos: 3,
	})
	r.Register("replayq", Signature{
		Params: []FnParam{{Name: "body", Type: TList}},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			l, err := AsList(a[0])
			if err != nil {
				return nil, coreSpecNotAList("replayq", a[0])
			}
			body := l.Slice()
			id := NextMarkID()
			toks := append([]Value{NewMark(id, body...)}, body...)
			return append(toks, NewMove(id, "replayq")), nil
		}),
		BarrierPos: 1,
	})
	// argsq is the door onto the ARGS STACK (Registry.Args): every call of a
	// boru-bodied function pushes the list of its arguments, in signature
	// order, and its frame's cleanup pops it. argsq answers the list of the
	// call it runs in. The word that reads it is basic's (`args`); the stack,
	// its push and its pop are the kernel's. (`__pa`, above, is the pop as a
	// word.)
	r.Register("argsq", Signature{
		Returns: []*Type{TList},
		Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			top, ok, err := reg.Args.Top()
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, &BoruError{Code: "fixture_no_args", Detail: "argsq: not inside a function"}
			}
			return []Value{top}, nil
		}),
		BarrierPos: 0,
	})
	// breakq and contq raise the two FLOW SIGNALS (Registry.FlowCtrl): not
	// errors, a redirection the run resolves after the step — the nearest
	// counted or conditional loop ahead on the tape ends, or starts its
	// next round. With no loop to take it the signal is a flow_error.
	r.Register("breakq", Signature{
		Returns: []*Type{},
		Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			reg.FlowCtrl = FlowBreak
			return nil, nil
		}),
		BarrierPos: 0,
	})
	r.Register("contq", Signature{
		Returns: []*Type{},
		Impl: Go(func(_ []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			reg.FlowCtrl = FlowContinue
			return nil, nil
		}),
		BarrierPos: 0,
	})
	// callq is the door onto the CALL REGION (CallRegion, loop.go): what a
	// native returns when its last act is running a body — `case`'s matched
	// block. It is a driven loop of ONE round: the input enters sealed and
	// inert, the body steps where the word stands, and the region's
	// residual replaces it AS THE WORD'S RESULTS — stepped again where the
	// word stood, where eachq's are handed to its driver and never stepped.
	r.Register("callq", Signature{
		Params: []FnParam{{Name: "x", Type: TAny}, {Name: "body", Type: TList}},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			return CallRegion(reg, "callq", "callq body", []Value{a[0]}, a[1])
		}),
		BarrierPos: 2,
	})
	// qanyq is the /q fixture whose name slot is ANY rather than Atom, and
	// it RETURNS what it captured, so a row can read the capture back. The
	// pair (undef's Atom slot, this Any one) is what pins /q's conditional
	// coercion: an Atom slot takes the Word→Atom conversion and an Any slot
	// — which the raw Word already fills — does not, so the handler is
	// handed a live Word that re-enters the tape and dispatches.
	r.Register("qanyq", Signature{
		Params:  []FnParam{{Name: "n", Type: TAny, Quote: true}},
		Returns: []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return []Value{a[0]}, nil
		}),
		BarrierPos: 1,
	})
	// bothq takes TWO gradual args from the forward side. One-arg words
	// cannot reach the collection loop's middle: a marker that parks and
	// then collects TWICE, and one that meets `end` with its slots still
	// unfilled, both need an arity of two.
	r.Register("bothq", Signature{
		Params:  []FnParam{{Name: "a", Type: TAny}, {Name: "b", Type: TAny}},
		Returns: []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return []Value{a[1]}, nil
		}),
		BarrierPos: 2,
	})
	// tyq's only slot is a TYPE-ARG slot: it admits a type (a bare literal
	// or a structural type body) and declines every concrete value, which is
	// a different rule from "a slot whose declared type is Type". It
	// returns what it was given so a row can read the match back.
	r.Register("tyq", Signature{
		Params:   []FnParam{{Name: "t", Type: TAny}},
		TypeArgs: map[int]bool{0: true},
		Returns:  []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return []Value{a[0]}, nil
		}),
		BarrierPos: 1,
	})
	// The RAW-CAPTURE slots: four ways a signature takes an operand as it
	// was written rather than as it evaluates. rawlq's slot leaves a pending
	// LIST unevaluated and rawmq's a pending MAP — the two are separate
	// fields, so a map at rawlq's slot evaluates and a list at rawmq's does.
	// Each returns what it was handed.
	r.Register("rawlq", Signature{
		Params:     []FnParam{{Name: "x", Type: TAny}},
		NoEvalArgs: map[int]bool{0: true},
		Returns:    []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return []Value{a[0]}, nil
		}),
		BarrierPos: 1,
	})
	r.Register("rawmq", Signature{
		Params:        []FnParam{{Name: "x", Type: TAny}},
		NoEvalMapArgs: map[int]bool{0: true},
		Returns:       []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return []Value{a[0]}, nil
		}),
		BarrierPos: 1,
	})
	// rawpq's slot captures a forward PAREN EXPRESSION as code, and formq's
	// captures ANY form — a word stays a word. A captured word or paren
	// handed back bare would re-enter the tape and run, so each returns its
	// capture inside a one-element list, where a row can read it.
	r.Register("rawpq", Signature{
		Params:    []FnParam{{Name: "x", Type: TAny}},
		RawParens: map[int]bool{0: true},
		Returns:   []*Type{TList},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return []Value{NewList([]Value{a[0]})}, nil
		}),
		BarrierPos: 1,
	})
	r.Register("formq", Signature{
		Params:   []FnParam{{Name: "x", Type: TAny}},
		FormArgs: map[int]bool{0: true},
		Returns:  []*Type{TList},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return []Value{NewList([]Value{a[0]})}, nil
		}),
		BarrierPos: 1,
	})
	// raw2q and form2q put the raw slot SECOND of two, so a row can tell
	// which position a capture belongs to; each returns both arguments in
	// signature order.
	r.Register("raw2q", Signature{
		Params:     []FnParam{{Name: "a", Type: TAny}, {Name: "b", Type: TAny}},
		NoEvalArgs: map[int]bool{1: true},
		Returns:    []*Type{TList},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return []Value{NewList([]Value{a[0], a[1]})}, nil
		}),
		BarrierPos: 2,
	})
	r.Register("form2q", Signature{
		Params:   []FnParam{{Name: "a", Type: TAny}, {Name: "b", Type: TAny}},
		FormArgs: map[int]bool{1: true},
		Returns:  []*Type{TList},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return []Value{NewList([]Value{a[0], a[1]})}, nil
		}),
		BarrierPos: 2,
	})
	// spliceq makes a SPLICE MARKER of its argument, as basic's `word` does.
	// Handed back, the marker is at the pointer with nothing waiting for
	// it, and fires: `spliceq [q 1 2 ]` leaves 1 and 2.
	r.Register("spliceq", Signature{
		Params:  []FnParam{{Name: "v", Type: TAny}},
		Returns: []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return []Value{NewSplice(a[0])}, nil
		}),
		BarrierPos: 1,
	})
	// THE PATTERN'S PENDING OPERAND (NUR235): a pattern that reads a
	// container's contents — a map shape, a typed list — judges the value
	// the callee receives, so a pending list or map standing at its slot is
	// EVALUATED by the dispatch before the pattern reads it. mpatq (a map
	// that must hold a:1) and lpatq (a list of Integers) are that rule;
	// rawmpatq and rawlpatq put the same patterns on slots that take their
	// operand RAW, which are exempt — the pattern judges what was written.
	// Each returns what it was handed.
	for _, fx := range []struct {
		name    string
		typ     *Type
		pattern Value
		rawList bool
		rawMap  bool
	}{
		{"mpatq", TMap, mapA1Pattern(), false, false},
		{"rawmpatq", TMap, mapA1Pattern(), false, true},
		{"lpatq", TList, NewTypedList(NewTypeLiteral(TInteger)), false, false},
		{"rawlpatq", TList, NewTypedList(NewTypeLiteral(TInteger)), true, false},
	} {
		pattern := fx.pattern
		sig := Signature{
			Params:  []FnParam{{Name: "x", Type: fx.typ, Pattern: &pattern}},
			Returns: []*Type{TAny},
			Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
				return []Value{a[0]}, nil
			}),
			BarrierPos: 1,
		}
		if fx.rawList {
			sig.NoEvalArgs = map[int]bool{0: true}
		}
		if fx.rawMap {
			sig.NoEvalMapArgs = map[int]bool{0: true}
		}
		r.Register(fx.name, sig)
	}
	// tpatq carries a TYPE-LITERAL pattern (rather than patq's concrete
	// scalar one) on a STACK slot. The distinction is load-bearing: a
	// type pattern is enforced only at stack positions, so this is the
	// shape that reaches the pattern matcher's type arm.
	r.Register("tpatq", Signature{
		Params:  []FnParam{{Name: "v", Type: TAny, Pattern: ptrTypeLit(TInteger)}},
		Returns: []*Type{TInteger},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
			return []Value{a[0]}, nil
		}),
		BarrierPos: 0,
	})
	// unifyq is the door onto UNIFICATION — the one core mechanism this
	// corpus could not reach at all. Its clients (`is`, `case`, typed defs,
	// record shapes) are basic-layer words, so nothing in a bare core
	// registry called the unifier, and the most fundamental thing core does
	// after dispatch went uncompared between the two ports. The word is a
	// FIXTURE over a mechanism core owns, exactly like __pa over the args
	// stack.
	//
	// It returns the PREDICATE half — did the two values unify. The VALUE
	// half is `meetq` below: the two were one word short while core/ts had
	// a predicate and no meet, and a question one engine cannot answer
	// pins a port gap as a language contract.
	r.Register("unifyq", Signature{
		Params:  []FnParam{{Name: "a", Type: TAny}, {Name: "b", Type: TAny}},
		Returns: []*Type{TBoolean},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			_, ok := UnifyR(a[0], a[1], reg)
			return []Value{NewBoolean(ok)}, nil
		}),
		BarrierPos: 2,
	})
	// meetq is unifyq's VALUE half: the unified value itself — the meet of
	// the two — or the fixture error `fixture_no_meet` when they do not
	// unify. The predicate cannot tell `5 tor 6` from `5` as the answer to
	// `d( 5 6 )` against `Integer`; this can.
	r.Register("meetq", Signature{
		Params:  []FnParam{{Name: "a", Type: TAny}, {Name: "b", Type: TAny}},
		Returns: []*Type{TAny},
		Impl: Go(func(a []Value, _ map[string]Value, _ []Value, reg *Registry) ([]Value, error) {
			meet, ok := UnifyR(a[0], a[1], reg)
			if !ok {
				return nil, &BoruError{Code: "fixture_no_meet", Detail: "the two values do not unify"}
			}
			return []Value{meet}, nil
		}),
		BarrierPos: 2,
	})
	// depthq is the FULL-STACK fixture: the handler receives the whole
	// resolved stack of the current paren scope and returns its complete
	// replacement, rather than N args and their replacement. One word is
	// enough to exercise the capability — the scope rule (a paren bounds
	// what it can see) is what the corpus rows actually pin.
	r.Register("depthq", Signature{
		Impl: Go(func(_ []Value, _ map[string]Value, stack []Value, _ *Registry) ([]Value, error) {
			return append(append([]Value(nil), stack...), NewInteger(int64(len(stack)))), nil
		}, FullStack()),
		BarrierPos: 0,
	})
	return r
}

// evalCoreSpec turns one row's expression into its rendered result, or into
// an "ERROR:<code>" string.
// coreSpecRun runs a `run` row's program on r and hands back what the run
// does, its error as it is.
func coreSpecRun(t *testing.T, r *Registry, prog string) ([]Value, error) {
	t.Helper()
	// A leading `def NAME <item> ;` clause installs a def BINDING before
	// the program runs, which is the only way the corpus can reach the
	// engine's def-substitution paths — nothing in the fixture
	// vocabulary binds a name. `;` ends the clause; several may stack.
	toks := coreSpecFields(prog)
	for len(toks) > 0 && toks[0] == "def" {
		var bound Value
		bound, pos := coreSpecItem(t, r, toks, 2)
		if pos >= len(toks) || toks[pos] != ";" {
			t.Fatalf("def clause for %q must end with ';'", toks[1])
		}
		r.Defs.Push(toks[1], bound)
		toks = toks[pos+1:]
	}
	eng := NewTop(r)
	if os.Getenv("CORE_PROBE_TRACE") != "" {
		// the probe's own view of a run: the tape and the pointer at
		// every step, to stderr
		eng.SetTrace(func(step, pointer int, tape []Value, note string) {
			cells := make([]string, len(tape))
			for i := range tape {
				cells[i] = CanonValue(tape[i])
			}
			fmt.Fprintf(os.Stderr, "%4d @%d  %s   %s\n", step, pointer, strings.Join(cells, " · "), note)
		})
	}
	return eng.Run(coreSpecAssemble(t, r, toks))
}

func evalCoreSpec(t *testing.T, r *Registry, expr string) string {
	t.Helper()
	kind, arg, _ := strings.Cut(expr, " ")
	render := func(vs []Value) string {
		parts := make([]string, 0, len(vs))
		for _, v := range vs {
			parts = append(parts, CanonValue(v))
		}
		return strings.Join(parts, " ")
	}
	switch kind {
	case "int":
		n, err := strconv.ParseInt(arg, 10, 64)
		if err != nil {
			t.Fatalf("int %q: %v", arg, err)
		}
		return CanonValue(NewInteger(n))
	case "bigint":
		n, ok := new(big.Int).SetString(arg, 10)
		if !ok {
			t.Fatalf("bigint %q: not a base-10 integer", arg)
		}
		return CanonValue(NewBigInteger(n))
	case "bigdec":
		d, _, err := apd.NewFromString(arg)
		if err != nil {
			t.Fatalf("bigdec %q: %v", arg, err)
		}
		return CanonValue(NewBigDecimal(d))
	case "float":
		f, err := strconv.ParseFloat(arg, 64)
		if err != nil {
			t.Fatalf("float %q: %v", arg, err)
		}
		return CanonValue(NewFloat(f))
	case "str":
		return CanonValue(NewString(arg))
	case "strx":
		return CanonValue(NewString(coreSpecUnescape(t, arg)))
	case "atomx":
		return CanonValue(NewAtom(coreSpecUnescape(t, arg)))
	case "bool":
		return CanonValue(NewBoolean(arg == "true"))
	case "none":
		return CanonValue(NewNone())
	case "end":
		return CanonValue(NewEnd())
	case "closeparen":
		return CanonValue(NewCloseParen())
	case "dispatchmod":
		return CanonValue(NewDispatchMod(DispatchModInfo{Val: arg == "v", Quote: arg == "q"}))
	case "typedlist":
		toks := coreSpecFields(arg)
		child := coreSpecToken(toks[0])
		var elems []Value
		for _, tok := range toks[1:] {
			elems = append(elems, coreSpecToken(tok))
		}
		return CanonValue(NewTypedListWithElements(child, elems))
	case "typedmap":
		toks := coreSpecFields(arg)
		child := coreSpecToken(toks[0])
		var entries []ChildEntry
		for _, tok := range toks[1:] {
			k, v, _ := strings.Cut(tok, ":")
			entries = append(entries, ChildEntry{Key: k, Value: coreSpecToken(v)})
		}
		return CanonValue(NewTypedMapWithEntries(child, entries))
	case "typelit":
		tl, ok := coreSpecTypeLit(arg)
		if !ok {
			t.Fatalf("typelit %q: not a corpus-known type name", arg)
		}
		return CanonValue(tl)
	case "list":
		return CanonValue(NewList(coreSpecAssemble(t, r, coreSpecFields(arg))))
	case "run":
		out, err := coreSpecRun(t, r, arg)
		if err != nil {
			var be *BoruError
			if errors.As(err, &be) {
				return "ERROR:" + be.Code
			}
			return "ERROR:non_boru:" + err.Error()
		}
		return render(out)
	case "runsteps":
		// `runsteps N <program>`: the `run` row's program, on a run whose
		// steps the host bounds at N, every scope's together (NUR529,
		// Registry.SetRunStepLimit).
		n, prog, _ := strings.Cut(arg, " ")
		limit, err := strconv.Atoi(n)
		if err != nil || limit < 1 {
			t.Fatalf("runsteps %q: the count must be a positive integer", n)
		}
		r.SetRunStepLimit(limit)
		return evalCoreSpec(t, r, "run "+prog)
	}
	t.Fatalf("unknown expression kind %q", kind)
	return ""
}

// coreSpecDivergentFile is the parity DEBT and has a different column shape,
// so TestCoreSpec skips it and TestCoreSpecDivergent reads it instead.
const coreSpecDivergentFile = "divergent.tsv"

// patqPattern is the concrete-scalar pattern on patq's only slot.
// FnParam.Pattern is a *Value, so it needs an addressable one.
func patqPattern() *Value {
	v := NewInteger(7)
	return &v
}

// mapA1Pattern is the map pattern {a:1}: a map that holds a:1 (and, the
// match being open, anything else beside it).
func mapA1Pattern() Value {
	m := NewOrderedMap()
	m.Set("a", NewInteger(1))
	return NewMap(m)
}

func TestCoreSpec(t *testing.T) {
	entries, err := os.ReadDir(fromRepo(t, coreSpecDir))
	if err != nil {
		t.Fatalf("read %s: %v", coreSpecDir, err)
	}
	total := 0
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".tsv") || e.Name() == coreSpecDivergentFile {
			continue
		}
		path := filepath.Join(coreSpecDir, e.Name())
		rows := parseCoreSpec(t, path)
		t.Run(strings.TrimSuffix(e.Name(), ".tsv"), func(t *testing.T) {
			for _, row := range rows {
				total++
				got := evalCoreSpec(t, coreSpecRegistry(t), row.expr)
				if got != row.expected {
					t.Errorf("%s:%d  %s\n  got  %s\n  want %s\n  (%s)",
						row.file, row.line, row.expr, got, row.expected, row.note)
				}
			}
		})
	}
	if total == 0 {
		t.Fatal("core/spec produced no rows — the corpus is not being read")
	}
	t.Logf("core/spec: %d rows", total)
}

// TestCoreProbe is the Go half of scripts/core-probe.sh — a developer probe,
// not a gate. It renders each candidate expression exactly as evalCoreSpec
// does, so a probe result can be pasted straight into a corpus file. Without
// CORE_PROBE_IN set it is a no-op, so `go test ./...` is unaffected.
//
// Why a probe at all: a corpus row is only honest if BOTH engines were asked
// before it was written down. The row's `expected` is still the CONTRACT —
// this corpus is a spec, not a differential — but a row neither engine
// produces should be a deliberate red row, not a surprise.
func TestCoreProbe(t *testing.T) {
	in, out := os.Getenv("CORE_PROBE_IN"), os.Getenv("CORE_PROBE_OUT")
	if in == "" || out == "" {
		t.Skip("CORE_PROBE_IN / CORE_PROBE_OUT unset — probe is opt-in")
	}
	src, err := os.ReadFile(in) //nolint:gosec // developer probe, path from env
	if err != nil {
		t.Fatalf("open %s: %v", in, err)
	}
	var b strings.Builder
	for _, line := range strings.Split(strings.TrimRight(string(src), "\n"), "\n") {
		if line == "" {
			continue
		}
		// A line the notation cannot read fails ITS subtest and answers
		// NOTATION, as the Lean probe answers it; the lines after it are
		// still evaluated, and the file is still written.
		got := "NOTATION"
		t.Run("line", func(st *testing.T) {
			// a truncated form can run the notation's reader off its tokens
			defer func() {
				if recover() != nil {
					got = "NOTATION"
				}
			}()
			got = evalCoreSpec(st, coreSpecRegistry(st), line)
		})
		b.WriteString(got)
		b.WriteByte('\n')
	}
	if err := os.WriteFile(out, []byte(b.String()), 0o600); err != nil {
		t.Fatalf("write %s: %v", out, err)
	}
}

// TestCoreSpecDivergent pins the Go side of every recorded core-level
// divergence, and fails a row that has STOPPED diverging — a fixed divergence
// must move to the spec file it belongs in, not sit here looking like debt.
// core/ts/src/corespec.test.ts asserts the other column from the same file,
// so both suites stay green while the difference stays visible. Same
// discipline as parser/spec/divergent.tsv.
func TestCoreSpecDivergent(t *testing.T) {
	path := filepath.Join(fromRepo(t, coreSpecDir), coreSpecDivergentFile)
	rows := parseCoreSpec(t, path)
	if len(rows) == 0 {
		// The debt is paid. Kept as a live assertion rather than deleted:
		// the file is the ratchet, so a NEW divergence has to be added here
		// deliberately instead of quietly landing as a changed expectation
		// somewhere else.
		t.Log("divergent.tsv: empty — core/go and core/ts agree on every corpus expression")
		return
	}
	for _, row := range rows {
		// parseCoreSpec puts column 2 in expected and column 3 in note; for
		// this file those are the go and ts columns.
		wantGo, wantTS := row.expected, row.note
		if wantGo == wantTS {
			t.Errorf("%s:%d: %q: go and ts columns are identical — move this row out of divergent.tsv",
				row.file, row.line, row.expr)
			continue
		}
		// A registry of its own per row, as TestCoreSpec gives each: one
		// shared across the file let a row's `def` clauses stack onto the
		// next row's, so a name defined in two rows had two definitions in
		// the second.
		if got := evalCoreSpec(t, coreSpecRegistry(t), row.expr); got != wantGo {
			t.Errorf("%s:%d: %q (go column)\n  want: %s\n  got : %s",
				row.file, row.line, row.expr, wantGo, got)
		}
	}
	t.Logf("core/spec divergent: %d rows", len(rows))
}

// TestCoreSpecTailCallsUnobservable holds the kernel's tail-call elision to
// its contract: it changes what a deep chain of calls COSTS, never what a
// program answers. Every corpus row is evaluated a second time with elision
// switched off (Registry.TCO.Disable, the diagnostic switch) and must give
// the answer the row records — the answer of plain nesting, which is also
// what the Lean specification computes: its machine nests every call and
// has no elision to get wrong.
//
// The second assertion keeps the first from going vacuous: the corpus must
// actually reach both forms of elision — the full replacement of a clean
// frame and the shell variant that keeps the caller's parens and return
// check — or the comparison is between two runs that nested alike.
//
// NUR407 is where the contract does not hold today: a callee that unbinds
// its own parameter reads the caller's binding of that name under nesting,
// and the caller's is already gone under elision. The ledger pins those
// rows with the nested answer in its ts column (core/ts only nests), and
// this test holds them to exactly that — elided, the go column; nested,
// the ts column — and to their number, so the fix has to take them out.
const coreSpecNUR407Rows = 2

func TestCoreSpecTailCallsUnobservable(t *testing.T) {
	entries, err := os.ReadDir(fromRepo(t, coreSpecDir))
	if err != nil {
		t.Fatalf("read %s: %v", coreSpecDir, err)
	}
	var detected, elided, replaced int64
	total, observable := 0, 0
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".tsv") {
			continue
		}
		ledger := e.Name() == coreSpecDivergentFile
		// parseCoreSpec puts column 2 in expected: the contract in a shared
		// file, the go column in the ledger — where column 3, its note
		// field, is the ts column.
		for _, row := range parseCoreSpec(t, filepath.Join(coreSpecDir, e.Name())) {
			total++
			on := coreSpecRegistry(t)
			if got := evalCoreSpec(t, on, row.expr); got != row.expected {
				// TestCoreSpec and TestCoreSpecDivergent report this row;
				// here it would only be noise
				continue
			}
			detected += on.TCO.Detected
			elided += on.TCO.Elided
			replaced += on.TCO.Replaced
			off := coreSpecRegistry(t)
			off.TCO.Disable = true
			if got := evalCoreSpec(t, off, row.expr); got != row.expected {
				if ledger && got == row.note {
					// NUR407: nested, the row answers as its ts column
					observable++
				} else {
					t.Errorf("%s:%d  %s\n  with elision    %s\n  without elision %s",
						row.file, row.line, row.expr, row.expected, got)
				}
			}
			if off.TCO.Elided+off.TCO.Replaced != 0 {
				t.Errorf("%s:%d  %s: elision ran with the switch off", row.file, row.line, row.expr)
			}
		}
	}
	if total == 0 {
		t.Fatal("core/spec produced no rows — the corpus is not being read")
	}
	if observable != coreSpecNUR407Rows {
		t.Errorf("elision changes the answer of %d ledger rows, want %d (NUR407): a row it no longer changes leaves %s, and a new one is a new defect",
			observable, coreSpecNUR407Rows, coreSpecDivergentFile)
	}
	if elided == 0 || replaced == 0 {
		t.Errorf("the corpus no longer reaches both forms of elision (shell %d, full replacement %d, of %d tail calls detected): the comparison above proves nothing",
			elided, replaced, detected)
	}
	t.Logf("core/spec: %d rows; %d tail calls detected, %d elided to a shell, %d replaced", total, detected, elided, replaced)
}

// ptrTypeLit is the addressable type literal FnParam.Pattern wants.
func ptrTypeLit(t *Type) *Value {
	v := NewTypeLiteral(t)
	return &v
}
