package native

import (
	"strings"
	"testing"
)

// Wave-4 coverage for the wide tail: filter in its three forms, raise and
// the Error value's fields as programs of the whole language (the words
// are pure's, pure/go/filter.go and raise.go), native_fileinfo.go
// (__folder/__file), and the small helpers (the StreamKind type,
// valueToMap).

func TestW4FilterBodyForm(t *testing.T) {
	w3MiscWant(t, `filter [2 gt] [1 2 3 4]`, `[3 4]`)
	w3MiscWant(t, `filter [0 gt] []`, `[]`)
	w3MiscWant(t, `{a:1 b:5 c:3} filter [gt 2]`, `{b:5 c:3}`)
	// Loud errors: no result, non-Boolean result, non-collection input.
	w3MiscErr(t, `filter [drop] [1]`, "produced no result")
	w3MiscErr(t, `filter [1 add] [1]`, "must produce a Boolean")
	w3MiscErr(t, `filter [1 add] {a:1}`, "must produce a Boolean")
	w3MiscErr(t, `filter [drop] {a:1}`, "produced no result")
	w3MiscErr(t, `filter [2 gt] 5`, "expects a concrete list or map")
}

func TestW4FilterLensForm(t *testing.T) {
	w3MiscWant(t, `filter $.on [{n:"a" on:true} {n:"b" on:false} {n:"c" on:true}] size`, `2`)
	w3MiscWant(t, `filter $.ok {a:{ok:true} b:{ok:false}} keys`, `['a']`)
	// A lens that reads a non-Boolean keeps nothing.
	w3MiscWant(t, `filter $.n [{n:1} {n:2}]`, `[]`)
	w3MiscErr(t, `filter $.x 5`, "lens form expects a concrete list or map")
}

func TestW4FilterFunctionForm(t *testing.T) {
	w3MiscWant(t, `filter ([p:Any] => [p.value gt 3]) [1 2 3 4 5]`, `[4 5]`)
	w3MiscWant(t, `filter ([p:Any] => [p.value gt 0]) []`, `[]`)
	w3MiscWant(t, `filter ([kv:KeyVal] => [kv.v gt 2]) {a:1 b:5 c:3}`, `{b:5 c:3}`)
	// A non-Boolean map predicate is a loud error; an arity-mismatched
	// callback has no matching signature.
	w3MiscErr(t, `{a:1 b:5} filter ([kv:KeyVal] => [kv.v])`, "must produce a Boolean")
	w3MiscErr(t, `{a:1} filter ([kv:KeyVal] => [kv.v drop])`, "produced no result")
	w3MiscErr(t, `filter ([a:Integer b:Integer] => [true]) [1]`, "no matching callback signature")
	w3MiscErr(t, `filter ([p:Any] => [w4-no-such-word]) [1]`, "callback error")
}

// ---- raise + Error field access ----------------------------------------------

func TestW4RaiseForms(t *testing.T) {
	w3MiscErr(t, `raise "boom"`, "user_error")
	w3MiscErr(t, `raise bad_input "expected a list"`, "bad_input")
	w3MiscErr(t, `raise {code: nope/q, message: "m"}`, "nope")
	w3MiscErr(t, `raise {code: "strcode", message: "m"}`, "strcode")
	w3MiscErr(t, `raise {message: "no code"}`, "raise_error")
	w3MiscErr(t, `raise {code: 42, message: "m"}`, "code must be an atom or string")
	w3MiscErr(t, `raise {code: ok/q, message: 42}`, "message must be a string")
}

func TestW4ErrorFieldAccess(t *testing.T) {
	w3MiscWant(t, `def e (do [raise bad_input "nope"]) e dot code`, `bad_input/q`)
	w3MiscWant(t, `def e (do [raise bad_input "nope"]) e.message`, `'nope'`)
	w3MiscWant(t, `def e (do [raise {code: too_big/q, message: "m", got: 42}]) e dot got`, `42`)
	w3MiscWant(t, `def e (do [raise "x"]) e dot nothere`, `None`)
	// String-key get on an Error value.
	w3MiscWant(t, `def e (do [raise "x"]) e "message" get`, `'x'`)
	w3MiscWant(t, `def e (do [raise "x"]) e "code" get`, `user_error/q`)
}

// ---- file info: __folder / __file ---------------------------------------------

func TestW4FileInfoWords(t *testing.T) {
	r := w3TypeReg()
	r.BaseFile = "/tmp/mods/m.boru"
	w3TypeWantReg := func(src, want string) {
		t.Helper()
		got, err := w3Run(t, r, src)
		if err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		if got != want {
			t.Errorf("%q = %q, want %q", src, got, want)
		}
	}
	w3TypeWantReg(`__file`, `'m.boru'`)
	got, err := w3Run(t, r, `__folder`)
	if err != nil || !strings.Contains(got, "mods") {
		t.Errorf("__folder = %q (%v)", got, err)
	}

	// BaseDir fallback (no BaseFile), relative directory.
	r2 := w3TypeReg()
	r2.BaseDir = "relmods/sub"
	out, err := srcFolderHandler(nil, nil, nil, r2)
	if err != nil || len(out) != 1 {
		t.Fatalf("srcFolderHandler: %v", err)
	}
	if got := Canon(out); !strings.Contains(got, "relmods") {
		t.Errorf("relative folder = %q", got)
	}
	// No source location at all: empty Path / empty String, never an error.
	r3 := w3TypeReg()
	if out, err := srcFolderHandler(nil, nil, nil, r3); err != nil || len(out) != 1 {
		t.Errorf("empty folder: %v %v", out, err)
	}
	if out, err := srcFileHandler(nil, nil, nil, r3); err != nil || Canon(out) != `''` {
		t.Errorf("empty file = %q (%v)", Canon(out), err)
	}
	// splitPathSegments drops empties and the leading separator.
	if got := splitPathSegments("/a//b/c/"); len(got) != 3 || got[0] != "a" || got[2] != "c" {
		t.Errorf("splitPathSegments = %v", got)
	}
}

// ---- small ReturnsFns and helpers -------------------------------------------------

func TestW4StreamKindMint(t *testing.T) {
	sk := NewStreamKind()
	if sk == nil || sk.Name() != "StreamKind" {
		t.Fatalf("NewStreamKind = %v", sk)
	}
	if !addrOf(NewAtom("stdout")).Is(sk) || !addrOf(NewAtom("stdin")).Is(sk) || !addrOf(NewAtom("stderr")).Is(sk) {
		t.Error("standard stream atoms should inhabit StreamKind")
	}
	if addrOf(NewAtom("other")).Is(sk) || addrOf(NewString("stdout")).Is(sk) {
		t.Error("non-stream values must not inhabit StreamKind")
	}
}

func TestW4ValueToMap(t *testing.T) {
	m := NewOrderedMap()
	m.Set("a", NewInteger(1))
	m.Set("b", NewString("x"))
	got, _ := valueToMap(NewMap(m), "test")
	if len(got) != 2 || got["a"] == nil || got["b"] != "x" {
		t.Errorf("valueToMap = %v", got)
	}
	if got, _ := valueToMap(NewTypeLiteral(TMap), "test"); got != nil {
		t.Error("valueToMap of a type literal should be nil")
	}
	if got, _ := valueToMap(NewInteger(1), "test"); got != nil {
		t.Error("valueToMap of a scalar should be nil")
	}
}
