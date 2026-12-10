package pure

import (
	"fmt"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
)

// This file holds the user-facing error words (design/legacy/ERRORS.8.ignore §2,
// retiring DX report T9.6):
//
//	raise "boom"                          code user_error
//	raise bad_input "expected a list"     explicit code (bare word ok)
//	raise {code: bad_input, message: "…", got: 42}
//
// `raise` constructs the same BoruError native handlers return, so the
// engine's existing abort/catch machinery applies unchanged: uncaught
// it formats as [boru/<code>], and `do [body] error [handler]` catches
// it as the same Ideal/Error value native errors produce. Extra spec-
// map keys ride along on the Error value (ErrorInfo.Data) for
// programmatic handlers; the formatter prints code + message only.
//
// The Error value's fields are readable in handlers via dot access /
// get: `e.code` (atom), `e.message` (string), plus any raise payload
// keys; `convert Map e` projects the same fields.
var errorNatives = []core.NativeFunc{
	{
		Name: "raise",

		Signatures: []core.Signature{
			// raise <code> <message> — the /q'd Atom position lets a
			// bare word name the code (raise bad_input "…").
			{
				Args:      []*core.Type{core.TAtom, core.TString},
				QuoteArgs: map[int]bool{0: true},
				Impl:      core.Go(raiseCodeMessageHandler),
				Returns:   []*core.Type{}, ReturnsFn: raiseReturns, BarrierPos: -1,
			},
			// raise <message> — code defaults to user_error.
			{
				Args:    []*core.Type{core.TString},
				Impl:    core.Go(raiseMessageHandler),
				Returns: []*core.Type{}, ReturnsFn: raiseReturns, BarrierPos: -1,
			},
			// raise <spec> — {code:… message:…} required; remaining
			// keys are preserved on the Error value for the handler.
			{
				Args:    []*core.Type{core.TMap},
				Impl:    core.Go(raiseSpecHandler),
				Returns: []*core.Type{}, ReturnsFn: raiseReturns, BarrierPos: -1,
			},
		},
	},
	{
		// get on an Error value — code/message plus any raise payload
		// keys. Registered here, not with get's other receivers (lang's
		// storage words), to keep the whole Error surface in one set.
		// `get` EVALUATES its key: the String AND Atom overloads accept an
		// already-evaluated key (a string, or a variable bound to
		// `code/q`), but NEITHER quotes a bare word — the
		// bare-word-quoting (QuoteArgs) variant lives on `dot`. Mirrors
		// the get/dot split of lang's storage words.
		Name: "get",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TString, core.TError}, Impl: core.Go(getErrorFieldHandler), ReturnsFn: errorFieldReturns, Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TAtom, core.TError}, Impl: core.Go(getErrorFieldHandler), ReturnsFn: errorFieldReturns, Returns: []*core.Type{core.TAny}, BarrierPos: -1},
		},
	},
	{
		// dot on an Error value — the `.`-sugar target; quotes a bare-word
		// key as a literal field name (`err.code` ≡ `err dot code`).
		Name: "dot",

		Signatures: []core.Signature{
			{Args: []*core.Type{core.TString, core.TError}, Impl: core.Go(getErrorFieldHandler), ReturnsFn: errorFieldReturns, Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TAtom, core.TError}, QuoteArgs: map[int]bool{0: true}, Impl: core.Go(getErrorFieldHandler), ReturnsFn: errorFieldReturns, Returns: []*core.Type{core.TAny}, BarrierPos: -1},
		},
	},
}

// raiseReturns is the check-mode mirror of an UNCONDITIONAL raise: the
// word always raises (even malformed args raise raise_error), so a raise
// dispatched on the top-level straight line — outside every fn body
// (FnBodyDepth), nested branch/loop/quotation body (NestedBodyDepth), and
// error-catching `do` body (CaughtBodyDepth, via CheckAddUniqueDiagnostic)
// — is a program that provably errors, flagged statically. Guard idioms
// (`if (n eq 0) [raise "zero"]`) live in nested bodies and stay silent.
// The diagnostic is a RuntimeMirror (via CheckAddUniqueDiagnostic): the
// compile pass models raise as a diverging terminal (CompileDiverges) and
// the compile failure loop skips mirrors, so the row still compiles and raises
// identically. The residual model is unchanged: raise produces no value.
func raiseReturns(args []core.Value, r *core.Registry) []core.Value {
	// A raise always raises when reached: at a `do` body's own level it
	// ends the body (NoteDefiniteRaise — the body's result is the caught
	// Error and nothing after the raise runs).
	r.Check.NoteDefiniteRaise(r.Defs.Snapshot)
	if check.CheckAtUncaughtTopLevel(r) && len(args) > 0 {
		detail := "raise: this raise is unconditionally reached — the program always errors"
		if msg, err := args[len(args)-1].AsConcreteString(); err == nil && len(args) <= 2 {
			code := "user_error"
			if len(args) == 2 {
				if c, cerr := args[0].AsConcreteAtom(); cerr == nil {
					code = c
				}
			}
			detail = fmt.Sprintf("raise: unconditionally raises [boru/%s]: %s", code, msg)
		}
		core.CheckAddUniqueDiagnostic(r, "unconditional_raise", detail, "raise", args[0].Pos())
	}
	return []core.Value{}
}

func raiseMessageHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	msg, err := args[0].AsConcreteString()
	if err != nil {
		return nil, r.BoruError("raise_error", "raise: message must be a concrete string", "raise")
	}
	return nil, r.BoruError("user_error", msg, "raise")
}

func raiseCodeMessageHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	code, err := args[0].AsConcreteAtom()
	if err != nil {
		return nil, r.BoruError("raise_error", "raise: code must be an atom (a bare word works: raise bad_input \"…\")", "raise")
	}
	msg, err := args[1].AsConcreteString()
	if err != nil {
		return nil, r.BoruError("raise_error", "raise: message must be a concrete string", "raise")
	}
	return nil, r.BoruError(code, msg, "raise")
}

func raiseSpecHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	m, err := core.RequireConcreteMap(args[0], "raise")
	if err != nil {
		return nil, r.BoruError("raise_error", "raise: spec must be a concrete map", "raise")
	}
	codeVal, hasCode := m.Get("code")
	msgVal, hasMsg := m.Get("message")
	if !hasCode || !hasMsg {
		return nil, r.BoruErrorHint("raise_error",
			"raise: spec map needs both 'code' and 'message' keys", "raise",
			`hint: raise {code: bad_input, message: "expected a list"} — extra keys ride along for the handler`)
	}
	code, cerr := codeVal.AsConcreteAtom()
	if cerr != nil {
		if s, serr := codeVal.AsConcreteString(); serr == nil {
			code = s
		} else {
			return nil, r.BoruError("raise_error",
				fmt.Sprintf("raise: code must be an atom or string, got %s", codeVal.String()), "raise")
		}
	}
	msg, merr := msgVal.AsConcreteString()
	if merr != nil {
		return nil, r.BoruError("raise_error",
			fmt.Sprintf("raise: message must be a string, got %s", msgVal.String()), "raise")
	}
	var data *core.OrderedMap
	for _, k := range m.Keys() {
		if k == "code" || k == "message" {
			continue
		}
		if data == nil {
			data = core.NewOrderedMap()
		}
		v, _ := m.Get(k)
		data.Set(k, v)
	}
	ae := core.MakeBoruError(code, msg, "raise", r.Source, "")
	ae.Data = data
	return nil, ae
}

// errorFieldReturns narrows a literal-key read off an Error carrier to the
// field's known type — the static mirror of getErrorFieldHandler's two
// well-known keys: `code`→Atom∪None (none when the error carries no stable
// code) and `message`→String. A payload key (an arbitrary raise-spec entry)
// or a computed/absent key stays dynamic(Any). Gradual (a caught Error may
// lack the key), discharged by the runtime read.
func errorFieldReturns(args []core.Value, r *core.Registry) []core.Value {
	dyn := []core.Value{core.NewDynamicCarrier(core.TAny)}
	if r == nil {
		return dyn
	}
	if len(args) < 1 || !core.IsConcrete(&args[0]) {
		return dyn
	}
	switch core.GetKey(args[0]) {
	case "code":
		return []core.Value{core.NewDynamicCarrierValue(core.JoinCarriers(core.NewCarrier(core.TAtom), core.NewCarrier(core.TNone)))}
	case "message":
		return []core.Value{core.NewDynamicCarrier(core.TString)}
	}
	return dyn
}

// getErrorFieldHandler reads a field off an Error value: "code" (an
// atom; none when the error carries no stable code), "message" (the
// short description), or any key the raising spec map carried. An
// unknown key yields none, mirroring map reads.
func getErrorFieldHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	key := core.ValToString(args[0])
	ei, err := core.AsError(args[1])
	if err != nil {
		return nil, r.BoruError("get_error", "get: not an error value", "get")
	}
	switch key {
	case "code":
		if ei.Code == "" {
			return []core.Value{core.NewTypeLiteral(core.TNone)}, nil
		}
		return []core.Value{core.NewAtom(ei.Code)}, nil
	case "message":
		return []core.Value{core.NewString(ei.Message)}, nil
	}
	if ei.Data != nil {
		if v, ok := ei.Data.Get(key); ok {
			return []core.Value{v}, nil
		}
	}
	return []core.Value{core.NewTypeLiteral(core.TNone)}, nil
}
