package io

import (
	core "github.com/boru-lang/boru/core/go"

	"bytes"
	"strings"
	"testing"
)

// ioRegistry returns a registry with the boru:io words registered against
// a freshly minted StreamKind — the same shape the module's build produces per
// import — and returns that StreamKind so tests can assert against it.
func ioRegistry(t *testing.T) (*core.Registry, *core.Type) {
	t.Helper()
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	sk := mintStreamKind(r.Types)
	for _, n := range natives(moduleTypes{streamKind: sk, fileType: mintFileType(r.Types), watcher: mintWatcherType(r.Types), file: mintFileHandleType(r.Types), lock: mintLockType(r.Types), mmap: mintMmapType(r.Types)}) {
		r.RegisterNativeFunc(n)
	}
	return r, sk
}

// The stream handles are Atoms of the StreamKind type — not string sentinels.
func TestStreamHandlesAreStreamKindAtoms(t *testing.T) {
	r, sk := ioRegistry(t)

	for _, name := range []string{"stdin", "stdout", "stderr"} {
		result := runBoru(t, r, []core.Value{core.NewWord(name)})
		if len(result) != 1 {
			t.Fatalf("%s: expected 1 result, got %d", name, len(result))
		}
		got := result[0]
		if !core.IsAtom(got) {
			t.Errorf("%s: result is not an Atom (parent=%s)", name, got.Parent())
		}
		if n, _ := core.AsAtom(got); n != name {
			t.Errorf("%s: atom name = %q, want %q", name, n, name)
		}
		if !got.Is(sk) {
			t.Errorf("%s: handle does not inhabit StreamKind", name)
		}
		if !got.Parent().Equal(sk) {
			t.Errorf("%s: typeof handle = %s, want StreamKind", name, got.Parent())
		}
	}
}

// StreamKind admits exactly the three handles — and nothing else. Membership
// is name-based, so a handle minted by one StreamKind is admitted by another.
func TestStreamKindTypeMembership(t *testing.T) {
	r, _ := defaultRegistry()
	sk := mintStreamKind(r.Types)
	other := mintStreamKind(r.Types) // a distinct StreamKind node

	if !addrOf(newStreamAtom("stdout", sk)).Is(sk) {
		t.Error("stdout handle should be a StreamKind")
	}
	if !addrOf(newStreamAtom("stdout", sk)).Is(other) {
		t.Error("a handle minted by one StreamKind should inhabit another (name-based)")
	}
	// A bare atom of the right name is admitted too (the type IS those atoms).
	if !addrOf(core.NewAtom("stderr")).Is(sk) {
		t.Error("a bare `stderr` atom should be a StreamKind")
	}
	// Unrelated atoms and non-atoms are rejected.
	if addrOf(core.NewAtom("foo")).Is(sk) {
		t.Error("`foo` atom must not be a StreamKind")
	}
	if addrOf(core.NewString("stdout")).Is(sk) {
		t.Error("the String \"stdout\" must not be a StreamKind")
	}
	if addrOf(core.NewInteger(1)).Is(sk) {
		t.Error("an Integer must not be a StreamKind")
	}
}

// Writing non-string data requires no options map — the value is serialized
// automatically and round-trips through read.
func TestWriteNonStringNoOptsMap(t *testing.T) {
	cases := []struct {
		name   string
		path   string
		write  []core.Value
		expect string
	}{
		{
			name:   "map",
			path:   "mem://m.json",
			write:  mapTokens("a", core.NewInteger(1), "b", core.NewInteger(2)),
			expect: "{a:1 b:2}",
		},
		{
			name:   "list",
			path:   "mem://l.jsonic",
			write:  []core.Value{core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)})},
			expect: "[1 2 3]",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, _ := ioRegistry(t)
			setupMemFS(t, r)

			// write path value  (no opts map)
			toks := append([]core.Value{core.NewWord("write"), pathV(tc.path)}, tc.write...)
			wres := runBoru(t, r, toks)
			if len(wres) != 1 {
				t.Fatalf("write returned %d values, want 1 (the path)", len(wres))
			}
			if !core.IsPathon(wres[0]) {
				t.Fatalf("write returned %v, want the Pathon target", wres[0])
			}

			// read it back
			rres := runBoru(t, r, []core.Value{core.NewWord("read"), pathV(tc.path)})
			if len(rres) != 1 {
				t.Fatalf("read returned %d values, want 1", len(rres))
			}
			if got := rres[0].String(); got != tc.expect {
				t.Errorf("round-trip = %s, want %s", got, tc.expect)
			}
		})
	}
}

// Writing to a stream handle routes to the host writer (no newline), and
// returns the handle itself.
func TestWriteToStdoutStream(t *testing.T) {
	r, sk := ioRegistry(t)
	var buf bytes.Buffer
	r.Output = &buf

	result := runBoru(t, r, []core.Value{core.NewWord("write"), newStreamAtom("stdout", sk), core.NewString("hello")})
	if buf.String() != "hello" {
		t.Errorf("stdout = %q, want %q", buf.String(), "hello")
	}
	if len(result) != 1 || !result[0].Is(sk) {
		t.Fatalf("write should return the StreamKind handle, got %v", result)
	}

	// A non-string value to a stream serializes with no opts map.
	buf.Reset()
	runBoru(t, r, append([]core.Value{core.NewWord("write"), newStreamAtom("stdout", sk)},
		mapTokens("x", core.NewInteger(7))...))
	if got := buf.String(); got != `{"x":7}` {
		t.Errorf("stdout = %q, want %q", got, `{"x":7}`)
	}
}

// Reading from an output stream is a clean error, not a panic.
func TestReadOutputStreamErrors(t *testing.T) {
	r, sk := ioRegistry(t)

	err := runBoruError(t, r, []core.Value{core.NewWord("read"), newStreamAtom("stdout", sk)})
	if err == nil {
		t.Fatal("expected an error reading from stdout")
	}
	if !strings.Contains(err.Error(), "read_error") {
		t.Errorf("error = %v, want a read_error", err)
	}
}

// Passing a bare StreamKind type literal must not panic any IO handler.
func TestStreamKindTypeLiteralNoPanic(t *testing.T) {
	defer func() {
		if rec := recover(); rec != nil {
			t.Fatalf("panic on StreamKind type literal: %v", rec)
		}
	}()
	r, _ := defaultRegistry()
	sk := mintStreamKind(r.Types)
	lit := core.NewTypeLiteral(sk)
	_, _ = streamSentinel(lit) // type literal → not a concrete stream atom
	_ = lit.Is(sk)
	_ = extractPath(lit)
}

// mapTokens builds the token form `{k0:v0 k1:v1 …}` as a single map Value.
func mapTokens(kv ...any) []core.Value {
	m := core.NewOrderedMap()
	for i := 0; i+1 < len(kv); i += 2 {
		m.Set(kv[i].(string), kv[i+1].(core.Value))
	}
	return []core.Value{core.NewMap(m)}
}
