package host

import (
	"io"
	"math"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/cockroachdb/apd/v3"

	core "github.com/boru-lang/boru/core/go"
)

// ToJSON writes v to w as one line of JSON: the text and a line break, so
// that one call after another writes a stream JSONValues reads back. It
// is what a --json flag prints. Nothing is written unless the whole of v
// can be.
//
// A Map is an object with its keys in the map's order, a List an array, a
// String a string, a Boolean true or false, none null. An Integer and a
// BigInteger are written in full, whatever their size. A Float is written
// with the fewest digits that read back as the same number, and always
// with a fraction or an exponent (2.0, 1e+21), as boru writes one; a
// BigDecimal is written exactly. An atom is its name, as a string. A
// value of a type a program defined is written as the data it is.
//
// The text is strict JSON (RFC 8259), and also safe to show: a control
// character in a string is written as an escape, DEL and U+0080 to U+009F
// among them, which JSON would take raw and a terminal would act on.
//
// What JSON cannot say is refused, with an `unsupported` error that names
// the place in v: a Float or a BigDecimal that is not a number or not
// finite, a String or a key that is not UTF-8, and any value that is not
// data — a function, a type, a word, an XML element. A value nested
// deeper than core.MaxValueDepth, which one that holds itself is, is an
// `evaluation_limit` error. An error of w's own is a `host_error` that
// wraps it.
//
// FromJSON reads the text back as the same value, with these exceptions:
// a whole Float in the Integer range comes back as that Integer, a
// BigDecimal as the Float or Integer nearest it, an atom as a String, and
// a value of a program's type as the kernel's.
func ToJSON(w io.Writer, v core.Value) error {
	out := jsonWriter{buf: make([]byte, 0, 256)}
	if no := out.value(v, 0); no != nil {
		return no.err()
	}
	out.buf = append(out.buf, '\n')
	if _, err := w.Write(out.buf); err != nil {
		return hostError("writing JSON: "+err.Error(), err)
	}
	return nil
}

// jsonWriter writes a value as JSON into buf.
type jsonWriter struct {
	buf []byte
}

// noJSON is a value ToJSON cannot write, and where in the value handed in
// it sits.
type noJSON struct {
	// deep is the depth bound: the refusal is of the value as a whole and
	// names no place.
	deep bool
	// what is the reason, without the place.
	what string
	// path is the place: the steps from the value handed in to the
	// refused one (`[2]["name"]`), each added by the container the walk
	// returns through. Empty when the value handed in is the refused one.
	path string
}

// under adds the step of the container the refusal is returning through.
func (n *noJSON) under(step string) *noJSON {
	if !n.deep {
		n.path = step + n.path
	}
	return n
}

func (n *noJSON) err() *core.BoruError {
	if n.deep {
		return core.ValueTooDeep("ToJSON")
	}
	detail := "ToJSON: " + n.what
	if n.path != "" {
		detail = "ToJSON: at " + n.path + ": " + n.what
	}
	return &core.BoruError{Code: "unsupported", Detail: detail,
		Hint: "JSON has objects, arrays, strings, numbers, true, false and null; give ToJSON data, or have the program turn the value into data first"}
}

// value writes v, which is inside depth containers, and returns nil, or
// why it cannot be written. It goes by what the Go bridge takes each kind
// of value for (core.ToNative), and takes nothing for data that is not:
// where the bridge falls back on a value's text, this refuses.
func (w *jsonWriter) value(v core.Value, depth int) *noJSON {
	if depth > core.MaxValueDepth {
		return &noJSON{deep: true}
	}
	switch t := v.Parent(); {
	case t.ConformsTo(core.TString):
		if s, err := core.AsString(v); err == nil {
			if !w.str(s) {
				return &noJSON{what: "a String that is not UTF-8 has no JSON form"}
			}
			return nil
		}
	case t.ConformsTo(core.TInteger):
		if i, err := core.AsInteger(v); err == nil {
			w.buf = strconv.AppendInt(w.buf, i, 10)
			return nil
		}
	case t.ConformsTo(core.TMap):
		if m, err := core.AsMap(v); err == nil {
			return w.object(m, depth)
		}
	case t.ConformsTo(core.TList):
		if l, err := core.AsList(v); err == nil {
			return w.array(l, depth)
		}
	case t.ConformsTo(core.TFloat):
		if f, err := core.AsFloat(v); err == nil {
			return w.float(f)
		}
	case t.ConformsTo(core.TBoolean):
		if b, err := core.AsBoolean(v); err == nil {
			w.buf = strconv.AppendBool(w.buf, b)
			return nil
		}
	case t.ConformsTo(core.TAtom):
		if a, err := core.AsAtom(v); err == nil {
			if !w.str(a) {
				return &noJSON{what: "an atom whose name is not UTF-8 has no JSON form"}
			}
			return nil
		}
	case t.ConformsTo(core.TBigInteger):
		if i, err := core.AsBigInteger(v); err == nil {
			w.buf = i.Append(w.buf, 10)
			return nil
		}
	case t.ConformsTo(core.TBigDecimal):
		if d, err := core.AsBigDecimal(v); err == nil {
			if d.Form != apd.Finite {
				return &noJSON{what: "a BigDecimal that is " + d.String() + " has no JSON form"}
			}
			// The general form: plain digits, or with an exponent where
			// the plain form would be long. Both are JSON numbers.
			w.buf = d.Append(w.buf, 'G')
			return nil
		}
	}
	if core.IsNoneShape(v) {
		w.buf = append(w.buf, "null"...)
		return nil
	}
	return &noJSON{what: notData(v) + " has no JSON form"}
}

// notData names a value that is not data, for a refusal's words. It names
// the value's kind and does not print it: a value can be large.
func notData(v core.Value) string {
	t := v.Parent()
	switch {
	case v == (core.Value{}):
		return "the zero core.Value, which is no value,"
	case t.ConformsTo(core.TFunction):
		return "a function"
	case t == nil || core.IsTypeBody(&v):
		return "a type"
	}
	return "a value of the type " + t.Name()
}

// room keeps a long text from being copied over and over as it grows:
// append adds a quarter to a large slice that is full, which copies a
// text five times in all, and room doubles one that is nearly full, which
// copies it twice. Each container asks for it as it opens.
func (w *jsonWriter) room() {
	if cap(w.buf)-len(w.buf) < 1024 && cap(w.buf) >= 4096 {
		w.buf = slices.Grow(w.buf, cap(w.buf))
	}
}

// object writes m as an object, its keys in m's order.
func (w *jsonWriter) object(m core.ReadMap, depth int) *noJSON {
	w.room()
	w.buf = append(w.buf, '{')
	for i, k := range m.Keys() {
		if i > 0 {
			w.buf = append(w.buf, ',')
		}
		if !w.str(k) {
			return &noJSON{what: "a key that is not UTF-8 has no JSON form: " + strconv.Quote(k)}
		}
		w.buf = append(w.buf, ':')
		e, _ := m.Get(k)
		if no := w.value(e, depth+1); no != nil {
			return no.under("[" + strconv.Quote(k) + "]")
		}
	}
	w.buf = append(w.buf, '}')
	return nil
}

// array writes l as an array.
func (w *jsonWriter) array(l core.ReadList, depth int) *noJSON {
	w.room()
	w.buf = append(w.buf, '[')
	for i := range l.Len() {
		if i > 0 {
			w.buf = append(w.buf, ',')
		}
		if no := w.value(l.Get(i), depth+1); no != nil {
			return no.under("[" + strconv.Itoa(i) + "]")
		}
	}
	w.buf = append(w.buf, ']')
	return nil
}

// float writes f with the fewest digits that read back as f, in the form
// JavaScript writes a number in — plain digits from 1e-6 up to 1e21, an
// exponent outside — and with a fraction where that form would have
// neither: a Float is written as one, as boru writes it (2.0).
func (w *jsonWriter) float(f float64) *noJSON {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return &noJSON{what: "a Float that is " + strconv.FormatFloat(f, 'g', -1, 64) + " has no JSON form"}
	}
	if abs := math.Abs(f); abs != 0 && (abs < 1e-6 || abs >= 1e21) {
		w.buf = strconv.AppendFloat(w.buf, f, 'e', -1, 64)
		// strconv writes an exponent in two digits at least: e-07 is e-7.
		// Only an exponent from -7 to -9 has the zero: one of 21 and up
		// has none, and one past 99 has three digits of its own.
		if n := len(w.buf); w.buf[n-4] == 'e' && w.buf[n-3] == '-' && w.buf[n-2] == '0' {
			w.buf[n-2] = w.buf[n-1]
			w.buf = w.buf[:n-1]
		}
		return nil
	}
	from := len(w.buf)
	w.buf = strconv.AppendFloat(w.buf, f, 'f', -1, 64)
	for _, c := range w.buf[from:] {
		if c == '.' {
			return nil
		}
	}
	w.buf = append(w.buf, ".0"...)
	return nil
}

// str writes s as a JSON string, and is false for an s that is not UTF-8,
// which JSON cannot hold. It escapes as the kernel's JSON print does: the
// quote and the backslash, newline, return and tab as \n \r \t, and every
// other control character as \u00XX — those below U+0020, which JSON
// requires, and DEL and U+0080 to U+009F, which a terminal acts on.
func (w *jsonWriter) str(s string) bool {
	const hex = "0123456789abcdef"
	w.buf = append(w.buf, '"')
	from := 0 // the start of the run of characters written as they are
	for i := 0; i < len(s); {
		c, size := rune(s[i]), 1
		if c >= utf8.RuneSelf {
			if c, size = utf8.DecodeRuneInString(s[i:]); c == utf8.RuneError && size == 1 {
				return false
			}
		}
		if c >= 0x20 && c != '"' && c != '\\' && (c < 0x7f || c > 0x9f) {
			i += size
			continue
		}
		w.buf = append(w.buf, s[from:i]...)
		switch c {
		case '"', '\\':
			w.buf = append(w.buf, '\\', byte(c))
		case '\n':
			w.buf = append(w.buf, '\\', 'n')
		case '\r':
			w.buf = append(w.buf, '\\', 'r')
		case '\t':
			w.buf = append(w.buf, '\\', 't')
		default:
			w.buf = append(w.buf, '\\', 'u', '0', '0', hex[c>>4], hex[c&0xf])
		}
		i += size
		from = i
	}
	w.buf = append(w.buf, s[from:]...)
	w.buf = append(w.buf, '"')
	return true
}
