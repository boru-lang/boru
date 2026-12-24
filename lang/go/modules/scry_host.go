package modules

import (
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// scryModule is boru:scry (pure/go/modules) on the language: its
// `modules` word lists the language's native modules (Names).
func scryModule() pure.NativeModule {
	return puremods.ScryWith(Names)
}
