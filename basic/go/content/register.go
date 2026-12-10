package content

import (
	basic "github.com/boru-lang/boru/basic/go"
)

// Install installs the content types that live in a registry: the Resource
// and Entity definitions, and the Micron family's Ideal, which `make`
// builds an Emailon, a Urlon or another Micron kind through. The set is
// installed once per registry (core's Install), under "basic/content", and
// needs none of basic's word sets to register.
//
// The types themselves join the process's type table when this package is
// linked, as the kernel's builtins do; Install adds what a registry holds of
// them. A failure to register one is recorded then, in basic's accumulator
// (basic.TypeInitError), and Install returns it before installing
// anything, as basic's Register does: the table these types close over is
// already wrong.
func Install(r *Registry) error {
	if err := basic.TypeInitError(); err != nil {
		return err
	}
	return r.Install("basic/content", func(r *Registry) error {
		InstallResourceTypes(r)
		InstallMicronIdeals(r)
		return nil
	})
}
