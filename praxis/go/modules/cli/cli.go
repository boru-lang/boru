// Package cli is boru:cli, the Cli namespace: command-line argument
// parsing (design/CLI-PROGRAMS.0.md §8, design/CLI-PROGRAMS.1.md §2–3).
//
// The module is written in boru: its body is cli.boru, embedded here, and
// [Module] is the module, built on the language a host lends
// (praxis/go/bodymod). The flag grammar, the usage renderer and the
// dispatch decision are all boru.
//
// The surface splits along one line — what touches the world:
//
//	Cli.parse / Cli.dispatch / Cli.usage   pure: argv and a spec map in, a
//	                                       decision map out. No IO, ever, so
//	                                       they run under the spec runner with
//	                                       nothing installed, and every arm is
//	                                       reachable from a test.
//	Cli.main                               the imperative shell: prints, exits,
//	                                       and reads the terminal's width and
//	                                       colour support to hand to Cli.usage.
//
// argv is always an explicit PARAMETER rather than an internal `IO.args`
// read: `boru test` cannot inject an argument vector (IO.args is empty
// there), so a parser that read it internally would be untestable by
// construction.
package cli

import (
	_ "embed"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
	pure "github.com/boru-lang/boru/pure/go"
)

//go:embed cli.boru
var source string

// body is the module's body, parsed at the first import. Its rows are a
// coverage source (boru:cli): the boru-line coverage gate of the language
// layer (lang/go/modules, cli_coverage_test.go) is what stands between
// cli.boru and untested code. Cli.main reads the environment (COLUMNS,
// NO_COLOR) and the terminal probe through boru:io, and those are host
// capabilities, not ambient state, so the home inherits the slots the
// host names: without them they would read as uninstalled there while
// the importing program saw the real ones.
var body = &bodymod.Module{Name: "cli", Body: source, Cover: true, Inherit: true}

// Module returns boru:cli, its body run on the language h lends. Its body
// imports boru:io and boru:string-util, which the language must offer.
func Module(h bodymod.Host) pure.NativeModule {
	return pure.NativeModule{
		Name:  body.Name,
		Build: func(parent *core.Registry) (core.ModuleDesc, error) { return body.Build(h, parent) },
		Docs:  docs(),
	}
}
