package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// The XML accessor words' handlers, driven directly: the refusal of a
// receiver that is not an element, and xml-text's walk against the depth
// bound. What the words answer over real elements is xml.tsv's, which
// spec_test.go runs on pure's own registry.

// TestXmlHandlersWrongType pins each word's refusal of a receiver that is
// not an Xml element.
func TestXmlHandlersWrongType(t *testing.T) {
	r := opsReg(t)
	if _, err := elemHandler([]core.Value{core.NewInteger(1)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "xml-elem") {
		t.Fatalf("elemHandler: expected xml-elem error, got %v", err)
	}
	if _, err := textHandler([]core.Value{core.NewInteger(1)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "xml-text") {
		t.Fatalf("textHandler: expected xml-text error, got %v", err)
	}
	// xml-attr's receiver is its second argument.
	if _, err := xmlAttrHandler([]core.Value{core.NewString("k"), core.NewInteger(1)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "xml-attr") {
		t.Fatalf("xmlAttrHandler: expected xml-attr error, got %v", err)
	}
}

// TestXmlTextDepth pins xml-text's walk: it collects an element's text, a
// level for each child, so an element nested past the bound, or one that
// holds itself, is refused, not walked for ever.
func TestXmlTextDepth(t *testing.T) {
	r := opsReg(t)
	out, err := textHandler([]core.Value{xmlAround(core.MaxValueDepth, core.NewString("hi"))}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("xml-text at the bound = %v, %v", out, err)
	}
	if s, _ := core.AsString(out[0]); s != "hi" {
		t.Errorf("xml-text at the bound = %q, want hi", s)
	}
	for name, v := range map[string]core.Value{
		"one past the bound":               xmlAround(core.MaxValueDepth+1, core.NewString("hi")),
		"a flex element that holds itself": selfXml(),
	} {
		if !refusedWith(func() error { _, err := textHandler([]core.Value{v}, nil, nil, r); return err }) {
			t.Errorf("xml-text of %s: want the refusal, counted once", name)
		}
	}
}

// TestXmlAttrReturnsStringOrNone pins xml-attr's check-mode model: an
// attribute's value is a String and a missing one none, so the model is
// the gradual union of the two, never a bare Any.
func TestXmlAttrReturnsStringOrNone(t *testing.T) {
	out := xmlAttrReturns(nil, nil)
	if len(out) != 1 || !core.IsDynamic(&out[0]) {
		t.Fatalf("xmlAttrReturns = %v, want one dynamic carrier", out)
	}
	if got := out[0].String(); !strings.Contains(got, "String") || !strings.Contains(got, "None") {
		t.Errorf("xmlAttrReturns = %s, want the String-or-None union", got)
	}
}
