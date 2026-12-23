package tui

import (
	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/tuikit"
)

// The general terminal utilities of design/legacy/TUI-UTILITIES.0.ignore: pure
// words on the module's no-backend tier, exposing the SAME color model,
// degradation tables, and width tables the framework renders with — to
// plain CLI scripts that never open the terminal. No policy scope, no
// goroutines, no state.

func tuiColorizeHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	st, err := styleFromMap(args[0], "colorize", r)
	if err != nil {
		return nil, err
	}
	text, tErr := args[1].AsConcreteString()
	if tErr != nil {
		return nil, r.BoruError("tui_error", "colorize: expected the text as a String", "colorize")
	}
	profileName := ""
	if len(args) > 2 {
		opts, oErr := core.RequireConcreteMap(args[2], "colorize")
		if oErr != nil {
			return nil, r.BoruError("tui_error", "colorize: options must be a Map", "colorize")
		}
		if profileName, oErr = tuiOptString(opts, "profile"); oErr != nil {
			return nil, r.BoruError("tui_error", "colorize: "+oErr.Error(), "colorize")
		}
	}
	profile, ok := tuikit.ParseProfile(profileName)
	if !ok {
		return nil, r.BoruError("tui_error", `colorize: profile: must be "truecolor", "256", "16" or "none"`, "colorize")
	}
	seq := tuikit.SGR(st, profile)
	if seq == "" {
		// the attribute-less style is the identity: no stray escapes
		return []core.Value{core.NewString(text)}, nil
	}
	return []core.Value{core.NewString(seq + text + tuikit.SGRReset)}, nil
}

func tuiStripAnsiHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	s, err := args[0].AsConcreteString()
	if err != nil {
		return nil, r.BoruError("tui_error", "strip-ansi: expected a String", "strip-ansi")
	}
	return []core.Value{core.NewString(tuikit.StripANSI(s))}, nil
}

func tuiTextWidthHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	s, err := args[0].AsConcreteString()
	if err != nil {
		return nil, r.BoruError("tui_error", "text-width: expected a String", "text-width")
	}
	// DISPLAY width: escapes occupy no cells, so strip before counting
	return []core.Value{core.NewInteger(int64(tuikit.StringWidth(tuikit.StripANSI(s))))}, nil
}

// tuiUtilNatives lists the standalone terminal utilities.
func tuiUtilNatives() []core.NativeFunc {
	T := func(ts ...*core.Type) []*core.Type { return ts }
	return []core.NativeFunc{
		{Name: "colorize", Signatures: []core.Signature{
			{Args: T(core.TMap, core.TString, core.TMap), Impl: core.Go(tuiColorizeHandler),
				Returns: T(core.TString), BarrierPos: -1},
			{Args: T(core.TMap, core.TString), Impl: core.Go(tuiColorizeHandler),
				Returns: T(core.TString), BarrierPos: -1},
		}},
		{Name: "strip-ansi", Signatures: []core.Signature{
			{Args: T(core.TString), Impl: core.Go(tuiStripAnsiHandler),
				Returns: T(core.TString), BarrierPos: -1},
		}},
		{Name: "text-width", Signatures: []core.Signature{
			{Args: T(core.TString), Impl: core.Go(tuiTextWidthHandler),
				Returns: T(core.TInteger), BarrierPos: -1},
		}},
	}
}
