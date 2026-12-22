package io

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	capabilities "github.com/boru-lang/boru/praxis/go/capabilities"
)

// A mounted filesystem's handler is chosen as a call would choose it, and
// a test of a signature tried before the first that admits the arguments,
// refused past core.MaxValueDepth, is the operation's error (NUR535):
// before, the refusal read as no, and a catch-all after the refused
// signature took the call.

// depthList is the Integer 1 nested in n single-element lists.
func depthList(n int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < n; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// seam5Run parses src and runs it on r through a top-level engine.
func seam5Run(r *core.Registry, src string) ([]core.Value, error) {
	toks, err := parser.Parse(src)
	if err != nil {
		return nil, err
	}
	r.Source = src
	e := core.NewTop(r)
	e.SetSource(src)
	return e.Run(toks)
}

// cbDepthReg is a registry with x a list levels deep and Deep a predicate
// type whose body canonicalizes it: at the bound a member test of Deep
// admits every value, past it the test is refused.
func cbDepthReg(t *testing.T, levels int) *core.Registry {
	t.Helper()
	r := seam5Reg(t)
	r.Defs.Push("x", depthList(levels))
	if _, err := seam5Run(r, `def Deep fnpred v:Any [canon x drop v]`); err != nil {
		t.Fatalf("Deep: %v", err)
	}
	return r
}

func TestMountHandlerSignatureRefusesPastBound(t *testing.T) {
	handler := func(r *core.Registry) *boruFileOps {
		t.Helper()
		out, err := seam5Run(r, `fn [[p:Deep] [String] ['deny'] [p:Any] [String] ['allow']]`)
		if err != nil || len(out) != 1 {
			t.Fatalf("handler: %v, %v", out, err)
		}
		om := core.NewOrderedMap()
		om.Set("read", out[0])
		return &boruFileOps{r: r, handlers: om}
	}
	path := []core.Value{core.NewPathonFromString("x")}
	res, err := handler(cbDepthReg(t, core.MaxValueDepth-1)).call("read", path)
	if s, sErr := res.AsConcreteString(); err != nil || sErr != nil || s != "deny" {
		t.Errorf("at the bound: %v, %v; want deny", res, err)
	}
	if res, err := handler(cbDepthReg(t, core.MaxValueDepth+1)).call("read", path); !core.IsValueTooDeep(err) {
		t.Errorf("past the bound: %v, %v; want the refusal", res, err)
	}
}

// Options to read's decoder: the kind's answer depends on them, so options
// nested past the bound are refused, not dropped.
func TestDecoderOptionsDepth(t *testing.T) {
	at := depthMapOf(depthList(core.MaxValueDepth - 1))
	past := depthMapOf(depthList(core.MaxValueDepth))
	if m, err := fileParserOpts(at); err != nil || len(m) != 1 {
		t.Errorf("read's parser options at the bound = %v, %v", m, err)
	}
	if _, err := fileParserOpts(past); !core.IsValueTooDeep(err) {
		t.Errorf("read's parser options one past the bound: %v; want the refusal", err)
	}
	// Options that are not a concrete map hold no parser options, and are
	// not converted.
	if m, err := fileParserOpts(core.NewTypeLiteral(core.TMap)); m != nil || err != nil {
		t.Errorf("read's parser options from the Map type = %v, %v; want none", m, err)
	}
}

// read decodes a document: one nested past the bound is refused
// (evaluation_limit), not reported as malformed — and not, as before, a
// crash: a JSON file six megabytes long nests three million deep.
func TestReadDocumentDepth(t *testing.T) {
	r, _ := defaultRegistry()
	registerIOWords(r)
	mem := setupMemFSForIO(t, r)
	for name, levels := range map[string]int{"at.json": core.MaxValueDepth, "past.json": core.MaxValueDepth + 1} {
		if err := mem.WriteFile(name, []byte(depthJSONText(levels)), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if _, err := readHandler([]core.Value{core.NewPathon([]string{"at.json"}, false)}, nil, nil, r); err != nil {
		t.Errorf("read of a document at the bound: %v", err)
	}
	if _, err := readHandler([]core.Value{core.NewPathon([]string{"past.json"}, false)}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("read of a document one past the bound: %v; want the refusal", err)
	}
	// read's options nested past the bound are refused too.
	if _, err := readOptsHandler([]core.Value{core.NewPathon([]string{"at.json"}, false), depthMapOf(depthList(core.MaxValueDepth))}, nil, nil, r); !core.IsValueTooDeep(err) {
		t.Errorf("read with options past the bound: %v; want the refusal", err)
	}
}

// `write` of any value writes its jsonic text: a value nested past the
// bound is refused, and no file is written.
func TestWriteAnyDepth(t *testing.T) {
	if s, err := valueToJsonic(depthList(core.MaxValueDepth)); err != nil || !strings.HasSuffix(s, "[1]"+strings.Repeat("]", core.MaxValueDepth-1)) {
		t.Errorf("jsonic text at the bound = %.20q…, %v", s, err)
	}
	r, mem := ioFSReg(t)
	if !refusedWith(func() error {
		_, err := writeAnyHandler([]core.Value{pathV("deep.j"), depthList(core.MaxValueDepth + 1)}, nil, nil, r)
		return err
	}) {
		t.Error("write of a value past the bound: want the refusal")
	}
	if !refusedWith(func() error {
		_, err := writeAnyOptsHandler([]core.Value{pathV("self.j"), selfMap(), core.NewMap(core.NewOrderedMap())}, nil, nil, r)
		return err
	}) {
		t.Error("write of a flex map that holds itself: want the refusal")
	}
	for _, f := range []string{"deep.j", "self.j"} {
		if _, ok := mem.Files[f]; ok {
			t.Errorf("%s was written; want nothing written", f)
		}
	}
}

// A recursive list and a recursive copy hold a Go frame for every level of
// the tree: one with no bottom is refused at the bound.
func TestDirectoryWalksDepth(t *testing.T) {
	r := seam5Reg(t)
	praxis.SetHostFileOps(r, endlessDirOps{capabilities.NewMem()})
	if _, err := collectEntries(r, "root", "", true, 0); err == nil || !strings.Contains(err.Error(), "nests deeper than") {
		t.Errorf("a recursive list with no bottom: %v; want the depth refusal", err)
	}
	if err := doCopy(r, "root", "out", true, 0); err == nil || !strings.Contains(err.Error(), "nests deeper than") {
		t.Errorf("a recursive copy with no bottom: %v; want the depth refusal", err)
	}
}
