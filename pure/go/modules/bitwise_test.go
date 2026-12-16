package modules

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Wave-7 coverage for bitwise.go: intPair's two accessor-error
// arms and every bitwise handler's error propagation, plus the
// shift-count guards (design/TEST-SEAMS.10.md). A bare type literal
// (Data==nil) is the panic-guard input the AsConcreteInteger accessor
// must reject rather than crash on.

func binHandlers() map[string]core.Handler {
	return map[string]core.Handler{
		"band": bandHandler,
		"bor":  borHandler,
		"bxor": bxorHandler,
		"bsl":  bslHandler,
		"bsr":  bsrHandler,
		"busr": busrHandler,
	}
}

func TestBinaryHandlersRejectNonInteger(t *testing.T) {
	r := testRegistry(t)
	lit := core.NewTypeLiteral(core.TInteger) // Data==nil panic guard
	for name, h := range binHandlers() {
		// Bad rhs (args[0]) — intPair's first accessor arm.
		if _, err := h([]core.Value{lit, core.NewInteger(2)}, nil, nil, r); err == nil {
			t.Fatalf("%s with type-literal rhs: expected error", name)
		}
		// Bad lhs (args[1]) — intPair's second accessor arm.
		if _, err := h([]core.Value{core.NewInteger(2), core.NewString("x")}, nil, nil, r); err == nil {
			t.Fatalf("%s with string lhs: expected error", name)
		}
		// Positive pair: two integers succeed.
		out, err := h([]core.Value{core.NewInteger(2), core.NewInteger(8)}, nil, nil, r)
		if err != nil || len(out) != 1 || !out[0].Is(core.TInteger) {
			t.Fatalf("%s(8,2) = %v / %v, want one Integer", name, out, err)
		}
	}
}

func TestBnotHandlerRejectsNonInteger(t *testing.T) {
	r := testRegistry(t)
	if _, err := bnotHandler([]core.Value{core.NewTypeLiteral(core.TInteger)}, nil, nil, r); err == nil {
		t.Fatal("bnot with type literal: expected error")
	}
	// Positive pair.
	out, err := bnotHandler([]core.Value{core.NewInteger(0)}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("bnot(0) = %v / %v", out, err)
	}
	if n, _ := core.AsInteger(out[0]); n != -1 {
		t.Fatalf("bnot(0) = %d, want -1", n)
	}
}

func TestIntPairAccessorArms(t *testing.T) {
	// rhs (args[0]) error arm.
	if _, _, err := intPair([]core.Value{core.NewString("x"), core.NewInteger(1)}); err == nil {
		t.Fatal("intPair(bad rhs): expected error")
	}
	// lhs (args[1]) error arm.
	if _, _, err := intPair([]core.Value{core.NewInteger(1), core.NewTypeLiteral(core.TInteger)}); err == nil {
		t.Fatal("intPair(bad lhs): expected error")
	}
	// Positive pair: sig order is [count, value] → lhs=value, rhs=count.
	lhs, rhs, err := intPair([]core.Value{core.NewInteger(2), core.NewInteger(8)})
	if err != nil || lhs != 8 || rhs != 2 {
		t.Fatalf("intPair(2,8) = %d,%d / %v, want lhs=8 rhs=2", lhs, rhs, err)
	}
}

func TestShiftCountGuards(t *testing.T) {
	r := testRegistry(t)
	// Negative counts error on every shift word (args[0] is the count).
	for _, name := range []string{"bsl", "bsr", "busr"} {
		h := binHandlers()[name]
		if _, err := h([]core.Value{core.NewInteger(-1), core.NewInteger(4)}, nil, nil, r); err == nil ||
			!strings.Contains(err.Error(), "non-negative") {
			t.Fatalf("%s(-1 count): expected non-negative error, got %v", name, err)
		}
	}
	// n >= 64 saturation. bsl/busr → 0; bsr → 0 for non-negative, -1 for negative.
	if out, _ := bslHandler([]core.Value{core.NewInteger(64), core.NewInteger(1)}, nil, nil, r); mustInt(t, out) != 0 {
		t.Fatal("bsl by 64 should saturate to 0")
	}
	if out, _ := busrHandler([]core.Value{core.NewInteger(64), core.NewInteger(-1)}, nil, nil, r); mustInt(t, out) != 0 {
		t.Fatal("busr by 64 should be 0")
	}
	if out, _ := bsrHandler([]core.Value{core.NewInteger(64), core.NewInteger(-1)}, nil, nil, r); mustInt(t, out) != -1 {
		t.Fatal("bsr of negative by 64 should be -1")
	}
	if out, _ := bsrHandler([]core.Value{core.NewInteger(64), core.NewInteger(8)}, nil, nil, r); mustInt(t, out) != 0 {
		t.Fatal("bsr of positive by 64 should be 0")
	}
}

func mustInt(t *testing.T, out []core.Value) int64 {
	t.Helper()
	if len(out) != 1 {
		t.Fatalf("expected 1 result, got %d", len(out))
	}
	n, err := core.AsInteger(out[0])
	if err != nil {
		t.Fatalf("not an integer: %v", err)
	}
	return n
}
