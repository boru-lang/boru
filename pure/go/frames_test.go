package pure

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// The binary frames on these sets alone. A frame type is defined as the
// language's `def P (refine BinarySpec [layout])` defines it — the
// BinarySpec constructor this set installs, then the kernel's DefineType,
// which `def` uses — and an instance is made with frameWord, a stand-in
// for the language's `make`, which this package does not hold.

// frameWord is `frame <class type> {fields}`: an instance of the class
// with those fields, as the language's `make` builds one.
var frameWord = core.NativeFunc{
	Name: "frame",
	Signatures: []core.Signature{{
		Args:     []*core.Type{core.TClass, core.TMap},
		TypeArgs: map[int]bool{0: true},
		Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
			spec := args[0]
			if body, ok := core.TypeContentOf(spec); ok && core.IsBareTypeNode(&spec) {
				spec = body
			}
			ot, err := core.AsClassType(spec)
			if err != nil {
				return nil, err
			}
			return core.MakeObject(ot, args[1], r)
		}),
		BarrierPos: -1,
	}},
}

// framesReg is opsReg with frameWord.
func framesReg(t *testing.T) *core.Registry {
	t.Helper()
	r := opsReg(t)
	r.RegisterNativeFunc(frameWord)
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	return r
}

// evalOn runs src on r: its result stack in canonical form, or ERROR: and
// the error's text.
func evalOn(t *testing.T, r *core.Registry, src string) string {
	t.Helper()
	program, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil {
		return "ERROR: " + err.Error()
	}
	return core.Canon(out)
}

// valueOf is the value src evaluates to on r.
func valueOf(t *testing.T, r *core.Registry, src string) core.Value {
	t.Helper()
	program, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil || len(out) != 1 {
		t.Fatalf("%s = %v, %v; want one value", src, out, err)
	}
	return out[0]
}

// defineFrame defines name on r as the frame type of the layout src
// evaluates to, or returns the constructor's refusal.
func defineFrame(t *testing.T, r *core.Registry, name, layout string) error {
	t.Helper()
	ideal := r.Ideals.Get("BinarySpec")
	if ideal == nil {
		t.Fatal("the bytes set installs the BinarySpec constructor")
	}
	spec, err := ideal.Construct(core.Value{}, valueOf(t, r, layout), r)
	if err != nil {
		return err
	}
	if _, err := r.DefineType(name, spec[0]); err != nil {
		t.Fatalf("define %s: %v", name, err)
	}
	return nil
}

// defineClass defines name on r as a class with one Integer field, a,
// and no wire layout: a class that is not a frame.
func defineClass(t *testing.T, r *core.Registry, name string) {
	t.Helper()
	fields := core.NewOrderedMap()
	fields.Set("a", core.NewTypeLiteral(core.TInteger))
	info := core.ClassTypeInfo{Fields: fields, ID: r.GenerateObjectTypeID()}
	class := core.NewClassType(r.Types.MintType(info.ID, core.TClass), info)
	if _, err := r.DefineType(name, class); err != nil {
		t.Fatalf("define %s: %v", name, err)
	}
}

// frameCase is a program run on a registry where P is the frame type of
// layout, and C a class that is not a frame.
type frameCase struct{ layout, src, want string }

func runFrameCases(t *testing.T, cases []frameCase) {
	t.Helper()
	for _, c := range cases {
		r := framesReg(t)
		if err := defineFrame(t, r, "P", c.layout); err != nil {
			t.Errorf("layout %s: %v", c.layout, err)
			continue
		}
		defineClass(t, r, "C")
		got := evalOn(t, r, c.src)
		if frag, ok := strings.CutPrefix(c.want, "ERROR:"); ok {
			if !strings.HasPrefix(got, "ERROR:") || !strings.Contains(got, frag) {
				t.Errorf("P = %s; %s = %s, want an error containing %q", c.layout, c.src, got, frag)
			}
			continue
		}
		if got != c.want {
			t.Errorf("P = %s; %s = %s, want %s", c.layout, c.src, got, c.want)
		}
	}
}

// convert Bytes packs a frame: constants and fields, each width and byte
// order, bits and padding, sizes given by a field.
func TestFramePack(t *testing.T) {
	runFrameCases(t, []frameCase{
		{`[{value:1 type:'u8'} {value:2 type:'u16'}]`, `convert Bytes (frame P {})`, `Bytes<01 00 02>`},
		{`[{name:'x' type:'u16' endian:'le'}]`, `convert Bytes (frame P {x:1})`, `Bytes<01 00>`},
		{`[{name:'x' type:'u16' endian:'be'}]`, `convert Bytes (frame P {x:1})`, `Bytes<00 01>`},
		{`[{name:'x' type:'u64'}]`, `convert Bytes (frame P {x:1})`, `Bytes<00 00 00 00 00 00 00 01>`},
		{`[{name:'x' type:'i8'}]`, `convert Bytes (frame P {x:(0 sub 1)})`, `Bytes<ff>`},
		{`[{value:1 type:'bits' size:4} {value:5 type:'bits' size:4}]`, `convert Bytes (frame P {})`, `Bytes<15>`},
		{`[{name:'x' type:'bits' size:4} {name:'p' type:'pad' size:4}]`, `convert Bytes (frame P {x:5})`, `Bytes<50>`},
		{`[{name:'x' type:'bits' size:64}]`, `convert Bytes (frame P {x:1})`, `Bytes<00 00 00 00 00 00 00 01>`},
		{`[{name:'n' type:'u8'} {name:'x' type:'bits' size:'n'}]`, `convert Bytes (frame P {n:8 x:255})`, `Bytes<08 ff>`},
		{`[{name:'s' type:'utf8' size:2}]`, `convert Bytes (frame P {s:'hi'})`, `Bytes<68 69>`},
		{`[{value:1 type:'u8'} {name:'len' type:'u16'} {name:'body' type:'bytes' size:'len'}]`,
			`convert Bytes (frame P {len:2 body:(convert Bytes "hi")})`, `Bytes<01 00 02 68 69>`},
	})
}

// convert Bytes refuses a field its segment cannot hold, a frame that does
// not end on a byte, a size it cannot read, and a class that is not a
// frame.
func TestFramePackRefusals(t *testing.T) {
	runFrameCases(t, []frameCase{
		{`[{name:'x' type:'u8'}]`, `convert Bytes (frame P {x:300})`, `ERROR:does not fit u8`},
		{`[{name:'x' type:'u8'}]`, `convert Bytes (frame P {x:(0 sub 1)})`, `ERROR:does not fit u8`},
		{`[{name:'x' type:'i8'}]`, `convert Bytes (frame P {x:(0 sub 129)})`, `ERROR:does not fit i8`},
		{`[{name:'x' type:'bits' size:4} {name:'p' type:'pad' size:4}]`, `convert Bytes (frame P {x:31})`, `ERROR:does not fit a 4-bit field`},
		{`[{name:'x' type:'bits' size:4} {name:'p' type:'pad' size:4}]`, `convert Bytes (frame P {x:(0 sub 1)})`, `ERROR:does not fit a 4-bit field`},
		{`[{value:1 type:'bits' size:3}]`, `convert Bytes (frame P {})`, `ERROR:unaligned`},
		{`[{value:1 type:'bits' size:4} {name:'b' type:'bytes'}]`, `convert Bytes (frame P {b:(convert Bytes "x")})`, `ERROR:not byte-aligned`},
		{`[{name:'b' type:'bytes' size:'nope'}]`, `convert Bytes (frame P {b:(convert Bytes "hi")})`, `ERROR:is not provided`},
		{`[{name:'b' type:'bytes' size:2} {name:'c' type:'bytes' size:'b'}]`,
			`convert Bytes (frame P {b:(convert Bytes "hi") c:(convert Bytes "xy")})`, `ERROR:is not an Integer`},
		{`[{name:'b' type:'bytes' size:3}]`, `convert Bytes (frame P {b:(convert Bytes "hi")})`, `ERROR:declared size is 3`},
		{`[{name:'s' type:'utf8' size:3}]`, `convert Bytes (frame P {s:'hi'})`, `ERROR:declared size is 3`},
		{`[{name:'x' type:'u8'}]`, `convert Bytes (frame C {a:1})`, `ERROR:not a Binary instance`},
	})
}

// unpack decodes bytes into a frame: guards, sizes read from an earlier
// field, bits and padding, the rest of the bytes, text, byte order, sign
// and floats.
func TestFrameUnpack(t *testing.T) {
	runFrameCases(t, []frameCase{
		{`[{name:'ver' type:'u8'} {name:'len' type:'u16'} {name:'body' type:'bytes' size:'len'}]`,
			`unpack P (convert Bytes [1 0 2 104 105])`, `Class/P{ver:1 len:2 body:Bytes<68 69>}`},
		{`[{value:127 type:'u8'} {name:'x' type:'u8'}]`, `unpack P (convert Bytes [127 2])`, `Class/P{x:2}`},
		{`[{name:'x' type:'bits' size:4} {name:'p' type:'pad' size:4}]`, `unpack P (convert Bytes [80])`, `Class/P{x:5}`},
		{`[{value:1 type:'bits' size:4} {value:5 type:'bits' size:4}]`, `unpack P (convert Bytes [21])`, `Class/P{}`},
		{`[{name:'b' type:'bytes'}]`, `unpack P (convert Bytes "hi")`, `Class/P{b:Bytes<68 69>}`},
		{`[{name:'s' type:'utf8'}]`, `unpack P (convert Bytes "hé")`, `Class/P{s:'hé'}`},
		{`[{name:'x' type:'u16' endian:'le'}]`, `unpack P (convert Bytes [1 0])`, `Class/P{x:1}`},
		{`[{name:'x' type:'i8'}]`, `unpack P (convert Bytes [5])`, `Class/P{x:5}`},
		{`[{name:'x' type:'i16'}]`, `unpack P (convert Bytes (frame P {x:(0 sub 2)}))`, `Class/P{x:-2}`},
		{`[{name:'x' type:'u8' signed:true}]`, `unpack P (convert Bytes [255])`, `Class/P{x:-1}`},
		{`[{name:'x' type:'f32'}]`, `unpack P (convert Bytes (frame P {x:1.5}))`, `Class/P{x:1.5}`},
		{`[{name:'x' type:'f64' endian:'le'}]`, `unpack P (convert Bytes (frame P {x:1.5}))`, `Class/P{x:1.5}`},
	})
}

// unpack refuses bytes that fail a guard or carry padding, too few bytes,
// a size it cannot resolve, a segment off a byte boundary, text that is
// not UTF-8, a u64 past Integer, and a class that is not a frame.
func TestFrameUnpackRefusals(t *testing.T) {
	runFrameCases(t, []frameCase{
		{`[{value:127 type:'u8'} {name:'x' type:'u8'}]`, `unpack P (convert Bytes [1 2])`, `ERROR:guard u8 != 127`},
		{`[{value:5 type:'bits' size:4} {name:'y' type:'bits' size:4}]`, `unpack P (convert Bytes [31])`, `ERROR:guard bits != 5`},
		{`[{name:'x' type:'bits' size:4} {name:'p' type:'pad' size:4}]`, `unpack P (convert Bytes [81])`, `ERROR:nonzero padding`},
		{`[{name:'x' type:'bits' size:4} {name:'p' type:'pad' size:4}]`, `unpack P (convert Bytes [])`, `ERROR:too short`},
		{`[{name:'x' type:'u16'}]`, `unpack P (convert Bytes [1])`, `ERROR:too short`},
		{`[{name:'b' type:'bytes' size:5}]`, `unpack P (convert Bytes [1 2])`, `ERROR:too short`},
		{`[{name:'x' type:'f64'}]`, `unpack P (convert Bytes [1 2])`, `ERROR:too short`},
		{`[{name:'b' type:'bytes' size:'len'}]`, `unpack P (convert Bytes [104 105])`, `ERROR:not an earlier field`},
		{`[{name:'x' type:'bits' size:4} {name:'b' type:'bytes' size:1}]`, `unpack P (convert Bytes [1 2])`, `ERROR:not byte-aligned`},
		{`[{name:'x' type:'bits' size:4}]`, `unpack P (convert Bytes [80])`, `ERROR:trailing sub-byte bits`},
		{`[{name:'s' type:'utf8'}]`, `unpack P (convert Bytes [255])`, `ERROR:bad-encoding`},
		{`[{name:'x' type:'u64'}]`, `unpack P (convert Bytes [255 255 255 255 255 255 255 255])`, `ERROR:exceeds Integer range`},
		{`[{name:'x' type:'u8'}]`, `unpack C (convert Bytes "x")`, `ERROR:not a BinarySpec`},
		{`[{name:'x' type:'u8'}]`, `unpack-prefix C (convert Bytes "x")`, `ERROR:not a BinarySpec`},
	})
}

// unpack-prefix decodes the frame the bytes start with and hands back the
// rest, or says how many more bytes the frame needs.
func TestFrameUnpackPrefix(t *testing.T) {
	runFrameCases(t, []frameCase{
		{`[{name:'ver' type:'u8'} {name:'len' type:'u16'} {name:'body' type:'bytes' size:'len'}]`,
			`unpack-prefix P (convert Bytes [1 0 2 104 105 170])`, `{ok:Class/P{ver:1 len:2 body:Bytes<68 69>} rest:Bytes<aa>}`},
		{`[{name:'ver' type:'u8'} {name:'len' type:'u16'}]`, `unpack-prefix P (convert Bytes [0])`, `{need:2}`},
		{`[{name:'x' type:'bits' size:8}]`, `unpack-prefix P (convert Bytes [])`, `{need:1}`},
		{`[{name:'b' type:'bytes' size:5}]`, `unpack-prefix P (convert Bytes [1 2])`, `{need:3}`},
		{`[{name:'x' type:'f64'}]`, `unpack-prefix P (convert Bytes [1 2])`, `{need:6}`},
		{`[{name:'x' type:'u8'}]`, `unpack-prefix P (convert Bytes [9])`, `{ok:Class/P{x:9} rest:Bytes<>}`},
		{`[{value:7 type:'u8'}]`, `unpack-prefix P (convert Bytes [8])`, `ERROR:guard u8 != 7`},
	})
}

// The BinarySpec constructor refuses a layout it cannot read: each segment
// is a Map with a name or a value, a known type, and the keys that type
// takes.
func TestFrameLayoutRefusals(t *testing.T) {
	for _, c := range []struct{ layout, frag string }{
		{`[5]`, "is not a Map"},
		{`[{name:'x' value:1 type:'u8'}]`, "both"},
		{`[{name:5 type:'u8'}]`, "`name` must be a String"},
		{`[{value:'x' type:'u8'}]`, "`value` must be an Integer"},
		{`[{type:'u8'}]`, "needs a `name` or `value`"},
		{`[{name:'x'}]`, "has no `type`"},
		{`[{name:'x' type:5}]`, "`type` must be a String"},
		{`[{name:'x' type:'nope'}]`, "unknown type"},
		{`[{value:1 type:'f32'}]`, "not valid on a f32"},
		{`[{value:1 type:'utf8'}]`, "not valid on a utf8"},
		{`[{name:'x' type:'u16' endian:'xx'}]`, "unknown endian"},
		{`[{name:'x' type:'u16' endian:5}]`, "`endian` must be a String"},
		{`[{name:'x' type:'u8' signed:5}]`, "`signed` must be a Boolean"},
		{`[{name:'x' type:'bytes' signed:true}]`, "not valid on bytes"},
		{`[{name:'x' type:'bytes' size:(0 sub 1)}]`, "must not be negative"},
		{`[{name:'x' type:'bytes' size:true}]`, "must be an Integer or a field-name String"},
		{`[{name:'x' type:'bits'}]`, "needs a `size`"},
		{`[{name:'x' type:'pad'}]`, "needs a `size`"},
		{`{name:'x' type:'u8'}`, "refine"},
	} {
		r := framesReg(t)
		err := defineFrame(t, r, "P", c.layout)
		if err == nil || !strings.Contains(err.Error(), c.frag) {
			t.Errorf("layout %s: %v, want a refusal containing %q", c.layout, err, c.frag)
		}
	}
}

// The set defines Binary, which a frame instance is, and BinarySpec, which
// a frame type is; a class that is not a frame is neither, and nor is
// anything else.
func TestBinaryTypes(t *testing.T) {
	r := framesReg(t)
	bin, spec := r.LookupTypeName("Binary"), r.LookupTypeName("BinarySpec")
	if bin == nil || spec == nil {
		t.Fatalf("Binary = %v, BinarySpec = %v; want both defined", bin, spec)
	}
	if err := defineFrame(t, r, "P", `[{name:'x' type:'u8'}]`); err != nil {
		t.Fatal(err)
	}
	defineClass(t, r, "C")
	frame, plain := valueOf(t, r, `frame P {x:1}`), valueOf(t, r, `frame C {a:1}`)
	pType, _ := core.TypeContentOf(valueOf(t, r, `P`))
	for _, c := range []struct {
		name      string
		v         core.Value
		bin, spec bool
	}{
		{"a frame", frame, true, false},
		{"a frame type", pType, false, true},
		{"an instance of a class that is not a frame", plain, false, false},
		{"an Integer", core.NewInteger(1), false, false},
	} {
		if got := c.v.Is(bin); got != c.bin {
			t.Errorf("%s is Binary = %v, want %v", c.name, got, c.bin)
		}
		if got := c.v.Is(spec); got != c.spec {
			t.Errorf("%s is BinarySpec = %v, want %v", c.name, got, c.spec)
		}
	}
}

// The set defines its two types once per registry, and refuses a registry
// where either name is taken: it reports the name, and registers no word.
func TestInstallBytesRefusesTakenNames(t *testing.T) {
	for _, taken := range []string{"Binary", "BinarySpec"} {
		r, err := core.NewRegistry()
		if err != nil {
			t.Fatal(err)
		}
		r.Defs.Push(taken, core.NewInteger(1))
		err = InstallBytes(r)
		if err == nil || !strings.Contains(err.Error(), "define "+taken) {
			t.Errorf("%s taken: InstallBytes = %v, want the refusal naming it", taken, err)
		}
		if r.Lookup("unpack-prefix") != nil {
			t.Errorf("%s taken: a bytes word is registered", taken)
		}
	}
}

// A registration of the Bytes type that failed is reported by the bytes
// set too, which then registers nothing.
func TestInstallBytesReportsTheBytesType(t *testing.T) {
	failed := errors.New("pure: register Scalar/Bytes: taken")
	saved := bytesTypeErr
	bytesTypeErr = failed
	t.Cleanup(func() { bytesTypeErr = saved })
	r, err := core.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if err := InstallBytes(r); !errors.Is(err, failed) {
		t.Fatalf("InstallBytes = %v, want the registration's failure", err)
	}
	if r.LookupTypeName("Binary") != nil || r.Lookup("convert") != nil {
		t.Fatal("the set defines nothing")
	}
}
