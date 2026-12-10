package pure

import core "github.com/boru-lang/boru/core/go"

// Register installs every set this package holds on the given registry,
// each once (core's Install), so a registry that has some of them already
// keeps each signature once. It returns the first registration failure, or
// nil: RegisterNativeFunc appends a failure to the registry's error list
// rather than raising it, so Register folds that list in.
//
// lang does not call this: it installs these sets among its own. Register
// is for a host that wants the computation words without the whole
// language.
func Register(r *core.Registry) error {
	for _, install := range []func(*core.Registry) error{
		InstallBoolean, InstallComparison,
	} {
		if err := install(r); err != nil {
			return err
		}
	}
	return r.Err()
}

// The sets. Each function installs its set once per registry, under the
// name it passes to core's Install, and a host may install any of them
// alone: a set needs no other set to register.

// InstallBoolean installs the Boolean words: not, and, or, otherwise, xor,
// any and all.
func InstallBoolean(r *core.Registry) error {
	return installNatives(r, "pure/boolean", booleanNatives)
}

// InstallComparison installs the comparison words: lt, gt, lte, gte, cmp,
// tcmp, eq, neq, deq and between.
func InstallComparison(r *core.Registry) error {
	return installNatives(r, "pure/comparison", comparisonNatives)
}

// installNatives installs the words natives as the set called name, once.
func installNatives(r *core.Registry, name string, natives []core.NativeFunc) error {
	return r.Install(name, func(r *core.Registry) error {
		for _, n := range natives {
			r.RegisterNativeFunc(n)
		}
		return nil
	})
}
