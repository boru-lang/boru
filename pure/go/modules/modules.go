// Package modules holds boru's pure native modules: the modules a program
// imports by name, written in Go, that need nothing but the kernel —
// `boru:array-util`, `boru:bin-util`, `boru:fmt`, `boru:fn-util`,
// `boru:logic-util`, `boru:math-util`, `boru:matrix-util`, `boru:report`,
// `boru:scry`, `boru:string-util` and `boru:type-util`. boru:string-util
// normalises Unicode only with a normaliser its host gives it
// ([StringUtilWith]), and boru:scry lists the native modules a program may
// import only with the list its host gives it ([ScryWith]).
//
// Each is a [pure.NativeModule], which the function of its namespace's
// name makes. A host offers them by installing a resolver over the ones it
// wants:
//
//	r.Modules.Resolver = pure.NativeResolver(modules.All()...)
//
// after which `import "boru:math-util"` binds MathUtil.sin and the rest;
// pure.NativeResolver(modules.MathUtil(), modules.LogicUtil()) offers two.
// A host links the modules it names and no others: a module's tables are
// built by the functions that make it, never at package initialisation.
//
// The modules hold no state between imports: every import builds the
// module afresh over its own home registry (see [pure.ModuleHome]), and a
// callback a module word runs (ArrayUtil.eachrank's body, FnUtil.compose's
// functions) runs on the importing program's registry.
package modules

import pure "github.com/boru-lang/boru/pure/go"

// ArrayUtil returns boru:array-util, the APL-style array vocabulary:
// shape, reshape, where, grade, eachrank, group, window and the rest.
func ArrayUtil() pure.NativeModule {
	return pure.NativeModule{Name: "array-util", Build: buildArray, Docs: arrayDocs(), Examples: arrayExamples()}
}

// BinUtil returns boru:bin-util: the bitwise operators, bit counts and
// single-bit words, character codes, FNV hashes, base64 and hex.
func BinUtil() pure.NativeModule {
	return pure.NativeModule{Name: "bin-util", Build: buildBinary, Docs: binDocs(), Examples: binExamples()}
}

// Fmt returns boru:fmt, the formatter behind `boru fmt` as words: format,
// format-markdown, format-html, rules, format-with, tree, render, kind and
// children.
func Fmt() pure.NativeModule {
	return pure.NativeModule{Name: "fmt", Build: buildFmt, Docs: fmtDocs(), Examples: fmtExamples()}
}

// FnUtil returns boru:fn-util, the point-free function vocabulary:
// compose, pipe, curry, partial, const, identity, flip, on, memoize.
func FnUtil() pure.NativeModule {
	return pure.NativeModule{Name: "fn-util", Build: buildFnUtil, Docs: fnDocs(), Examples: fnExamples()}
}

// LogicUtil returns boru:logic-util, the derived boolean connectives:
// nand, nor, iff, xnor, implies.
func LogicUtil() pure.NativeModule {
	return pure.NativeModule{Name: "logic-util", Build: buildLogic, Docs: logicDocs(), Examples: logicExamples()}
}

// MathUtil returns boru:math-util: rounding, roots, logarithms,
// trigonometry, the IEEE-754 classifiers, pi and e.
func MathUtil() pure.NativeModule {
	return pure.NativeModule{Name: "math-util", Build: buildMath, Docs: mathDocs(), Examples: mathExamples()}
}

// MatrixUtil returns boru:matrix-util: the Tensor, Matrix and Vector
// types and the dense float matrix words.
func MatrixUtil() pure.NativeModule {
	return pure.NativeModule{Name: "matrix-util", Build: buildMatrix, Docs: matrixDocs(), Examples: matrixExamples()}
}

// Report returns boru:report, the pretty-printers: value, record, table
// and list, each rendering what it is given as a String the caller prints
// or composes.
func Report() pure.NativeModule {
	return pure.NativeModule{Name: "report", Build: buildReport, Docs: reportDocs(), Examples: reportExamples()}
}

// Scry returns boru:scry, the running system's knowledge of itself as
// data: words, defs, sig, body, deps and shape. It has no `modules` word:
// the native modules a program may import are the host's to list
// (ScryWith gives it the list).
func Scry() pure.NativeModule { return ScryWith(nil) }

// ScryWith returns boru:scry with its `modules` word, which lists the
// native modules names answers (SelfKnowledge.ModuleNames). ScryWith(nil)
// is Scry.
func ScryWith(names func() []string) pure.NativeModule {
	return pure.NativeModule{Name: "scry", Build: scryBuild(names), Docs: scryDocs(names != nil), Examples: scryExamples()}
}

// StringUtil returns boru:string-util, the string words: upper, lower,
// concat, split, trim, contains, indexof, replace, changecase, repeat, pad,
// match and escape. It normalises no Unicode: it has no `normalize` word,
// and refuses a `norm` option that asks for normalisation (StringUtilWith
// gives it a normaliser).
func StringUtil() pure.NativeModule { return StringUtilWith(nil) }

// StringUtilWith returns boru:string-util with the Unicode normaliser
// norm: its `normalize` word, and the `norm` option of split, trim,
// contains, indexof, replace, changecase and match, put text in the form
// they name with it. StringUtilWith(nil) is StringUtil.
func StringUtilWith(norm Normalizer) pure.NativeModule {
	return pure.NativeModule{Name: "string-util", Build: stringBuild(norm), Docs: stringDocs(norm != nil), Examples: stringExamples(norm != nil)}
}

// TypeUtil returns boru:type-util, the second-tier type operations:
// pick, omit, exclude, extract, merge, lca, brand and the rest.
func TypeUtil() pure.NativeModule {
	return pure.NativeModule{Name: "type-util", Build: buildType, Docs: typeDocs(), Examples: typeExamples()}
}

// All returns the pure native modules, in name order: a host that calls it
// links all eleven. Its boru:scry is Scry(), which has no `modules` word,
// and its boru:string-util is StringUtil(), which normalises no Unicode; a
// host that lists its modules offers ScryWith's in Scry's place, and one
// that has a normaliser StringUtilWith's in StringUtil's.
func All() []pure.NativeModule {
	return []pure.NativeModule{ArrayUtil(), BinUtil(), Fmt(), FnUtil(), LogicUtil(), MathUtil(), MatrixUtil(), Report(), Scry(), StringUtil(), TypeUtil()}
}
