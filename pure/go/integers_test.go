package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The rest of pure tests an index, a count or a size as the Integer it is
// (array_integers_test.go has the array words). Each word below made the
// Integer an int before it tested it, and where an int has 32 bits an
// Integer past 2^31 wrapped into one in range: `[10 20 30] has
// 4294967296` answered true, `set 4294967297 99 [10 20 30]` wrote the
// second element, `slice 4294967297 b` answered b from its second byte,
// `force-arity 4294967298 add` made a two-argument wrapper, and a frame
// whose u32 length read 2^31 took the rest of the buffer as its body.
//
// The cases are the Integers an int of 32 bits cannot hold — 2^31, 2^32,
// 2^32+1, the ends of the Integer range, and their negatives — with one
// in range beside each, which answers as before. They pass on a 64-bit
// platform either way but where noted; `make test-32bit` runs them where
// an int has 32 bits. Three cases fail on 64-bit too, without the fix:
// `force-arity` at the top of the Integer range allocated a signature of
// that many parameters (internal_error, or the process's memory), a frame
// size field holding -1 read as "the rest", and a 64-bit bits field with
// its top bit set decoded as -1.

func TestIndicesAreTestedAsIntegers(t *testing.T) {
	runArrayIntegerCases(t, []arrayIntegerCase{
		{src: "[10 20 30] get 1", want: "20"},
		{src: "[10 20 30] get 4294967296", want: "None"},
		{src: "[10 20 30] get 4294967297", want: "None"},
		{src: "[10 20 30] get -4294967295", want: "None"},
		{src: "[10 20 30] get 9223372036854775807", want: "None"},
		{src: "[10 20 30] get -9223372036854775808", want: "None"},

		{src: "[10 20 30] getr 2", want: "30"},
		{src: "[10 20 30] getr 4294967296", refused: "getr: index 4294967296 out of bounds (length 3)"},
		{src: "[10 20 30] getr -4294967294", refused: "getr: index -4294967294 out of bounds (length 3)"},
		{src: "[10 20 30] getr 9223372036854775807", refused: "getr: index 9223372036854775807 out of bounds"},

		{src: "[10 20 30] has 2", want: "true"},
		{src: "[10 20 30] has 4294967296", want: "false"},
		{src: "[10 20 30] has 4294967297", want: "false"},
		{src: "[10 20 30] has -4294967294", want: "false"},
		{src: "[10 20 30] has -9223372036854775808", want: "false"},

		{src: "set 1 99 [10 20 30]", want: "[10 99 30]"},
		{src: "set 4294967297 99 [10 20 30]", refused: "set: index 4294967297 out of range for list of length 3"},
		{src: "set -4294967295 99 [10 20 30]", refused: "set: index -4294967295 out of range for list of length 3"},
		{src: "set 9223372036854775807 99 [10 20 30]", refused: "set: index 9223372036854775807 out of range"},

		{src: "set 1 99 (flex [10 20 30])", want: "flex [10 99 30]"},
		{src: "set 4294967297 99 (flex [10 20 30])", refused: "set: index 4294967297 out of bounds for FlexList (length 3)"},
		{src: "set -4294967295 99 (flex [10 20 30])", refused: "set: index -4294967295 out of bounds for FlexList (length 3)"},
	})
}

// set over a WeakFlexList and get's check-mode reading test the index the
// same way; neither has a spelling in a program on these sets alone.
func TestWeakListAndCheckedIndicesAreTestedAsIntegers(t *testing.T) {
	r := opsReg(t)
	w := core.NewWeakFlexList()
	wd, _ := core.AsWeakFlexList(w)
	for _, v := range []int64{10, 20, 30} {
		if refusal := wd.Append(core.NewInteger(v)); refusal != nil {
			t.Fatal("fixture append refused")
		}
	}
	if _, err := setWeakFlexListHandler([]core.Value{core.NewInteger(1), core.NewInteger(99), w}, nil, nil, r); err != nil {
		t.Fatalf("set 1 on a weak list: %v", err)
	}
	for _, idx := range []int64{4294967297, -4294967295, 9223372036854775807} {
		_, err := setWeakFlexListHandler([]core.Value{core.NewInteger(idx), core.NewInteger(7), w}, nil, nil, r)
		if err == nil || !strings.Contains(err.Error(), "out of bounds for WeakFlexList") {
			t.Errorf("set %d on a weak list: %v, want out of bounds", idx, err)
		}
	}
	if view, err := core.AsList(w); err != nil || view.Len() != 3 ||
		!core.ValuesEqual(view.Get(0), core.NewInteger(10)) || !core.ValuesEqual(view.Get(1), core.NewInteger(99)) {
		t.Errorf("the weak list holds %v, %v; want [10 99 30]: an out-of-range set wrote it", view.Elems(), err)
	}

	list := listOf(core.NewInteger(10), core.NewInteger(20), core.NewInteger(30))
	if out := getIntKeyReturns([]core.Value{core.NewInteger(1), list}, r); len(out) != 1 || !out[0].Parent().ConformsTo(core.TInteger) {
		t.Errorf("get 1 in check mode = %v, want an Integer", out)
	}
	for _, idx := range []int64{4294967296, 4294967297, -4294967295} {
		out := getIntKeyReturns([]core.Value{core.NewInteger(idx), list}, r)
		if len(out) != 1 || !out[0].Parent().Equal(core.TNone) {
			t.Errorf("get %d in check mode = %v, want None", idx, out)
		}
	}
}

func TestBytesSliceTestsItsBoundsAsIntegers(t *testing.T) {
	runArrayIntegerCases(t, []arrayIntegerCase{
		{src: `slice 1 (convert Bytes "abc")`, want: `convert Bytes "bc"`},
		{src: `slice 4294967296 (convert Bytes "abc")`, want: `convert Bytes ""`},
		{src: `slice 4294967297 (convert Bytes "abc")`, want: `convert Bytes ""`},
		{src: `slice -4294967295 (convert Bytes "abc")`, want: `convert Bytes "abc"`},
		{src: `slice 9223372036854775807 (convert Bytes "abc")`, want: `convert Bytes ""`},

		{src: `slice 0 2 (convert Bytes "abc")`, want: `convert Bytes "ab"`},
		{src: `slice 0 4294967297 (convert Bytes "abc")`, want: `convert Bytes "abc"`},
		{src: `slice 1 -4294967294 (convert Bytes "abc")`, want: `convert Bytes ""`},
		{src: `slice -9223372036854775808 9223372036854775807 (convert Bytes "abc")`, want: `convert Bytes "abc"`},
	})
}

// force-arity's wrapper holds a parameter per argument, so the arity is
// tested before anything is built: no more than the arguments a signature
// may declare (core.MaxArgs), or the function's own longest signature.
func TestForceArityTestsItsArityAsAnInteger(t *testing.T) {
	runArrayIntegerCases(t, []arrayIntegerCase{
		{src: "force-arity 2 add 1 2", want: "3"},
		{src: "force-arity 33 add 1 2", refused: "force-arity: arity 33 is more than the 32 arguments a signature may take"},
		{src: "force-arity 4294967298 add 1 2", refused: "force-arity: arity 4294967298 is more than the 32 arguments"},
		{src: "force-arity 9223372036854775807 add 1 2", refused: "force-arity: arity 9223372036854775807 is more than the 32 arguments"},
		{src: "force-arity -1 add 1 2", refused: "force-arity requires a non-negative arity"},
		{src: "force-arity -4294967294 add 1 2", refused: "force-arity requires a non-negative arity"},
		{src: "force-arity -9223372036854775808 add 1 2", refused: "force-arity requires a non-negative arity"},
	})

	// A function whose own signature is longer than MaxArgs can be forced
	// to that length, and no further.
	r := opsReg(t)
	r.Defs.Push("g40", anonymous(40))
	got, err := w9Run(t, r, "force-arity 40 g40")
	if err != nil || len(got) != 1 || !core.IsFunctionRef(got[0]) {
		t.Errorf("force-arity 40 g40 = %v, %v; want a function", got, err)
	}
	_, err = w9Run(t, r, "force-arity 41 g40")
	if err == nil || !strings.Contains(err.Error(), "force-arity: arity 41 is more than the 40 arguments a signature may take") {
		t.Errorf("force-arity 41 g40: %v, want the arity refused", err)
	}
}

// A frame's sizes — a literal, a field's on pack, a decoded field's on
// unpack — are Integers: a negative one is refused, not taken for "the
// rest", one past an int is no smaller for it, and one that would take a
// packed frame past MaxStringResultBytes is refused before it is written.
func TestFrameSizesAreTestedAsIntegers(t *testing.T) {
	const lenBody = `[{name:'len' type:'i8'} {name:'body' type:'bytes' size:'len'}]`
	const u32Body = `[{name:'len' type:'u32'} {name:'body' type:'bytes' size:'len'}]`
	const u64Body = `[{name:'len' type:'u64'} {name:'body' type:'bytes' size:'len'}]`
	const u64Pad = `[{name:'n' type:'u64'} {name:'p' type:'pad' size:'n'}]`
	const u64Bits = `[{name:'n' type:'u64'} {name:'x' type:'bits' size:'n'}]`
	// Seventy-seven bits after four: the zeros above x's 64 start
	// mid-byte and end one bit past a byte.
	const wide = `[{name:'a' type:'bits' size:4} {name:'x' type:'bits' size:77} {name:'b' type:'bits' size:7}]`
	runFrameCases(t, []frameCase{
		// Pack.
		{lenBody, `convert Bytes (frame P {len:2 body:(convert Bytes "hi")})`, `Bytes<02 68 69>`},
		{lenBody, `convert Bytes (frame P {len:(0 sub 1) body:(convert Bytes "hi")})`, `ERROR:size field "len" is negative (-1)`},
		{u64Pad, `convert Bytes (frame P {n:8})`, `Bytes<00 00 00 00 00 00 00 08 00>`},
		{u64Pad, `convert Bytes (frame P {n:2147483656})`, `ERROR:the frame would exceed 268435456 bytes`},
		{u64Bits, `convert Bytes (frame P {n:8 x:255})`, `Bytes<00 00 00 00 00 00 00 08 ff>`},
		{u64Bits, `convert Bytes (frame P {n:2147483656 x:1})`, `ERROR:the frame would exceed 268435456 bytes`},
		{`[{name:'x' type:'bits' size:72}]`, `convert Bytes (frame P {x:1})`, `Bytes<00 00 00 00 00 00 00 00 01>`},
		{wide, `convert Bytes (frame P {a:15 x:1 b:0})`, `Bytes<f0 00 00 00 00 00 00 00 00 00 80>`},

		// Unpack: a decoded length.
		{lenBody, `unpack P (convert Bytes [2 104 105])`, `Class/P{len:2 body:Bytes<68 69>}`},
		{lenBody, `unpack P (convert Bytes [255 104 105])`, `ERROR:size field "len" is negative (-1)`},
		{lenBody, `unpack-prefix P (convert Bytes [255 104 105])`, `ERROR:size field "len" is negative (-1)`},
		{u32Body, `unpack-prefix P (convert Bytes [0 0 0 2 104 105 170])`, `{ok:Class/P{len:2 body:Bytes<68 69>} rest:Bytes<aa>}`},
		{u32Body, `unpack-prefix P (convert Bytes [128 0 0 0 104 105])`, `{need:2147483646}`},
		{u64Body, `unpack-prefix P (convert Bytes [0 0 0 1 0 0 0 1 104 105])`, `{need:4294967295}`},
		{u64Body, `unpack P (convert Bytes [0 0 0 1 0 0 0 1 104 105])`, `ERROR:too short`},
		{u64Bits, `unpack P (convert Bytes [0 0 0 0 0 0 0 8 255])`, `Class/P{n:8 x:255}`},
		{u64Bits, `unpack P (convert Bytes [0 0 0 1 0 0 0 8 255])`, `ERROR:too short`},
		{u64Bits, `unpack-prefix P (convert Bytes [0 0 0 1 0 0 0 8 255])`, `{need:1}`},

		// Unpack: a bits field is an unsigned Integer, and a pad is zero,
		// however wide.
		{`[{name:'x' type:'bits' size:64}]`, `unpack P (convert Bytes [127 255 255 255 255 255 255 255])`, `Class/P{x:9223372036854775807}`},
		{`[{name:'x' type:'bits' size:64}]`, `unpack P (convert Bytes [255 255 255 255 255 255 255 255])`, `ERROR:bits field "x" exceeds Integer range`},
		{`[{name:'x' type:'bits' size:72}]`, `unpack P (convert Bytes [0 0 0 0 0 0 0 0 5])`, `Class/P{x:5}`},
		{wide, `unpack P (convert Bytes [240 0 0 0 0 0 0 0 0 0 128])`, `Class/P{a:15 x:1 b:0}`},
		{wide, `unpack P (convert Bytes [240 64 0 0 0 0 0 0 0 0 128])`, `ERROR:bits field "x" exceeds Integer range`},
		{`[{name:'x' type:'bits' size:72}]`, `unpack P (convert Bytes [1 0 0 0 0 0 0 0 5])`, `ERROR:bits field "x" exceeds Integer range`},
		{`[{value:5 type:'bits' size:72}]`, `unpack P (convert Bytes [0 0 0 0 0 0 0 0 5])`, `Class/P{}`},
		{`[{value:5 type:'bits' size:72}]`, `unpack P (convert Bytes [1 0 0 0 0 0 0 0 5])`, `ERROR:guard bits != 5`},
		{`[{name:'p' type:'pad' size:72} {name:'x' type:'u8'}]`, `unpack P (convert Bytes [0 0 0 0 0 0 0 0 0 7])`, `Class/P{x:7}`},
		{`[{name:'p' type:'pad' size:72} {name:'x' type:'u8'}]`, `unpack P (convert Bytes [128 0 0 0 0 0 0 0 0 7])`, `ERROR:nonzero padding`},
	})
}

// The frame's cap is tested before a segment is written: room answers
// whether n more bits keep the frame within MaxStringResultBytes, counting
// the bits a writer holds short of a byte.
func TestFrameRoomIsTheCap(t *testing.T) {
	r := opsReg(t)
	for _, c := range []struct {
		w    *bitWriter
		n    int64
		fits bool
	}{
		{&bitWriter{}, maxFrameBits, true},
		{&bitWriter{}, maxFrameBits + 1, false},
		{&bitWriter{accCnt: 3}, maxFrameBits - 3, true},
		{&bitWriter{accCnt: 3}, maxFrameBits - 2, false},
		{&bitWriter{out: make([]byte, 2)}, maxFrameBits - 16, true},
		{&bitWriter{out: make([]byte, 2)}, maxFrameBits - 15, false},
	} {
		err := c.w.room(c.n, r, "convert")
		if c.fits != (err == nil) {
			t.Errorf("room(%d) after %d bytes and %d bits = %v, want fits %v", c.n, len(c.w.out), c.w.accCnt, err, c.fits)
		}
		if err != nil && !strings.Contains(err.Error(), "the frame would exceed 268435456 bytes") {
			t.Errorf("room(%d): %v, want the cap named", c.n, err)
		}
	}

	// A Bytes or a String field is no exception: one byte more than a full
	// frame is refused before it is copied. The frames share one
	// allocation, address space the test never touches but for its last
	// few bytes, so they cost no memory; a frame short of full writes into
	// that allocation's capacity, so the append copies nothing.
	om := core.NewOrderedMap()
	om.Set("b", NewBytes([]byte("x")))
	om.Set("s", core.NewString("x"))
	om.Set("i", core.NewInteger(-2))
	om.Set("f", core.NewFloat(1.5))
	fields, merr := core.RequireConcreteMap(core.NewMap(om), "t")
	if merr != nil {
		t.Fatal(merr)
	}
	frame := make([]byte, MaxStringResultBytes)
	for _, seg := range []bitSeg{{name: "b", typ: "bytes"}, {name: "s", typ: "utf8"}} {
		if err := packSeg(&bitWriter{out: frame[:MaxStringResultBytes-1]}, seg, fields, r, "convert"); err != nil {
			t.Errorf("packSeg(%s) into a frame one byte short of full: %v", seg.typ, err)
		}
		full := &bitWriter{out: frame}
		err := packSeg(full, seg, fields, r, "convert")
		if err == nil || !strings.Contains(err.Error(), "the frame would exceed") || len(full.out) != MaxStringResultBytes {
			t.Errorf("packSeg(%s) into a full frame: %v, %d bytes; want the cap refused", seg.typ, err, len(full.out))
		}
	}

	// Nor is a fixed-width field: it fits a frame short of full by its
	// width, and a frame a byte shorter than that refuses it unwritten.
	for _, seg := range []bitSeg{
		{isLit: true, litVal: 7, typ: "u8", width: 1},
		{name: "i", typ: "i16", width: 2, signed: true},
		{name: "f", typ: "f32", width: 4},
		{isLit: true, litVal: 7, typ: "u64", width: 8},
		{name: "f", typ: "f64", width: 8},
	} {
		if err := packSeg(&bitWriter{out: frame[:MaxStringResultBytes-seg.width]}, seg, fields, r, "convert"); err != nil {
			t.Errorf("packSeg(%s) with %d bytes free: %v", seg.typ, seg.width, err)
		}
		short := &bitWriter{out: frame[:MaxStringResultBytes-seg.width+1]}
		err := packSeg(short, seg, fields, r, "convert")
		if err == nil || !strings.Contains(err.Error(), "the frame would exceed") || len(short.out) != MaxStringResultBytes-seg.width+1 {
			t.Errorf("packSeg(%s) with %d bytes free: %v, %d bytes; want the cap refused", seg.typ, seg.width-1, err, len(short.out))
		}
	}
}

// A Function the check pass knows only by its type has no signatures to
// read, so its limit is MaxArgs and the run decides.
func TestForceArityLimitOfAFunctionCarrier(t *testing.T) {
	if limit, isFn := forceArityLimit(core.NewDynamicCarrier(core.TFunction)); limit != core.MaxArgs || isFn {
		t.Errorf("forceArityLimit(a Function carrier) = %d, %v; want %d, false", limit, isFn, core.MaxArgs)
	}
	if limit, isFn := forceArityLimit(core.NewInteger(5)); limit != core.MaxArgs || isFn {
		t.Errorf("forceArityLimit(5) = %d, %v; want %d, false", limit, isFn, core.MaxArgs)
	}
}
