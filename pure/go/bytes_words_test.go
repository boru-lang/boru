package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The bytes set's helpers driven directly, with the segments and fields a
// program cannot hand them: the arms the frames' surface tests
// (frames_test.go) do not reach.

func emptyFields(t *testing.T) core.ReadMap {
	t.Helper()
	f, err := core.RequireConcreteMap(core.NewMap(core.NewOrderedMap()), "t")
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// The handlers refuse what dispatch does not hand them: a type literal in
// the data slot.
func TestBytesHandlersRefuseTypeLiterals(t *testing.T) {
	r := opsReg(t)
	litB := core.NewTypeLiteral(TBytes)
	litS := core.NewTypeLiteral(core.TString)
	litL := core.NewTypeLiteral(core.TList)

	if _, herr := convertStringToBytes([]core.Value{litB, litS}, nil, nil, r); herr == nil {
		t.Error("convertStringToBytes(type literal) must error")
	}
	if _, herr := convertBytesToString([]core.Value{litS, litB}, nil, nil, r); herr == nil {
		t.Error("convertBytesToString(type literal) must error")
	}
	if _, herr := convertBytesToList([]core.Value{litL, litB}, nil, nil, r); herr == nil {
		t.Error("convertBytesToList(type literal) must error")
	}
	if _, herr := convertBytesToBytes([]core.Value{litB, litB}, nil, nil, r); herr == nil {
		t.Error("convertBytesToBytes(type literal) must error")
	}
	if _, herr := convertListToBytes([]core.Value{litB, litL}, nil, nil, r); herr == nil {
		t.Error("convertListToBytes(type literal) must error")
	}
	if _, herr := readBitSegments(litL, r, "w"); herr == nil {
		t.Error("readBitSegments(type literal) must error")
	}
	if _, ok := binarySpecLayout(core.NewInteger(1)); ok {
		t.Error("binarySpecLayout(Integer) must decline")
	}
	if _, ok := binaryInstanceLayout(core.NewInteger(1)); ok {
		t.Error("binaryInstanceLayout(Integer) must decline")
	}
}

// packSeg's missing-field / wrong-type branches: `make` validates fields
// against the schema, so these are only reachable with a handcrafted map.
func TestPackSegRefusesMissingAndMistypedFields(t *testing.T) {
	r := opsReg(t)
	empty, merr := core.RequireConcreteMap(core.NewMap(core.NewOrderedMap()), "t")
	if merr != nil {
		t.Fatal(merr)
	}
	missing := []bitSeg{
		{name: "x", typ: "u8", width: 1},
		{name: "x", typ: "f32", width: 4},
		{name: "x", typ: "f64", width: 8},
		{name: "x", typ: "bytes"},
		{name: "x", typ: "utf8"},
		{name: "x", typ: "bits", hasSize: true, sizeLit: 4},
	}
	for _, seg := range missing {
		w := &bitWriter{}
		if perr := packSeg(w, seg, empty, r, "convert"); perr == nil ||
			!strings.Contains(perr.Error(), "not provided") {
			t.Errorf("packSeg(%s, empty fields) err = %v, want 'not provided'", seg.typ, perr)
		}
	}

	// Wrong field types.
	om := core.NewOrderedMap()
	om.Set("x", core.NewInteger(1))
	badFields, merr := core.RequireConcreteMap(core.NewMap(om), "t")
	if merr != nil {
		t.Fatal(merr)
	}
	bytesSegSpec := bitSeg{name: "x", typ: "bytes"}
	if perr := packSeg(&bitWriter{}, bytesSegSpec, badFields, r, "convert"); perr == nil ||
		!strings.Contains(perr.Error(), "is not Bytes") {
		t.Errorf("packSeg(bytes, Integer field) err = %v", perr)
	}
	om2 := core.NewOrderedMap()
	om2.Set("x", NewBytes([]byte("b")))
	badFields2, merr := core.RequireConcreteMap(core.NewMap(om2), "t")
	if merr != nil {
		t.Fatal(merr)
	}
	utf8SegSpec := bitSeg{name: "x", typ: "utf8"}
	if perr := packSeg(&bitWriter{}, utf8SegSpec, badFields2, r, "convert"); perr == nil ||
		!strings.Contains(perr.Error(), "is not a String") {
		t.Errorf("packSeg(utf8, Bytes field) err = %v", perr)
	}
}

// packSeg refuses a pad or bits segment sized by a field that is not
// provided.
func TestPackSegRefusesAnUnknownSizeField(t *testing.T) {
	r := opsReg(t)
	fields := emptyFields(t)

	padSeg := bitSeg{typ: "pad", hasSize: true, sizeName: "nope"}
	if err := packSeg(&bitWriter{}, padSeg, fields, r, "w"); err == nil ||
		!strings.Contains(err.Error(), "not provided") {
		t.Fatalf("packSeg(pad, missing size field) = %v", err)
	}
	bitsSeg := bitSeg{typ: "bits", hasSize: true, sizeName: "nope"}
	if err := packSeg(&bitWriter{}, bitsSeg, fields, r, "w"); err == nil ||
		!strings.Contains(err.Error(), "not provided") {
		t.Fatalf("packSeg(bits, missing size field) = %v", err)
	}
}

// The binding decode mode (decodeSegs bind=true) installs fields as defs and
// reports short buffers as hard errors rather than needMore.
func TestDecodeSegsBinding(t *testing.T) {
	r := opsReg(t)
	mkSpec := func(kvs ...func(*core.OrderedMap)) core.Value {
		var elems []core.Value
		for _, fill := range kvs {
			om := core.NewOrderedMap()
			fill(om)
			elems = append(elems, core.NewMap(om))
		}
		return core.NewList(elems)
	}
	intSpec := mkSpec(func(om *core.OrderedMap) {
		om.Set("name", core.NewString("bx"))
		om.Set("type", core.NewString("u8"))
	})
	segs, serr := readBitSegments(intSpec, r, "unpack")
	if serr != nil {
		t.Fatal(serr)
	}
	out, rest, derr := decodeSegs([]byte{5, 9}, segs, r, "unpack", true)
	if derr != nil {
		t.Fatalf("bind decode: %v", derr)
	}
	if out.Len() != 0 {
		t.Errorf("bind decode must install defs, not collect: %v", out)
	}
	if len(rest) != 1 || rest[0] != 9 {
		t.Errorf("bind decode rest = %v, want [9]", rest)
	}
	if v, ok := r.Defs.Top("bx"); !ok {
		t.Error("bind decode must install the field as a def")
	} else if n, aerr := core.AsInteger(v); aerr != nil || n != 5 {
		t.Errorf("bound field = %v, want 5", v)
	}

	// Short buffer, binding mode: a hard no_match error (fixed-int path).
	if _, _, derr = decodeSegs(nil, segs, r, "unpack", true); derr == nil ||
		!strings.Contains(derr.Error(), "buffer too short") {
		t.Errorf("bind short int err = %v, want 'buffer too short'", derr)
	}

	// Same for the bit-level path.
	bitsSpec := mkSpec(func(om *core.OrderedMap) {
		om.Set("name", core.NewString("bb"))
		om.Set("type", core.NewString("bits"))
		om.Set("size", core.NewInteger(8))
	})
	bitSegs, serr := readBitSegments(bitsSpec, r, "unpack")
	if serr != nil {
		t.Fatal(serr)
	}
	if _, _, derr = decodeSegs(nil, bitSegs, r, "unpack", true); derr == nil ||
		!strings.Contains(derr.Error(), "buffer too short") {
		t.Errorf("bind short bits err = %v, want 'buffer too short'", derr)
	}
}

// decodeSegs refuses a pad or bits segment sized by a name that is not an
// earlier field, and padding past the end of the bytes.
func TestDecodeSegsRefusals(t *testing.T) {
	r := opsReg(t)

	// pad sized by a name that is not an earlier field.
	padName := []bitSeg{{typ: "pad", hasSize: true, sizeName: "nope"}}
	if _, _, err := decodeSegs([]byte{1}, padName, r, "w", false); err == nil ||
		!strings.Contains(err.Error(), "not an earlier field") {
		t.Fatalf("decodeSegs(pad, unknown size field) = %v", err)
	}

	// pad with a literal size but too few bytes → short buffer.
	padShort := []bitSeg{{typ: "pad", hasSize: true, sizeLit: 8}}
	if _, _, err := decodeSegs(nil, padShort, r, "w", false); err == nil {
		t.Fatalf("decodeSegs(pad, empty buffer) = nil, want short error")
	}

	// bits sized by a name that is not an earlier field.
	bitsName := []bitSeg{{typ: "bits", hasSize: true, sizeName: "nope"}}
	if _, _, err := decodeSegs([]byte{1}, bitsName, r, "w", false); err == nil ||
		!strings.Contains(err.Error(), "not an earlier field") {
		t.Fatalf("decodeSegs(bits, unknown size field) = %v", err)
	}
}

// A short buffer is a needMore, of at least one byte, when decoding a
// prefix, and an error when binding.
func TestShortBufferErrors(t *testing.T) {
	nm := needMore{n: 2}
	if e := nm.Error(); !strings.Contains(e, "need more bytes") {
		t.Errorf("needMore.Error() = %q", e)
	}
	// Non-binding mode wraps the shortfall as needMore, clamped to >= 1.
	if ne, ok := shortErr("w", false).(needMore); !ok || ne.n != 1 {
		t.Errorf("shortErr(false) = %v", ne)
	}
	if ne, ok := shortErr2("w", false, 0).(needMore); !ok || ne.n != 1 {
		t.Errorf("shortErr2(false, 0) = %v, want need 1", ne)
	}
	if ne, ok := shortErr2("w", false, 3).(needMore); !ok || ne.n != 3 {
		t.Errorf("shortErr2(false, 3) = %v, want need 3", ne)
	}
	// Binding mode is a hard error, not a needMore.
	if _, ok := shortErr("w", true).(needMore); ok {
		t.Error("shortErr(true) must not be needMore")
	}
	if _, ok := shortErr2("w", true, 3).(needMore); ok {
		t.Error("shortErr2(true) must not be needMore")
	}
}

// slice clamps a negative start to the first byte.
func TestClampRangeNegativeStart(t *testing.T) {
	s, e := clampRange(-1, 2, 5)
	if s != 0 || e != 2 {
		t.Fatalf("clampRange(-1,2,5) = (%d,%d), want (0,2)", s, e)
	}
}

// A segment without a size is the rest of the bytes: segSize says so, and
// checkSegLen holds its length to nothing.
func TestSegSizeWithoutASize(t *testing.T) {
	r := opsReg(t)
	fields := emptyFields(t)

	n, err := segSize(bitSeg{hasSize: false}, fields, r, "w")
	if err != nil || n != -1 {
		t.Fatalf("segSize(no-size) = (%d,%v), want (-1,nil)", n, err)
	}
	if err := checkSegLen(bitSeg{hasSize: false}, fields, 5, r, "w"); err != nil {
		t.Fatalf("checkSegLen(no-size) = %v, want nil", err)
	}
}
