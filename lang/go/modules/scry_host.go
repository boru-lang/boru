package modules

import (
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// moduleNamesFn is Names, set in init. Scry.modules and Debug.modules list
// the language's native modules, and both modules are among them
// (layerModules, modules), so naming Names where they are built would
// make those tables' initialisers depend on themselves; an init func is
// outside the variables' initialisation order.
var moduleNamesFn func() []string

func init() { moduleNamesFn = Names }

// moduleNames answers the language's native modules, by name (Names,
// through moduleNamesFn): the list Scry.modules and Debug.modules give.
func moduleNames() []string { return moduleNamesFn() }

// scryModule is boru:scry (pure/go/modules) on the language: its
// `modules` word lists the language's native modules (moduleNames).
func scryModule() pure.NativeModule {
	return puremods.ScryWith(moduleNames)
}
