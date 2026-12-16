package modules

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// MiniLangSpec describes a Go-implemented mini-language for the value
// constructor (NewMiniLangFn). The standard minilang prefix
// [src:String opts:Map] is supplied automatically — a host declares only
// the additional stack Inputs (zero or more, AFTER the prefix), the
// Returns, and the Handler. The handler receives args[0]=src,
// args[1]=opts, args[2..]=Inputs in order, exactly like a built-in kind.
type MiniLangSpec struct {
	// Name is the mini-language's name — used in the value's inner native
	// word and in error messages. Lowercase, like the name it will usually
	// be bound to.
	Name string
	// Inputs are the kind's stack inputs AFTER the [src opts] prefix.
	// Nil/empty for a generator kind (inputs come from opts). Params
	// should be unnamed (only Type / Quote are read) so the wrapper keeps
	// the trivial-delegation dispatch short-circuit. Exactly ONE input
	// makes the value FILTER-shaped: `mini <name> <src>` then expands to a
	// partially-applied Function awaiting the subject.
	Inputs []core.FnParam
	// Returns are the kind's output types (nil = no declared output).
	Returns []*core.Type
	// Handler implements the mini-language at runtime — the immediate
	// transducer `[src opts …inputs] → outputs`.
	Handler core.Handler
}

// NewMiniLangFn builds a mini-language Function VALUE from spec — the
// value-form successor of the removed RegisterHostMiniLang. The standard
// [src:String opts:Map] prefix is prepended to spec.Inputs (copied
// type/quote-only so every wrapper param stays unnamed — the
// trivial-delegation dispatch contract), so the value satisfies the `mini`
// word's prefix contract (pure.MiniLangFnSigWhy): `mini <name> '<src>'`
// works once the value is bound to <name>. Exactly one Input makes the
// value FILTER-shaped — the `mini` expansion then produces a
// partially-applied Function awaiting the subject, like the built-in
// filter kinds (but with no named member type: those are keyed to built-in
// kinds). The value's inner word lives on a home of its own
// (pure.ModuleHome), so building one builds no language.
func NewMiniLangFn(spec MiniLangSpec) (core.Value, error) {
	if spec.Name == "" {
		return core.Value{}, fmt.Errorf("new minilang fn: Name must not be empty")
	}
	if spec.Handler == nil {
		return core.Value{}, fmt.Errorf("new minilang fn %q: Handler must not be nil", spec.Name)
	}
	params := make([]core.FnParam, 0, 2+len(spec.Inputs))
	params = append(params,
		core.FnParam{Type: core.TString},
		core.FnParam{Type: core.TMap})
	for _, in := range spec.Inputs {
		params = append(params, core.FnParam{Type: in.Type, Quote: in.Quote})
	}
	args := make([]*core.Type, len(params))
	// A Quote:true Input rides as QuoteArgs on BOTH the inner native
	// signature (the trivial-delegation dispatch matches against it, so
	// forward collection /q-captures a bare word there) and the wrapper —
	// the documented FnParam.Quote contract.
	var quotes map[int]bool
	for i, p := range params {
		args[i] = p.Type
		if p.Quote {
			if quotes == nil {
				quotes = map[int]bool{}
			}
			quotes[i] = true
		}
	}
	inner := "minilang-value-" + spec.Name
	home, err := pure.ModuleHome("boru:minilang", core.NativeFunc{
		Name: inner,
		Signatures: []core.Signature{{
			Args:       args,
			QuoteArgs:  quotes,
			Returns:    spec.Returns,
			BarrierPos: -1,
			Impl:       core.Go(spec.Handler),
		}},
	})
	// The home refuses a native whose name is no word's (ADR-005: no
	// panics, the refusal recorded) — surface it as this constructor's
	// error.
	if err != nil {
		return core.Value{}, fmt.Errorf("new minilang fn %q: name is not a valid word (use a plain lowercase name)", spec.Name)
	}
	return pure.Wrap(inner, home, pure.WrapSig{Params: params, Returns: spec.Returns, Quote: quotes}), nil
}
