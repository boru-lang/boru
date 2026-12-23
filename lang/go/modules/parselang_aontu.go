package modules

import (
	aontu "github.com/rjrodger/aontu/go"

	"github.com/boru-lang/boru/lang/go/native"
	praxis "github.com/boru-lang/boru/praxis/go"
	fmtmods "github.com/boru-lang/boru/pure/format/go/modules"
)

// The language's own parse kind: aontu (github.com/rjrodger/aontu, a
// CUE-inspired unification config dialect, through its upstream Go port).
// boru:parselang is the format family's (pure/format/go/modules); the
// language builds it with this kind after the tabnas kinds
// (fmtmods.ParseLangWith), because aontu reads an include from the disk
// itself, and the family links no file access. The include guard is
// praxis's (praxis.AontuIncludeRefusal), and boru:model, the SDK's
// (praxis/sdk/go/model), resolves a model's source with aontu and the same
// guard.

// aontuParse parses, unifies, and generates aontu source into generic Go
// data (map[string]any, []any, and scalars), or an error. opts is accepted
// for uniformity with the tabnas parser family (pure/format/go's
// TabnasParser); aontu's `parse`/`read` options are not yet surfaced, so it
// is ignored.
//
// Generate runs the full aontu pipeline (parse → unify → generate), so a
// conflict, an unresolvable reference, or a value that does not fully
// resolve to concrete data surfaces as an error.
//
// A relative include (@"file") is read against the process's working
// directory, as the default file operations read a relative path. The
// handler refuses an include first where the run's file access is
// restricted (praxis.AontuIncludeRefusal).
func aontuParse(src string, _ map[string]any) (any, error) {
	return aontu.New().Generate(src)
}

// aontuConvert seams the conversion of aontu's output for its refusal arm
// (design/TEST-SEAMS.10.md). The conversion counts its depth and refuses
// data nested past the bound (NUR535); aontu itself refuses a document
// nested past 1,998 levels today ("Cannot unify value"), so its output does
// not reach the bound — but that guarantee is aontu's, not this package's.
var aontuConvert = native.AnyToValueStrict

// aontuKind is the aontu parse kind, with its describe page. Its handler
// decodes the resolved source via aontuParse and converts the
// generic result (map[string]any / []any / scalars) to a boru Node of Maps
// and Lists; a decode or unification failure raises
// [boru/parse_syntax_error]. A source that may include a file (@"path") is
// refused unless the run's file access is unrestricted, because aontu reads
// an include itself, past the run's file operations
// (praxis.AontuIncludeRefusal; NUR560).
func aontuKind() fmtmods.ParseKind {
	return fmtmods.ParseKind{
		Spec: fmtmods.ParseLangSpec{
			Name:    "aontu",
			Returns: []*native.Type{native.TAny},
			// aontuParse is a pure decode + unification over the source
			// text — same fold contract as the tabnas family — for a source
			// with no include. One with an include is refused at check
			// time, so its fold falls back to the dynamic type and reads no
			// file.
			Pure:    true,
			Handler: aontuParseHandler,
		},
		Doc: "Built-in aontu parser: `parse aontu <text>` — the upstream Go port of " +
			"github.com/rjrodger/aontu, a CUE-inspired unification config dialect → a Node of Maps " +
			"and Lists. Top-level `k:v` entries and the colon-chain `a:b:c:1` build Maps, `[…]` builds " +
			"Lists, duplicate keys and `&` deep-merge, bare kind words (string/number/integer/boolean/top) " +
			"constrain scalars, an absolute `$.a` reference resolves from the root and a relative `.k` " +
			"reference resolves a sibling key. A conflict, unresolvable reference or a value that does " +
			"not fully resolve to concrete data raises parse_syntax_error. An include, `@\"path\"`, " +
			"is read by aontu itself, from the disk, so it is refused (permission_denied, or " +
			"capability_not_installed with no file capability) unless the run's file access is " +
			"unrestricted: no policy, mount or in-memory file system. Any @ counts; inside an aontu " +
			"string write it as \\u0040.",
		Examples: []string{`parse aontu 'a: 1'`},
	}
}

// aontuParseHandler is the aontu kind's parser: args[0] is the source the
// framework resolved, args[1] the opts.
func aontuParseHandler(args []native.Value, _ map[string]native.Value, _ []native.Value, r *native.Registry) ([]native.Value, error) {
	src, err := args[0].AsConcreteString() // resolved by the framework
	if err != nil {
		return nil, r.BoruError("parse_error", "aontu: src: "+err.Error(), "parse_aontu")
	}
	opts, oerr := native.OptsToMap(args[1], "parse_aontu")
	if oerr != nil {
		return nil, oerr
	}
	if ierr := praxis.AontuIncludeRefusal(r, src, "parse_aontu"); ierr != nil {
		return nil, ierr
	}
	v, perr := aontuParse(src, opts)
	if perr != nil {
		return nil, r.BoruErrorHint("parse_syntax_error",
			native.FirstCleanLine(perr.Error()), "parse_aontu",
			"check that the source is well-formed aontu")
	}
	out, cerr := aontuConvert(v, "parse_aontu")
	if cerr != nil {
		return nil, cerr
	}
	return []native.Value{out}, nil
}
