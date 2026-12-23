// Package core is the boru kernel: values and types, the signatures that
// say how a word takes its arguments, the registry that holds a program's
// words and bindings, and the step loop that runs a program. It depends on
// no other boru module and on one module outside them,
// github.com/cockroachdb/apd/v3, for its decimals.
//
// # Embedding
//
// A host — a command-line tool, a REPL, a service that runs scripts —
// builds a [Registry], registers the words its programs may use, and runs a
// program on it with an [Engine]:
//
//	r, err := core.NewRegistry()
//	// handle err
//	r.RegisterNativeFunc(core.NativeFunc{Name: "greet", Signatures: sigs})
//	if err := r.Err(); err != nil { /* a registration failed */ }
//	r.InitRootContext()
//	r.MarkReady()
//	out, err := core.NewTop(r).Run(program)
//
// A program is a slice of [Value]. The parser module,
// github.com/boru-lang/boru/parser/go, makes one from source text, and a
// host may build one itself. A registry from [NewRegistry] holds no word
// but the host's: the base language, github.com/boru-lang/boru/basic/go,
// adds definitions, functions and control flow, and the whole language,
// github.com/boru-lang/boru/lang/go, everything else. The package example
// is the whole path.
//
// A registry from [NewRegistry] is quiet. The kernel reads nothing from the
// environment; a program's streams are the registry's Output, ErrOutput and
// Input, which discard what is written and read nothing until the host
// passes its own; and the kernel's warnings — a run's tape nearing its
// ceiling — go to the hook a host sets in [Registry].Warn, or nowhere.
// [Registry.Err] reports every registration that failed, and
// [Registry.InitRootContext] may be called again without harm. The IDs a
// program can see come from its registry: [Registry.SeedIDs] makes them the
// same from run to run, and seeding one registry moves no other's.
//
// # Sets of words
//
// A library of words installs itself as named sets ([Registry.Install]),
// each once per registry, so a host may name the sets it wants in any order
// and name one twice; [Registry.Installed] reports which are there. A
// word's signatures are kept in the order they sort in, wherever they came
// from. A registration that needs other sets in place first is a finishing
// step ([Registry.AddFinisher]): it runs when the host marks the registry
// ready ([Registry.MarkReady]), and again after each set installed later,
// with the record of what it has done on that registry — the registry
// keeps it, and a fork of the registry takes a copy — so it does only what
// is new.
//
// # Words and their arguments
//
// A word's [Signature] lists the types of its arguments. A call binds them
// in signature order: from the tokens written after the word, in the order
// written, up to the signature's BarrierPos, and then from the value stack,
// its top first. A [Handler] receives them in that order, so `greet
// "world"` and `"world" greet` both hand greet the string. That is the one
// rule, at every arity; the house style writes arguments after the word,
// except for the operators (`10 sub 3`).
//
// # Go data in and out
//
// [FromNative] lifts a host's Go data to a value, and [ToNative] brings a
// value back as Go data. Their strict twins, [FromNativeStrict] and
// [ToNativeStrict], return an error where the lenient forms put a String in
// place of what has no counterpart.
//
// # Errors
//
// A program's failure is a [*BoruError] with a code — undefined_word,
// signature_error, evaluation_limit and the rest — that errors.As finds.
//
// # Limits
//
// A run is bounded, and meets its bound as an error. [Registry].StepLimit
// caps the steps of each loop a run steps — the run's own and each
// evaluation nested in it, counted apart, so it bounds a scope rather than
// the whole run ([DefaultStepLimit] when unset). [Registry.SetRunStepLimit]
// bounds the whole run: every step of it, in every scope and every fork it
// makes, counted together (none when unset). A run's tape grows a
// bounded number of times ([TapeConfig]). Evaluations nested inside one
// another are counted ([DefaultEvalStackLimit], [DefaultRunDepthLimit]),
// and so is a value's nesting ([MaxValueDepth]). Memory has no bound of its
// own: a host that must bound it runs programs in a process of its own,
// under the system's limit.
//
// # Concurrency
//
// A Registry, and an Engine running on it, is not safe for concurrent use:
// a run writes the registry's bindings, contexts and stacks at every step.
// Two registries share nothing a run writes, so a host runs programs on
// several goroutines with a registry for each; TestOneRegistryPerGoroutine
// holds the kernel to that under the race detector. The words that run work
// on goroutines of their own inside a program give each one a registry of
// its own with [Registry.ForkConcurrent]. A fork shares its maker's
// capability store, which is safe for concurrent use: a word may write a
// slot while the program's forks read the store ([CapabilityRegistry]).
//
// One table is the process's: the global type table, [Builtin], which
// every registry reads without a lock. A host or a library registers its
// own types there ([TypeTable.RegisterType]) while the process starts — in
// a package-level variable or an init function — and once any program has
// run, a registration there is refused.
//
// # Stability
//
// The module is at major version zero. Its exported surface is the
// kernel's own and large, and a release may change it.
package core
