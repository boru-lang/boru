// Package modules holds boru's pure native modules: the util modules a
// program imports by name, written in Go, that need nothing but the
// kernel — `boru:array-util`, `boru:bin-util`, `boru:fn-util`,
// `boru:logic-util`, `boru:math-util`, `boru:matrix-util` and
// `boru:type-util`.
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

// TypeUtil returns boru:type-util, the second-tier type operations:
// pick, omit, exclude, extract, merge, lca, brand and the rest.
func TypeUtil() pure.NativeModule {
	return pure.NativeModule{Name: "type-util", Build: buildType, Docs: typeDocs(), Examples: typeExamples()}
}

// All returns the pure native modules, in name order: a host that calls it
// links all seven.
func All() []pure.NativeModule {
	return []pure.NativeModule{ArrayUtil(), BinUtil(), FnUtil(), LogicUtil(), MathUtil(), MatrixUtil(), TypeUtil()}
}
