package basic

// Register installs the base language's words on the given registry:
// every set below, in the order lang's Register installs the same sets.
// Each is installed once (core's Install), so a registry that has some of
// them already keeps each signature once.
//
// The content types — the time family, the structured scalars (e-mail
// addresses, URLs and the rest of the Micron family), and Resource and
// Entity — are a package and a set of their own, basic/go/content,
// which a host installs beside these with content.Install. Register does
// not install them, so a host that takes only the words links no network
// code: the structured scalars' validators use net, net/mail and net/url,
// and those make a binary built with cgo dynamically linked.
//
// lang does not call this: it installs these sets among its own, in its
// own order. Register is for a host that wants the fundamental words
// without the whole language — calc/go builds on the kernel alone the same
// way, one layer down.
//
// def's keyword forms (`def f fn […]`) are a finishing step: they are made
// when the host marks the registry ready, from the constructors installed
// by then. It returns the first registration failure, or nil. Both channels a
// failure can arrive on are folded in, because a host on the kernel has
// no DefaultRegistryWithPolicy above it to check them: the init-time
// type-registration accumulator (typeinit.go) and the registry's own
// error list, which RegisterNativeFunc appends to rather than raising.
func Register(r *Registry) error {
	// An init-time external-type failure means the type table these words
	// close over is already wrong, so decline before installing anything —
	// the early return lang's DefaultRegistryWithPolicy makes for its
	// own layer.
	if err := TypeInitError(); err != nil {
		return err
	}
	for _, install := range []func(*Registry) error{
		InstallStack, InstallDefinitions, InstallGenerics, InstallControl,
	} {
		if err := install(r); err != nil {
			return err
		}
	}
	return r.Err()
}

// The base language's sets of words. Each function installs its set once
// per registry, under the name it passes to core's Install, and a host may
// install any of them alone: a set needs none of the others to register.

// InstallStack installs the stack words: dup, swap, drop, over, rot, nip,
// tuck, dup2, swap2, drop2, over2, depth, pick and roll.
func InstallStack(r *Registry) error {
	return installNatives(r, "basic/stack", StackNatives)
}

// InstallDefinitions installs the definition words — def, undef, var, fn,
// afn, fnsig, fnpred, args and const — and the finishing step that gives
// def its keyword forms (`def f fn […]`, `def Name class {…}`): when the
// registry is marked ready, def mirrors the signatures of each constructor
// installed by then. It binds the `=>` sugar (SugarLambda) to afn, the
// word it lowers to.
func InstallDefinitions(r *Registry) error {
	return r.Install("basic/definitions", func(r *Registry) error {
		registerNatives(r, DefinitionNatives)
		r.RegisterNativeFunc(ConstNative)
		r.BindSugarWord(SugarLambda, "afn")
		r.AddFinisher("basic/def-keyword-forms", finishDefKeywordForms)
		return nil
	})
}

// InstallGenerics installs the type-generics words: gen, extends, default
// and of. It binds the sugar roles they lower: a generic head written
// `Name<T>` to gen (SugarGenHead), a use site `Name<Integer>` and a bounded
// type `X/t` to of (SugarGenApply), and a type parameter's default `T =
// Integer` to default (SugarGenDefault).
func InstallGenerics(r *Registry) error {
	return r.Install("basic/generics", func(r *Registry) error {
		registerNatives(r, GenNatives)
		r.BindSugarWord(SugarGenHead, "gen")
		r.BindSugarWord(SugarGenApply, "of")
		r.BindSugarWord(SugarGenDefault, "default")
		return nil
	})
}

// InstallControl installs the control words: do, if, case, for, while,
// break, continue and error.
func InstallControl(r *Registry) error {
	return installNatives(r, "basic/control", ControlNatives)
}

// installNatives installs, once, the set called name made of the given
// native words.
func installNatives(r *Registry, name string, natives []NativeFunc) error {
	return r.Install(name, func(r *Registry) error {
		registerNatives(r, natives)
		return nil
	})
}

// registerNatives registers each of the given native words.
func registerNatives(r *Registry, natives []NativeFunc) {
	for _, n := range natives {
		r.RegisterNativeFunc(n)
	}
}
