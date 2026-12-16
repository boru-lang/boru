package modules

import (
	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// buildLogic builds the "boru:logic-util" native module (LogicUtil
// namespace). It holds the derived boolean connectives moved out of core:
// nand, nor, iff, xnor, implies. The everyday connectives (and, or, not, xor,
// any, all) stay built-in.
//
//	import "boru:logic-util"
//	true false LogicUtil.nand        # → true
//	true false LogicUtil.implies     # → false
func buildLogic(parent *core.Registry) (core.ModuleDesc, error) {
	return pure.DelegatingModule(parent, "boru:logic-util", "LogicUtil", LogicModuleNatives())
}
