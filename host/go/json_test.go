package host_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
	"unicode/utf8"

	core "github.com/boru-lang/boru/core/go"
	host "github.com/boru-lang/boru/host/go"
)

// read is the value FromJSON reads text as.
func read(t *testing.T, text string) core.Value {
	t.Helper()
	v, err := host.FromJSON(strings.NewReader(text))
	if err != nil {
		t.Fatalf("FromJSON(%q): %v", text, err)
	}
	return v
}

// shown is v as a test states it: its type's name, and its print.
func shown(v core.Value) string {
	return v.Parent().Name() + " " + v.String()
}

func TestFromJSONReadsEachKindOfValue(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{`null`, "None none"},
		{`true`, "Boolean true"},
		{`false`, "Boolean false"},
		{`0`, "Integer 0"},
		{`-0`, "Integer 0"},
		{`42`, "Integer 42"},
		{`-7`, "Integer -7"},
		{`""`, "EmptyString ''"},
		{`"text"`, "ProperString 'text'"},
		{`[]`, "List []"},
		{`{}`, "Map {}"},
		{`[1,"two",[3],{"four":4},null,true]`, "List [1 'two' [3] {four:4} none true]"},
		{`{"b":1,"a":{"d":2,"c":[]}}`, "Map {b:1 a:{d:2 c:[]}}"},
		// White space stands between tokens and nowhere else matters.
		{" \t\r\n[ 1 ,\n\t2 ] \n", "List [1 2]"},
		{"{ \"a\" : 1 , \"b\" : [ ] }", "Map {a:1 b:[]}"},
		// A byte order mark before the text is passed over.
		{"\xef\xbb\xbf{\"a\":1}", "Map {a:1}"},
		{"\xef\xbb\xbf 7", "Integer 7"},
	} {
		if got := shown(read(t, tc.text)); got != tc.want {
			t.Errorf("FromJSON(%q) = %s, want %s", tc.text, got, tc.want)
		}
	}
}

// A map's keys stand in the order they are written, whatever it is.
func TestFromJSONKeepsKeyOrder(t *testing.T) {
	text := `{"zeta":1,"alpha":2,"Mid":3,"10":4,"9":5,"":6,"é":7}`
	m, err := core.AsMap(read(t, text))
	must(t, err)
	if got, want := strings.Join(m.Keys(), "|"), "zeta|alpha|Mid|10|9||é"; got != want {
		t.Errorf("keys %q, want %q", got, want)
	}
	// The bridge, given the same document decoded by encoding/json, has
	// them sorted: the order was lost before it saw them.
	var decoded any
	must(t, json.Unmarshal([]byte(text), &decoded))
	sorted, err := core.AsMap(core.FromNative(decoded))
	must(t, err)
	if got, want := strings.Join(sorted.Keys(), "|"), "|10|9|Mid|alpha|zeta|é"; got != want {
		t.Errorf("the bridge's keys %q, want %q", got, want)
	}
}

func TestFromJSONReadsStrings(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{`"plain"`, "plain"},
		{`"é ☃ 𝄞"`, "é ☃ 𝄞"},
		{`"\" \\ \/ \b \f \n \r \t"`, "\" \\ / \b \f \n \r \t"},
		{`"\u0041\u00e9\u2603"`, "Aé☃"},
		{`"\u00E9\u00e9"`, "éé"},
		{`"\ud834\udd1e"`, "𝄞"},
		{`"\uD834\uDD1E!"`, "𝄞!"},
		{`"\u0000"`, "\x00"},
		{`"a\\"`, `a\`},
		{`"\\\""`, `\"`},
		{`"\ufffd"`, "\ufffd"},
		// DEL and the C1 controls are not controls to JSON.
		{"\"\x7f\u0085\"", "\x7f\u0085"},
		// A string ten times the reader's first buffer.
		{`"` + strings.Repeat("abcdefgh", 5000) + `\n"`, strings.Repeat("abcdefgh", 5000) + "\n"},
	} {
		got, err := core.AsString(read(t, tc.text))
		must(t, err)
		if got != tc.want {
			t.Errorf("FromJSON(%.40q) = %.40q, want %.40q", tc.text, got, tc.want)
		}
	}
}

// numberText is a number written as text, as encoding/json hands one over
// (json.Number): what the bridge reads as the number.
type numberText = json.Number

// An integer is read exactly, whatever its size, and a number written
// with a fraction or an exponent as a float64 is; each as the bridge
// reads the same text.
func TestFromJSONReadsNumbersAsTheBridgeDoes(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{`1`, "Integer 1"},
		{`123456789012345678`, "Integer 123456789012345678"},   // 18 digits
		{`-123456789012345678`, "Integer -123456789012345678"}, // 18 digits
		{`1234567890123456789`, "Integer 1234567890123456789"}, // 19 digits
		{`9007199254740993`, "Integer 9007199254740993"},       // 2^53 + 1: no float64 holds it
		{`9223372036854775807`, "Integer 9223372036854775807"},
		{`-9223372036854775808`, "Integer -9223372036854775808"},
		{`9223372036854775808`, "BigInteger 0d9223372036854775808"},
		{`-9223372036854775809`, "BigInteger -0d9223372036854775809"},
		{`123456789012345678901234567890`, "BigInteger 0d123456789012345678901234567890"},
		{`1.5`, "Float 1.5"},
		{`-0.25`, "Float -0.25"},
		{`0.1`, "Float 0.1"},
		{`1e-7`, "Float 0.0000001"},
		{`1E+30`, "Float 1e+30"},
		{`2.5e3`, "Integer 2500"},
		// A whole number is an Integer however it is written.
		{`1.0`, "Integer 1"},
		{`1e2`, "Integer 100"},
		{`-0.0`, "Integer 0"},
		{`10.00`, "Integer 10"},
		// Written with a fraction it is read as a float64 is: rounded.
		{`9007199254740993.0`, "Integer 9007199254740992"},
		// Whole, and past the Integer range: a Float.
		{`1e19`, "Float 10000000000000000000.0"},
		{`9223372036854775808.0`, "Float 9223372036854776000.0"},
		{`-9223372036854775808.0`, "Integer -9223372036854775808"},
		// Too small to tell from nothing.
		{`1e-400`, "Integer 0"},
	} {
		v := read(t, tc.text)
		if got := shown(v); got != tc.want {
			t.Errorf("FromJSON(%s) = %s, want %s", tc.text, got, tc.want)
		}
		bridged, err := core.FromNativeStrict(numberText(tc.text))
		must(t, err)
		if got, want := shown(v), shown(bridged); got != want {
			t.Errorf("FromJSON(%s) = %s; the bridge reads the same text as %s", tc.text, got, want)
		}
	}
}

func TestFromJSONRefusals(t *testing.T) {
	for _, tc := range []struct {
		text     string
		row, col int
		detail   string
	}{
		// No text.
		{``, 1, 1, "there is no JSON text: the input is empty"},
		{" \n\n  ", 3, 3, "there is no JSON text: the input is empty"},
		// More than one.
		{`1 2`, 1, 3, "`2` after the end of the text, which is one value"},
		{"{}\n[]", 2, 1, "`[` after the end of the text, which is one value"},
		{`nullx`, 1, 5, "`x` after the end of the text, which is one value"},
		{`01`, 1, 1, "a number written with a leading zero"},
		// What starts no value.
		{`x`, 1, 1, "`x` where a value should be"},
		{`[1,]`, 1, 4, "`]` where a value should be"},
		{`[,1]`, 1, 2, "`,` where a value should be"},
		{`+1`, 1, 1, "`+` where a value should be"},
		{`.5`, 1, 1, "`.` where a value should be"},
		{`'a'`, 1, 1, "`'` where a value should be"},
		{"[\x01]", 1, 2, "the character U+0001 where a value should be"},
		{`[é]`, 1, 2, "the character U+00E9 where a value should be"},
		{"[\xff]", 1, 2, "the character U+FFFD where a value should be"},
		{"[\xc3]", 1, 2, "the character U+FFFD where a value should be"},
		{"[1,\xe2\x98", 1, 4, "the character U+FFFD where a value should be"},
		{`[☃]`, 1, 2, "the character U+2603 where a value should be"},
		{`[1 𝄞]`, 1, 4, "the character U+1D11E where a list goes on with `,` or ends with `]`"},
		// A mark that is not whole is no mark.
		{"\xef\xbb", 1, 1, "the character U+FFFD where a value should be"},
		{"\xef", 1, 1, "the character U+FFFD where a value should be"},
		{"\xef\xbb\xbe1", 1, 1, "the character U+FEFE where a value should be"},
		{"\xef\xbf\xbd", 1, 1, "the character U+FFFD where a value should be"},
		{`NaN`, 1, 1, "`N` where a value should be"},
		// Words.
		{`tru`, 1, 4, "the text ends inside the word true"},
		{`[trux]`, 1, 2, "a word that is not a value: the one that starts with `t` is true"},
		{`fals`, 1, 5, "the text ends inside the word false"},
		{`False`, 1, 1, "`F` where a value should be"},
		{`nil`, 1, 1, "a word that is not a value: the one that starts with `n` is null"},
		// Lists.
		{`[`, 1, 2, "the text ends where a value should be"},
		{`[1`, 1, 3, "the text ends inside a list"},
		{`[1,`, 1, 4, "the text ends where a value should be"},
		{`[1 2]`, 1, 4, "`2` where a list goes on with `,` or ends with `]`"},
		{`[1}`, 1, 3, "`}` where a list goes on with `,` or ends with `]`"},
		{`]`, 1, 1, "`]` where a value should be"},
		// Maps.
		{`{`, 1, 2, "the text ends inside a map"},
		{`{"a"`, 1, 5, "the text ends inside a map"},
		{`{"a":`, 1, 6, "the text ends where a value should be"},
		{`{"a":1`, 1, 7, "the text ends inside a map"},
		{`{"a":1,`, 1, 8, "the text ends inside a map"},
		{`{a:1}`, 1, 2, "`a` where a map's key should be, a string in double quotes"},
		{`{1:1}`, 1, 2, "`1` where a map's key should be, a string in double quotes"},
		{`{"a":1,}`, 1, 8, "`}` where a map's key should be, a string in double quotes"},
		{`{"a" 1}`, 1, 6, "`1` where `:` should follow a map's key"},
		{`{"a":1 "b":2}`, 1, 8, "`\"` where a map goes on with `,` or ends with `}`"},
		{`{"a":1]`, 1, 7, "`]` where a map goes on with `,` or ends with `}`"},
		// A key written twice is refused where it is written again.
		{`{"a":1,"b":2,"a":3}`, 1, 14, "the key \"a\" is written twice in one map"},
		{`{"":1,"":2}`, 1, 7, "the key \"\" is written twice in one map"},
		{`{"a":{"x":1,"x":[2]}}`, 1, 13, "the key \"x\" is written twice in one map"},
		{"{\"k\\n\":1,\n \"k\\u000a\":2}", 2, 2, "the key \"k\\n\" is written twice in one map"},
		{`{"a":1,"a"`, 1, 8, "the key \"a\" is written twice in one map"},
		// Strings.
		{`"abc`, 1, 5, "the text ends inside a string"},
		{`"abc\`, 1, 6, "the text ends inside a string"},
		{`"abc\"`, 1, 7, "the text ends inside a string"},
		{`{"abc`, 1, 6, "the text ends inside a string"},
		{"\"a\nb\"", 1, 3, "a control character (U+000A) inside a string, where JSON writes an escape"},
		{"\"a\tb\"", 1, 3, "a control character (U+0009) inside a string, where JSON writes an escape"},
		{"\"\x00\"", 1, 2, "a control character (U+0000) inside a string, where JSON writes an escape"},
		{`"a\xb"`, 1, 3, "a backslash before `x`, which is no escape of JSON's"},
		{`"\'"`, 1, 2, "a backslash before `'`, which is no escape of JSON's"},
		{`"\é"`, 1, 2, "a backslash before the character U+00E9, which is no escape of JSON's"},
		{"\"\\\t\"", 1, 2, "a backslash before the character U+0009, which is no escape of JSON's"},
		{"\"a\\\n\"", 1, 3, "a backslash before the character U+000A, which is no escape of JSON's"},
		{`"\U0041"`, 1, 2, "a backslash before `U`, which is no escape of JSON's"},
		{`"ab\u12"`, 1, 4, "`\\u` without the four hex digits of a character after it"},
		{`"\u12g4"`, 1, 2, "`\\u` without the four hex digits of a character after it"},
		{`"\u"`, 1, 2, "`\\u` without the four hex digits of a character after it"},
		{`"\ud834"`, 1, 2, "an escape that is half of a surrogate pair, and no character"},
		{`"\ud834x"`, 1, 2, "an escape that is half of a surrogate pair, and no character"},
		{`"\ud834\u0041"`, 1, 2, "an escape that is half of a surrogate pair, and no character"},
		{`"\ud834\ud834"`, 1, 2, "an escape that is half of a surrogate pair, and no character"},
		{`"\udd1e\ud834"`, 1, 2, "an escape that is half of a surrogate pair, and no character"},
		{`"\ud834\udd"`, 1, 2, "an escape that is half of a surrogate pair, and no character"},
		{`"x\udd1e"`, 1, 3, "an escape that is half of a surrogate pair, and no character"},
		{"\"ab\xffcd\"", 1, 4, "a string with a byte (0xff) that is not UTF-8"},
		{"\"é\xc3\"", 1, 3, "a string with a byte (0xc3) that is not UTF-8"},
		{"\"\\n\xed\xa0\x80\"", 1, 4, "a string with a byte (0xed) that is not UTF-8"},
		{"{\"\xff\":1}", 1, 3, "a string with a byte (0xff) that is not UTF-8"},
		// Numbers.
		{`-`, 1, 2, "the text ends inside a number"},
		{`-x`, 1, 2, "`x` where a number's digits should go on"},
		{`[-]`, 1, 3, "`]` where a number's digits should go on"},
		{`--1`, 1, 2, "`-` where a number's digits should go on"},
		{`1.`, 1, 3, "the text ends inside a number"},
		{`[1.]`, 1, 4, "`]` where a number's digits should go on"},
		{`1.e5`, 1, 3, "`e` where a number's digits should go on"},
		{`1e`, 1, 3, "the text ends inside a number"},
		{`1e+`, 1, 4, "the text ends inside a number"},
		{`[1e-]`, 1, 5, "`]` where a number's digits should go on"},
		{`1E+x`, 1, 4, "`x` where a number's digits should go on"},
		{`00`, 1, 1, "a number written with a leading zero"},
		{`-012`, 1, 2, "a number written with a leading zero"},
		{`[1.5.2]`, 1, 5, "`.` where a list goes on with `,` or ends with `]`"},
		{`0x10`, 1, 2, "`x` after the end of the text, which is one value"},
		{`1_000`, 1, 2, "`_` after the end of the text, which is one value"},
		{`1e400`, 1, 1, "the number 1e400 is beyond a Float's range"},
		{`[1, -1E400]`, 1, 5, "the number -1E400 is beyond a Float's range"},
		{`1` + strings.Repeat("0", 400) + `.5`, 1, 1, "the number 1000000000000000000000000000000000000000… is beyond a Float's range"},
		// The place is counted in characters, and over lines.
		{"[\n  \"é☃𝄞\", x\n]", 2, 10, "`x` where a value should be"},
		{"{\"a\":1,\r\n\"b\":\r\n  tru }", 3, 3, "a word that is not a value: the one that starts with `t` is true"},
	} {
		// Each is refused the same way however the text arrives.
		for how, r := range map[string]io.Reader{
			"at once":          strings.NewReader(tc.text),
			"a byte at a time": iotest.OneByteReader(strings.NewReader(tc.text)),
		} {
			_, err := host.FromJSON(r)
			if err == nil {
				t.Errorf("FromJSON(%.50q), %s: no error, want %q", tc.text, how, tc.detail)
				continue
			}
			be := coded(t, err)
			if be.Code != "json_error" || be.Detail != tc.detail || be.Row != tc.row || be.Col != tc.col {
				t.Errorf("FromJSON(%.50q), %s:\n got %s at %d:%d: %s\nwant json_error at %d:%d: %s", tc.text, how, be.Code, be.Row, be.Col, be.Detail, tc.row, tc.col, tc.detail)
			}
		}
	}
}

// A stream's first text is given when it has been read: the reader does
// not wait on what follows it to know that no byte order mark stands
// before it.
func TestJSONValuesDoesNotWaitOnTheStart(t *testing.T) {
	for _, first := range []string{"0\n", "{}", `""`, "[]"} {
		pr, pw := io.Pipe()
		go func() {
			// The text, and then nothing: the writer stays open until
			// the value has been taken.
			io.WriteString(pw, first)
		}()
		for v, err := range host.JSONValues(pr) {
			must(t, err)
			if got, want := v.String(), read(t, first).String(); got != want {
				t.Errorf("the first text of the stream %q is %s, want %s", first, got, want)
			}
			break
		}
		pw.Close()
	}
}

// nested is depth lists, one inside the next, around inner.
func nested(depth int, inner string) string {
	return strings.Repeat("[", depth) + inner + strings.Repeat("]", depth)
}

// A text may nest as deep as a value may (core.MaxValueDepth), and no
// deeper: the bound is the bridge's.
func TestFromJSONDepthBound(t *testing.T) {
	deep := func(v core.Value) int {
		n := 0
		for {
			l, err := core.AsList(v)
			if err != nil || l.Len() == 0 {
				return n
			}
			v, n = l.Get(0), n+1
		}
	}
	const most = core.MaxValueDepth
	for _, tc := range []struct {
		text string
		ok   bool
		col  int // of the value that is one level too deep
	}{
		{nested(most, "1"), true, 0},
		{nested(most+1, "1"), false, most + 2},
		{nested(most+1, ""), true, 0},
		{nested(most+2, ""), false, most + 2},
		{nested(most, `{"a":1}`), false, most + 6},
		{nested(most, `{}`), true, 0},
		{strings.Repeat(`{"a":`, most) + "1" + strings.Repeat("}", most), true, 0},
		{strings.Repeat(`{"a":`, most+1) + "1" + strings.Repeat("}", most+1), false, 5*(most+1) + 1},
	} {
		v, err := host.FromJSON(strings.NewReader(tc.text))
		// The bridge, on the same document as encoding/json decodes it —
		// where it does: it has a bound of its own on a text's nesting.
		var decoded any
		if json.Unmarshal([]byte(tc.text), &decoded) == nil {
			if _, bridgeErr := core.FromNativeStrict(decoded); (bridgeErr == nil) != tc.ok {
				t.Errorf("%.20s…: the bridge's error is %v, want ok=%v", tc.text, bridgeErr, tc.ok)
			}
		}
		if tc.ok {
			if err != nil {
				t.Errorf("%.20s… (%d bytes): %v", tc.text, len(tc.text), err)
			} else if strings.HasPrefix(tc.text, "[") && deep(v) < most {
				t.Errorf("%.20s…: read %d deep", tc.text, deep(v))
			}
			continue
		}
		if err == nil {
			t.Errorf("%.20s… (%d bytes): no error", tc.text, len(tc.text))
			continue
		}
		be := coded(t, err)
		if be.Code != "evaluation_limit" || be.Detail != "the JSON text nests deeper than 10000 levels" || be.Row != 1 || be.Col != tc.col {
			t.Errorf("%.20s…: %s at %d:%d, want column %d: %s", tc.text, be.Code, be.Row, be.Col, tc.col, be.Detail)
		}
	}
}

// An integer of up to ten thousand digits is read, exactly; a longer one
// is refused, which takes time out of proportion to its length to read.
func TestFromJSONDigitsBound(t *testing.T) {
	most := strings.Repeat("9", 10000)
	for _, text := range []string{most, "-" + most} {
		v := read(t, text)
		n, err := core.AsBigInteger(v)
		must(t, err)
		if got := n.String(); got != text {
			t.Errorf("%d digits read back as %d digits", len(text), len(got))
		}
	}
	for _, text := range []string{most + "9", "-" + most + "9", "[1," + most + "0]"} {
		_, err := host.FromJSON(strings.NewReader(text))
		if err == nil {
			t.Errorf("%d digits: no error", len(text))
			continue
		}
		if be := coded(t, err); be.Code != "evaluation_limit" || be.Detail != "an integer of 10001 digits: the most read is 10000" || be.Row != 1 {
			t.Errorf("%d digits: %s at %d:%d: %s", len(text), be.Code, be.Row, be.Col, be.Detail)
		}
	}
	// The bound is on an integer's digits. A number with a fraction is
	// read as a float64, in time that goes with its length.
	long := "1." + strings.Repeat("3", 200000)
	if got := shown(read(t, long)); got != "Float 1.3333333333333333" {
		t.Errorf("a long fraction read as %s", got)
	}
}

// A stream is read as it arrives, however it arrives: a byte at a time,
// with its end announced along with its last bytes, or with reads that
// give nothing before one that gives something.
func TestFromJSONReadsAnyReader(t *testing.T) {
	text := "{\"list\": [1, 2.5, \"three\", \"\\u00e9\\ud834\\udd1e\", null, true, false, -12345678901234567890],\n \"map\": {\"k\": \"" +
		strings.Repeat("long ", 2000) + "\"}}\n"
	want := read(t, text).String()
	for name, r := range map[string]io.Reader{
		"a byte at a time":       iotest.OneByteReader(strings.NewReader(text)),
		"half of what is asked":  iotest.HalfReader(strings.NewReader(text)),
		"its end with its data":  iotest.DataErrReader(strings.NewReader(text)),
		"a byte, end with data":  iotest.DataErrReader(iotest.OneByteReader(strings.NewReader(text))),
		"empty reads in between": &stutter{r: strings.NewReader(text), empties: 99},
	} {
		v, err := host.FromJSON(r)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := v.String(); got != want {
			t.Errorf("%s: read %.60s…, want %.60s…", name, got, want)
		}
	}
}

// stutter is a reader that gives nothing, and no error, empties times
// before each read that gives a byte.
type stutter struct {
	r       io.Reader
	empties int
	n       int
}

func (s *stutter) Read(p []byte) (int, error) {
	if s.n < s.empties {
		s.n++
		return 0, nil
	}
	s.n = 0
	return s.r.Read(p[:1])
}

// A reader's own error is the error, wherever in a text it comes, as a
// host_error that wraps it; a reader that keeps giving nothing has
// stopped.
func TestFromJSONGivesTheReadersError(t *testing.T) {
	broken := errors.New("the pipe broke")
	for _, text := range []string{``, `  `, `[1, 2`, `{"a"`, `{"a":`, `{"a":1`, `"abc`, `tru`, `-`, `1.`, `12`, `[1,2]`, `[1,2] `} {
		_, err := host.FromJSON(io.MultiReader(strings.NewReader(text), iotest.ErrReader(broken)))
		if err == nil {
			t.Errorf("%q then an error: no error", text)
			continue
		}
		be := coded(t, err)
		if be.Code != "host_error" || be.Detail != "reading JSON: the pipe broke" || !errors.Is(err, broken) {
			t.Errorf("%q then an error: %s: %s", text, be.Code, be.Detail)
		}
	}
	// What was read before the error is still read: a refusal that stands
	// before it is the refusal.
	_, err := host.FromJSON(io.MultiReader(strings.NewReader(`[1,x`), iotest.ErrReader(broken)))
	if be := coded(t, err); be.Code != "json_error" || be.Detail != "`x` where a value should be" {
		t.Errorf("a refusal before the error: %s: %s", be.Code, be.Detail)
	}

	_, err = host.FromJSON(&stutter{r: strings.NewReader(`[1]`), empties: 100})
	if be := coded(t, err); be.Code != "host_error" || !errors.Is(err, io.ErrNoProgress) {
		t.Errorf("a reader that gives nothing: %s: %s", be.Code, be.Detail)
	}
}

// The place of a refusal is right however much of the text has been let
// go: far into a long line, after long lines, and read a byte at a time.
func TestFromJSONPlacesARefusalInALongText(t *testing.T) {
	item := `{"name":"é☃𝄞","n":[1,2,3]}`
	chars := utf8.RuneCountInString(item)
	for _, tc := range []struct {
		name     string
		text     string
		row, col int
	}{
		{"far into one line", "[" + strings.Repeat(item+",", 3000) + "x]", 1, 2 + 3000*(chars+1)},
		{"after long lines", "[" + strings.Repeat(item+",\n", 3000) + "  x]", 3001, 3},
		{"far into the last of them", "[" + strings.Repeat(item+",\n", 10) + strings.Repeat(item+",", 3000) + "x]", 11, 1 + 3000*(chars+1)},
		{"in a long string", `["` + strings.Repeat("é", 9000) + `\x"]`, 1, 9003},
	} {
		for name, r := range map[string]io.Reader{
			"at once":          strings.NewReader(tc.text),
			"a byte at a time": iotest.OneByteReader(strings.NewReader(tc.text)),
		} {
			_, err := host.FromJSON(r)
			if err == nil {
				t.Errorf("%s, %s: no error", tc.name, name)
				continue
			}
			if be := coded(t, err); be.Row != tc.row || be.Col != tc.col {
				t.Errorf("%s, %s: placed at %d:%d, want %d:%d (%s)", tc.name, name, be.Row, be.Col, tc.row, tc.col, be.Detail)
			}
		}
	}
}

// collect reads the texts of a stream with JSONValues: their prints, and
// the error that ended it.
func collect(r io.Reader) (values []string, err error) {
	for v, e := range host.JSONValues(r) {
		if e != nil {
			return values, e
		}
		values = append(values, v.String())
	}
	return values, nil
}

func TestJSONValuesReadsTextAfterText(t *testing.T) {
	for _, tc := range []struct {
		text string
		want []string
	}{
		{``, nil},
		{" \n ", nil},
		{`1`, []string{"1"}},
		{"{\"a\":1}\n{\"a\":2}\n{\"a\":3}\n", []string{"{a:1}", "{a:2}", "{a:3}"}},
		{`1 2 3`, []string{"1", "2", "3"}},
		{`{}{}[][]""""`, []string{"{}", "{}", "[]", "[]", "''", "''"}},
		{`nullnulltrue`, []string{"none", "none", "true"}},
		{"\xef\xbb\xbf1\n2", []string{"1", "2"}},
		{`[1,2]"x"3.5 {"k":null}`, []string{"[1 2]", "'x'", "3.5", "{k:none}"}},
	} {
		got, err := collect(strings.NewReader(tc.text))
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("JSONValues(%q) = %q, %v; want %q", tc.text, got, err, tc.want)
		}
		got, err = collect(iotest.OneByteReader(strings.NewReader(tc.text)))
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("JSONValues(%q), a byte at a time = %q, %v; want %q", tc.text, got, err, tc.want)
		}
	}
}

// An error ends the sequence: the values before it were given, the error
// is given once, and nothing after it.
func TestJSONValuesEndsAtAnError(t *testing.T) {
	got, err := collect(strings.NewReader("1\n[2]\n{x}\n4\n"))
	if !reflect.DeepEqual(got, []string{"1", "[2]"}) || err == nil {
		t.Fatalf("got %q, %v", got, err)
	}
	if be := coded(t, err); be.Code != "json_error" || be.Row != 3 || be.Col != 2 {
		t.Errorf("%s at %d:%d: %s", be.Code, be.Row, be.Col, be.Detail)
	}
	// A byte order mark is passed over at the start of the stream, and is
	// no JSON anywhere else.
	_, err = collect(strings.NewReader("1\n\xef\xbb\xbf2"))
	if be := coded(t, err); be.Code != "json_error" || be.Row != 2 || be.Col != 1 {
		t.Errorf("a mark in the stream: %s at %d:%d: %s", be.Code, be.Row, be.Col, be.Detail)
	}

	broken := errors.New("the pipe broke")
	got, err = collect(io.MultiReader(strings.NewReader("1 2 "), iotest.ErrReader(broken)))
	if !reflect.DeepEqual(got, []string{"1", "2"}) || !errors.Is(err, broken) {
		t.Errorf("a reader's error: got %q, %v", got, err)
	}
	coded(t, err)

	// Each call of the sequence gives the error once and stops.
	calls := 0
	for _, e := range host.JSONValues(strings.NewReader("x 1 2")) {
		calls++
		if e == nil {
			t.Error("a value after the error")
		}
	}
	if calls != 1 {
		t.Errorf("%d turns of the loop, want 1", calls)
	}
}

// A text is given as soon as it is read: a loop that stops has read no
// further than the texts it took, and a stream that stays open gives the
// texts it has.
func TestJSONValuesGivesEachTextAsItIsRead(t *testing.T) {
	// The second text never ends, and the loop never asks for it.
	for v := range host.JSONValues(io.MultiReader(strings.NewReader("{\"first\":1}\n["), neverEnds{})) {
		if got := v.String(); got != "{first:1}" {
			t.Errorf("first text %s", got)
		}
		break
	}

	// A reader that has given two lines and is waiting for more.
	pr, pw := io.Pipe()
	go func() {
		fmt.Fprint(pw, "{\"n\":1}\n{\"n\":2}\n")
	}()
	var got []string
	for v, err := range host.JSONValues(pr) {
		must(t, err)
		if got = append(got, v.String()); len(got) == 2 {
			break
		}
	}
	pw.Close()
	if !reflect.DeepEqual(got, []string{"{n:1}", "{n:2}"}) {
		t.Errorf("got %q", got)
	}
}

// neverEnds is a stream of list openings with no end.
type neverEnds struct{}

func (neverEnds) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = '['
	}
	return len(p), nil
}

// native is v as Go data, a map as a Go map: what two values that differ
// only in the order of their keys have in common.
func native(t *testing.T, v core.Value) any {
	t.Helper()
	n, err := core.ToNativeStrict(v)
	must(t, err)
	return n
}

// corpus is JSON texts and near-JSON texts: the seeds of the fuzz target
// below, and what it checks when it is run as a test.
var corpus = []string{
	`null`, `true`, `false`, `0`, `-0`, `1`, `-1`, `1.5`, `1e2`, `1E-2`, `1.0`, `0.1`, `1e400`, `-1e400`, `1e-400`,
	`9007199254740993`, `9223372036854775807`, `9223372036854775808`, `-9223372036854775809`, `123456789012345678901234567890`,
	`""`, `"a"`, `"\u00e9"`, `"\ud834\udd1e"`, `"\ud834"`, `"\udd1e"`, `"\n\t\"\\\/"`, `"\x"`, "\"\xff\"", "\"a\nb\"", `"é☃𝄞"`,
	`[]`, `[1]`, `[1,2]`, `[1,]`, `[,]`, `[[],[[]],[[],[]]]`, `[1 2]`, `[`, `]`, `[1`, `[1,`,
	`{}`, `{"a":1}`, `{"a":1,"b":[true,false,null]}`, `{"a":1,"a":2}`, `{"a":{"a":{"a":{}}}}`, `{a:1}`, `{"a"}`, `{"a":}`, `{"a":1,}`, `{`, `}`,
	` [ 1 , { "k" : "v" } ] `, "\t\r\n1\n", "\xef\xbb\xbf[1]", `1 2`, `[1][2]`, `nullnull`, `truefalse`, `01`, `-`, `1.`, `1e`, `+1`, `.5`,
	`{"z":1,"y":2,"x":{"c":3,"b":4,"a":[5,6,{"q":7,"p":8}]}}`, `[1.5,2.25,1e21,1e-7,123456.789,0.000001,1e20,5e-324,1.7976931348623157e308]`,
	`{"id":7,"name":"record-7","email":"user7@example.com","active":false,"score":7.07,"tags":["alpha","beta"],"note":null}`,
	nested(40, `{"k":[1,"two",3.5]}`), `"` + strings.Repeat(`\u0041`, 50) + `"`, `tru`, `nul`, `fals`, `xyz`, ``, ` `,
}

// FuzzFromJSON holds FromJSON to encoding/json and the bridge, on any
// text: what FromJSON reads, encoding/json reads, and the bridge makes
// the same value of it but for the order of a map's keys; what
// encoding/json refuses, FromJSON refuses; and what FromJSON refuses of
// the rest is what it says it refuses — a key written twice, text that is
// not UTF-8, half a surrogate pair, a number the bridge has no value for
// — and nothing else.
func FuzzFromJSON(f *testing.F) {
	for _, text := range corpus {
		f.Add([]byte(text))
	}
	f.Fuzz(func(t *testing.T, text []byte) {
		got, err := host.FromJSON(bytes.NewReader(text))

		// encoding/json has no byte order mark, and reads a number as
		// text when asked, as the bridge wants one.
		dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(text, []byte("\xef\xbb\xbf"))))
		dec.UseNumber()
		var decoded any
		stdErr := dec.Decode(&decoded)
		if stdErr == nil {
			// One text, and nothing after it.
			if _, more := dec.Token(); more != io.EOF {
				stdErr = errors.New("more than one text")
			}
		}

		if err == nil {
			if stdErr != nil {
				t.Fatalf("FromJSON read %q as %s; encoding/json refuses it: %v", text, got.String(), stdErr)
			}
			want, bridgeErr := core.FromNativeStrict(decoded)
			if bridgeErr != nil {
				t.Fatalf("FromJSON read %q as %s; the bridge refuses it: %v", text, got.String(), bridgeErr)
			}
			if g, w := native(t, got), native(t, want); !reflect.DeepEqual(g, w) {
				t.Fatalf("FromJSON read %q as %v; the bridge makes %v of it", text, g, w)
			}
			// It reads back from ToJSON as itself.
			var out bytes.Buffer
			if err := host.ToJSON(&out, got); err != nil {
				t.Fatalf("ToJSON(FromJSON(%q)): %v", text, err)
			}
			again, err := host.FromJSON(bytes.NewReader(out.Bytes()))
			if err != nil {
				t.Fatalf("FromJSON(ToJSON(FromJSON(%q))) = FromJSON(%q): %v", text, out.Bytes(), err)
			}
			if a, g := again.String(), got.String(); a != g {
				t.Fatalf("%q read as %s, was written %q, and that read as %s", text, g, out.Bytes(), a)
			}
			return
		}

		be, ok := err.(*core.BoruError)
		if !ok {
			t.Fatalf("FromJSON(%q): the error is a %T", text, err)
		}
		if stdErr != nil {
			return // both refuse it
		}
		// encoding/json reads it. FromJSON refuses it for a reason of
		// its own, or the bridge would have refused what was decoded.
		own := be.Code == "evaluation_limit"
		for _, reason := range []string{"is written twice in one map", "that is not UTF-8", "half of a surrogate pair", "is beyond a Float's range"} {
			own = own || strings.Contains(be.Detail, reason)
		}
		if !own {
			t.Fatalf("FromJSON refuses %q (%s: %s); encoding/json reads it", text, be.Code, be.Detail)
		}
		if strings.Contains(be.Detail, "is beyond a Float's range") {
			if _, bridgeErr := core.FromNativeStrict(decoded); bridgeErr == nil {
				t.Fatalf("FromJSON refuses %q (%s); the bridge has a value for it", text, be.Detail)
			}
		}
	})
}
