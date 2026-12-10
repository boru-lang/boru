package pure

import (
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// TestW9InferReturnsHelpers reaches the inference table's constant-word
// arm and the arithmetic rule's arity and Scalar arms directly.
func TestW9InferReturnsHelpers(t *testing.T) {
	// inferExact: math-pi / math-e constant words (398.27,399.41).
	if got := inferExact("math-pi", core.Signature{}); len(got) != 1 || got[0] != "Scalar/Number/Float" {
		t.Fatalf("inferExact(math-pi) = %v", got)
	}
	if got := inferExact("math-e", core.Signature{}); len(got) != 1 {
		t.Fatalf("inferExact(math-e) = %v", got)
	}

	// inferArithReturns: wrong arity → nil (472.30,474.3).
	if got := inferArithReturns("add", core.Signature{}); got != nil {
		t.Fatalf("inferArithReturns(non-2-arg) = %v, want nil", got)
	}
	// inferArithReturns: add with two Scalar args → String (478.55,480.3).
	scalarSig := core.Signature{Args: []*core.Type{core.TScalar, core.TScalar}}
	if got := inferArithReturns("add", scalarSig); len(got) != 1 || got[0] != "Scalar/String" {
		t.Fatalf("inferArithReturns(add, Scalar Scalar) = %v", got)
	}
}

// sigOf is a native signature over args, with no body.
func sigOf(args ...*core.Type) core.Signature {
	return core.Signature{Args: args, BarrierPos: -1}
}

func TestSigReturnNamesReadsTheDeclaration(t *testing.T) {
	body := &core.BoruImpl{Body: []core.Value{core.NewInteger(1)}}
	twentyTwo := core.NewInteger(22)
	for _, c := range []struct {
		about string
		name  string
		sig   core.Signature
		want  []string
	}{
		// A builtin the table knows: the table's answer wins over the slot.
		{"a native the table knows", "upper",
			core.Signature{Args: []*core.Type{core.TString}, Returns: []*core.Type{core.TAny}}, []string{"Scalar/String"}},
		// A signature with a body is boru source: its declaration is the
		// contract even where it shares a builtin's name.
		{"a body shadowing a builtin", "upper",
			core.Signature{Args: []*core.Type{core.TInteger}, Returns: []*core.Type{core.TInteger}, Impl: body}, []string{"Integer"}},
		{"a fallback shadowing a builtin", "upper",
			core.Signature{Fallback: true, Returns: []*core.Type{core.TBoolean}}, []string{"Boolean"}},
		// Where a return carries a pattern, the pattern is the contract.
		{"a return pattern", "nosuch",
			core.Signature{Returns: []*core.Type{core.TInteger, core.TString}, ReturnPatterns: []*core.Value{&twentyTwo}},
			[]string{"22", "String"}},
		{"a pattern slot left empty", "nosuch",
			core.Signature{Returns: []*core.Type{core.TInteger}, ReturnPatterns: []*core.Value{nil}}, []string{"Integer"}},
		{"no returns at all", "nosuch", core.Signature{}, []string{}},
	} {
		if got := SigReturnNames(c.name, c.sig); !equalNames(got, c.want) {
			t.Errorf("%s: SigReturnNames(%s) = %v, want %v", c.about, c.name, got, c.want)
		}
	}
}

func TestInferReturnsByCategory(t *testing.T) {
	for _, c := range []struct {
		name string
		args []*core.Type
		want []string
	}{
		{"sub", []*core.Type{core.TFloat, core.TFloat}, []string{"Scalar/Number/Float"}},
		{"add", []*core.Type{core.TScalar, core.TScalar}, []string{"Scalar/String"}},
		{"sqrt", []*core.Type{core.TFloat}, []string{"Scalar/Number/Float"}},
		{"abs", []*core.Type{core.TInteger}, []string{"Integer"}},
		{"sign", []*core.Type{core.TFloat}, []string{"Scalar/Number/Integer"}},
		{"floor", []*core.Type{core.TFloat}, []string{"Scalar/Number/Integer"}},
		{"lt", []*core.Type{core.TInteger, core.TInteger}, []string{"Scalar/Boolean"}},
		{"xor", []*core.Type{core.TBoolean, core.TBoolean}, []string{"Scalar/Boolean"}},
		{"not", []*core.Type{core.TBoolean}, []string{"Scalar/Boolean"}},
		// A category word at the wrong arity, and a word in no category.
		{"add", []*core.Type{core.TInteger}, nil},
		{"nosuch", []*core.Type{core.TInteger}, nil},
		{"nosuch", []*core.Type{core.TInteger, core.TInteger}, nil},
	} {
		if got := InferReturns(c.name, sigOf(c.args...)); !equalNames(got, c.want) {
			t.Errorf("InferReturns(%s over %d) = %v, want %v", c.name, len(c.args), got, c.want)
		}
	}
}

func TestInferExactNamesEachBuiltin(t *testing.T) {
	str, boolean, anyOne := []string{"Scalar/String"}, []string{"Scalar/Boolean"}, []string{"Any"}
	list := []string{"Node/List"}
	cases := map[string][]string{
		"upper": str, "lower": str, "concat": str, "split": list,
		"trim": str, "changecase": str, "normalize": str, "escape": str, "repeat": str, "pad": str, "replace": str,
		"contains": boolean, "indexof": {"Scalar/Number/Integer"}, "match": {"Node/Map"},
		"typeof": {"Type"}, "is": boolean, "inspect": {"Node/Map"}, "convert": {"Scalar"},
		"base": anyOne, "make": anyOne,
		"set": nil, "context-set": nil, "get": anyOne, "dot": anyOne, "context-get": anyOne,
		"def": nil, "undef": nil, "fn": {"Word/Function"}, "args": list, "var": anyOne,
		"do": anyOne, "if": anyOne, "for": anyOne, "quote": anyOne, "error": anyOne,
		"getr": anyOne, "dotr": anyOne, "!.": anyOne,
		"print": nil, "printstr": nil, "read": anyOne, "write": str, "trace": anyOne,
		"stdin": str, "stdout": str, "stderr": str,
		"module": {"Ideal/Module"}, "import": nil,
		"unify": {"Scalar/String", "Scalar/Boolean"},
		"tor":   anyOne, "tand": anyOne, "any": anyOne, "all": anyOne, "tany": anyOne, "tall": anyOne,
		"help": nil, "describe": nil,
		"math-pi": {"Scalar/Number/Float"}, "math-e": {"Scalar/Number/Float"},
		"depth": {"Scalar/Number/Integer"}, "stack": list,
		"dup": {"Any", "Any"}, "swap": {"Any", "Any"}, "drop": nil,
		"over": {"Any", "Any", "Any"}, "rot": {"Any", "Any", "Any"}, "nip": anyOne, "tuck": {"Any", "Any", "Any"},
		"dup2": {"Any", "Any", "Any", "Any"}, "swap2": {"Any", "Any", "Any", "Any"}, "drop2": nil,
		"over2": {"Any", "Any", "Any", "Any", "Any", "Any"}, "pick": anyOne, "roll": anyOne,
		"break": nil, "continue": nil, "nosuch": nil,
	}
	for name, want := range cases {
		if got := inferExact(name, sigOf()); !equalNames(got, want) {
			t.Errorf("inferExact(%s) = %v, want %v", name, got, want)
		}
	}

	// slice answers a String unless its last operand is a list; or and
	// and answer Any over Any operands and a Boolean otherwise.
	for _, c := range []struct {
		name string
		args []*core.Type
		want []string
	}{
		{"slice", []*core.Type{core.TString, core.TInteger}, str},
		{"or", []*core.Type{core.TAny, core.TAny}, anyOne},
		{"and", []*core.Type{core.TBoolean, core.TBoolean}, boolean},
		{"and", []*core.Type{core.TAny}, boolean},
	} {
		if got := inferExact(c.name, sigOf(c.args...)); !equalNames(got, c.want) {
			t.Errorf("inferExact(%s over %d) = %v, want %v", c.name, len(c.args), got, c.want)
		}
	}
}

// equalNames compares two name lists; nil and empty differ, as an
// inference that answers nothing differs from one that answers no names.
func equalNames(got, want []string) bool {
	if (got == nil) != (want == nil) || len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
