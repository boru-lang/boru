package pure

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Direct-handler tests for the NUR021 accessor-family fill: the strict
// Store/Xml readers and the Xml/Module presence rows. The happy paths
// are pinned language-level in lang/spec/accessor.tsv, xml.tsv and
// module-instance.tsv; these cover the defensive arms a spec row cannot
// reach (a type literal never dispatches into the handler — the sig
// match declines first — so the wrong-payload arms need direct calls,
// the same pattern as the array-word handler tests).

func TestGetrStoreHandlerArms(t *testing.T) {
	r := opsReg(t)
	// Wrong payload (a plain Integer in the Store slot) errors.
	if _, err := getrStoreHandler([]core.Value{core.NewString("k"), core.NewInteger(1)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "getr: expected a Store") {
		t.Errorf("non-store payload: got %v, want 'getr: expected a Store'", err)
	}
	// A real store: miss raises not_found, hit reads the value.
	sv := core.NewStore(core.TStore)
	store, err := core.AsStore(sv)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	if _, err := getrStoreHandler([]core.Value{core.NewString("nope"), sv}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "not_found") {
		t.Errorf("miss: got %v, want not_found", err)
	}
	store.Set("k", core.NewInteger(42))
	out, err := getrStoreHandler([]core.Value{core.NewString("k"), sv}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("hit: %v %v", out, err)
	}
	if n, _ := core.AsInteger(out[0]); n != 42 {
		t.Errorf("hit = %v, want 42", out[0])
	}
}

func TestGetrXmlHandlerArms(t *testing.T) {
	r := opsReg(t)
	// Wrong payload (non-Xml) errors with the getr_error arm.
	if _, err := getrXmlHandler([]core.Value{core.NewString("tag"), core.NewInteger(1)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "non-Xml") {
		t.Errorf("non-xml payload: got %v, want the non-Xml error", err)
	}
}

func TestHasXmlHandlerNonXmlIsFalse(t *testing.T) {
	r := opsReg(t)
	out, err := hasXmlHandler([]core.Value{core.NewString("tag"), core.NewInteger(1)}, nil, nil, r)
	if err != nil {
		t.Fatalf("has is total, got error: %v", err)
	}
	if b, _ := core.AsBoolean(out[0]); b {
		t.Error("non-Xml payload must answer false")
	}
}

func TestHasModuleHandlersNonConcreteIsFalse(t *testing.T) {
	r := opsReg(t)
	mlit := core.NewTypeLiteral(core.TModule)
	out, err := hasModuleInstHandler([]core.Value{core.NewString("kind"), mlit}, nil, nil, r)
	if err != nil {
		t.Fatalf("has is total, got error: %v", err)
	}
	if b, _ := core.AsBoolean(out[0]); b {
		t.Error("a Module type literal binds nothing — want false")
	}
}
