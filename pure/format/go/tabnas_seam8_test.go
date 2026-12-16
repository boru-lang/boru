package format

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Seam-8 coverage for tabnas.go: fromXml's child and top-level arms,
// jsonRoundTrip's marshal error, and the feed kind's parse error.

func TestW8TabnasXmlValueOtherChild(t *testing.T) {
	m := map[string]any{
		"name":     "tag",
		"children": []any{42}, // neither string nor map[string]any
	}
	v, _ := tabnasConverter("xml")(m)
	// A well-formed element value is produced without panicking; the
	// numeric child was stringified.
	if !v.Parent().ConformsTo(core.TXml) {
		t.Errorf("expected an Xml element value, got %s", v.Parent())
	}
}

// fromXml's non-element arm. Since tabnas/xml v0.7.1 a source that does
// not denote an element is a parse ERROR rather than a nil result, so a
// parse no longer reaches this arm. It is covered through the `xml` kind's
// Convert instead of allowlisted: the arm is reachable there, and what it
// must do — hand a non-element top level to the GENERIC conversion rather
// than mint a malformed Xml element — is worth pinning. Before v0.7.1 the
// decoder returned `(nil, nil)` for `""`, `"hello"` and `"<!-- c -->"`, and
// those sources covered this arm through `parse xml`; a future decoder that
// reintroduces a non-element success would land here again.
func TestW8TabnasXmlValueNonElementTop(t *testing.T) {
	convert := tabnasConverter("xml")
	// A string top level: generic conversion, NOT an Xml element.
	v, _ := convert("hello")
	if s, _ := core.AsString(v); s != "hello" || !v.Is(core.TString) {
		t.Errorf("non-map top level -> %s, want String hello", v.String())
	}
	if v.Is(core.TXml) {
		t.Errorf("non-map top level must not become an Xml element, got %s", v.String())
	}
	// The nil top level the pre-v0.7.1 decoder produced: None, not a panic.
	if got, _ := convert(nil); !got.Is(core.TNone) {
		t.Errorf("nil top level -> %s, want None", got.String())
	}
}

func TestW8JsonRoundTripMarshalError(t *testing.T) {
	// A channel cannot be marshalled by encoding/json.
	if _, err := jsonRoundTrip(make(chan int)); err == nil {
		t.Fatal("jsonRoundTrip of an unmarshalable value must error")
	}
}

func TestW8TabnasFeedParseError(t *testing.T) {
	var feed TabnasKind
	for _, k := range TabnasKinds() {
		if k.Name == "feed" {
			feed = k
		}
	}
	if feed.Parse == nil {
		t.Fatal("feed kind not found")
	}
	if _, err := feed.Parse("<<<>>>", nil); err == nil {
		t.Fatal("feed.Parse of malformed input must error")
	}
}
