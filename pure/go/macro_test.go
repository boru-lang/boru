package pure

import (
	"errors"
	"slices"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The macro words on pure's own registry, as a host that opts in to them
// runs them (InstallMacro): gensym; macro, its template escapes and
// macroexpand; and mini, parse and emit over the namespaces a module's
// import binds, or over a fn value. The namespaces here are stand-ins
// whose exports answer what they were given, so a test reads where the
// expansion put each operand. lang's corpus runs the same words over the
// real modules (lang/spec/macro.tsv, module-minilang.tsv,
// module-parselang.tsv, module-emitlang.tsv).

// macroWords is opsReg with the macro words.
func macroWords(t *testing.T) *core.Registry {
	t.Helper()
	r := opsReg(t)
	if err := InstallMacro(r); err != nil {
		t.Fatal(err)
	}
	return r
}

// macroFns are the stand-in exports, by name:
//
//   - up is a mini-language of the value shape, [src opts] → [src opts];
//   - flt is one of the filter shape, [src opts subject] → [src opts
//     subject];
//   - p is a parser, [source opts] → [source opts];
//   - e and auto are emitters, [value opts] → their name and
//     [value opts] as text;
//   - badmini, badparse and bademit are of the wrong shape for their word:
//     an Integer source, no return, a String value.
func macroFns(t *testing.T) map[string]core.Value {
	t.Helper()
	param := func(name string, ty *core.Type) core.FnParam { return core.FnParam{Name: name, Type: ty} }
	src, opts := param("src", core.TString), param("opts", core.TMap)
	anyOut, strOut := []*core.Type{core.TAny}, []*core.Type{core.TString}
	return map[string]core.Value{
		"up":       fnParams(t, []core.FnParam{src, opts}, anyOut, "[src opts]"),
		"flt":      fnParams(t, []core.FnParam{src, opts, param("subject", core.TString)}, anyOut, "[src opts subject]"),
		"p":        fnParams(t, []core.FnParam{param("source", core.TString), opts}, anyOut, "[source opts]"),
		"e":        fnParams(t, []core.FnParam{param("value", core.TAny), opts}, strOut, "'e' add ([value opts] canon)"),
		"auto":     fnParams(t, []core.FnParam{param("value", core.TAny), opts}, strOut, "'auto' add ([value opts] canon)"),
		"badmini":  fnParams(t, []core.FnParam{param("n", core.TInteger), opts}, anyOut, "n"),
		"badparse": fnParams(t, []core.FnParam{param("source", core.TString), opts}, nil, ""),
		"bademit":  fnParams(t, []core.FnParam{param("value", core.TString), opts}, strOut, "value"),
	}
}

// macroReg is macroWords with the stand-ins bound: MiniLang exports up as
// the kind up and flt as the kind flt, ParseLang exports p as the kind p,
// and EmitLang exports e as the kind e and auto as emit's auto form; M
// exports every stand-in under its own name, for the value forms read in
// place (M.up/v); dbl, ff, pf, ef, badm, badp and bade name up, flt, p,
// e, badmini, badparse and bademit; twice and spl are macros, twice e
// for e add e and spl xs for xs spliced; and opts is a Map.
func macroReg(t *testing.T) *core.Registry {
	t.Helper()
	r := macroWords(t)
	fns := macroFns(t)
	namespace := func(name string, exports ...string) {
		fields := core.NewOrderedMap()
		for i := 0; i < len(exports); i += 2 {
			fields.Set(exports[i], fns[exports[i+1]])
		}
		r.Defs.Push(name, testModuleNamespace(name, fields, core.Value{}))
	}
	namespace("MiniLang", "lang_up", "up", "lang_flt", "flt")
	namespace("ParseLang", "parse_p", "p")
	namespace("EmitLang", "emit_e", "e", "emit_auto", "auto")
	namespace("M", "up", "up", "flt", "flt", "p", "p", "e", "e",
		"badmini", "badmini", "badparse", "badparse", "bademit", "bademit")
	for name, fn := range map[string]string{
		"dbl": "up", "ff": "flt", "pf": "p", "ef": "e",
		"badm": "badmini", "badp": "badparse", "bade": "bademit",
	} {
		r.Defs.Push(name, fns[fn])
	}
	r.Defs.Push("twice", macroOf(t, r, "[[e] [quote [unquote e add unquote e]]]"))
	r.Defs.Push("spl", macroOf(t, r, "[[xs] [quote [splice xs]]]"))
	r.Defs.Push("opts", valueOf(t, r, "{k:9}"))
	return r
}

// macroOf is the macro `macro <spec>` builds on r.
func macroOf(t *testing.T, r *core.Registry, spec string) core.Value {
	t.Helper()
	m := valueOf(t, r, "macro "+spec)
	if fd, ok := m.Data().(*core.FnDefInfo); !ok || !fd.Macro {
		t.Fatalf("macro %s = %v, want a macro", spec, core.Canon([]core.Value{m}))
	}
	return m
}

// wantOutcome checks what src does on r: its result stack in canonical
// form, or, for a want that starts ERROR:, an error whose text holds the
// rest.
func wantOutcome(t *testing.T, r *core.Registry, src, want string) {
	t.Helper()
	got := evalOn(t, r, src)
	if text, isErr := strings.CutPrefix(want, "ERROR:"); isErr {
		if !strings.HasPrefix(got, "ERROR:") || !strings.Contains(got, text) {
			t.Errorf("%s = %s, want an error with %q", src, got, text)
		}
		return
	}
	if got != want {
		t.Errorf("%s = %s, want %s", src, got, want)
	}
}

// The macro words run on pure's registry alone. gensym counts per
// registry; a macro expands where it is called, and macroexpand answers
// the expansion; unquote and splice are a template's and are refused
// outside one. mini, parse and emit each run over a kind of the namespace,
// a fn bound to a name and a fn read in place, with options and without,
// and refuse a fn of the wrong shape and a kind no namespace exports.
func TestMacroWordsRunOnPure(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"gensym", "tmp$g1/q"},
		{"[gensym gensym]", "[tmp$g1/q tmp$g2/q]"},
		{"twice 5", "10"},
		{"macroexpand (twice 5)", "[5 add 5]"},
		{"macroexpand (spl [1 2])", "[1 2]"},
		{"macroexpand (nope 5)", "ERROR: [boru/macroexpand_error]: macroexpand: undefined macro nope"},
		{"macro [[a]]", "ERROR: [boru/macro_error]: macro: expected [[params] [body]] (2 elements), got 1"},
		{"macro [a [b]]", "ERROR: [boru/macro_error]: macro: params must be a list of names"},
		{"macro [[] [b]]", "ERROR: [boru/macro_error]: macro: needs at least one parameter"},
		{"unquote 5", "ERROR: [boru/unquote_error]: unquote: only valid inside a macro template"},
		{"splice [1]", "ERROR: [boru/splice_error]: splice: only valid inside a macro template"},

		{"mini up 'ab'", "['ab' {}]"},
		{"mini up 'ab' {k:1}", "['ab' {k:1}]"},
		{"'x' mini flt 'ab'", "['ab' {} 'x']"},
		{"mini flt 'ab'", "fn [[__mini_subject:String][Any][__mini_subject MiniLang dot lang_flt 'ab' {}]]"},
		{"mini dbl 'ab' {k:2}", "['ab' {k:2}]"},
		{"'y' mini ff 'ab'", "['ab' {} 'y']"},
		{"mini M.up/v 'ab'", "['ab' {}]"},
		{"'z' mini M.flt/v 'ab' {k:3}", "['ab' {k:3} 'z']"},
		{"mini badm 'ab'", "ERROR: [boru/mini_bad_signature]: mini: every signature must start with the standard prefix [src:String opts:Map …]"},
		{"mini M.badmini/v 'ab'", "ERROR: [boru/mini_bad_signature]: mini: every signature must start with the standard prefix"},
		{"mini nope 'ab'", `ERROR: [boru/mini_unknown_lang]: mini: no mini-language "nope" is registered`},

		{"parse p 'x'", "['x' {}]"},
		{"parse p {k:1} 'x'", "['x' {k:1}]"},
		{"parse pf 'x'", "['x' {}]"},
		{"parse M.p/v 'x'", "['x' {}]"},
		{"parse M.p/v {k:2} 'x'", "['x' {k:2}]"},
		{"parse badp 'x'", "ERROR: [boru/parse_bad_signature]: parse: every signature must declare exactly one return (a parser yields one result)"},
		{"parse M.badparse/v 'x'", "ERROR: [boru/parse_bad_signature]: parse: every signature must declare exactly one return"},
		{"parse nope 'x'", `ERROR: [boru/parse_unknown_lang]: parse: no parser "nope" is registered`},

		{"emit e {a:1}", "'e[{a:1} {}]'"},
		{"emit e {k:1} {a:1}", "'e[{a:1} {k:1}]'"},
		{"emit {a:1}", "'auto[{a:1} {}]'"},
		{"emit {k:1} {a:1}", "'auto[{a:1} {k:1}]'"},
		{"emit opts", "'auto[{k:9} {}]'"},
		{"emit opts {a:1}", "'auto[{a:1} {k:9}]'"},
		{"emit ef {a:1}", "'e[{a:1} {}]'"},
		{"emit M.e/v {k:1} {a:1}", "'e[{a:1} {k:1}]'"},
		{"emit bade {a:1}", "ERROR: [boru/emit_bad_signature]: emit: the first parameter must be value:Any so the emitter accepts every value"},
		{"emit M.bademit/v {a:1}", "ERROR: [boru/emit_bad_signature]: emit: the first parameter must be value:Any"},
		{"emit nope {a:1}", `ERROR: [boru/emit_unknown_lang]: emit: no emitter "nope" is registered`},
	} {
		wantOutcome(t, macroReg(t), c.src, c.want)
	}
}

// A kind's module may give mini a compile hook for the kind (core's
// Registry.SetMiniCompileHook). At run time, over a concrete source, the
// call splices what the hook answers in place of the standard call — for
// a filter kind, as the body of the partial — and the hook is given the
// source and the options. A hook that answers nil leaves the standard
// call, and a hook's failure is the call's.
func TestMiniRunsACompileHook(t *testing.T) {
	var gotSrc, gotOpts string
	hook := func(answer []core.Value, fail error) core.MiniCompileHook {
		return func(src string, opts core.Value, _ *core.Registry) ([]core.Value, error) {
			gotSrc, gotOpts = src, core.Canon([]core.Value{opts})
			return answer, fail
		}
	}
	for _, c := range []struct {
		kind      string
		hook      core.MiniCompileHook
		src, want string
		opts      string
	}{
		{"up", hook([]core.Value{core.NewString("hooked")}, nil), "mini up 'ab' {k:1}", "'hooked'", "{k:1}"},
		{"up", hook(nil, nil), "mini up 'ab'", "['ab' {}]", "{}"},
		{"flt", hook([]core.Value{core.NewWord("size")}, nil), "'xyz' mini flt 'ab'", "3", "{}"},
		{"up", hook(nil, errors.New("the hook fails")), "mini up 'ab'", "ERROR:the hook fails", "{}"},
	} {
		gotSrc, gotOpts = "", ""
		r := macroReg(t)
		r.SetMiniCompileHook(c.kind, c.hook)
		wantOutcome(t, r, c.src, c.want)
		if gotSrc != "ab" || gotOpts != c.opts {
			t.Errorf("%s: the hook is given %q and %s, want 'ab' and %s", c.src, gotSrc, gotOpts, c.opts)
		}
	}
}

// A check pass stays on the standard call: the kind's hook does not run
// under analysis.
func TestMiniLeavesItsHookToTheRun(t *testing.T) {
	r := macroReg(t)
	ran := false
	r.SetMiniCompileHook("up", func(string, core.Value, *core.Registry) ([]core.Value, error) {
		ran = true
		return []core.Value{core.NewString("hooked")}, nil
	})
	defer r.Check.Begin()()
	out, err := miniHandler([]core.Value{core.NewAtom("up"), core.NewString("ab")}, nil, nil, r)
	if err != nil || ran {
		t.Fatalf("mini under analysis: %v, the hook ran: %v", err, ran)
	}
	if got := splicedWords(t, out); !slices.Equal(got, []string{"MiniLang", "dot", "lang_up"}) {
		t.Errorf("mini under analysis splices the words %v, want the standard call's", got)
	}
}

// splicedWords are the names of the words in the one splice out holds.
func splicedWords(t *testing.T, out []core.Value) []string {
	t.Helper()
	if len(out) != 1 {
		t.Fatalf("%s: want one splice", core.Canon(out))
	}
	sp, err := core.AsSplice(&out[0])
	if err != nil {
		t.Fatal(err)
	}
	toks, err := core.RequireConcreteList(sp.Data, "splice")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tok := range toks.Slice() {
		if w, err := core.AsWord(&tok); err == nil {
			names = append(names, w.Name)
		}
	}
	return names
}

// macroHandlers are the handlers of the words that expand over a kind or a
// fn value, by word.
var macroHandlers = []struct {
	word    string
	handler func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error)
}{
	{"mini", miniHandler},
	{"parse", parseHandler},
	{"emit", emitHandler},
}

// expand runs the word's handler under analysis over [lead 'x'].
func expand(t *testing.T, r *core.Registry, handler func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error), lead core.Value) ([]core.Value, error) {
	t.Helper()
	return handler([]core.Value{lead, core.NewString("x")}, nil, nil, r)
}

// degraded reports whether out is the one dynamic value a word answers
// where its expansion cannot be read, and r's pass holds the advisory
// that says so for word.
func degraded(r *core.Registry, word string, out []core.Value) bool {
	if len(out) != 1 || !core.IsDynamic(&out[0]) {
		return false
	}
	for _, d := range r.Check.Diagnostics {
		if d.Code == "macro_not_expandable" && d.Word == word {
			return true
		}
	}
	return false
}

// Under analysis a leading operand the pass knows only as dynamic(Any), or
// as an Atom it cannot read, may be a fn or a kind: mini, parse and emit
// degrade to a dynamic value, with the advisory. An operand of another
// type is neither, and mini and parse refuse it as the run would; emit
// takes it as the options of its auto form.
func TestMacroWordsDegradeOverAGradualOperand(t *testing.T) {
	for _, w := range macroHandlers {
		for _, lead := range []core.Value{core.NewDynamicCarrier(core.TAny), core.NewCarrier(core.TAtom)} {
			r := macroReg(t)
			end := r.Check.Begin()
			out, err := expand(t, r, w.handler, lead)
			if err != nil || !degraded(r, w.word, out) {
				t.Errorf("%s over %v: %v, %v; want a dynamic value and the advisory", w.word, core.Canon([]core.Value{lead}), core.Canon(out), err)
			}
			end()
		}
		r := macroReg(t)
		end := r.Check.Begin()
		out, err := expand(t, r, w.handler, core.NewCarrier(core.TInteger))
		switch {
		case w.word == "emit":
			if err != nil || len(out) != 1 || !core.IsSplice(&out[0]) {
				t.Errorf("emit over an Integer: %v, %v; want the auto form's splice", core.Canon(out), err)
			}
		case err == nil || !strings.Contains(err.Error(), "the kind must be a literal name"):
			t.Errorf("%s over an Integer: %v, %v; want the literal-name refusal", w.word, core.Canon(out), err)
		}
		end()
	}
}

// Under analysis a name def-bound to a computed fn has no binding the pass
// reads: the def records the fn's carrier in the pass's table
// (core.NoteCheckFnCarrierBind), and mini, parse and emit look the name
// up there. A carrier degrades, with the advisory; a fn the table holds is
// expanded as the value form is. Either way the name is used.
func TestMacroWordsReadThePassTable(t *testing.T) {
	fns := macroFns(t)
	for _, w := range macroHandlers {
		r := macroReg(t)
		end := r.Check.Begin()
		core.NoteCheckFnCarrierBind(r, "g", core.NewCarrier(core.TFunction))
		out, err := expand(t, r, w.handler, core.NewAtom("g"))
		if err != nil || !degraded(r, w.word, out) || !r.Check.DefsUsed["g"] {
			t.Errorf("%s over a computed fn's carrier: %v, %v, used %v; want a dynamic value, the advisory and the use", w.word, core.Canon(out), err, r.Check.DefsUsed["g"])
		}
		end()

		r = macroReg(t)
		end = r.Check.Begin()
		fn := map[string]string{"mini": "up", "parse": "p", "emit": "e"}[w.word]
		core.NoteCheckFnCarrierBind(r, "g", fns[fn])
		out, err = expand(t, r, w.handler, core.NewAtom("g"))
		if err != nil || len(out) != 1 || !core.IsSplice(&out[0]) || !r.Check.DefsUsed["g"] {
			t.Errorf("%s over a fn in the table: %v, %v, used %v; want the value form's splice and the use", w.word, core.Canon(out), err, r.Check.DefsUsed["g"])
		}
		end()
	}
}

// Under analysis a name bound to a fn carrier — a parameter, a computed
// parser — is a parser at run time that the pass cannot expand: parse
// degrades, with the advisory. (mini's and emit's are in
// macro_minemitfn_test.go.) Outside analysis a Function type literal bound
// to the name is no parser, and the kind is unknown.
func TestParseOverANameBoundToACarrier(t *testing.T) {
	r := macroReg(t)
	end := r.Check.Begin()
	r.Defs.Push("q", core.NewCarrier(core.TFunction))
	out, err := expand(t, r, parseHandler, core.NewAtom("q"))
	if err != nil || !degraded(r, "parse", out) || !r.Check.DefsUsed["q"] {
		t.Errorf("parse over a carrier binding: %v, %v; want a dynamic value, the advisory and the use", core.Canon(out), err)
	}
	end()

	r = macroReg(t)
	r.Defs.Push("q", core.NewTypeLiteral(core.TFunction))
	if _, err := expand(t, r, parseHandler, core.NewAtom("q")); err == nil || !strings.Contains(err.Error(), `no parser "q" is registered`) {
		t.Errorf("parse over a Function type literal: %v, want the unknown-kind refusal", err)
	}
}

// Under analysis with no namespace bound for the word — the import may be
// outside the fragment the pass checks — a kind it cannot find degrades
// to a dynamic value (mini and parse say so). With the namespace bound, a
// kind it does not export is the error it is at run time.
func TestMacroWordsUnderAnalysisWithoutTheImport(t *testing.T) {
	for _, w := range macroHandlers {
		r := macroWords(t)
		end := r.Check.Begin()
		out, err := expand(t, r, w.handler, core.NewAtom("nope"))
		if err != nil || len(out) != 1 || !core.IsDynamic(&out[0]) {
			t.Errorf("%s without its namespace: %v, %v; want a dynamic value", w.word, core.Canon(out), err)
		}
		if w.word != "emit" && !degraded(r, w.word, out) {
			t.Errorf("%s without its namespace records no advisory", w.word)
		}
		end()

		r = macroReg(t)
		end = r.Check.Begin()
		if _, err := expand(t, r, w.handler, core.NewAtom("nope")); err == nil || !strings.Contains(err.Error(), "_unknown_lang") {
			t.Errorf("%s with its namespace, over an unknown kind: %v; want the unknown-kind refusal", w.word, err)
		}
		end()
	}
}

// The contracts a fn value meets to serve each word, read over its own
// signatures: a parser opens [source:String|Any opts:Map …] and declares
// one return; a mini-language opens [src:String opts:Map …], and is of the
// filter shape when every signature takes exactly one input more; an
// emitter is [value:Any opts:Map …] → [String …].
func TestLangFnContracts(t *testing.T) {
	sig := func(returns []*core.Type, params ...*core.Type) core.FnSig {
		ps := make([]core.FnParam, len(params))
		for i, p := range params {
			ps[i] = core.FnParam{Name: "p", Type: p}
		}
		return core.FnSig{Params: ps, Returns: returns}
	}
	fn := func(sigs ...core.FnSig) core.FnDefInfo { return core.FnDefInfo{Signatures: sigs} }
	str, anyT, mapT, intT := core.TString, core.TAny, core.TMap, core.TInteger
	one, none, strOut := []*core.Type{anyT}, []*core.Type(nil), []*core.Type{str}

	for _, c := range []struct {
		name string
		got  string
		want string
	}{
		{"parser of one param", ParseLangFnSigWhy(fn(sig(one, str))), "every signature must start [source:String opts:Map …]"},
		{"parser over an Integer", ParseLangFnSigWhy(fn(sig(one, intT, mapT))), "every signature must start [source:String opts:Map …]"},
		{"parser without a return", ParseLangFnSigWhy(fn(sig(none, str, mapT))), "every signature must declare exactly one return (a parser yields one result)"},
		{"parser over Any", ParseLangFnSigWhy(fn(sig(one, anyT, mapT), sig(one, str, mapT, intT))), ""},
		{"mini over an Integer", MiniLangFnSigWhy(fn(sig(one, intT, mapT))), "every signature must start with the standard prefix [src:String opts:Map …]"},
		{"mini", MiniLangFnSigWhy(fn(sig(one, str, mapT))), ""},
		{"emitter of one param", EmitLangFnSigWhy(fn(sig(strOut, anyT))), "every signature must start [value:Any opts:Map …] and return a value"},
		{"emitter over a String", EmitLangFnSigWhy(fn(sig(strOut, str, mapT))), "the first parameter must be value:Any so the emitter accepts every value"},
		{"emitter without options", EmitLangFnSigWhy(fn(sig(strOut, anyT, intT))), "every signature must start [value:Any opts:Map …] and return a String"},
		{"emitter without a return", EmitLangFnSigWhy(fn(sig(none, anyT, mapT))), "every signature must return a String (emit is value→string)"},
		{"emitter of an Integer", EmitLangFnSigWhy(fn(sig([]*core.Type{intT}, anyT, mapT))), "every signature must return a String (emit is value→string)"},
		{"emitter", EmitLangFnSigWhy(fn(sig(strOut, anyT, mapT))), ""},
	} {
		if c.got != c.want {
			t.Errorf("%s: %q, want %q", c.name, c.got, c.want)
		}
	}

	for _, c := range []struct {
		name string
		fn   core.FnDefInfo
		want bool
	}{
		{"filter", fn(sig(one, str, mapT, str)), true},
		{"value and filter", fn(sig(one, str, mapT), sig(one, str, mapT, str)), false},
		{"value", fn(sig(one, str, mapT)), false},
	} {
		if got := MiniLangFnFilterShaped(c.fn); got != c.want {
			t.Errorf("%s: filter-shaped %v, want %v", c.name, got, c.want)
		}
	}
}
