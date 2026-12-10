package native

import pure "github.com/boru-lang/boru/pure/go"

// LogicModuleNatives holds the derived boolean connectives moved out of core
// into the boru:logic-util module (LogicUtil namespace):
//
//	nand     not (a and b)
//	nor      not (a or b)
//	iff      a == b (logical biconditional)
//	xnor     a == b (alias of iff)
//	implies  (not a) or b
//
// The everyday connectives — and, or, not, xor, any, all — are pure/go's
// Boolean set. pure.BooleanConnective builds the first four here;
// impliesHandler lives in natives.go.
var LogicModuleNatives = []NativeFunc{
	pure.BooleanConnective("nand", func(a, b bool) bool { return !(a && b) }),
	pure.BooleanConnective("nor", func(a, b bool) bool { return !(a || b) }),
	pure.BooleanConnective("iff", func(a, b bool) bool { return a == b }),
	pure.BooleanConnective("xnor", func(a, b bool) bool { return a == b }),
	{
		Name: "implies",
		Signatures: []Signature{
			{Args: []*Type{TBoolean, TBoolean}, Impl: Go(impliesHandler), Returns: []*Type{TBoolean}, BarrierPos: -1},
			{Args: []*Type{TAny, TAny}, Impl: Go(impliesHandler), Returns: []*Type{TBoolean}, BarrierPos: -1},
		},
	},
}
