// Package modules holds the native modules of the format family: the
// modules a program imports by name, written in Go, that read or write the
// formats of package format. It holds `boru:emitlang`, the namespace of
// writers behind the `emit` word, and `boru:parselang`, the namespace of
// parsers behind the `parse` word. The family's third, `boru:parse`, which
// builds a parser from a grammar, is in package grammar, so that only a
// host that offers it links the ABNF reader.
//
// Each is a [pure.NativeModule], which the function of its namespace's
// name makes. A host offers them, with pure's or on their own, by
// installing a resolver over the ones it wants:
//
//	r.Modules.Resolver = pure.NativeResolver(modules.EmitLang(), modules.ParseLang())
//
// after which `import "boru:emitlang"` binds the EmitLang namespace, and
// `emit json {a:1}` writes '{"a":1}'; `import "boru:parselang"` binds
// ParseLang, and `parse json '{"a":1}'` reads it back. The `emit` and
// `parse` words are pure's, in the macro set a host opts in to; they reach
// the writers and parsers through the namespaces the imports bind.
//
// A host adds parser kinds of its own with [ParseLangWith], each a
// [ParseKind]: the language adds aontu, whose parser this family does not
// link.
//
// A host links the modules it names and no others: a module's tables are
// built by the functions that make it, never at package initialisation.
// The modules hold no state between imports: every import builds the
// module afresh over its own home registry (see [pure.ModuleHome]).
package modules

import pure "github.com/boru-lang/boru/pure/go"

// EmitLang returns boru:emitlang, the EmitLang namespace of writers: one
// export per built-in kind (emit_json, emit_jsonic, emit_yaml, emit_csv,
// emit_tsv, emit_toml, emit_ini, emit_xml), the natural-format dispatcher
// emit_auto, kinds, and the register tombstone.
func EmitLang() pure.NativeModule {
	return pure.NativeModule{Name: "emitlang", Build: buildEmitLang, Docs: emitDocs(), Examples: emitExamples()}
}

// All returns this package's native modules, in name order: the format
// family's but boru:parse, which package grammar makes (grammar.Parse).
func All() []pure.NativeModule {
	return []pure.NativeModule{EmitLang(), ParseLang()}
}
