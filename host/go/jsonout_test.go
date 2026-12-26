package host_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/cockroachdb/apd/v3"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
)

// written is the JSON ToJSON writes for v, without the line's end.
func written(t *testing.T, v core.Value) string {
	t.Helper()
	var b bytes.Buffer
	if err := host.ToJSON(&b, v); err != nil {
		t.Fatalf("ToJSON(%s): %v", v.String(), err)
	}
	text, ended := strings.CutSuffix(b.String(), "\n")
	if !ended || strings.Contains(text, "\n") {
		t.Fatalf("ToJSON(%s) wrote %q, want one line", v.String(), b.String())
	}
	if !json.Valid([]byte(text)) {
		t.Fatalf("ToJSON(%s) wrote %q, which is not JSON", v.String(), text)
	}
	return text
}

// mapOf is a map of the keys and values given, in the order given.
func mapOf(entries ...any) core.Value {
	m := core.NewOrderedMap()
	for i := 0; i < len(entries); i += 2 {
		m.Set(entries[i].(string), entries[i+1].(core.Value))
	}
	return core.NewMap(m)
}

func listOf(elems ...core.Value) core.Value { return core.NewList(elems) }

func bigInt(text string) core.Value {
	n, _ := new(big.Int).SetString(text, 10)
	return core.NewBigInteger(n)
}

func bigDecimal(t *testing.T, text string) core.Value {
	t.Helper()
	d, _, err := apd.NewFromString(text)
	must(t, err)
	return core.NewBigDecimal(d)
}

// one is the one value src gives on e.
func one(t *testing.T, e *host.Engine, src string) core.Value {
	t.Helper()
	out, err := e.Eval(context.Background(), src)
	if err != nil || len(out) == 0 {
		t.Fatalf("Eval(%q): %d values, %v", src, len(out), err)
	}
	return out[len(out)-1]
}

func TestToJSONWritesEachKindOfValue(t *testing.T) {
	i, s, f := core.NewInteger, core.NewString, core.NewFloat
	for _, tc := range []struct {
		v    core.Value
		want string
	}{
		{core.NewNone(), `null`},
		{core.NewBoolean(true), `true`},
		{core.NewBoolean(false), `false`},
		{i(0), `0`},
		{i(-1), `-1`},
		{i(math.MaxInt64), `9223372036854775807`},
		{i(math.MinInt64), `-9223372036854775808`},
		{bigInt("9223372036854775808"), `9223372036854775808`},
		{bigInt("-340282366920938463463374607431768211456"), `-340282366920938463463374607431768211456`},
		{s(""), `""`},
		{s("text"), `"text"`},
		{s("é ☃ 𝄞"), `"é ☃ 𝄞"`},
		{s("a\"b\\c/d"), `"a\"b\\c/d"`},
		{s("line\nreturn\rtab\t"), `"line\nreturn\rtab\t"`},
		{s("\x00\x01\x1b[2J\x1f"), `"\u0000\u0001\u001b[2J\u001f"`},
		{s("\b\f"), `"\u0008\u000c"`},
		{s("del\x7f c1\u0080\u0085\u009f \u00a0"), `"del\u007f c1\u0080\u0085\u009f ` + "\u00a0" + `"`},
		{s("<a href='x'>&</a>\u2028\u2029"), `"<a href='x'>&</a>` + "\u2028\u2029" + `"`},
		{core.NewAtom("ready"), `"ready"`},
		{listOf(), `[]`},
		{mapOf(), `{}`},
		{listOf(i(1), s("two"), listOf(i(3)), mapOf("four", i(4)), core.NewNone(), core.NewBoolean(true)), `[1,"two",[3],{"four":4},null,true]`},
		{mapOf("zeta", i(1), "alpha", mapOf("d", i(2), "c", listOf()), "", i(3), "k\"\n", i(4)), `{"zeta":1,"alpha":{"d":2,"c":[]},"":3,"k\"\n":4}`},
		// A Float is written with the fewest digits that read back as it,
		// and always as a Float.
		{f(1.5), `1.5`},
		{f(0.1), `0.1`},
		{f(-0.25), `-0.25`},
		{f(2), `2.0`},
		{f(0), `0.0`},
		{f(math.Copysign(0, -1)), `-0.0`},
		{f(123456.789), `123456.789`},
		{f(1e6), `1000000.0`},
		{f(9007199254740993), `9007199254740992.0`},
		{f(1e20), `100000000000000000000.0`},
		{f(123456789012345680000), `123456789012345680000.0`},
		{f(1e21), `1e+21`},
		{f(-1.5e300), `-1.5e+300`},
		{f(math.MaxFloat64), `1.7976931348623157e+308`},
		{f(0.000001), `0.000001`},
		{f(0.00000123), `0.00000123`},
		{f(1e-7), `1e-7`},
		{f(-2.5e-8), `-2.5e-8`},
		{f(1.25e-9), `1.25e-9`},
		{f(1e-10), `1e-10`},
		{f(1.5e-100), `1.5e-100`},
		{f(math.SmallestNonzeroFloat64), `5e-324`},
		// A BigDecimal is written exactly, in the digits it has.
		{bigDecimal(t, "1.50"), `1.50`},
		{bigDecimal(t, "-0.000001"), `-0.000001`},
		{bigDecimal(t, "123456789012345678901234567890.123456789"), `123456789012345678901234567890.123456789`},
		{bigDecimal(t, "1E+3"), `1E+3`},
		{bigDecimal(t, "1E-7"), `1E-7`},
		{bigDecimal(t, "1E+400"), `1E+400`},
		{bigDecimal(t, "0"), `0`},
		{bigDecimal(t, "-0"), `-0`},
	} {
		if got := written(t, tc.v); got != tc.want {
			t.Errorf("ToJSON(%s) = %s, want %s", tc.v.String(), got, tc.want)
		}
	}
}

// The values a program makes are written as the data they are: a typed
// list or map, a value of a type the program defined, a flex container,
// the none of the type literal.
func TestToJSONWritesAProgramsValues(t *testing.T) {
	e := engine(t, host.Options{})
	eval(t, e, `def Uid Integer  def Name String  def Pt (refine Record [ { x:Integer } { y:Integer } ])`)
	for _, tc := range []struct{ src, want string }{
		{`[:Integer 1 2]`, `[1,2]`},
		{`{:Integer b:1 a:2}`, `{"b":1,"a":2}`},
		{`make Uid 7`, `7`},
		{`make Name "n"`, `"n"`},
		{`make Pt {x:1 y:2}`, `{"x":1,"y":2}`},
		{`flex [1 [2] {a:3}]`, `[1,[2],{"a":3}]`},
		{`flex {b:1 a:(flex [2])}`, `{"b":1,"a":[2]}`},
		{`b:1`, `{"b":1}`},
		{`none`, `null`},
		{`None`, `null`},
		{`quote ready`, `"ready"`},
		{`0d123456789012345678901234567890`, `123456789012345678901234567890`},
		{`0d1.50`, `1.50`},
		{`10.0 div 4`, `2.5`},
		{`4.0 div 2`, `2.0`},
		{`{name:"é" list:[1 2.5 true none] nested:{k:[]}}`, `{"name":"é","list":[1,2.5,true,null],"nested":{"k":[]}}`},
	} {
		if got := written(t, one(t, e, tc.src)); got != tc.want {
			t.Errorf("ToJSON of `%s` = %s, want %s", tc.src, got, tc.want)
		}
	}
}

// A Float is written as JavaScript writes a number, which is how
// encoding/json writes a float64 — but for a whole one, which has its
// fraction — and reads back as the same float64.
func TestToJSONWritesFloatsAsJavaScriptDoes(t *testing.T) {
	floats := []float64{0, 1, -1, 0.5, 1e-6, 1e-7, 9.999999e-7, 1e20, 1e21, 9.999999999999999e20, 1.0000000000000001e21,
		1e22, 1e23, 1e100, 1e-100, 1e-9, 1e-10, 1.5e-7, 1.5e-10, 4.9e-324, 2.2250738585072014e-308, 1.7976931348623157e308,
		123456789, 0.1 + 0.2, 1.0 / 3.0, math.Pi, math.E, 100, 1e15, 1e16, 1e17, 5e-5, 1 << 53, 1<<53 + 2, 1 << 63, 1 << 64}
	r := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		if f := math.Float64frombits(r.Uint64()); !math.IsNaN(f) && !math.IsInf(f, 0) {
			floats = append(floats, f)
		}
		// And numbers of an ordinary size.
		floats = append(floats, math.Round(r.Float64()*1e6)/1e3, float64(r.IntN(2000)-1000), (r.Float64()-0.5)*math.Pow10(r.IntN(60)-30))
	}
	for _, f := range floats {
		got := written(t, core.NewFloat(f))
		std, err := json.Marshal(f)
		must(t, err)
		want := string(std)
		if !strings.ContainsAny(want, ".e") {
			want += ".0"
		}
		if got != want {
			t.Fatalf("ToJSON(%g) = %s; JavaScript writes %s", f, got, std)
		}
		if back, err := strconv.ParseFloat(got, 64); err != nil || math.Float64bits(back) != math.Float64bits(f) {
			t.Fatalf("ToJSON(%g) = %s, which reads back as %g (%v)", f, got, back, err)
		}
		// FromJSON reads it as the Float, or as the Integer a whole one
		// in range is.
		v := read(t, got)
		if n, err := core.AsFloat(v); err == nil {
			if n != f {
				t.Fatalf("ToJSON(%g) = %s, which FromJSON reads as the Float %g", f, got, n)
			}
		} else if n, err := core.AsInteger(v); err != nil || float64(n) != f {
			t.Fatalf("ToJSON(%g) = %s, which FromJSON reads as %s", f, got, shown(v))
		}
	}
}

// A string is escaped as the kernel's JSON print escapes one, character
// for character, and encoding/json reads it back as the string.
func TestToJSONEscapesAsTheKernelDoes(t *testing.T) {
	check := func(s string) {
		t.Helper()
		got := written(t, core.NewString(s))
		if want := core.FormatValueJSON(core.NewString(s)); got != want {
			t.Fatalf("ToJSON(%q) = %s; the kernel writes %s", s, got, want)
		}
		var back string
		if err := json.Unmarshal([]byte(got), &back); err != nil || back != s {
			t.Fatalf("ToJSON(%q) = %s, which reads back as %q (%v)", s, got, back, err)
		}
		if again, err := core.AsString(read(t, got)); err != nil || again != s {
			t.Fatalf("ToJSON(%q) = %s, which FromJSON reads as %q (%v)", s, got, again, err)
		}
		for _, c := range got {
			if c < 0x20 || c >= 0x7f && c <= 0x9f {
				t.Fatalf("ToJSON(%q) = %q: a control character is written raw", s, got)
			}
		}
	}
	// Every character alone and between others, up past the controls, and
	// a spread of the rest.
	for c := rune(0); c <= 0x10FFFF; c++ {
		if c >= 0x300 && c%0x101 != 0 && c != 0x2028 && c != 0x2029 && c != 0xFFFD && c != 0xFFFF && c != 0x10000 && c != 0x10FFFF {
			continue
		}
		if !utf8.ValidRune(c) {
			continue
		}
		check(string(c))
		check("a" + string(c) + "b" + string(c))
	}
	check("")
	check(strings.Repeat("plain ", 100))
	check(strings.Repeat("\"\\\n", 100))
	check("\u0085")
}

func TestToJSONRefusals(t *testing.T) {
	e := engine(t, host.Options{})
	i := core.NewInteger
	fn := one(t, e, `fn [[x:Integer] [Integer] [x add 1]]`)
	for _, tc := range []struct {
		name   string
		v      core.Value
		detail string
	}{
		{"not a number", core.NewFloat(math.NaN()), "ToJSON: a Float that is NaN has no JSON form"},
		{"infinite", core.NewFloat(math.Inf(1)), "ToJSON: a Float that is +Inf has no JSON form"},
		{"infinite below", core.NewFloat(math.Inf(-1)), "ToJSON: a Float that is -Inf has no JSON form"},
		{"a decimal that is no number", bigDecimal(t, "NaN"), "ToJSON: a BigDecimal that is NaN has no JSON form"},
		{"an infinite decimal", bigDecimal(t, "-Infinity"), "ToJSON: a BigDecimal that is -Infinity has no JSON form"},
		{"a string that is not UTF-8", core.NewString("ab\xffcd"), "ToJSON: a String that is not UTF-8 has no JSON form"},
		{"a string cut inside a character", core.NewString("é\xc3"), "ToJSON: a String that is not UTF-8 has no JSON form"},
		{"a surrogate half as bytes", core.NewString("\xed\xa0\x80"), "ToJSON: a String that is not UTF-8 has no JSON form"},
		{"a key that is not UTF-8", mapOf("ok", i(1), "k\xff", i(2)), `ToJSON: a key that is not UTF-8 has no JSON form: "k\xff"`},
		{"an atom that is not UTF-8", core.NewAtom("a\xff"), "ToJSON: an atom whose name is not UTF-8 has no JSON form"},
		{"a function", fn, "ToJSON: a function has no JSON form"},
		{"a type", one(t, e, `Integer`), "ToJSON: a type has no JSON form"},
		{"the type of everything", one(t, e, `Any`), "ToJSON: a type has no JSON form"},
		{"a type of numbers past ten", one(t, e, `Integer gt 10`), "ToJSON: a type has no JSON form"},
		{"a type of lists", one(t, e, `[:Integer]`), "ToJSON: a type has no JSON form"},
		{"a type of maps", one(t, e, `{:Integer}`), "ToJSON: a type has no JSON form"},
		{"a union", one(t, e, `Integer or String`), "ToJSON: a type has no JSON form"},
		{"an XML element", one(t, e, `<a b="1">t</a>`), "ToJSON: a value of the type Xml has no JSON form"},
		{"no value", core.Value{}, "ToJSON: the zero core.Value, which is no value, has no JSON form"},
		// The place of the refused value is named, from the value given.
		{"in a list", listOf(i(1), i(2), fn), "ToJSON: at [2]: a function has no JSON form"},
		{"in a map", mapOf("a", i(1), "run", fn), `ToJSON: at ["run"]: a function has no JSON form`},
		{"deep", mapOf("items", listOf(mapOf("id", i(1)), mapOf("id", i(2), "tags", listOf(core.NewString("x"), core.NewFloat(math.NaN()))))),
			`ToJSON: at ["items"][1]["tags"][1]: a Float that is NaN has no JSON form`},
		{"under a key that needs quoting", mapOf("a \"b\"\n", listOf(fn)), `ToJSON: at ["a \"b\"\n"][0]: a function has no JSON form`},
		{"a key, deep", listOf(mapOf("a", mapOf("\xfe", i(1)))), `ToJSON: at [0]["a"]: a key that is not UTF-8 has no JSON form: "\xfe"`},
		{"words", one(t, e, `quote [a b]`), "ToJSON: at [0]: a value of the type Word has no JSON form"},
		{"a type in a program's map", one(t, e, `{a:[1 Integer]}`), `ToJSON: at ["a"][1]: a type has no JSON form`},
	} {
		var b bytes.Buffer
		err := host.ToJSON(&b, tc.v)
		if err == nil {
			t.Errorf("%s: wrote %q, want a refusal", tc.name, b.String())
			continue
		}
		be := coded(t, err)
		if be.Code != "unsupported" || be.Detail != tc.detail || be.Hint == "" {
			t.Errorf("%s:\n got %s: %s\nwant unsupported: %s", tc.name, be.Code, be.Detail, tc.detail)
		}
		if b.Len() != 0 {
			t.Errorf("%s: %q was written before the refusal", tc.name, b.String())
		}
	}
}

// A value may nest as deep as a text may, and no deeper; a value that
// holds itself is one that never ends.
func TestToJSONDepthBound(t *testing.T) {
	deep := func(depth int) core.Value {
		v := core.NewInteger(1)
		for range depth {
			v = listOf(v)
		}
		return v
	}
	// The deepest value there is a text for, and FromJSON reads it back.
	text := written(t, deep(core.MaxValueDepth))
	if text != nested(core.MaxValueDepth, "1") {
		t.Errorf("the deepest value is written as %d bytes", len(text))
	}
	read(t, text)

	e := engine(t, host.Options{})
	for name, v := range map[string]core.Value{
		"a level deeper":              deep(core.MaxValueDepth + 1),
		"far deeper":                  deep(3 * core.MaxValueDepth),
		"a map that holds itself":     one(t, e, `def m (flex {})  m set 'self' m  m`),
		"a list that holds itself":    one(t, e, `def l (flex [1])  l push l  l`),
		"a deep value inside a value": mapOf("a", listOf(deep(core.MaxValueDepth))),
	} {
		var b bytes.Buffer
		err := host.ToJSON(&b, v)
		if err == nil {
			t.Errorf("%s: wrote %d bytes, want a refusal", name, b.Len())
			continue
		}
		if be := coded(t, err); be.Code != "evaluation_limit" || !core.IsValueTooDeep(err) {
			t.Errorf("%s: %s: %s", name, be.Code, be.Detail)
		}
		if b.Len() != 0 {
			t.Errorf("%s: %d bytes were written before the refusal", name, b.Len())
		}
	}
}

// writes keeps what is written to it and counts the writes, and fails
// them when it is to.
type writes struct {
	buf  bytes.Buffer
	n    int
	fail error
}

func (w *writes) Write(p []byte) (int, error) {
	w.n++
	if w.fail != nil {
		return 0, w.fail
	}
	return w.buf.Write(p)
}

func (w *writes) String() string { return w.buf.String() }

// The text is written whole, in one write; an error of the writer's is
// the error, as a host_error.
func TestToJSONWritesOnce(t *testing.T) {
	v := read(t, string(records()))
	var w writes
	must(t, host.ToJSON(&w, v))
	if w.n != 1 || !strings.HasSuffix(w.String(), "}]\n") {
		t.Errorf("%d writes; the text is %d bytes", w.n, len(w.String()))
	}

	full := errors.New("the disk is full")
	err := host.ToJSON(&writes{fail: full}, v)
	if be := coded(t, err); be.Code != "host_error" || be.Detail != "writing JSON: the disk is full" || !errors.Is(err, full) {
		t.Errorf("a writer's error: %s: %s", be.Code, be.Detail)
	}
}

// One call after another writes a stream of lines, which JSONValues reads
// back value by value.
func TestToJSONWritesAStream(t *testing.T) {
	values := []core.Value{mapOf("n", core.NewInteger(1)), listOf(), core.NewString("a\nb"), core.NewNone(), core.NewFloat(2.5), bigInt("12345678901234567890")}
	var b bytes.Buffer
	for _, v := range values {
		must(t, host.ToJSON(&b, v))
	}
	if got, want := b.String(), "{\"n\":1}\n[]\n\"a\\nb\"\nnull\n2.5\n12345678901234567890\n"; got != want {
		t.Errorf("the stream is %q, want %q", got, want)
	}
	i := 0
	for v, err := range host.JSONValues(&b) {
		must(t, err)
		if got, want := shown(v), shown(values[i]); got != want {
			t.Errorf("value %d read back as %s, want %s", i, got, want)
		}
		i++
	}
	if i != len(values) {
		t.Errorf("%d values read back, want %d", i, len(values))
	}
}

// What is read is written back as it was read: integers exact whatever
// their size, and a map's keys in the order they stood.
func TestJSONRoundTripIsExact(t *testing.T) {
	for _, text := range []string{
		`{"id":9007199254740993,"big":123456789012345678901234567890,"min":-9223372036854775808,"over":9223372036854775808}`,
		`{"zeta":1,"alpha":2,"Mid":3,"10":4,"9":5,"":6,"é":7,"nested":{"b":[],"a":{}}}`,
		`[0,-1,1.5,-0.25,1e+21,1e-7,"",null,true,false,[],{}]`,
		`{"text":"é ☃ 𝄞 \" \\ \n \u0000 \u007f \u0085"}`,
		`[[[[[[[[[[{"k":[[[[[[[[[[1]]]]]]]]]]}]]]]]]]]]]`,
		`"plain"`, `0`, `null`,
	} {
		v := read(t, text)
		if got := written(t, v); got != text {
			t.Errorf("read      %s\nand wrote %s", text, got)
		}
	}
	// Bound to a name, the data is the program's, as exact as it was
	// read; and what the program gives is written the same way.
	e := engine(t, host.Options{})
	must(t, e.Bind("order", read(t, `{"id":9007199254740993,"lines":[{"sku":"a-1","qty":2},{"sku":"b-2","qty":3}]}`)))
	if got := written(t, one(t, e, `{next:(order.id add 1) skus:[order.lines.0.sku order.lines.1.sku] first:(order.lines.0)}`)); got != `{"next":9007199254740994,"skus":["a-1","b-2"],"first":{"sku":"a-1","qty":2}}` {
		t.Errorf("the program's value is written %s", got)
	}
}
