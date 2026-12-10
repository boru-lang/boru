package native

import "testing"

// Gate tests for the post-opacity resolution arms the spec suites reach
// only through composed behaviour (ADR-012 rule 4), paired with their
// negatives.

// caseNumericValue declines a non-concrete scrutinee outright — the
// carrier shape static analysis feeds it.
func TestCaseNumericValueNonConcrete(t *testing.T) {
	if _, _, _, ok := caseNumericValue(NewCarrier(TInteger)); ok {
		t.Fatal("a carrier must not read as a numeric value")
	}
	if isInt, n, _, ok := caseNumericValue(NewInteger(7)); !ok || !isInt || n != 7 {
		t.Fatal("a concrete Integer must read exactly")
	}
}
