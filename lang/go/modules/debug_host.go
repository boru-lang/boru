package modules

import (
	debugmod "github.com/boru-lang/boru/praxis/go/modules/debug"
	pure "github.com/boru-lang/boru/pure/go"
)

// debugModule is boru:debug (praxis/go/modules/debug) on the language:
// Debug.modules lists the language's native modules (Names), and
// Debug.disasm compiles its body on a registry built for the program that
// calls it (moduleBody), under that program's policy.
func debugModule() pure.NativeModule {
	return debugmod.Module(debugmod.Host{
		ModuleNames: Names,
		NewRegistry: moduleBody,
	})
}
