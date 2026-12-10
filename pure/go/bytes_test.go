package pure

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Bytes opts into the const pool (core.ConstBakeable): immutable, shared
// zero-copy, so a pooled const shares as the interpreter does. Pinned here
// since the seventy-first increment: the stored-fn unit that used to bake
// mini-s3's delimiter reads it live now, so no corpus row reaches the
// method.
func TestBytesBakeableConst(t *testing.T) {
	if !(BytesBehavior{}).BakeableConst(NewBytes([]byte("x"))) {
		t.Fatal("Bytes is a bakeable const")
	}
}

// The type is registered once per program: another registration of its
// path or its FixedID is refused, and the error names the type.
func TestBytesTypeRegistersOnce(t *testing.T) {
	if bytesTypeErr != nil {
		t.Fatalf("the package's own registration: %v", bytesTypeErr)
	}
	if typ, err := registerBytesType(); typ != nil || err == nil || !strings.Contains(err.Error(), "pure: register Scalar/Bytes") {
		t.Fatalf("a second registration = %v, %v; want the refusal", typ, err)
	}
}

// A registration that failed is reported by the set that needs the type,
// which then registers no word over a type that is not there.
func TestInstallArithmeticReportsTheBytesType(t *testing.T) {
	failed := errors.New("pure: register Scalar/Bytes: taken")
	saved := bytesTypeErr
	bytesTypeErr = failed
	t.Cleanup(func() { bytesTypeErr = saved })
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if err := InstallArithmetic(r); !errors.Is(err, failed) {
		t.Fatalf("InstallArithmetic = %v, want the registration's failure", err)
	}
	if r.Lookup("add") != nil {
		t.Fatal("no arithmetic word is registered")
	}
}

// The Behavior: hex text capped at 32 bytes, byte equality and order, a
// bare type literal below every value, and the length as the size.
func TestBytesBehavior(t *testing.T) {
	var b BytesBehavior
	ab, cd := NewBytes([]byte("ab")), NewBytes([]byte("cd"))
	if got := b.Format(ab); got != "Bytes<61 62>" {
		t.Errorf("Format = %q", got)
	}
	long := NewBytes([]byte(strings.Repeat("x", 40)))
	if got := b.Format(long); !strings.HasSuffix(got, "78 … (40)>") {
		t.Errorf("Format of 40 bytes = %q, want the first 32 and the length", got)
	}
	if got := b.Format(core.NewInteger(1)); got != "Bytes<?>" {
		t.Errorf("Format of a non-Bytes = %q", got)
	}
	if !b.Equal(ab, NewBytes([]byte("ab"))) || b.Equal(ab, cd) {
		t.Error("Equal compares the bytes")
	}
	if b.Equal(ab, core.NewString("ab")) {
		t.Error("a Bytes is not equal to a String of its bytes")
	}
	lit := core.NewTypeLiteral(TBytes)
	for _, c := range []struct {
		a, b core.Value
		want int
		err  error
	}{
		{ab, cd, -1, nil},
		{cd, ab, 1, nil},
		{lit, ab, -1, nil},
		{ab, lit, 1, nil},
		{lit, lit, 0, core.ErrNoComparer},
		{ab, core.NewString("ab"), 0, core.ErrNoComparer},
	} {
		if got, err := b.Compare(c.a, c.b); got != c.want || !errors.Is(err, c.err) {
			t.Errorf("Compare(%v, %v) = %d, %v; want %d, %v", c.a, c.b, got, err, c.want, c.err)
		}
	}
	if b.Size(long) != 40 || b.Size(core.NewInteger(1)) != 0 {
		t.Error("Size is the byte length, and 0 for a non-Bytes")
	}
	if _, ok := AsBytes(core.NewCarrier(TBytes)); ok {
		t.Error("a Bytes with no value holds no bytes")
	}
	if _, ok := AsBytes(core.NewValueRaw(TBytes, &core.TimeoutInfo{})); ok {
		t.Error("a Bytes whose payload is no extension holds no bytes")
	}
	if _, ok := AsBytes(core.NewExtension(TBytes, "not-bytes")); ok {
		t.Error("a Bytes extension whose body is no []byte holds no bytes")
	}
	if b.Equal(core.NewInteger(1), ab) {
		t.Error("an Integer is not equal to a Bytes")
	}
}

// The Go bridge carries []byte as Bytes both ways, copying at each
// crossing.
func TestBytesBridge(t *testing.T) {
	in := []byte("ab")
	v := core.FromNative(in)
	in[0] = 'z'
	if got, ok := AsBytes(v); !ok || string(got) != "ab" {
		t.Fatalf("FromNative([]byte) = %v; want Bytes ab, copied", v)
	}
	out, ok := core.ToNative(v).([]byte)
	if !ok || string(out) != "ab" {
		t.Fatalf("ToNative(Bytes) = %v", core.ToNative(v))
	}
	out[0] = 'z'
	if got, _ := AsBytes(v); string(got) != "ab" {
		t.Error("ToNative hands out a copy")
	}
	// A Pathon is none of the kinds the kernel converts itself, so the
	// conversion asks the bridge, which declines it: the value's own text.
	if got := core.ToNative(core.NewPathonFromString("a/b")); got != "a/b" {
		t.Errorf("ToNative(Pathon) = %#v; want its text, not []byte", got)
	}
}
