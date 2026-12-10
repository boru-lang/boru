package native

import (
	"strings"
	"testing"
)

// Codex round-4 fixes (design/TYPED-CONTAINER-TAG-RETENTION.0.md):
//
//	P1a the args stack (args.N) + unnamed body pushes now bind the RETAGGED arg,
//	    so a body write through args.N enforces the {:T}/[:T] param contract
//	    identically to the named binding (and to the compiled path).
//	P1b remove-at, at, replicate, compress retain the source tag; insert-at
//	    enforces the inserted element AND retains the tag (the array words
//	    are pure's: pure/go/array_typed_test.go pins P1b).
//	P2  the immutable list/map `set` check residual is a PROPER typed carrier
//	    when the receiver is tagged, so a read from `(xs set i v)` narrows.

// --- P1a: args.N write enforces the param contract ---

func TestParamArgsStackWriteEnforced(t *testing.T) {
	for _, src := range []string{
		`def p fn [[m:{:Integer}] [Map] [(args.0 set b/q "bad")]] (p {a:1})`,
		`def p fn [[xs:[:Integer]] [List] [(args.0 set 0 "bad")]] (p [1 2 3])`,
		// a flex argument reached through args.0 is tagged too
		`def p fn [[m:{:Integer}] [Map] [(args.0 set b/q "bad")]] (p (flex {a:1}))`,
	} {
		_, err := tcRun(t, src)
		if err == nil || !strings.Contains(err.Error(), "does not conform to element type") {
			t.Errorf("[%s] args.N write should enforce the param contract, got %v", src, err)
		}
	}
	// A conforming args.0 write succeeds; an untyped param arg is unenforced.
	if _, err := tcRun(t, `def p fn [[m:{:Integer}] [Map] [(args.0 set b/q 2)]] (p {a:1})`); err != nil {
		t.Errorf("conforming args.0 write should succeed: %v", err)
	}
	if _, err := tcRun(t, `def p fn [[m:Map] [Map] [(args.0 set b/q "ok")]] (p {a:1})`); err != nil {
		t.Errorf("untyped args.0 write should succeed: %v", err)
	}
}

// --- P1b: array copy/gather ops retain the tag; insert-at enforces + retains ---
