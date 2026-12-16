package modules

import (
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// LogicModuleNatives returns the derived boolean connectives moved out of core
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
// impliesHandler is below.
func LogicModuleNatives() []core.NativeFunc {
	return []core.NativeFunc{
		pure.BooleanConnective("nand", func(a, b bool) bool { return !(a && b) }),
		pure.BooleanConnective("nor", func(a, b bool) bool { return !(a || b) }),
		pure.BooleanConnective("iff", func(a, b bool) bool { return a == b }),
		pure.BooleanConnective("xnor", func(a, b bool) bool { return a == b }),
		{
			Name: "implies",
			Signatures: []core.Signature{
				{Args: []*core.Type{core.TBoolean, core.TBoolean}, Impl: core.Go(impliesHandler), Returns: []*core.Type{core.TBoolean}, BarrierPos: -1},
				{Args: []*core.Type{core.TAny, core.TAny}, Impl: core.Go(impliesHandler), Returns: []*core.Type{core.TBoolean}, BarrierPos: -1},
			},
		},
	}
}

// impliesHandler implements the "implies" boolean operator. Args[1] is
// the antecedent (left), args[0] is the consequent (right): !left||right.
func impliesHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
	left := core.CoerceBoolean(args[1])
	right := core.CoerceBoolean(args[0])
	return []core.Value{core.NewBoolean(!left || right)}, nil
}
