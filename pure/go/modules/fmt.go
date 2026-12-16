package modules

import (
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
	"github.com/boru-lang/boru/pure/go/formatter"
)

// buildFmt builds the "boru:fmt" native module: the source pretty-printer,
// exposed as a runtime boru API under the "Fmt" namespace.
//
// After import, the words are accessed via dot notation:
//
//	import "boru:fmt"
//	Fmt.format "def   x    1"        # => "def x 1\n"  — canonical layout
//
// The word wraps the shared, dependency-free driver in package formatter
// (formatter.Format). The `boru fmt` CLI subcommand calls that SAME driver
// directly on file bytes, so the command line and the language share one
// implementation — a single source of formatting truth rather than two
// paths that can drift.
//
// boru:fmt is a capability/DSL module, so its namespace is the plain "Fmt"
// (not the "*Util" form reserved for utility-helper libraries) — matching
// boru:io -> IO and boru:net -> Net (lang/go/CLAUDE.md, "Naming rule").
func buildFmt(parent *core.Registry) (core.ModuleDesc, error) {
	return buildFmtOver(formatter.DefaultRulesInitError, parent)
}

// buildFmtOver is buildFmt with the check of the embedded stylesheet given:
// buildFmt gives it formatter.DefaultRulesInitError, and a test gives it
// one that fails. The formatter's compiled stylesheet is a cache that
// nothing may change, so a test cannot write a failure into it.
func buildFmtOver(stylesheetErr func() error, parent *core.Registry) (core.ModuleDesc, error) {
	// Surface a stylesheet-parse failure (the embedded fmt-rules.boru — the
	// rules are EXPRESSED IN boru, see formatter/rules_boru.go) at module
	// construction rather than formatting with a zero table — the ADR-005
	// recorded-error pattern.
	if err := stylesheetErr(); err != nil {
		return core.ModuleDesc{}, err
	}
	return pure.DelegatingModule(parent, "boru:fmt", "Fmt", fmtNatives())
}

// fmtNatives returns the boru:fmt module's Go-implemented words. Each wraps
// a function in package formatter so the language-level word and the CLI
// share one driver:
//
//   - format          — format a boru source string (canonical rule table).
//   - format-markdown — reformat boru inside ```boru fences and
//     <!-- borufmt --> … <!-- /borufmt --> regions of a
//     Markdown document, leaving the rest untouched.
//   - format-html     — reformat boru inside <!-- borufmt --> regions of an
//     HTML document, leaving the rest untouched.
//   - rules           — the canonical layout rule table as boru data.
//   - format-with     — format under a (partial) rule-table override.
//   - tree            — the layout CST as a $kind-tagged value tree.
//   - render          — the document algebra (see fmtdoc.go).
//   - kind / children — the rule-dispatch vocabulary (see fmtrule.go).
//
// buildFmt registers them into the module's isolated sub-registry; every
// signature is BarrierPos -1 (all-forward eligible), the rule module
// wrappers must follow so the infix form `src Fmt.format` still dispatches
// (lang/go/CLAUDE.md, "Module FnDef Wrappers").
func fmtNatives() []core.NativeFunc {
	return append([]core.NativeFunc{
		stringFormatterNative("format", formatter.Format),
		stringFormatterNative("format-markdown", formatter.FormatMarkdown),
		stringFormatterNative("format-html", formatter.FormatHTML),
		renderDocNative(),
		fmtTreeNative(),
		fmtRulesNative(),
		fmtFormatWithNative(),
	}, fmtRuleNatives()...)
}

// stringFormatterNative builds a String -> String native named name whose
// handler applies fn to a concrete source string, rejecting a non-concrete
// argument (a type literal / dependent-type constraint) rather than
// panicking.
func stringFormatterNative(name string, fn func(string) string) core.NativeFunc {
	return core.NativeFunc{
		Name: name,
		Signatures: []core.Signature{
			{
				Args: []*core.Type{core.TString},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					src, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewString(fn(src))}, nil
				}),
				Returns:    []*core.Type{core.TString},
				BarrierPos: -1,
			},
		},
	}
}
