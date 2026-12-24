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
// language. It leaves out the macro words, which a host installs on its own
// (InstallMacro).
func Register(r *core.Registry) error {
	for _, install := range []func(*core.Registry) error{
		InstallAccessor, InstallArithmetic, InstallArray, InstallBoolean,
		InstallBytes, InstallComparison, InstallError, InstallFlex,
		InstallInspect, InstallList, InstallMake, InstallMap, InstallModule,
		InstallQuote, InstallSort, InstallStorage, InstallTypes,
		InstallUnify, InstallUnpack, InstallValof, InstallWalk, InstallXml,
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

// InstallAccessor installs the strict and presence readers beside get:
// getr, which raises not_found where get reads none (a missing key or
// field, an index out of range, a None parent), and dotr, its twin for a
// bare-word key, which the `!.` sugar lowers to; and has, which answers
// whether a key, an index or a field is bound and never raises. They read
// every receiver get does but a Micron (see InstallStorage).
func InstallAccessor(r *core.Registry) error {
	return installNatives(r, "pure/accessor", accessorNatives)
}

// InstallArithmetic installs the arithmetic words: add, sub, mul, div,
// mod and pow over numbers (the numeric tower: Integer, BigInteger,
// BigDecimal and Float), add's string concatenation, and with-decimal. Its
// finishing step gives the six words their within-type defaults once the
// registry is marked ready — String, Atom, Boolean and Bytes pairs, and the
// field-wise default for two Microns of one kind (scalar_ops.go) — after
// every set, so a more specific overload another set brings dispatches
// first.
func InstallArithmetic(r *core.Registry) error {
	return r.Install("pure/arithmetic", func(r *core.Registry) error {
		if bytesTypeErr != nil {
			return bytesTypeErr
		}
		for _, n := range mathNatives {
			r.RegisterNativeFunc(n)
		}
		r.AddFinisher("pure/scalar-op-defaults", finishScalarOpDefaults)
		return nil
	})
}

// InstallArray installs the array words: iota and range (lists of
// integers); take, shed and reverse (a list's first n elements, the rest,
// and its elements in reverse order); and the words that run a code body
// over a list — each (a body mapped over its elements), for-each (a body
// run on each for its effects), fold and scan (the elements reduced with an
// accumulator, and every accumulator along the way), outer (a body applied
// to every pair drawn from two lists) and inner (the generalised inner
// product). each, for-each, fold and scan take a Map too, and keep its
// shape (map_iter.go). The specialised array words — shape, reshape,
// where, grade and the rest — are not here: ArrayModuleNatives makes them,
// for boru:array-util's own registry (package modules).
func InstallArray(r *core.Registry) error {
	return installNatives(r, "pure/array", arrayNatives())
}

// InstallBytes installs the bytes words: convert between Bytes and String
// (UTF-8), between Bytes and a List of byte values, and from Bytes to a
// compact copy; slice and add over Bytes; and the binary frames — the
// types Binary and BinarySpec, the constructor `refine BinarySpec [layout]`
// reaches, convert Bytes over a frame, unpack and unpack-prefix. A frame
// type is built with the language's `refine` and its instances with
// `make`, which this set does not bring (bytes_words.go).
func InstallBytes(r *core.Registry) error {
	return r.Install("pure/bytes", func(r *core.Registry) error {
		if bytesTypeErr != nil {
			return bytesTypeErr
		}
		if err := defineBinaryTypes(r); err != nil {
			return err
		}
		for _, n := range bytesNatives {
			r.RegisterNativeFunc(n)
		}
		return nil
	})
}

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

// InstallError installs raise — a program's own error, from a message, a
// code and a message, or a spec map whose other keys ride along on it — and
// get and dot over an Error value: its code, its message and those keys.
func InstallError(r *core.Registry) error {
	return installNatives(r, "pure/error", errorNatives)
}

// InstallFlex installs the flex-node words: flex (a deep mutable copy of a
// node: a Map becomes a FlexMap, a List a FlexList, an Xml a FlexXml),
// node (the inverse, a deep immutable copy), and append (one element, or a
// List's elements, added in place to a FlexList, a WeakFlexList, a FlexXml
// or a WeakFlexXml, which it answers so calls chain). A write into a
// container with an element tag adopts the tag (writes.go).
func InstallFlex(r *core.Registry) error {
	return installNatives(r, "pure/flex", flexNatives)
}

// InstallInspect installs inspect and canon. inspect describes a word, a
// value or a type as a map — a word's kind and signatures, a type's kind
// and its fields, alternatives, child or bounds — the machine-readable
// counterpart of describe. canon writes a value as the boru source that
// reads back as it (core.CanonValueStrict).
func InstallInspect(r *core.Registry) error {
	return installNatives(r, "pure/inspect", inspectNatives)
}

// InstallList installs the list words: slice (a run of a List's elements
// or a String's characters), stack (the top values of the stack, as a
// List), size (a value's natural size: a container's count, a String's
// characters), flatten (the Lists in a List spliced into it, to a depth),
// filter (the elements a type, a Function or a quotation body keeps), join
// (the texts of a List's elements, with a separator between), and push,
// pop, unshift and shift (a List or a FlexList grown or cut at its end or
// its start).
func InstallList(r *core.Registry) error {
	return installNatives(r, "pure/list", listNatives)
}

// InstallMacro installs the macro words, the set Register leaves out: a
// host that installs it lets a program write code. macro builds a macro, a
// function the expander runs on its operands as they were written,
// splicing what it answers where it was called; unquote and splice are its
// template's escapes, and are refused outside one; macroexpand answers an
// expansion without running it; gensym mints an atom no program's name
// collides with. mini, parse and emit expand to a call of a mini-language,
// a parser or an emitter: a kind a module exports into the MiniLang,
// ParseLang or EmitLang namespace a program imports, or a fn value of the
// kind's shape. The module that exports a mini-language kind may give mini
// a compile hook for it on the importing registry
// (core.Registry.SetMiniCompileHook). It binds the literal form of a
// mini-language, `+re/[0-9]+/` (SugarMini), to mini. A host that does not
// call InstallMacro links none of the set's code.
func InstallMacro(r *core.Registry) error {
	return r.Install("pure/macro", func(r *core.Registry) error {
		registerNatives(r, macroNatives())
		r.BindSugarWord(core.SugarMini, "mini")
		return nil
	})
}

// InstallMake installs make: a typed value built from data — a scalar of
// a type, through the kind that claims the type (a Micron kind's, which the
// content layer brings); an instance of a class or a Resource; a record or
// a table; and a FlexMap or FlexList copied from a node, or a Map or List
// back — with an options map where the target takes one.
func InstallMake(r *core.Registry) error {
	return installNatives(r, "pure/make", makeNatives)
}

// InstallMap installs the map projections: keys and vals, a Map's keys
// and its values as lists, in insertion order. The map forms of each,
// for-each, fold and scan are the array set's.
func InstallMap(r *core.Registry) error {
	return installNatives(r, "pure/map", mapNatives)
}

// InstallModule installs the module words: module, which runs a body of
// code as a module, on a registry of its own, and answers the module;
// export, which in a module body publishes a namespace of the body's names,
// and outside one does nothing, so a file runs alone too; and import,
// which binds a module's namespaces in the importer — a module value's, an
// inline body's, a native module's (`import "boru:…"`, through the
// resolver the host installs, core.ModuleRegistry.Resolver) or a file's.
// Finding and reading a file is an effect, so the host brings it: the
// loader core.ModuleRegistry.Loader. A module body runs on the registry
// core.ModuleRegistry.NewBody builds, which the host gives the words a body
// may use and what of the importer's it may reach, such as its output; on
// a registry without one, module refuses a body
// (module_error), and import refuses a file without a loader
// (import_error).
func InstallModule(r *core.Registry) error {
	return installNatives(r, "pure/module", moduleNatives())
}

// InstallQuote installs the quote words: quote and codequote, which hold a
// value back from evaluation (a word as an Atom, a list as data, and for
// codequote a paren as code); referent, which answers what an Atom's name
// refers to (what quote recorded, or else what the name is bound to now);
// reach, which builds a lens over a receiver from a list of keys; and word,
// which binds a value that splices where it is referenced.
func InstallQuote(r *core.Registry) error {
	return installNatives(r, "pure/quote", quoteNatives)
}

// InstallSort installs sort: a List or a Map put in ascending order (a Map
// by its values), by the kernel's order, and by print where the kernel has
// none for a pair.
func InstallSort(r *core.Registry) error {
	return installNatives(r, "pure/sort", []core.NativeFunc{sortNative})
}

// InstallStorage installs the storage words: get, which reads a key, an
// index or a field and answers none where it is absent, and dot, its twin
// for a bare-word key, which the `.` sugar lowers to; set, which writes one
// — into a copy of a Map or a List, in place into a flex node, a Store
// (copy on write) or a class instance — and del, which removes one where
// set writes it; and context, the Store of the innermost active context.
// They read and write a Map, List or record (a module namespace among
// them), a class instance or a Resource, a Store, an Xml element, a Module
// descriptor and None; a write into a container with an element tag must
// conform to it (writes.go). A Micron's rows are not here: its properties
// are its content kind's, and lang adds them.
func InstallStorage(r *core.Registry) error {
	return installNatives(r, "pure/storage", storageNatives)
}

// InstallTypes installs the type words: refine (a subtype of a type, or a
// type an Ideal builds: a record from a list of field pairs, a table from a
// record type, a subclass from a class), class, enum and surface, which
// build types; typeof, is and as (a value's type, a membership test, an
// ascription); exposes (a type's declared conformance to a surface); tor,
// tand, tnot, tany and tall (the type algebra), teq and tis; guard, base and
// pathof; convert (a scalar to another scalar type); istype (whether a value
// is a type, or holds one); and behave, which
// gives a type the program defines a capability of its own (compare, canon,
// nodify, unify, truthy, deq, eq, size or make). It also gives the kernel's
// Object, Record and Table Ideals the type-level constructors refine
// reaches.
func InstallTypes(r *core.Registry) error {
	return r.Install("pure/types", func(r *core.Registry) error {
		for _, n := range typeNatives {
			r.RegisterNativeFunc(n)
		}
		r.RegisterNativeFunc(behaveNative)
		installIdeals(r)
		return nil
	})
}

// InstallUnify installs unify: the kernel's structural unification of two
// values, answered as the unified value and true, or as the failure marker
// and false.
func InstallUnify(r *core.Registry) error {
	return installNatives(r, "pure/unify", unifyNatives)
}

// InstallUnpack installs the structural unpack: entries of a Map or a
// record bound as words in the current scope — the ones named, every one
// (`all`), or each under a name of its own — and the words a module exports
// bound without their namespace, through the module resolver a host
// installs on the registry. The binary frames' unpack is the bytes set's.
func InstallUnpack(r *core.Registry) error {
	return installNatives(r, "pure/unpack", unpackNatives)
}

// InstallValof installs the words of function values: valof (a name's
// bound value, never a call), apply (a function value called on the stack,
// or a lens read off its receiver), rebind (a lens given a receiver), and
// usurp, stack-args, forward-args and force-arity (a function wrapped to
// dispatch with its arguments reversed, from the stack, forward, or with a
// given count of them). It binds the sugars that lower to those four:
// `/u` to usurp, `/s` to stack-args, `/f` to forward-args and `/N` to
// force-arity.
func InstallValof(r *core.Registry) error {
	return r.Install("pure/valof", func(r *core.Registry) error {
		registerNatives(r, valofNatives)
		r.BindSugarWord(core.SugarUsurp, "usurp")
		r.BindSugarWord(core.SugarStackArgs, "stack-args")
		r.BindSugarWord(core.SugarForwardArgs, "forward-args")
		r.BindSugarWord(core.SugarForceArity, "force-arity")
		return nil
	})
}

// InstallWalk installs walk: a visit of every node of a value — the
// containers and the leaves, the fields of every Ideal value among them —
// depth first or breadth first, with a hook run on the way down and,
// optionally, one on the way back up. It answers its input unchanged.
func InstallWalk(r *core.Registry) error {
	return installNatives(r, "pure/walk", walkNatives)
}

// InstallXml installs the XML accessor words: xml-elem (an element's
// child elements, its text nodes left out), xml-text (the text of the whole
// subtree, concatenated) and xml-attr (an attribute's value, or none). Each
// takes an Xml or a FlexXml.
func InstallXml(r *core.Registry) error {
	return installNatives(r, "pure/xml", xmlNatives)
}

// installNatives installs the words natives as the set called name, once.
func installNatives(r *core.Registry, name string, natives []core.NativeFunc) error {
	return r.Install(name, func(r *core.Registry) error {
		registerNatives(r, natives)
		return nil
	})
}

// registerNatives registers each of the given native words.
func registerNatives(r *core.Registry, natives []core.NativeFunc) {
	for _, n := range natives {
		r.RegisterNativeFunc(n)
	}
}
