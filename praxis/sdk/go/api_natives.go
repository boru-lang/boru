package sdk

import (
	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
)

// APINatives returns the API words a host adds to boru:net after fetch
// (NetWords): prepare builds a request from an API descriptor without
// sending it, and direct builds and sends it. They are this package's, not
// the module's (praxis/go/modules/net), because their handlers reach the
// SDKs (getSDK, sdk_helper.go), which the module does not link.
//
// At dispatch the module's wrapper runs the inner word's handler on the
// registry of the program that called it, not on the module's home — so
// prepare and direct reach that registry's SDKs, exactly as the former
// core words did.
//
// Both carry the shared API-descriptor pattern on arg 0 (the inner
// native's signature drives dot-access dispatch, so the pattern is
// preserved even though the wrapper FnSig does not copy it).
func APINatives() []core.NativeFunc {
	return []core.NativeFunc{
		{
			Name: "prepare",
			Signatures: []core.Signature{
				// The SDK's prepared fetch definition (anyToValue): Any.
				{Args: []*core.Type{core.TMap}, Impl: core.Go(prepareAPIHandler), Patterns: map[int]core.Value{0: apiPatternValue()}, Returns: []*core.Type{core.TAny}, ReturnsFn: apiDescriptorMirror("prepare"), BarrierPos: -1},
			},
		},
		{
			Name: "direct",
			Signatures: []core.Signature{
				// The SDK's raw response (anyToValue): Any.
				{Args: []*core.Type{core.TMap}, Impl: core.Go(directAPIHandler), Patterns: map[int]core.Value{0: apiPatternValue()}, Returns: []*core.Type{core.TAny}, ReturnsFn: apiDescriptorMirror("direct"), BarrierPos: -1},
			},
		},
	}
}

// apiDescriptorMirror is the check-mode guaranteed-error mirror for the
// API words (prepare / direct): it runs ValidateAPIDescriptor — getSDK's
// own pure prefix, sharing its lines so the message cannot drift — so a
// descriptor that provably fails validation (a missing "spec", a
// non-String spec or entity) is reported at check time with the
// byte-identical detail. Everything getSDK does AFTER that prefix reads
// host state (the SDK cache, the manager) and never runs during
// analysis.
//
// Gated on DeepConcreteOptions: a descriptor whose spec is computed
// (`{kind:"api" spec:(join …)}`) is a concrete Map with a carrier field,
// and reading that field as a missing/malformed spec would flag a
// correct program. The residual is the declared Any either way.
func apiDescriptorMirror(word string) core.ReturnsFunc {
	return check.MirrorReturns(word, check.DeepConcreteOptions,
		func(args []core.Value, _ *core.Registry) error {
			m, err := core.RequireConcreteMap(args[0], word)
			if err != nil {
				return nil // not a readable map: dispatch owns the compile failure
			}
			_, _, vErr := ValidateAPIDescriptor(m, word)
			return vErr
		},
		check.ReturnsStatic(core.TAny))
}
