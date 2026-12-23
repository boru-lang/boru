package modules

import (
	"github.com/boru-lang/boru/lang/go/native"
	debugmod "github.com/boru-lang/boru/praxis/go/modules/debug"
	pure "github.com/boru-lang/boru/pure/go"
)

// debugModule is boru:debug (praxis/go/modules/debug) on the language:
// Debug.modules lists the language's native modules (moduleNames), and
// Debug.disasm compiles its body on a default registry
// (newDefaultRegistry, read at each call so a test's seam reaches it).
func debugModule() pure.NativeModule {
	return debugmod.Module(debugmod.Host{
		ModuleNames: moduleNames,
		NewRegistry: func() (*native.Registry, error) { return newDefaultRegistry() },
	})
}
