// Package modules holds the native modules of the format family: the
// modules a program imports by name, written in Go, that read or write the
// formats of package format. It holds `boru:emitlang`, the namespace of
// writers behind the `emit` word.
//
// Each is a [pure.NativeModule], which the function of its namespace's
// name makes. A host offers them, with pure's or on their own, by
// installing a resolver over the ones it wants:
//
//	r.Modules.Resolver = pure.NativeResolver(modules.EmitLang())
//
// after which `import "boru:emitlang"` binds the EmitLang namespace, and
// `emit json {a:1}` writes '{"a":1}'. The `emit` word is pure's, in the
// macro set a host opts in to; it reaches the writers through the
// namespace the import binds.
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

// All returns the format family's native modules, in name order.
func All() []pure.NativeModule {
	return []pure.NativeModule{EmitLang()}
}
