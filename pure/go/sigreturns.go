package pure

import (
	core "github.com/boru-lang/boru/core/go"
)

// SigReturnNames names a signature's return types for the introspection
// surfaces. `describe` and `inspect` both call it, so the two cannot
// disagree about what a function returns.
//
// A DECLARED return wins. Running the handler to observe its result is
// not feasible, so for a native the hand-tuned per-word table comes
// first: inferExact and the category rules know more about a builtin
// than its declared slot type does (`add` declares Number and infers
// Integer for two Integers), and many builtins declare no Returns at
// all. But that table is keyed on the NAME alone, so it answered for a
// user fn that happens to shadow a builtin — `def upper fn x:Integer
// [Integer] [x]` reported `Scalar/String`, a contract the function does
// not have. sigIsDefined draws the line: a signature with a body is
// boru-source, and its declaration is not a guess.
//
// Where a return carries a PATTERN, the pattern is the contract and the
// *Type is the weaker half. A literal return type admits exactly itself
// (design/legacy/FN-OUTPUT-SIG.0.ignore), so `def f fn x:String 22 [22]` returns
// `22`, not `Integer`; a declared union degrades its type to `Any` and
// keeps the whole domain in the pattern. Reporting the type alone named
// a contract wider than the one enforced.
func SigReturnNames(name string, sig core.Signature) []string {
	if !sigIsDefined(sig) {
		if ret := InferReturns(name, sig); len(ret) > 0 {
			return ret
		}
	}
	out := make([]string, 0, len(sig.Returns))
	for i, t := range sig.Returns {
		if i < len(sig.ReturnPatterns) && sig.ReturnPatterns[i] != nil {
			out = append(out, sig.ReturnPatterns[i].String())
			continue
		}
		out = append(out, t.String())
	}
	return out
}

// sigIsDefined reports whether this signature belongs to a boru-defined
// word rather than a Go-registered native — the test for whether the
// name-keyed builtin table may speak for it.
//
// A body is what a native never has. The synthetic 0-arg fallback has
// no body either, but `Fallback` is only ever set on the catch-all
// injected for a boru word (Registry.fnFallbackSig), so it counts as
// defined too: it declares no returns, and rendering none is right,
// where letting the table answer would have it report the return type
// of the builtin the word shadows.
func sigIsDefined(sig core.Signature) bool {
	return sig.Fallback || len(sig.Body()) > 0
}

// InferReturns attempts to determine return types for a signature.
// Uses known patterns for builtin words.
func InferReturns(name string, sig core.Signature) []string {
	nArgs := len(sig.ArgTypes())

	// Exact overrides first (word → return types per sig shape).
	if ret := inferExact(name, sig); ret != nil {
		return ret
	}

	// Category-based inference.
	switch {
	case nArgs == 2 && isArithWord(name):
		return inferArithReturns(name, sig)
	case nArgs == 1 && isUnaryMathWord(name):
		return inferUnaryMathReturns(name, sig)
	case nArgs == 2 && isCompareWord(name):
		return []string{"Scalar/Boolean"}
	case nArgs == 2 && isBoolWord(name):
		return []string{"Scalar/Boolean"}
	case nArgs == 1 && name == "not":
		return []string{"Scalar/Boolean"}
	}
	return nil
}

// inferExact handles words with specific, known return types.
func inferExact(name string, sig core.Signature) []string {
	nArgs := len(sig.ArgTypes())
	switch name {
	// String ops
	case "upper", "lower":
		return []string{"Scalar/String"}
	case "concat":
		return []string{"Scalar/String"}
	case "split":
		return []string{"Node/List"}
	case "trim", "changecase", "normalize", "escape", "repeat", "pad", "replace":
		return []string{"Scalar/String"}
	case "contains":
		return []string{"Scalar/Boolean"}
	case "indexof":
		return []string{"Scalar/Number/Integer"}
	case "match":
		return []string{"Node/Map"}
	case "slice":
		if nArgs > 0 {
			last := sig.ArgTypes()[nArgs-1].String()
			if last == "Node/List" { //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
				return []string{"Node/List"}
			}
		}
		return []string{"Scalar/String"}

	// *Type ops
	case "typeof":
		return []string{"Type"}
	case "is":
		return []string{"Scalar/Boolean"}
	case "inspect":
		return []string{"Node/Map"}
	case "convert":
		return []string{"Scalar"}
	case "base":
		return []string{"Any"}
	case "make":
		return []string{"Any"}

	// Storage
	case "set", "context-set":
		return nil // no return
	case "get", "dot", "context-get":
		return []string{"Any"}

	// Definition
	case "def", "undef":
		return nil
	case "fn":
		return []string{"Word/Function"}
	case "args":
		return []string{"Node/List"}
	case "var":
		return []string{"Any"}

	// Control flow
	case "do":
		return []string{"Any"}
	case "if":
		return []string{"Any"}
	case "for":
		return []string{"Any"}
	case "quote":
		return []string{"Any"}
	case "error":
		return []string{"Any"}

	// Accessors
	case "getr", "dotr", "!.":
		return []string{"Any"}

	// I/O
	case "print", "printstr":
		return nil
	case "read":
		return []string{"Any"}
	case "write":
		return []string{"Scalar/String"}
	case "trace":
		return []string{"Any"}
	case "stdin", "stdout", "stderr":
		return []string{"Scalar/String"}

	// Module
	case "module":
		return []string{"Ideal/Module"}
	case "import":
		return nil

	// Unify
	case "unify":
		return []string{"Scalar/String", "Scalar/Boolean"}

	// or/and short-circuit, returning the winning operand. The
	// [Boolean, Boolean] sig keeps the result narrowed to Boolean;
	// the [Any, Any] coerce sig returns the operand value as-is.
	case "or", "and":
		if nArgs == 2 && sig.ArgTypes()[0].String() == "Any" {
			return []string{"Any"}
		}
		return []string{"Scalar/Boolean"}

	// *Type union: tor builds a disjunct from any two values.
	case "tor":
		return []string{"Any"}

	// *Type conjunction: tand merges/unifies two values.
	case "tand":
		return []string{"Any"}

	// List quantifiers: any/all return the winning element value;
	// tany/tall return a folded disjunct or merged value.
	case "any", "all", "tany", "tall":
		return []string{"Any"}

	// Help / describe
	case "help", "describe":
		return nil

	// Constants
	case "math-pi", "math-e":
		return []string{"Scalar/Number/Float"}

	// Stack ops
	case "depth":
		return []string{"Scalar/Number/Integer"}
	case "stack":
		return []string{"Node/List"}
	case "dup":
		return []string{"Any", "Any"}
	case "swap":
		return []string{"Any", "Any"}
	case "drop":
		return nil
	case "over":
		return []string{"Any", "Any", "Any"}
	case "rot":
		return []string{"Any", "Any", "Any"}
	case "nip":
		return []string{"Any"}
	case "tuck":
		return []string{"Any", "Any", "Any"}
	case "dup2":
		return []string{"Any", "Any", "Any", "Any"}
	case "swap2":
		return []string{"Any", "Any", "Any", "Any"}
	case "drop2":
		return nil
	case "over2":
		return []string{"Any", "Any", "Any", "Any", "Any", "Any"}
	case "pick", "roll":
		return []string{"Any"}
	case "break", "continue":
		return nil
	}
	return nil
}

func isArithWord(name string) bool {
	switch name {
	case "add", "sub", "mul", "div", "mod", "min", "max", "pow",
		"atan2", "hypot":
		return true
	}
	return false
}

func isUnaryMathWord(name string) bool {
	switch name {
	case "abs", "negate", "sign", "ceil", "floor", "round", "trunc",
		"sqrt", "cbrt", "exp", "log", "log2", "log10",
		"sin", "cos", "tan", "asin", "acos", "atan":
		return true
	}
	return false
}

func isCompareWord(name string) bool {
	switch name {
	case "lt", "gt", "lte", "gte", "eq", "neq", "deq":
		return true
	}
	return false
}

func isBoolWord(name string) bool {
	switch name {
	case "and", "or", "xor", "nand", "nor", "iff", "xnor", "implies":
		return true
	}
	return false
}

func inferArithReturns(name string, sig core.Signature) []string {
	if len(sig.ArgTypes()) != 2 {
		return nil
	}
	a0 := sig.ArgTypes()[0].String()
	a1 := sig.ArgTypes()[1].String()

	if name == "add" && a0 == "Scalar" && a1 == "Scalar" {
		return []string{"Scalar/String"}
	}
	if a0 == "Scalar/Number/Integer" && a1 == "Scalar/Number/Integer" { //covergate:allow native handler defensive error-propagation / same-assertion guard (§native)
		return []string{"Scalar/Number/Integer"}
	}
	return []string{"Scalar/Number/Float"}
}

func inferUnaryMathReturns(name string, sig core.Signature) []string {
	a0 := sig.ArgTypes()[0].String()
	switch name {
	case "abs", "negate":
		return []string{a0}
	case "sign":
		return []string{"Scalar/Number/Integer"}
	case "ceil", "floor", "round", "trunc":
		return []string{"Scalar/Number/Integer"}
	default:
		return []string{"Scalar/Number/Float"}
	}
}
