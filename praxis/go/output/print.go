// Package output holds the words that write to a run's output: print.
//
// print is not pure (design/CLI-BASE-LAYER.0.md §3.3). It writes to a
// stream, the one the host gave the registry (core.Registry's Output). It
// is a set of its own, so a host that takes the computation words alone
// (github.com/boru-lang/boru/pure/go) and wants its scripts to print
// installs this one set. Without it, a script's results come back to the
// host as values. The package imports only the kernel, so a host that
// installs it links no file, network or process code.
//
// # Use
//
//	r, err := core.NewRegistry()
//	if err != nil {
//		return err
//	}
//	if err := pure.Register(r); err != nil {
//		return err
//	}
//	if err := output.InstallPrint(r); err != nil {
//		return err
//	}
//	r.Output = os.Stdout // a registry the host builds writes nowhere until it is given a stream
//	r.InitRootContext()
//	r.MarkReady()
package output

import (
	core "github.com/boru-lang/boru/core/go"
)

// InstallPrint installs print. print takes one value, writes its print
// form (core.FormatForPrintStrict) to the registry's Output followed by a
// newline, and leaves nothing. A value nested past the kernel's depth
// bound is refused, and nothing is written. The set is installed once
// per registry (core's Install), under "praxis/print".
//
// printstr, which writes without the newline, is boru:io's (IO.printstr).
func InstallPrint(r *core.Registry) error {
	return r.Install("praxis/print", func(r *core.Registry) error {
		for _, n := range printNatives {
			r.RegisterNativeFunc(n)
		}
		return nil
	})
}

// printNatives is the print word. The print form of a value is the
// kernel's (core/go/print.go); this file owns the word.
var printNatives = []core.NativeFunc{
	{
		Name: "print",

		Signatures: []core.Signature{{
			Args:    []*core.Type{core.TAny},
			Impl:    core.Go(core.PrintHandler),
			Returns: []*core.Type{}, BarrierPos: -1,
		}},
	},
}
