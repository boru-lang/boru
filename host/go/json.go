package host

import (
	"fmt"
	"io"
	"iter"
	"math"
	"math/big"
	"strconv"
	"unicode/utf16"
	"unicode/utf8"

	core "github.com/boru-lang/boru/core/go"
)

// maxJSONDigits is the most digits FromJSON reads an integer of. An
// integer past the Integer range is read exactly, as a BigInteger, and
// the time that takes grows with the square of its length: ten thousand
// digits are read in a fraction of a millisecond, a million in over a
// second, four million in half a minute. The bound keeps a text's cost in
// line with its size.
const maxJSONDigits = 10000

// FromJSON reads one JSON text from r and returns it as a value: an
// object as a Map, its keys in the order they are written; an array as a
// List; a string as a String; true and false as Booleans; null as none.
// It builds nothing on the way but the value.
//
// A number is read as the Go bridge reads one (core.FromNative). Written
// as an integer, it is that Integer exactly, and a BigInteger beyond the
// Integer range: no integer passes through a float64. Written with a
// fraction or an exponent, it is read as a float64 is, and is a Float, or
// the Integer a whole one in the Integer range is: 1.0 and 1e2 are 1 and
// 100.
//
// The text is JSON as RFC 8259 defines it, and what a looser reader lets
// through is refused: a key written twice in one object, a string that is
// not UTF-8, an escape that is half of a surrogate pair, a number beyond
// a Float's range, and anything after the text but white space. A byte
// order mark before the text is passed over.
//
// Two bounds hold whatever the text. One nested deeper than
// core.MaxValueDepth levels is refused, as the kernel refuses to walk a
// value that deep. So is an integer of more than ten thousand digits,
// which takes time out of proportion to its length to read. The size of
// the text has no bound: FromJSON holds the token it is reading and the
// value it is making, and a caller that does not trust its input bounds
// r (io.LimitReader).
//
// r is read to its end, which is how the text is known to be one; the
// texts of a stream that stays open are JSONValues's to read.
//
// The error is a *core.BoruError. A text that is not JSON is a
// `json_error`, with the row and column of the place; one past a bound is
// an `evaluation_limit`, placed the same way; and an error of r's own is
// a `host_error` that wraps it.
func FromJSON(r io.Reader) (core.Value, error) {
	d := jsonReader{src: r}
	v, err := d.read()
	if err == io.EOF {
		d.refuse(0, "there is no JSON text: the input is empty")
		err = d.refusal
	}
	if err != nil {
		return core.Value{}, err
	}
	if _, more := d.token(); more {
		d.refuse(0, "%s after the end of the text, which is one value", d.found(0))
		return core.Value{}, d.refusal
	}
	if d.stopped != nil {
		return core.Value{}, readError(d.stopped)
	}
	return v, nil
}

// JSONValues reads the JSON texts of r one after another, each as
// FromJSON reads one: the lines of an NDJSON stream, or texts that simply
// follow each other, with or without white space between them. Each is
// given as soon as it has been read, so a stream that stays open is read
// as it arrives.
//
//	for v, err := range host.JSONValues(os.Stdin) {
//		if err != nil {
//			return err
//		}
//		…
//	}
//
// An error ends the sequence: it is given once, with no value, and
// nothing after it.
func JSONValues(r io.Reader) iter.Seq2[core.Value, error] {
	return func(yield func(core.Value, error) bool) {
		d := jsonReader{src: r}
		for {
			v, err := d.read()
			if err == io.EOF || !yield(v, err) || err != nil {
				return
			}
		}
	}
}

// readError is the error of a stream that failed while its JSON was being
// read.
func readError(err error) *core.BoruError {
	return hostError("reading JSON: "+err.Error(), err)
}

// jsonReader reads the JSON texts of a stream, a value at a time.
type jsonReader struct {
	src io.Reader
	// buf holds the bytes read and not yet let go: pos is the next to
	// read, and tok where the token being read starts. Nothing from tok
	// on is let go, so a place in a token is counted from tok, and stays
	// right when more of the stream is read.
	buf      []byte
	pos, tok int
	// end is set once src has no more to give, and stopped is why, when
	// that was not the end of the stream.
	end     bool
	stopped error
	// The place, for a refusal. row lines have ended. The current line
	// starts at buf[bol], or before the buffer when bol is negative, and
	// gone of its characters have been let go.
	row, bol, gone int
	// started is set once the start of the stream has been looked at.
	started bool
	// vals holds the elements of the lists being read, each list's from
	// where the list started, so that a list is one allocation of its own
	// size.
	vals []core.Value
	// text is where the text of a string written with escapes is put
	// together.
	text []byte
	// refusal is why the read stopped.
	refusal *core.BoruError
}

// read returns the next text of the stream as a value, and io.EOF when
// the stream has none left.
func (d *jsonReader) read() (core.Value, error) {
	if !d.started {
		d.started = true
		// A byte order mark is not JSON, and RFC 8259 lets a reader pass
		// over one: files written on Windows start with it. No JSON text
		// starts with the mark's first byte, so the two after it are
		// asked for only where the text is the mark or no JSON at all: a
		// stream's first text is not kept waiting on its second.
		if c, _ := d.peek(0); c == 0xEF {
			if _, ok := d.peek(2); ok && d.buf[1] == 0xBB && d.buf[2] == 0xBF {
				d.pos, d.bol = 3, 3
			}
		}
	}
	if _, ok := d.token(); !ok {
		if d.stopped != nil {
			return core.Value{}, readError(d.stopped)
		}
		return core.Value{}, io.EOF
	}
	v, ok := d.value(0)
	if !ok {
		return core.Value{}, d.refusal
	}
	return v, nil
}

// more reads more of the stream after what the buffer holds, first
// letting go of what lies before the token being read. It reports whether
// it read anything.
func (d *jsonReader) more() bool {
	if d.end {
		return false
	}
	if d.tok > 0 {
		d.gone += utf8.RuneCount(d.buf[max(d.bol, 0):d.tok])
		n := copy(d.buf, d.buf[d.tok:])
		d.buf, d.pos, d.bol, d.tok = d.buf[:n], d.pos-d.tok, d.bol-d.tok, 0
	}
	if len(d.buf) == cap(d.buf) {
		grown := make([]byte, len(d.buf), max(2*cap(d.buf), 4096))
		copy(grown, d.buf)
		d.buf = grown
	}
	// A reader may give nothing and no error, and is asked again; one
	// that keeps doing so has stopped (bufio's rule, and its count).
	for range 100 {
		n, err := d.src.Read(d.buf[len(d.buf):cap(d.buf)])
		d.buf = d.buf[:len(d.buf)+n]
		if err != nil {
			d.end = true
			if err != io.EOF {
				d.stopped = err
			}
			return n > 0
		}
		if n > 0 {
			return true
		}
	}
	d.end, d.stopped = true, io.ErrNoProgress
	return false
}

// token passes over white space and returns the byte that starts the next
// token, which it leaves unread and marks as the token's start. It is
// false at the end of the stream.
func (d *jsonReader) token() (byte, bool) {
	for {
		for d.pos < len(d.buf) {
			switch c := d.buf[d.pos]; c {
			case ' ', '\t', '\r':
				d.pos++
			case '\n':
				d.pos++
				d.row, d.bol, d.gone = d.row+1, d.pos, 0
			default:
				d.tok = d.pos
				return c, true
			}
		}
		d.tok = d.pos
		if !d.more() {
			return 0, false
		}
	}
}

// peek returns the byte n bytes into the token being read, reading on
// when the buffer ends before it. It is false when the stream ends first.
func (d *jsonReader) peek(n int) (byte, bool) {
	for d.tok+n >= len(d.buf) {
		if !d.more() {
			return 0, false
		}
	}
	return d.buf[d.tok+n], true
}

// place is the row and column of the byte n bytes into the token being
// read, each counted from 1, the column in characters.
func (d *jsonReader) place(n int) (row, col int) {
	return d.row + 1, d.gone + utf8.RuneCount(d.buf[max(d.bol, 0):d.tok+n]) + 1
}

// refuse stops the read at the byte n bytes into the token being read:
// the text is not JSON there, for the reason given. It returns false, as
// a read that stopped does.
func (d *jsonReader) refuse(n int, format string, args ...any) bool {
	row, col := d.place(n)
	d.refusal = &core.BoruError{Code: "json_error", Detail: fmt.Sprintf(format, args...), Row: row, Col: col}
	return false
}

// bound stops the read at the token being read, which is past a bound.
func (d *jsonReader) bound(format string, args ...any) bool {
	row, col := d.place(0)
	d.refusal = &core.BoruError{Code: "evaluation_limit", Detail: fmt.Sprintf(format, args...), Row: row, Col: col}
	return false
}

// ends stops the read where the stream ended with a text unfinished: with
// the stream's own error when it has one, and otherwise as a text that
// ends where, in the caller's words.
func (d *jsonReader) ends(where string) bool {
	if d.stopped != nil {
		d.refusal = readError(d.stopped)
		return false
	}
	return d.refuse(len(d.buf)-d.tok, "the text ends %s", where)
}

// found names the character n bytes into the token being read, for a
// refusal's words.
func (d *jsonReader) found(n int) string {
	// The whole of the character, where the stream has it: the buffer
	// may end inside one.
	for !utf8.FullRune(d.buf[d.tok+n:]) && d.more() {
	}
	r, _ := utf8.DecodeRune(d.buf[d.tok+n:])
	return named(r)
}

// named names the character r for a refusal's words: itself where it can
// be seen, its code point where it cannot.
func named(r rune) string {
	if 0x20 < r && r < 0x7f {
		return "`" + string(r) + "`"
	}
	return fmt.Sprintf("the character %U", r)
}

// value reads the value the next token starts. depth counts the lists and
// maps it is inside.
func (d *jsonReader) value(depth int) (core.Value, bool) {
	c, ok := d.token()
	if !ok {
		return core.Value{}, d.ends("where a value should be")
	}
	// The bound is the bridge's (core.FromNative): a value inside more
	// than core.MaxValueDepth containers.
	if depth > core.MaxValueDepth {
		return core.Value{}, d.bound("the JSON text nests deeper than %d levels", core.MaxValueDepth)
	}
	switch c {
	case '{':
		return d.object(depth)
	case '[':
		return d.array(depth)
	case '"':
		s, ok := d.str()
		if !ok {
			return core.Value{}, false
		}
		return core.NewString(s), true
	case 't':
		return d.word("true", core.NewBoolean(true))
	case 'f':
		return d.word("false", core.NewBoolean(false))
	case 'n':
		return d.word("null", core.NewNone())
	}
	if c == '-' || '0' <= c && c <= '9' {
		return d.number()
	}
	return core.Value{}, d.refuse(0, "%s where a value should be", d.found(0))
}

// word reads the word the token being read starts with the first letter
// of, which stands for v.
func (d *jsonReader) word(word string, v core.Value) (core.Value, bool) {
	for i := 1; i < len(word); i++ {
		c, ok := d.peek(i)
		if !ok {
			return core.Value{}, d.ends("inside the word " + word)
		}
		if c != word[i] {
			return core.Value{}, d.refuse(0, "a word that is not a value: the one that starts with `%c` is %s", word[0], word)
		}
	}
	d.pos = d.tok + len(word)
	return v, true
}

// array reads the list the token being read opens.
func (d *jsonReader) array(depth int) (core.Value, bool) {
	d.pos++
	if c, ok := d.token(); ok && c == ']' {
		d.pos++
		return core.NewList([]core.Value{}), true
	}
	base := len(d.vals)
	for {
		v, ok := d.value(depth + 1)
		if !ok {
			return core.Value{}, false
		}
		d.vals = append(d.vals, v)
		c, ok := d.token()
		if !ok {
			return core.Value{}, d.ends("inside a list")
		}
		if c == ']' {
			break
		}
		if c != ',' {
			return core.Value{}, d.refuse(0, "%s where a list goes on with `,` or ends with `]`", d.found(0))
		}
		d.pos++
	}
	d.pos++
	elems := make([]core.Value, len(d.vals)-base)
	copy(elems, d.vals[base:])
	clear(d.vals[base:])
	d.vals = d.vals[:base]
	return core.NewList(elems), true
}

// object reads the map the token being read opens.
func (d *jsonReader) object(depth int) (core.Value, bool) {
	d.pos++
	m := core.NewOrderedMap()
	if c, ok := d.token(); ok && c == '}' {
		d.pos++
		return core.NewMap(m), true
	}
	for {
		c, ok := d.token()
		if !ok {
			return core.Value{}, d.ends("inside a map")
		}
		if c != '"' {
			return core.Value{}, d.refuse(0, "%s where a map's key should be, a string in double quotes", d.found(0))
		}
		key, ok := d.str()
		if !ok {
			return core.Value{}, false
		}
		// A key written twice is one a reader may take either value of,
		// and readers differ; it is refused, at the key.
		if _, twice := m.Get(key); twice {
			return core.Value{}, d.refuse(0, "the key %s is written twice in one map", strconv.Quote(key))
		}
		if c, ok = d.token(); !ok {
			return core.Value{}, d.ends("inside a map")
		}
		if c != ':' {
			return core.Value{}, d.refuse(0, "%s where `:` should follow a map's key", d.found(0))
		}
		d.pos++
		v, ok := d.value(depth + 1)
		if !ok {
			return core.Value{}, false
		}
		m.Set(key, v)
		if c, ok = d.token(); !ok {
			return core.Value{}, d.ends("inside a map")
		}
		if c == '}' {
			d.pos++
			return core.NewMap(m), true
		}
		if c != ',' {
			return core.Value{}, d.refuse(0, "%s where a map goes on with `,` or ends with `}`", d.found(0))
		}
		d.pos++
	}
}

// str reads the string the token being read is, and returns its text.
func (d *jsonReader) str() (string, bool) {
	// n counts into the token, past its opening quote. A backslash takes
	// the byte after it along, whatever it is, so the quote that closes
	// the string is the first one met.
	n, plain, ascii := 1, true, true
scan:
	for {
		if _, ok := d.peek(n); !ok {
			return "", d.ends("inside a string")
		}
		for tok := d.buf[d.tok:]; n < len(tok); n++ {
			switch c := tok[n]; {
			case c == '"':
				break scan
			case c == '\\':
				plain = false
				n++
			case c < 0x20:
				return "", d.refuse(n, "a control character (%U) inside a string, where JSON writes an escape", c)
			case c >= utf8.RuneSelf:
				ascii = false
			}
		}
	}
	raw := d.buf[d.tok+1 : d.tok+n]
	d.pos = d.tok + n + 1
	if !ascii {
		if i := firstInvalid(raw); i < len(raw) {
			return "", d.refuse(1+i, "a string with a byte (0x%02x) that is not UTF-8", raw[i])
		}
	}
	if plain {
		return string(raw), true
	}
	return d.unescape(raw)
}

// firstInvalid is the index of the first byte of b that is not UTF-8, and
// len(b) when there is none.
func firstInvalid(b []byte) int {
	i := 0
	for i < len(b) {
		r, size := utf8.DecodeRune(b[i:])
		if r == utf8.RuneError && size == 1 {
			break
		}
		i += size
	}
	return i
}

// unescape returns the text of a string written with escapes. raw is what
// stands between its quotes: UTF-8, and every backslash in it has a byte
// after it.
func (d *jsonReader) unescape(raw []byte) (string, bool) {
	out := d.text[:0]
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c != '\\' {
			out = append(out, c)
			continue
		}
		at := 1 + i // the backslash, counted into the token
		i++
		switch e := raw[i]; e {
		case '"', '\\', '/':
			out = append(out, e)
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'u':
			r, ok := hex4(raw[i+1:])
			if !ok {
				return "", d.refuse(at, "`\\u` without the four hex digits of a character after it")
			}
			i += 4
			if utf16.IsSurrogate(r) {
				// A character past U+FFFF is written as two escapes, the
				// halves of a surrogate pair. One half alone is no
				// character.
				low, ok := rune(0), false
				if rest := raw[i+1:]; len(rest) >= 2 && rest[0] == '\\' && rest[1] == 'u' {
					low, ok = hex4(rest[2:])
				}
				if r = utf16.DecodeRune(r, low); !ok || r == utf8.RuneError {
					return "", d.refuse(at, "an escape that is half of a surrogate pair, and no character")
				}
				i += 6
			}
			out = utf8.AppendRune(out, r)
		default:
			r, _ := utf8.DecodeRune(raw[i:])
			return "", d.refuse(at, "a backslash before %s, which is no escape of JSON's", named(r))
		}
	}
	d.text = out
	return string(out), true
}

// hex4 reads the four hex digits b starts with as a number, and is false
// when b does not start with four.
func hex4(b []byte) (rune, bool) {
	if len(b) < 4 {
		return 0, false
	}
	var r rune
	for _, c := range b[:4] {
		switch {
		case '0' <= c && c <= '9':
			c -= '0'
		case 'a' <= c && c <= 'f':
			c -= 'a' - 10
		case 'A' <= c && c <= 'F':
			c -= 'A' - 10
		default:
			return 0, false
		}
		r = r<<4 | rune(c)
	}
	return r, true
}

// digits returns the count of bytes into the token being read at which
// the run of digits that starts n bytes in ends: n itself when no digit
// stands there.
func (d *jsonReader) digits(n int) int {
	for {
		if c, ok := d.peek(n); !ok || c < '0' || c > '9' {
			return n
		}
		n++
	}
}

// wants stops the read n bytes into the number being read, where the
// number has to go on with a digit and does not.
func (d *jsonReader) wants(n int) bool {
	if _, ok := d.peek(n); !ok {
		return d.ends("inside a number")
	}
	return d.refuse(n, "%s where a number's digits should go on", d.found(n))
}

// number reads the number the token being read is: an optional minus,
// digits with no leading zero, an optional fraction and an optional
// exponent.
func (d *jsonReader) number() (core.Value, bool) {
	first := 0
	if c, _ := d.peek(0); c == '-' {
		first = 1
	}
	n := d.digits(first)
	if n == first {
		return core.Value{}, d.wants(n)
	}
	if n > first+1 && d.buf[d.tok+first] == '0' {
		return core.Value{}, d.refuse(first, "a number written with a leading zero")
	}
	integer := true
	if c, _ := d.peek(n); c == '.' {
		end := d.digits(n + 1)
		if end == n+1 {
			return core.Value{}, d.wants(end)
		}
		n, integer = end, false
	}
	if c, _ := d.peek(n); c == 'e' || c == 'E' {
		from := n + 1
		if c, _ := d.peek(from); c == '+' || c == '-' {
			from++
		}
		end := d.digits(from)
		if end == from {
			return core.Value{}, d.wants(end)
		}
		n, integer = end, false
	}
	text := d.buf[d.tok : d.tok+n]
	d.pos = d.tok + n

	if !integer {
		// Read as a float64 is: the syntax is right, so the one error
		// left is a number beyond the range.
		f, err := strconv.ParseFloat(string(text), 64)
		if err != nil {
			return core.Value{}, d.refuse(0, "the number %s is beyond a Float's range", clip(text))
		}
		// The bridge's rule for a float (core.FromNative): a whole one in
		// the Integer range is that Integer. Both bounds are float64s.
		if f >= -9223372036854775808 && f < 9223372036854775808 && f == math.Trunc(f) {
			return core.NewInteger(int64(f)), true
		}
		return core.NewFloat(f), true
	}
	if n-first <= 18 {
		// Eighteen digits are within the Integer range whatever they are.
		var i int64
		for _, c := range text[first:] {
			i = i*10 + int64(c-'0')
		}
		if first == 1 {
			i = -i
		}
		return core.NewInteger(i), true
	}
	if i, err := strconv.ParseInt(string(text), 10, 64); err == nil {
		return core.NewInteger(i), true
	}
	if n-first > maxJSONDigits {
		return core.Value{}, d.bound("an integer of %d digits: the most read is %d", n-first, maxJSONDigits)
	}
	whole, _ := new(big.Int).SetString(string(text), 10) // a sign and digits, as just read
	return core.NewBigInteger(whole), true
}

// clip is text for a refusal's words: all of a short one, the start of a
// long one.
func clip(text []byte) string {
	if len(text) > 40 {
		return string(text[:40]) + "…"
	}
	return string(text)
}
