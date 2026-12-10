package pure

import (
	"strings"

	core "github.com/boru-lang/boru/core/go"
)

// xmlNatives installs the Node/Xml query/accessor words (Increment 5 of
// design/XML-LITERAL.0.md §5.5). The stored fields tag / attr / cren are
// reached by dotted access (`x.tag`) via the storage set's get; these
// words are the COMPUTED views. All carry the `xml-` prefix so they never
// shadow the generic `text` / `elem` identifiers programs use freely:
//
//	xml-elem <xml>        — the element children only (DOM `children`):
//	                        cren filtered to Node/Xml elements, dropping
//	                        text nodes. Returns a List.
//	xml-text <xml>        — the concatenated text content of the whole
//	                        subtree (DOM `textContent`). Returns a String.
//	xml-attr <name> <xml> — one attribute's value (a String) or none.
//
// They accept both the immutable Node/Xml and the mutable FlexXml (which
// conforms to it). The CSS-selector surface (`cs/…`) sketched in §4 is a
// separate follow-up — it rides the `cs` mini-language kind.
var xmlNatives = []core.NativeFunc{
	{
		Name: "xml-elem",
		Signatures: []core.Signature{{
			Args:    []*core.Type{core.TXml},
			Impl:    core.Go(elemHandler),
			Returns: []*core.Type{core.TList}, BarrierPos: -1,
		}},
	},
	{
		Name: "xml-text",
		Signatures: []core.Signature{{
			Args:    []*core.Type{core.TXml},
			Impl:    core.Go(textHandler),
			Returns: []*core.Type{core.TString}, BarrierPos: -1,
		}},
	},
	{
		Name: "xml-attr",
		Signatures: []core.Signature{
			// An attribute value is always a String (the parser's attr map);
			// a missing attribute reads as None — so the result is the
			// gradual String-or-None union, never bare Any.
			{
				Args:      []*core.Type{core.TString, core.TXml},
				Impl:      core.Go(xmlAttrHandler),
				Returns:   []*core.Type{core.TAny},
				ReturnsFn: xmlAttrReturns, BarrierPos: -1,
			},
			{
				Args:      []*core.Type{core.TAtom, core.TXml},
				QuoteArgs: map[int]bool{0: true},
				Impl:      core.Go(xmlAttrHandler),
				Returns:   []*core.Type{core.TAny},
				ReturnsFn: xmlAttrReturns, BarrierPos: -1,
			},
		},
	},
}

func elemHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	_, _, cren, ok := core.XmlParts(args[0])
	if !ok {
		return nil, r.BoruError("xml_elem_error", "xml-elem: expected an Xml element, got "+args[0].Parent().String(), "xml-elem")
	}
	out := make([]core.Value, 0, len(cren))
	for _, c := range cren {
		if core.IsXmlValue(c) {
			out = append(out, c)
		}
	}
	return []core.Value{core.NewList(out)}, nil
}

func textHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if !core.IsXmlValue(args[0]) {
		return nil, r.BoruError("xml_text_error", "xml-text: expected an Xml element, got "+args[0].Parent().String(), "xml-text")
	}
	var b strings.Builder
	var w valueWalk
	w.collectXmlText(&b, args[0])
	if err := w.refused("xml-text"); err != nil {
		return nil, err
	}
	return []core.Value{core.NewString(b.String())}, nil
}

// collectXmlText appends the subtree's text content: a text-node child
// contributes its raw string; an element child recurses, a level below its
// element. A FlexXml takes any value as a child, itself among them, so the
// walk counts (valueWalk): past core.MaxValueDepth it is over, and
// xml-text raises the refusal rather than the text of part of the subtree.
func (w *valueWalk) collectXmlText(b *strings.Builder, v core.Value) {
	_, _, cren, ok := core.XmlParts(v)
	if !ok {
		if s, err := core.AsString(v); err == nil {
			b.WriteString(s)
		}
		return
	}
	for _, c := range cren {
		if !w.Enter() {
			return
		}
		w.collectXmlText(b, c)
		w.Leave()
	}
}

// xmlAttrReturns: dynamic(String tor None) — see the sig comment.
func xmlAttrReturns(_ []core.Value, _ *core.Registry) []core.Value {
	return []core.Value{core.NewDynamicCarrierValue(core.NewDisjunct([]core.Value{
		core.NewTypeLiteral(core.TString), core.NewTypeLiteral(core.TNone),
	}))}
}

func xmlAttrHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	_, attr, _, ok := core.XmlParts(args[1])
	if !ok {
		return nil, r.BoruError("xml_attr_error", "xml-attr: expected an Xml element, got "+args[1].Parent().String(), "xml-attr")
	}
	if attr != nil {
		if v, has := attr.Get(core.GetKey(args[0])); has {
			return []core.Value{v}, nil
		}
	}
	return []core.Value{core.NewTypeLiteral(core.TNone)}, nil
}
