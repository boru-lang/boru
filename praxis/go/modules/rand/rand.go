// Package rand is boru:rand, random values for a program: Rand.int,
// Rand.bool, Rand.float, Rand.string and Rand.one-of draw them,
// Rand.list-of and Rand.map-from run a generator body to build a list or
// a map, and Rand.with-seed makes a generator of a program's own, whose
// sequence its seed fixes.
//
// It is praxis's, not pure's (design/CLI-BASE-LAYER.0.md §3.3): each
// import's generator is seeded from a clock, so two runs draw different
// values. Which clock is its host's to say. [Module] seeds it from the
// wall clock; [ModuleWith] takes the seed from a function the host gives
// it, which the language answers with the run's clock — a clock a host or
// a test can fix (praxis.SetHostClock), so that a run under it draws the
// same values every time. A generator Rand.with-seed makes draws the same
// sequence for one seed on every run and every host.
//
// A host offers the module with a resolver:
//
//	r.Modules.Resolver = pure.NativeResolver(rand.Module())
//
// after which `import "boru:rand"` binds Rand. The package imports the
// kernel and pure, and nothing of praxis's root, so a host of the lower
// tiers can offer it without linking the capability implementations or
// the network (design/CLI-BASE-LAYER.0.md §3.4; test/go/tiergate holds it
// there). A registry builds the module at its first import, with a
// generator of its own over a home registry of its own (pure.ModuleHome),
// and a later import there binds the same generator; a generator body
// that Rand.list-of or Rand.map-from runs runs on the importing program's
// registry.
package rand

import (
	"fmt"
	mathrand "math/rand"
	"sync"
	"time"

	core "github.com/boru-lang/boru/core/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// owner is the module's reference: its home's mint owner.
const owner = "boru:rand"

// Module returns boru:rand, the generator each registry's import builds
// seeded from the wall clock.
func Module() pure.NativeModule { return ModuleWith(nil) }

// ModuleWith returns boru:rand, the generator each registry's import
// builds seeded with what seed answers for that registry. A nil seed is
// the wall clock's, as Module's. The language passes the run's clock
// (lang/go/modules), so a fixed clock fixes the values an unseeded program
// draws.
func ModuleWith(seed func(parent *core.Registry) int64) pure.NativeModule {
	if seed == nil {
		seed = wallClockSeed
	}
	return pure.NativeModule{
		Name: "rand",
		Build: func(parent *core.Registry) (core.ModuleDesc, error) {
			return build(parent, seed(parent))
		},
		Docs:     docs(),
		Examples: examples(),
	}
}

// wallClockSeed is Module's seed: the wall clock's time, in nanoseconds.
func wallClockSeed(*core.Registry) int64 { return time.Now().UnixNano() }

// Instance returns the methods of a generator of its own, seeded with
// seed: the map `Rand.with-seed seed` answers, with int, bool, float,
// string, one-of, list-of and map-from. Two instances of one seed draw the
// same sequence. It is for a host that hands a program a seeded generator,
// as boru:test's check-prop binds `r` to one per run.
func Instance(seed int64) (*core.OrderedMap, error) {
	_, methods, err := homeAndMethods(newGenerator(seed))
	return methods, err
}

// Natives returns the module's words bound to a generator of their own,
// seeded with seed, under the names its methods dispatch to: rand-int,
// rand-bool, rand-float, rand-string, rand-list-of, rand-map-from and
// rand-one-of. A host registers them on a registry of its own to run a
// program that calls the words by those names, as boru:test's shrinker
// replays the stack form a generator body recorded.
func Natives(seed int64) []core.NativeFunc { return natives(newGenerator(seed)) }

// newHome makes a home for the module's words: pure.ModuleHome, a seam
// (design/TEST-SEAMS.10.md) so that a test can fail it — a home of these
// words, whose names are fixed and valid, fails only where
// core.NewRegistry does.
var newHome = pure.ModuleHome

// generator is one stream of random values. Successive draws from one
// generator share its stream; two generators (an import's and a
// `Rand.with-seed N` instance, or two imports') are independent.
type generator struct {
	mu  sync.Mutex
	rng *mathrand.Rand
}

// newGenerator makes a generator seeded with seed.
func newGenerator(seed int64) *generator {
	return &generator{rng: mathrand.New(mathrand.NewSource(seed))}
}

// build makes boru:rand for parent, its generator seeded with seed. The
// Rand namespace holds the generator's methods and `with-seed`, which
// makes a fresh generator of its own on each call — no global state is
// touched.
//
//	import "boru:rand"
//	Rand.int 0 100              # random, [0, 100)
//	def r (Rand.with-seed 42)   # a generator of its own, seeded 42
//	r.int 0 100                 # the same at seed 42 on every run
func build(parent *core.Registry, seed int64) (core.ModuleDesc, error) {
	home, exports, err := homeAndMethods(newGenerator(seed), withSeedNative())
	if err != nil {
		return core.ModuleDesc{}, err
	}
	exports.Set("with-seed", pure.Wrap("rand-with-seed", home, pure.WrapSig{
		Params:  params(core.TInteger),
		Returns: []*core.Type{core.TMap},
	}))
	return pure.NativeDesc(parent, "Rand", home, exports), nil
}

// withSeedNative is `Rand.with-seed N`: a fresh generator seeded with N,
// as a Map of its methods (Instance).
func withSeedNative() core.NativeFunc {
	return core.NativeFunc{
		Name: "rand-with-seed",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TInteger},
			Returns:    []*core.Type{core.TMap},
			BarrierPos: -1,
			// Check-mode shape: a Rand instance's METHOD TABLE is static (the
			// same wrapper FnDefs for every seed -- only the captured RNG state
			// differs). Surface a concrete Map of those wrappers so a downstream
			// `r get list-of` resolves the closure-bearing wrapper and dispatches
			// the SAME closure-word path as the `Rand.list-of` module-export form
			// (getNodeReturns -> isClosureBearingWrapper). The wrappers ride a
			// throwaway shape-only home; the only handler the compiler can reach
			// through them (rand-list-of) is a closure DRIVER that does not
			// itself draw from the RNG, so the resolved shape is seed-agnostic
			// and the runtime answer is unchanged. RNG-bound methods
			// (int/bool/...) stay dynamic at the field read, so no seed-specific
			// draw is baked.
			ReturnsFn: withSeedReturns,
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
				seed, err := args[0].AsConcreteInteger()
				if err != nil {
					return nil, err
				}
				instance, err := Instance(seed)
				if err != nil {
					return nil, err
				}
				return []core.Value{core.NewMap(instance)}, nil
			}),
		}},
	}
}

// withSeedReturns is the check-mode shape for `Rand.with-seed N`. The
// handler does not run during static analysis, so the result would
// otherwise be a shapeless Map carrier and a downstream `r get list-of`
// could not resolve the closure-bearing wrapper. This returns a CONCRETE
// Map of the instance's method wrappers (built from a fixed shape-only
// generator) so the field read resolves the wrapper and the dispatch
// records the closure-word path -- identical to the `Rand.list-of`
// module-export form. The generator here is used ONLY for its method
// SHAPE; the sole compiler-reachable wrapper (list-of) is an
// RNG-independent closure driver, so no seed-specific RNG behaviour is
// baked.
func withSeedReturns(_ []core.Value, _ *core.Registry) []core.Value {
	instance, err := Instance(0)
	if err != nil {
		// Fall back to the bare Map carrier on the (registration-time
		// impossible) build error; the row simply declines as before.
		return []core.Value{core.NewCarrier(core.TMap)}
	}
	// A MODEL, not the run's instance: its generator is seeded 0, so no const
	// gate may bake its methods in place of the run's (NUR331).
	core.MarkShapeModel(instance)
	return []core.Value{core.NewMap(instance)}
}

// listOfReturns is `Rand.list-of`'s check-mode model: the generator body
// runs in the pass's registry as each's body does (pure.AnalyseMultiRunBody
// — no inputs, the body's defs kept), so a name the body binds is the
// body's binding after the call (NUR330). The result stays the declared
// List.
func listOfReturns(args []core.Value, r *core.Registry) []core.Value {
	pure.AnalyseMultiRunBody(r, args[0])
	return []core.Value{core.NewCarrier(core.TList)}
}

// mapFromReturns is `Rand.map-from`'s check-mode model: each value's
// generator body runs in the pass's registry, in key order, as the handler
// runs it (InvokeBody on the shared registry, no def cleanup) — so a name a
// body binds is that body's binding for the next body and after the call
// (NUR330: `def k 5 Rand.map-from {b:[def k 1 k]} k` is [{b:1} 1] on the
// interpreter, where the compiled program read the k it had recorded before
// the call, 5).
//
// The compiled program runs these bodies as run-time token bodies it never
// joins into its model, so a binding one makes has no placement in the
// compiled stream: the run notes it as a bind transition under the
// multi-run guard, and the twin regime declines the program ("a bind
// transition has no stream placement") — a sound, loud refusal in place of
// the stale read. A body that binds nothing leaves the model as it was and
// the call compiles as before. The run's DIAGNOSTICS are dropped: the pass
// did not analyse these bodies before, and one that raises (an undefined
// word) still raises at run time from the hosted body, as the interpreter's
// does. A value that is no code body is left to the handler's own error.
// The result stays the declared Map. A schema the pass holds as a carrier
// (a Map param) has no bodies to run here; its bodies stay the handler's
// alone (NUR330's recorded residual).
func mapFromReturns(args []core.Value, r *core.Registry) []core.Value {
	if schema, err := core.RequireConcreteMap(args[0], "Rand.map-from schema"); err == nil {
		base := len(r.Check.Diagnostics)
		for _, key := range schema.Keys() {
			if body, _ := schema.Get(key); core.IsConcrete(&body) && body.Parent().ConformsTo(core.TList) {
				pure.AnalyseMultiRunBody(r, body)
			}
		}
		r.Check.TruncateDiagnostics(base)
	}
	return []core.Value{core.NewCarrier(core.TMap)}
}

// homeAndMethods makes a home of g's words, with extra registered beside
// them, and the map of g's methods over it: int, bool, float, string,
// one-of, list-of and map-from, each a wrapper that dispatches to its word
// on the home. An import's generator and each `Rand.with-seed` instance
// gets its own.
func homeAndMethods(g *generator, extra ...core.NativeFunc) (*core.Registry, *core.OrderedMap, error) {
	home, err := newHome(owner, append(natives(g), extra...)...)
	if err != nil {
		return nil, nil, err
	}
	methods := core.NewOrderedMap()
	// Wrapper FnSig Params match the inner Signature.Args order
	// (top-first per SIG-ORDER-REFACTOR.10.md). Aligned with the
	// FORWARD canonical surface — sig[0] is the first arg written
	// after the word: `Rand.int LO HI`, `Rand.string CHARSET LEN`.
	methods.Set("int", pure.Wrap("rand-int", home, pure.WrapSig{
		Params:  params(core.TInteger, core.TInteger),
		Returns: []*core.Type{core.TInteger},
	}))
	methods.Set("bool", pure.Wrap("rand-bool", home, pure.WrapSig{
		Returns: []*core.Type{core.TBoolean},
	}))
	methods.Set("float", pure.Wrap("rand-float", home, pure.WrapSig{
		Returns: []*core.Type{core.TFloat},
	}))
	methods.Set("string", pure.Wrap("rand-string", home, pure.WrapSig{
		Params:  params(core.TString, core.TInteger),
		Returns: []*core.Type{core.TString},
	}))
	methods.Set("one-of", pure.Wrap("rand-one-of", home, pure.WrapSig{
		Params:  params(core.TList),
		Returns: []*core.Type{core.TAny},
	}))
	// list-of takes a quoted generator body — NoEval[0] on both the
	// wrapper and the inner native's signature, so the body reaches the
	// handler intact rather than being auto-evaluated at either boundary.
	// Without it the wrapper's own collection would run the body before
	// the inner handler sees it.
	methods.Set("list-of", pure.Wrap("rand-list-of", home, pure.WrapSig{
		Params:  params(core.TList, core.TInteger),
		Returns: []*core.Type{core.TList},
		NoEval:  map[int]bool{0: true},
	}))
	// map-from takes a schema map whose values are quoted generators.
	// NoEvalMap[0] so the map structure (and inner gen lists) survive
	// unchanged.
	methods.Set("map-from", pure.Wrap("rand-map-from", home, pure.WrapSig{
		Params:    params(core.TMap),
		Returns:   []*core.Type{core.TMap},
		NoEvalMap: map[int]bool{0: true},
	}))
	return home, methods, nil
}

// params are a wrapper's unnamed parameters of the types ts, in the inner
// word's Signature.Args order (top-first).
func params(ts ...*core.Type) []core.FnParam {
	out := make([]core.FnParam, len(ts))
	for i, t := range ts {
		out[i] = core.FnParam{Type: t}
	}
	return out
}

// natives builds the Go-implemented rand primitives. Every handler closes
// over g directly, so each call mints a new set of natives bound to one
// generator. No capability lookup — the generator is captured at
// construction.
func natives(g *generator) []core.NativeFunc {
	return []core.NativeFunc{
		{
			Name: "rand-int",
			Signatures: []core.Signature{{
				// Canonical surface (forward form): `Rand.int LO HI`.
				// sig[0]=lo, sig[1]=hi. Returns a uniform integer in
				// the HALF-OPEN range [lo, hi) — inclusive lower,
				// exclusive upper. Matches Python's random.randrange,
				// Rust's gen_range, Go's rand.Intn.
				Args:       []*core.Type{core.TInteger, core.TInteger},
				Returns:    []*core.Type{core.TInteger},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					lo, err := args[0].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					hi, err := args[1].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					if hi <= lo {
						return nil, r.BoruError("rand_error",
							fmt.Sprintf("Rand.int: hi (%d) <= lo (%d); range must be non-empty", hi, lo),
							"Rand.int")
					}
					g.mu.Lock()
					n := lo + g.rng.Int63n(hi-lo)
					g.mu.Unlock()
					return []core.Value{core.NewInteger(n)}, nil
				}),
			}},
		},
		{
			Name: "rand-bool",
			Signatures: []core.Signature{{
				Args:       []*core.Type{},
				Returns:    []*core.Type{core.TBoolean},
				BarrierPos: -1,
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					g.mu.Lock()
					b := g.rng.Intn(2) == 1
					g.mu.Unlock()
					return []core.Value{core.NewBoolean(b)}, nil
				}),
			}},
		},
		{
			Name: "rand-float",
			Signatures: []core.Signature{{
				// Returns a uniform decimal in [0.0, 1.0).
				Args:       []*core.Type{},
				Returns:    []*core.Type{core.TFloat},
				BarrierPos: -1,
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					g.mu.Lock()
					f := g.rng.Float64()
					g.mu.Unlock()
					return []core.Value{core.NewFloat(f)}, nil
				}),
			}},
		},
		{
			Name: "rand-string",
			Signatures: []core.Signature{{
				// Canonical surface (forward form):
				// `Rand.string CHARSET LENGTH`. sig[0]=charset (String),
				// sig[1]=length (Integer).
				Args:       []*core.Type{core.TString, core.TInteger},
				Returns:    []*core.Type{core.TString},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					charset, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					length, err := args[1].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					if length < 0 {
						return nil, r.BoruError("rand_error",
							fmt.Sprintf("Rand.string: length (%d) < 0", length), "Rand.string")
					}
					runes := []rune(charset)
					if len(runes) == 0 {
						if length == 0 {
							return []core.Value{core.NewString("")}, nil
						}
						return nil, r.BoruError("rand_error",
							"Rand.string: empty charset", "Rand.string")
					}
					out := make([]rune, length)
					g.mu.Lock()
					for i := range out {
						out[i] = runes[g.rng.Intn(len(runes))]
					}
					g.mu.Unlock()
					return []core.Value{core.NewString(string(out))}, nil
				}),
			}},
		},
		{
			// Run `body` `n` times, collecting each iteration's
			// top-of-stack into a List. body is a quoted code block
			// (NoEvalArgs[0]=true) — typically uses `r` or rand.*
			// to produce a single value per iteration.
			Name: "rand-list-of",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TList, core.TInteger},
				Returns:    []*core.Type{core.TList},
				NoEvalArgs: map[int]bool{0: true},
				BarrierPos: -1,
				ReturnsFn:  listOfReturns,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					n, err := args[1].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					if n < 0 {
						return nil, r.BoruError("rand_error",
							fmt.Sprintf("Rand.list-of: length (%d) < 0", n), "Rand.list-of")
					}
					out := make([]core.Value, 0, n)
					// Run the quoted token body in a sub-engine.
					body, err := core.RequireConcreteList(args[0], "Rand.list-of body")
					if err != nil {
						return nil, err
					}
					bodyTokens := body.Slice()
					// A STEPLESS body is its own residual — the engine would place
					// its values and hand them straight back — so N iterations of
					// `Rand.list-of ['a','b'] 2` do not need N sub-engines to
					// discover that. Same rule as `do {key:[body]}` and the mixed
					// apply's window, at the site that owns this loop.
					if core.IsSteplessWindow(bodyTokens) {
						// n == 0 runs the body ZERO times, so an empty body is not
						// an error there — the loop below never reaches its
						// no-value check either. Measured: guarding on the body
						// alone made `Rand.list-of [] 0` raise where the answer
						// is [].
						if n > 0 && len(bodyTokens) == 0 {
							return nil, r.BoruError("rand_error",
								"Rand.list-of[0]: body produced no value", "Rand.list-of")
						}
						for i := int64(0); i < n; i++ {
							out = append(out, bodyTokens[len(bodyTokens)-1])
						}
						return []core.Value{core.NewList(out)}, nil
					}
					for i := int64(0); i < n; i++ {
						res, err := core.RunPooled(r, bodyTokens)
						if err != nil {
							return nil, fmt.Errorf("evaluating Rand.list-of[%d]: %w", i, err)
						}
						if len(res) == 0 {
							return nil, r.BoruError("rand_error",
								fmt.Sprintf("Rand.list-of[%d]: body produced no value", i),
								"Rand.list-of")
						}
						out = append(out, res[len(res)-1])
					}
					return []core.Value{core.NewList(out)}, nil
				}),
			}},
		},
		{
			// Build a Map by running each key's quoted body. Schema is
			// a Map whose values are quoted code blocks; the result
			// has the same keys with each body's top-of-stack as the
			// corresponding value.
			Name: "rand-map-from",
			Signatures: []core.Signature{{
				Args:          []*core.Type{core.TMap},
				Returns:       []*core.Type{core.TMap},
				NoEvalMapArgs: map[int]bool{0: true},
				BarrierPos:    -1,
				ReturnsFn:     mapFromReturns,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					schema, err := core.RequireConcreteMap(args[0], "Rand.map-from schema")
					if err != nil {
						return nil, err
					}
					out := core.NewOrderedMap()
					for _, key := range schema.Keys() {
						bodyVal, _ := schema.Get(key)
						if _, err := core.RequireConcreteList(bodyVal, "Rand.map-from value"); err != nil {
							return nil, fmt.Errorf("evaluating Rand.map-from[%s]: %w", key, err)
						}
						// The body runs through InvokeBody, the one entry every
						// code-body word shares: RunPooled's run exactly
						// (RunResolved over no inputs).
						res, err := core.InvokeBody(r, bodyVal, nil)
						if err != nil {
							return nil, fmt.Errorf("evaluating Rand.map-from[%s]: %w", key, err)
						}
						// A break/continue the body raised with no loop of
						// its own ends the build and returns NO result, the
						// iterating natives' contract (core.BodyEscaped): the
						// enclosing run resolves the signal, and the escaped
						// run's residual is no key's value.
						if core.BodyEscaped(r) {
							return nil, nil
						}
						if len(res) == 0 {
							return nil, r.BoruError("rand_error",
								fmt.Sprintf("Rand.map-from[%s]: body produced no value", key),
								"Rand.map-from")
						}
						out.Set(key, res[len(res)-1])
					}
					return []core.Value{core.NewMap(out)}, nil
				}),
			}},
		},
		{
			Name: "rand-one-of",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TList},
				Returns:    []*core.Type{core.TAny},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					lst, err := core.RequireConcreteList(args[0], "Rand.one-of")
					if err != nil {
						return nil, err
					}
					n := lst.Len()
					if n == 0 {
						return nil, r.BoruError("rand_error",
							"Rand.one-of: empty list", "Rand.one-of")
					}
					g.mu.Lock()
					idx := g.rng.Intn(n)
					g.mu.Unlock()
					return []core.Value{lst.Get(idx)}, nil
				}),
			}},
		},
	}
}
