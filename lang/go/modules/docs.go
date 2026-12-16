package modules

// moduleDocs maps one of lang's native modules' import id (its desc.Ref,
// e.g. "boru:struct-util") to a per-export one-line summary keyed by the
// EXPORT name — the dotted suffix a user types, e.g. "merge" for
// StructUtil.merge. pure's modules (pure/go/modules) carry their own.
//
// Resolve (modules.go) applies these as FnDefInfo.Doc, through
// pure.NativeModule, so `describe Namespace.word` shows a real summary
// alongside the signatures and module provenance. Keeping the docs here as data — rather than threading a
// doc string through each module's bespoke FnDef maker — gives one uniform
// place to author and review them. TestModuleExportDocs (docs_test.go)
// asserts every function export has an entry, so this table cannot silently
// fall behind the export set.
//
// The table is assembled from per-module files (docs_<name>.go) via
// registerDocs in their init(), so each module's docs live in their own file
// and can be authored independently. Each summary is a single line: a terse
// statement of what the word does, matching the verified
// lang/spec/module-*.tsv row descriptions where one exists. Type exports
// (capitalised names) are not functions and carry no entry.
var moduleDocs = map[string]map[string]string{}

// registerDocs records the per-export doc summaries for one module, keyed by
// its import id (e.g. "boru:struct-util"). Called from per-module docs_*.go
// init() functions. Entries merge into any existing map for the id so the
// docs for one module may be split across files if ever convenient.
func registerDocs(ref string, docs map[string]string) {
	m := moduleDocs[ref]
	if m == nil {
		m = make(map[string]string, len(docs))
		moduleDocs[ref] = m
	}
	for k, v := range docs {
		m[k] = v
	}
}

// moduleExamples is the docs table's twin for `describe` EXAMPLES: import
// id → export name → the lines shown verbatim under "Examples:".
//
// It exists because the fallback is worse than nothing for a capability
// word. With no authored examples, describe generates positional
// permutations from the signature — for `Net.fetch` that yields
// `Net.fetch 'a' {a:1,b:2}`, which is well-formed, runs nowhere, and
// hides the only thing a reader needs (what goes IN the options map).
// A summary line cannot carry that; a worked call can.
//
// Unlike moduleDocs this is OPT-IN: an export with no entry keeps the
// generated permutations, which are genuinely useful for the pure
// helpers (`ArrayUtil.reshape 2 3 [1 2 3 4 5 6]` reads fine). The
// ratchet is the other direction — TestModuleExampleKeys asserts every
// key names a real export, so the table cannot rot as words are renamed.
//
// Authoring rules, so the lines stay trustworthy:
//   - Write what a user would actually type, including the `import` when
//     the example needs one to make sense on its own.
//   - Comment with `;# …` in the same style as the core words' examples.
//   - Never show a result that is not what the word returns.
var moduleExamples = map[string]map[string][]string{}

// registerExamples records per-export `describe` examples for one module,
// keyed by its import id. Called from per-module docs_*.go init()
// functions, next to that module's registerDocs call.
func registerExamples(ref string, examples map[string][]string) {
	m := moduleExamples[ref]
	if m == nil {
		m = make(map[string][]string, len(examples))
		moduleExamples[ref] = m
	}
	for k, v := range examples {
		m[k] = v
	}
}
