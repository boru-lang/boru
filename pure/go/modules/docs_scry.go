package modules

// scryDocs returns Scry's one-line export docs, keyed by export name;
// modules says whether the module has its `modules` word.
func scryDocs(modules bool) map[string]string {
	docs := map[string]string{
		"words": "Every word actually dispatchable in this registry (live natives + defs).",
		"defs":  "Current def-bound names mapped to their active top binding.",
		"sig":   "The signatures of a word as structured {args, returns} data.",
		"body":  "The quoted body of a boru-defined word; `native` for a host word.",
		"deps":  "The distinct word names a quoted body references.",
		"shape": "Structural census of a value: counts by kind, node count, and max depth.",
	}
	if modules {
		docs["modules"] = "The native modules available to import."
	}
	return docs
}

// scryExamples returns Scry's examples, keyed by export name.
func scryExamples() map[string][]string {
	return map[string][]string{
		"words": {`Scry.words typeof                                ;# List — every dispatchable word`},
		"sig":   {`("add" Scry.sig) typeof                          ;# List — the signatures, as data`},
		"deps":  {`size ([1 add 2 mul 3] Scry.deps)                 ;# 2 — the words a body depends on`},
		"shape": {`(Scry.shape [1 2 [3]]) get "max-depth"           ;# 2 — the value's nesting`},
	}
}
