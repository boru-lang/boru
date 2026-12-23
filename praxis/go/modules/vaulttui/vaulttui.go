// Package vaulttui is boru:vault-tui, the VaultTui namespace: the
// interactive vault TUI, the application layer of
// design/VAULT-TUI-PORT.0.md.
//
// The module is written in boru: its body is vault_tui.boru, embedded
// here, and [Module] is the module, built on the language a host lends
// (praxis/go/bodymod). The app itself is all boru.
//
// The app reaches the terminal and the vault through the host's backends
// (tuimod.RegisterHost / vaultmod.RegisterHost, praxis/go/modules/tui and
// praxis/go/modules/vault). Both capability slots ride into the module's
// home by pointer — the slots a host names for a module body to inherit,
// which a file module's body takes too — so a host registers its backends
// before the program imports "boru:vault-tui". With no backends the module
// still loads (it only defines words); the app raises `no_backend` when
// run.
package vaulttui

import (
	_ "embed"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
	pure "github.com/boru-lang/boru/pure/go"
)

//go:embed vault_tui.boru
var source string

// body is the module's body, parsed at the first import. Its rows are a
// coverage source (boru:vault-tui), and its home inherits the slots the
// host names: the terminal and vault backends the app dispatches against.
var body = &bodymod.Module{Name: "vault-tui", Body: source, Cover: true, Inherit: true}

// Module returns boru:vault-tui, its body run on the language h lends. Its
// body imports boru:tui, boru:vault, boru:math-util and boru:string-util,
// which the language must offer; for the app to run, h must name the
// slots of the terminal and vault backends among those a home inherits
// (Host.Inherited: tuimod.CapHost and vaultmod.CapHost).
func Module(h bodymod.Host) pure.NativeModule {
	return pure.NativeModule{
		Name:     body.Name,
		Build:    func(parent *core.Registry) (core.ModuleDesc, error) { return body.Build(h, parent) },
		Docs:     docs(),
		Examples: examples(),
	}
}
