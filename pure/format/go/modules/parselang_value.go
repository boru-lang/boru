package modules

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
	format "github.com/boru-lang/boru/pure/format/go"
	"github.com/boru-lang/boru/pure/format/go/internal/parsesrc"
	pure "github.com/boru-lang/boru/pure/go"
)

// The VALUE constructors — the host-side successors of the removed
// registration APIs (RegisterHostParser / RegisterFormatParser's parse
// side). The kind namespace is FIXED, so a Go-implemented custom language
// is handed to programs as a Function VALUE: bind it to a name (a host's
// DefineValue, or a def), export it from a module, or pass it to the
// `parse` word directly. The values carry the same framework shell the
// kinds get (source resolution, pure folding), wrapped as a
// trivial-delegation FnDef over a home of their own (pure.ModuleHome), so
// they dispatch exactly like a ParseLang.parse_<kind> export and building
// one builds no language.

// NewParseLangFn builds a ParseLang Function VALUE from spec: the
// source-resolving shell (parsesrc.Shell — a String or {src:…} map
// resolves before the handler runs) over spec.Handler, with the check-time
// pure fold wired when spec.Pure. The value satisfies the `parse` word's
// [source opts] contract (pure.ParseLangFnSigWhy), so `parse <name>
// '<text>'` works once the value is bound to <name>.
func NewParseLangFn(spec ParseLangSpec) (core.Value, error) {
	returns, err := parserReturns("new parser fn", spec)
	if err != nil {
		return core.Value{}, err
	}
	inner := "parselang-value-" + spec.Name
	shell := parsesrc.Shell(spec.Handler)
	sig := core.Signature{
		Args:       []*core.Type{core.TAny, core.TMap},
		Returns:    returns,
		BarrierPos: -1,
		Impl:       core.Go(shell),
	}
	if spec.Pure {
		sig.ReturnsFn = pureParseFoldReturns(returns, shell)
	}
	home, err := pure.ModuleHome("boru:parselang", core.NativeFunc{
		Name:       inner,
		Signatures: []core.Signature{sig},
	})
	// The home refuses a native whose name is no word's (ADR-005: no
	// panics, the refusal recorded) — surface it as this constructor's
	// error.
	if err != nil {
		return core.Value{}, fmt.Errorf("new parser fn %q: name is not a valid word (use a plain lowercase name)", spec.Name)
	}
	return pure.Wrap(inner, home, parserSig(returns)), nil
}

// NewFormatParserFn wraps a read Format's Decode (a format.DecodeOpter
// format additionally honours opts) as a ParseLang Function VALUE — the
// value-form successor of the removed RegisterFormatParser's parse side.
// The read side is the host's: a format reachable from `read` is
// registered there separately (the language's RegisterFormat).
func NewFormatParserFn(name string, f format.Format) (core.Value, error) {
	return NewParseLangFn(ParseLangSpec{
		Name:    name,
		Returns: []*core.Type{core.TAny},
		Handler: formatParseHandler(name, f),
	})
}
