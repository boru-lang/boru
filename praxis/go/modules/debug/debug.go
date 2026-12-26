// Package debug is boru:debug, the Debug namespace: the front door for
// debugging a boru program — printing taps, structural and system
// introspection, value sizing, performance measurement, interactive
// stepping and a dashboard snapshot (design/DEBUG-MODULE.0.md).
//
//	import "boru:debug"
//	(compute) Debug.tap further-process     # print + pass through
//	[1 add 2 mul 3] Debug.steps             # engine step count (deterministic)
//	[heavy] 100 Debug.bench                 # {n mean-ms min-ms max-ms ...}
//	big-value Debug.sizeof                  # estimated retained bytes
//	"add" Debug.explain                     # the describe text as a String
//
// The words run as words of the program that calls them: a tap prints to
// its output, Debug.steps runs its body on a sub-engine of its registry,
// Debug.words lists its words. Two words need what only the host knows,
// and a [Host] lends it: Debug.modules lists the native modules the host
// offers to `import` (Host.ModuleNames), and Debug.disasm compiles its body
// on a fresh registry of the language, built for the program that calls it
// and held to its policy (Host.NewRegistry). Each is offered
// only where the host lends what it needs, as boru:scry's modules word is
// (pure/go/modules.ScryWith).
//
// Debug.step, Debug.break and Debug.break-when pause at the controller a
// host installs (praxis.SetHostDebugOps); with none, Debug.step prints each
// frame and a breakpoint does nothing. Debug.time and Debug.bench read the
// run's clock (praxis.EffectiveClock). Seven of the words — words, defs,
// modules, sig, body, deps and shape — are copies of boru:scry's, made by
// its constructor (pure/go/modules.SelfKnowledge) so the two cannot fork;
// they are frozen and deprecated (NUR063), and new self-knowledge lands in
// boru:scry only.
//
// A host offers the module with a resolver:
//
//	r.Modules.Resolver = pure.NativeResolver(debug.Module(debug.Host{ModuleNames: names, NewRegistry: build}))
//
// after which `import "boru:debug"` binds Debug. The module's Go words live
// on a home of their own (pure.ModuleHome).
package debug

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"unsafe"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/describe"
	"github.com/boru-lang/boru/praxis/go/stackform"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// Host is what boru:debug needs that only the program's host can answer.
type Host struct {
	// ModuleNames answers the bare names (`io`, not `boru:io`) of the native
	// modules the host offers to `import`; Debug.modules lists them, sorted,
	// as boru:scry's modules word does. Nil offers no Debug.modules.
	ModuleNames func() []string
	// NewRegistry builds a registry of the language for Debug.disasm to
	// compile its body on: the body runs there, so what it defines stays
	// there. It is built for parent, the registry running the word, as the
	// host builds the one a module body of parent's runs on — holding
	// parent's policy and the capabilities parent has, and none of its own
	// (praxis/go's loader.Host.Body builds one so): the body is the
	// program's code, and a registry built without them runs it outside
	// the program's policy. The module nests it under parent (core's
	// Registry.NestUnder), marks it ready, refusing it if that leaves it
	// with an error (core's Registry.Err), and gives it its root context; a
	// registry the host has already readied is left as it is. An error is
	// the word's. Nil offers no Debug.disasm.
	NewRegistry func(parent *core.Registry) (*core.Registry, error)
}

// Module returns boru:debug, with what h lends.
func Module(h Host) pure.NativeModule {
	return pure.NativeModule{
		Name:     "debug",
		Build:    func(parent *core.Registry) (core.ModuleDesc, error) { return build(h, parent) },
		Docs:     docs(h),
		Examples: examples(h),
	}
}

// build makes boru:debug for parent, the importing registry: its natives on
// a home of their own, each exported under Debug by a wrapper with its own
// signatures, keyed by its name without the "debug-" prefix.
func build(h Host, parent *core.Registry) (core.ModuleDesc, error) {
	all := natives(h)
	return pure.BuildNative(parent, "boru:debug", "Debug", all, func(home *core.Registry) *core.OrderedMap {
		exports := core.NewOrderedMap()
		for _, n := range all {
			exports.Set(exportName(n.Name), pure.WrapNative(n, home))
		}
		return exports
	})
}

// natives are the module's words, in the order they are exported: the
// inspecting words, Debug.modules where h names the modules, the measuring
// words, Debug.disasm where h builds registries, the runtime's words, the
// stepping words and the dashboard's.
func natives(h Host) []core.NativeFunc {
	self := selfKnowledge(h)
	all := inspectNatives(self)
	if h.ModuleNames != nil {
		all = append(all, self.Modules())
	}
	all = append(all, measureNatives(self)...)
	if h.NewRegistry != nil {
		all = append(all, disasmNative(h))
	}
	all = append(all, runtimeNatives()...)
	all = append(all, stepNatives()...)
	return append(all, dashboardNatives()...)
}

// selfKnowledge makes boru:debug's copies of the seven self-knowledge words
// (words, defs, modules, sig, body, deps, shape) with the constructor
// boru:scry — their canonical home — uses, so the two surfaces cannot
// fork; Debug.modules lists the modules h names, as Scry.modules does.
func selfKnowledge(h Host) puremods.SelfKnowledge {
	return puremods.SelfKnowledge{Prefix: "debug", Namespace: "Debug", Code: "debug_error", ModuleNames: h.ModuleNames}
}

// exportName strips the internal "debug-" prefix off an inner native name
// to produce the dotted export key (debug-tap -> "tap").
func exportName(internal string) string {
	return strings.TrimPrefix(internal, "debug-")
}

// debugParseHandler is Debug.parse's handler. It is NAMED so the sig wires
// the same function as both the runtime Impl and the check-mode
// DryPassReturns mirror.
func debugParseHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	src, err := args[0].AsConcreteString()
	if err != nil {
		return nil, err
	}
	if r.ParseFunc == nil {
		return nil, r.BoruError("debug_error", "Debug.parse: parser not configured", "Debug.parse")
	}
	tokens, perr := r.ParseFunc(src)
	if perr != nil {
		return nil, r.BoruError("parse_error", fmt.Sprintf("Debug.parse: %v", perr), "Debug.parse")
	}
	lst := core.NewList(tokens)
	core.SetQuoted(&lst, true)
	return []core.Value{lst}, nil
}

// inspectNatives are the words from tap to defs: printing, the structure
// of a program and of the system. Every word of the module uses
// BarrierPos: -1 so the dotted infix form (`value Debug.tap`) dispatches
// (lang/go/CLAUDE.md, "Module FnDef Wrappers"); the body-taking words mark
// NoEvalArgs so the quoted code body reaches the handler unevaluated.
func inspectNatives(self puremods.SelfKnowledge) []core.NativeFunc {
	return []core.NativeFunc{
		// ── (A) Printing & tracing ────────────────────────────────────
		{
			Name: "debug-tap",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TAny},
				Returns:    []*core.Type{core.TAny},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					fmt.Fprintln(r.Output, core.FormatForPrint(args[0]))
					return []core.Value{args[0]}, nil
				}),
			}},
		},
		{
			// The labelled tap: `<value> "label" Debug.label` — print
			// "label: value" and return the value. The label is sig[0] (the
			// top / the literal written after the word) and the value is
			// sig[1] (deeper on the stack), so the pipeline form
			// `(compute) "label" Debug.label` taps a value already on the
			// stack — the whole point of a labelled tap.
			Name: "debug-label",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TString, core.TAny},
				Returns:    []*core.Type{core.TAny},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					label, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					value := args[1]
					fmt.Fprintf(r.Output, "%s: %s\n", label, core.FormatForPrint(value))
					return []core.Value{value}, nil
				}),
			}},
		},
		{
			// Like tap, but prints the type alongside the value.
			Name: "debug-dump",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TAny},
				Returns:    []*core.Type{core.TAny},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					v := args[0]
					typeName := "Any"
					if v.Parent() != nil {
						typeName = v.Parent().String()
					}
					fmt.Fprintf(r.Output, "%s = %s\n", typeName, core.FormatForPrint(v))
					return []core.Value{v}, nil
				}),
			}},
		},
		{
			// `cond msg Debug.assert` — raise assertion_failure when cond is false.
			Name: "debug-assert",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TBoolean, core.TString},
				Returns:    []*core.Type{},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					cond, err := args[0].AsConcreteBoolean()
					if err != nil {
						return nil, err
					}
					msg, err := args[1].AsConcreteString()
					if err != nil {
						return nil, err
					}
					if !cond {
						return nil, r.BoruError("assertion_failure", msg, "Debug.assert")
					}
					return nil, nil
				}),
			}},
		},
		{
			// A typed hole: always raises not_implemented with the message.
			Name: "debug-todo",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TString},
				Returns:    []*core.Type{core.TNever},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					msg, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					return nil, r.BoruError("not_implemented", msg, "Debug.todo")
				}),
			}},
		},

		// ── (C) Program structural analysis ───────────────────────────
		{
			// Parse source to its token/value list without running it.
			// Pure parse of the literal: the DryPassReturns mirror flags a
			// top-level parse of provably-malformed source at check time.
			Name: "debug-parse",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TString},
				Returns:    []*core.Type{core.TList},
				ReturnsFn:  check.DryPassReturns(debugParseHandler, core.TList),
				BarrierPos: -1,
				Impl:       core.Go(debugParseHandler),
			}},
		},
		self.Deps(),
		{
			// The full `describe` text for a word, as a String.
			Name: "debug-explain",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TString},
				Returns:    []*core.Type{core.TString},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					name, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					var sb strings.Builder
					describe.Name(r, &sb, name)
					return []core.Value{core.NewString(strings.TrimRight(sb.String(), "\n"))}, nil
				}),
			}},
		},

		// ── (D) System structural analysis ────────────────────────────
		self.Words(),
		self.Defs(),
	}
}

// measureNatives are the words from sizeof to watch: memory, performance
// and the reflection of one word.
func measureNatives(self puremods.SelfKnowledge) []core.NativeFunc {
	return []core.NativeFunc{
		// ── (E) Memory analysis ───────────────────────────────────────
		{
			// Estimated retained byte size of a value (deep walk).
			Name: "debug-sizeof",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TAny},
				Returns:    []*core.Type{core.TInteger},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					n, err := sizeOfValue(args[0])
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewInteger(int64(n))}, nil
				}),
			}},
		},
		self.Shape(),

		// ── (F) Performance analysis ──────────────────────────────────
		{
			// Engine step count for a body (deterministic, clock-free).
			Name: "debug-steps",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TList},
				Returns:    []*core.Type{core.TInteger},
				NoEvalArgs: map[int]bool{0: true},
				BarrierPos: -1,
				ReturnsFn:  bodyAnalysisReturns(core.TInteger),
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					_, steps, err := runCounted(r, args[0], "Debug.steps")
					if err != nil {
						return nil, err
					}
					return []core.Value{core.NewInteger(int64(steps))}, nil
				}),
			}},
		},
		{
			// Run once, return {result, elapsed-ms, steps}.
			Name: "debug-time",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TList},
				Returns:    []*core.Type{core.TMap},
				NoEvalArgs: map[int]bool{0: true},
				BarrierPos: -1,
				ReturnsFn:  bodyAnalysisReturns(core.TMap),
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					clk := praxis.EffectiveClock(r)
					start := clk.Now()
					res, steps, err := runCounted(r, args[0], "Debug.time")
					elapsed := clk.Now().Sub(start)
					if err != nil {
						return nil, err
					}
					om := core.NewOrderedMap()
					om.Set("result", lastOrNone(res))
					om.Set("elapsed-ms", core.NewFloat(float64(elapsed.Nanoseconds())/1e6))
					om.Set("steps", core.NewInteger(int64(steps)))
					return []core.Value{core.NewMap(om)}, nil
				}),
			}},
		},
		{
			// `body n Debug.bench` — run n times, return timing stats.
			Name: "debug-bench",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TList, core.TInteger},
				Returns:    []*core.Type{core.TMap},
				NoEvalArgs: map[int]bool{0: true},
				BarrierPos: -1,
				ReturnsFn:  bodyAnalysisReturns(core.TMap),
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					n, err := args[1].AsConcreteInteger()
					if err != nil {
						return nil, err
					}
					if n <= 0 {
						return nil, r.BoruError("debug_error",
							fmt.Sprintf("Debug.bench: n (%d) must be > 0", n), "Debug.bench")
					}
					clk := praxis.EffectiveClock(r)
					var total, minMs, maxMs float64
					var steps int
					for i := int64(0); i < n; i++ {
						start := clk.Now()
						_, s, rerr := runCounted(r, args[0], "Debug.bench")
						ms := float64(clk.Now().Sub(start).Nanoseconds()) / 1e6
						if rerr != nil {
							return nil, rerr
						}
						steps = s
						total += ms
						if i == 0 || ms < minMs {
							minMs = ms
						}
						if i == 0 || ms > maxMs {
							maxMs = ms
						}
					}
					om := core.NewOrderedMap()
					om.Set("n", core.NewInteger(n))
					om.Set("total-ms", core.NewFloat(total))
					om.Set("mean-ms", core.NewFloat(total/float64(n)))
					om.Set("min-ms", core.NewFloat(minMs))
					om.Set("max-ms", core.NewFloat(maxMs))
					om.Set("steps-per-run", core.NewInteger(int64(steps)))
					return []core.Value{core.NewMap(om)}, nil
				}),
			}},
		},
		{
			// Run a body with step-by-step tracing printed to output.
			Name: "debug-trace",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TList},
				Returns:    []*core.Type{core.TAny},
				NoEvalArgs: map[int]bool{0: true},
				BarrierPos: -1,
				ReturnsFn:  bodyAnalysisReturns(core.TAny),
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					body, err := core.RequireConcreteList(args[0], "Debug.trace")
					if err != nil {
						return nil, err
					}
					res, terr := core.RunTrace(r, body.Elems(), r.Output)
					if terr != nil {
						return nil, terr
					}
					return []core.Value{lastOrNone(res)}, nil
				}),
			}},
		},
		{
			// Per-word step-count profile of a body, costliest first.
			Name: "debug-profile",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TList},
				Returns:    []*core.Type{core.TList},
				NoEvalArgs: map[int]bool{0: true},
				BarrierPos: -1,
				ReturnsFn:  bodyAnalysisReturns(core.TList),
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					body, err := core.RequireConcreteList(args[0], "Debug.profile")
					if err != nil {
						return nil, err
					}
					counts := map[string]int{}
					sub := core.New(r)
					// Count by the engine's DISPATCH note rather than the bare
					// word at the pointer: that attributes a dotted module call
					// (`Math.sqrt`, `Debug.tap`) to the function it resolves to,
					// not just the `get` expansion a bare-word filter would see
					// (PR #190 review). A dispatch sets exactly one note per
					// call, so notes don't double-count.
					sub.SetTrace(func(_ int, _ int, _ []core.Value, note string) {
						if name, ok := dispatchedName(note); ok {
							counts[name]++
						}
					})
					// This run IS the profile: the word's answer is a tally of
					// DISPATCHES observed by the trace hook above.
					_, rerr := sub.Run(body.Elems())
					if rerr != nil {
						return nil, rerr
					}
					return []core.Value{profileRows(counts)}, nil
				}),
			}},
		},

		// ── (C2) Word reflection ──────────────────────────────────────
		self.Sig(),
		self.Body(),
		{
			// Print a name's current binding and return it (None if unbound).
			Name: "debug-watch",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TString},
				Returns:    []*core.Type{core.TAny},
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					name, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					v, ok := r.Defs.Top(name)
					if !ok {
						v = core.NewNone()
					}
					fmt.Fprintf(r.Output, "%s = %s\n", name, core.FormatForPrint(v))
					return []core.Value{v}, nil
				}),
			}},
		},
	}
}

// disasmNative is Debug.disasm: compile a quoted body to its StackForm
// disassembly (a String), on a registry h builds (disasmRegistry).
func disasmNative(h Host) core.NativeFunc {
	return core.NativeFunc{
		Name: "debug-disasm",
		Signatures: []core.Signature{{
			Args:       []*core.Type{core.TList},
			Returns:    []*core.Type{core.TString},
			NoEvalArgs: map[int]bool{0: true},
			BarrierPos: -1,
			Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
				body, err := core.RequireConcreteList(args[0], "Debug.disasm")
				if err != nil {
					return nil, err
				}
				sub, derr := disasmRegistry(h, r)
				if derr != nil {
					return nil, derr
				}
				_, form, cerr := stackform.Compile(sub, body.Elems())
				if cerr != nil {
					return nil, r.BoruError("debug_error",
						fmt.Sprintf("Debug.disasm: %v", cerr), "Debug.disasm")
				}
				return []core.Value{core.NewString(strings.TrimRight(stackform.Pretty(form), "\n"))}, nil
			}),
		}},
	}
}

// disasmRegistry has h build, for r, the registry Debug.disasm compiles on
// and nests it under r, the registry running the word: the compile runs inside
// the word, so what it nests is counted with its caller's. It then marks
// the registry ready, refusing it where that leaves it with an error, and
// gives it its root context — both of which do nothing to a registry the
// host has already readied.
func disasmRegistry(h Host, r *core.Registry) (*core.Registry, error) {
	sub, err := h.NewRegistry(r)
	if err != nil {
		return nil, err
	}
	sub.NestUnder(r)
	sub.MarkReady()
	if err := sub.Err(); err != nil {
		return nil, err
	}
	sub.InitRootContext()
	return sub, nil
}

// runtimeNatives are stack, heap and gc: the call site's stack and the
// Go runtime's memory.
func runtimeNatives() []core.NativeFunc {
	return []core.NativeFunc{
		{
			// A snapshot of the current data stack at the call site.
			Name: "debug-stack",
			Signatures: []core.Signature{{
				Args:       []*core.Type{},
				Returns:    []*core.Type{core.TList},
				BarrierPos: -1,
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					snap, ok := r.CurrentStack()
					if !ok {
						return []core.Value{core.NewList(nil)}, nil
					}
					return []core.Value{core.NewList(snap)}, nil
				}),
			}},
		},

		// ── (E2) Runtime memory (host) ────────────────────────────────
		{
			// Go-runtime heap stats as a map.
			Name: "debug-heap",
			Signatures: []core.Signature{{
				Args:       []*core.Type{},
				Returns:    []*core.Type{core.TMap},
				BarrierPos: -1,
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					var m runtime.MemStats
					runtime.ReadMemStats(&m)
					return []core.Value{heapMap(&m)}, nil
				}),
			}},
		},
		{
			// Force a GC and report before/after heap deltas.
			Name: "debug-gc",
			Signatures: []core.Signature{{
				Args:       []*core.Type{},
				Returns:    []*core.Type{core.TMap},
				BarrierPos: -1,
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					var before, after runtime.MemStats
					runtime.ReadMemStats(&before)
					runtime.GC()
					runtime.ReadMemStats(&after)
					om := core.NewOrderedMap()
					om.Set("alloc-before", core.NewInteger(int64(before.Alloc)))
					om.Set("alloc-after", core.NewInteger(int64(after.Alloc)))
					om.Set("num-gc", core.NewInteger(int64(after.NumGC)))
					return []core.Value{core.NewMap(om)}, nil
				}),
			}},
		},
	}
}

// heapMap renders runtime.MemStats as the Debug.heap result map.
func heapMap(m *runtime.MemStats) core.Value {
	om := core.NewOrderedMap()
	om.Set("alloc", core.NewInteger(int64(m.Alloc)))
	om.Set("total-alloc", core.NewInteger(int64(m.TotalAlloc)))
	om.Set("heap-objects", core.NewInteger(int64(m.HeapObjects)))
	om.Set("num-gc", core.NewInteger(int64(m.NumGC)))
	return core.NewMap(om)
}

// bodyAnalysisReturns is the check-mode ReturnsFn for the body-running debug
// words (steps/time/bench/trace/profile). Because the body arg is NoEval and
// the handler is skipped in check mode, a type error inside the body would
// otherwise never surface — `Debug.steps [1 add "x"]` would check clean. This
// analyses the (concrete) body for its diagnostics, exactly as `do [body]`
// does, then returns the word's fixed result carrier. A non-concrete/computed
// body (a carrier the checker can't run statically) declines analysis and
// just yields the fixed shape — the same escape hatch `do` uses.
func bodyAnalysisReturns(fixed *core.Type) core.ReturnsFunc {
	return func(args []core.Value, r *core.Registry) []core.Value {
		if len(args) > 0 {
			body := args[0]
			if core.IsConcrete(&body) && body.Parent() != nil && body.Parent().ConformsTo(core.TList) {
				core.RunCarrierBody(r, body)
			}
		}
		return []core.Value{core.NewCarrier(fixed)}
	}
}

// runCounted runs a quoted body (args[0]) in a fresh sub-engine with a
// step-counting trace hook installed, returning the residual stack and
// the number of engine steps executed. The body list must be concrete.
func runCounted(parent *core.Registry, bodyVal core.Value, op string) ([]core.Value, int, error) {
	body, err := core.RequireConcreteList(bodyVal, op)
	if err != nil {
		return nil, 0, err
	}
	steps := 0
	sub := core.New(parent)
	sub.SetTrace(func(_ int, _ int, _ []core.Value, _ string) { steps++ })
	// The RESULT of this word is the engine-step count, so the interpreter
	// run is the measurement itself.
	res, rerr := sub.Run(body.Elems())
	if rerr != nil {
		return nil, 0, rerr
	}
	return res, steps, nil
}

// lastOrNone returns the last value of a residual stack, or None when empty.
func lastOrNone(res []core.Value) core.Value {
	if len(res) == 0 {
		return core.NewNone()
	}
	return res[len(res)-1]
}

// dispatchedName extracts the dispatched word/function name from an engine
// trace note, counting each call exactly once. The engine sets "stack
// NAME(types)" at the moment a word executes and "call NAME" when a
// module-export dispatches; both are execution-time, one per call. The
// "forward→ NAME" note is the PLANNING phase of a forward-collected word —
// the same word also emits "stack NAME" when it finally runs, so counting
// "forward→" too would double-count. Other notes (collect/mark/move/for/…)
// are not dispatches and are ignored.
func dispatchedName(note string) (string, bool) {
	for _, prefix := range []string{"call ", "stack "} {
		if !strings.HasPrefix(note, prefix) {
			continue
		}
		name := note[len(prefix):]
		if i := strings.IndexByte(name, '('); i >= 0 {
			name = name[:i]
		}
		name = strings.TrimSpace(name)
		if name != "" {
			return name, true
		}
	}
	return "", false
}

// profileRows converts a per-word count map into a List of
// {word, steps} maps sorted by descending step count (ties by name).
func profileRows(counts map[string]int) core.Value {
	type row struct {
		word  string
		steps int
	}
	rows := make([]row, 0, len(counts))
	for w, n := range counts {
		rows = append(rows, row{w, n})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].steps != rows[j].steps {
			return rows[i].steps > rows[j].steps
		}
		return rows[i].word < rows[j].word
	})
	out := make([]core.Value, len(rows))
	for i, rw := range rows {
		om := core.NewOrderedMap()
		om.Set("word", core.NewString(rw.word))
		om.Set("steps", core.NewInteger(int64(rw.steps)))
		out[i] = core.NewMap(om)
	}
	return core.NewList(out)
}

// sizeOfValue estimates the retained byte size of a boru value by a deep
// walk. The estimate is heuristic (per-node overhead + payload bytes) but
// deterministic, so it is useful for relative comparisons. Type literals
// and carriers (non-concrete) contribute only their node overhead — the
// walk never calls a list/map accessor on a non-concrete value, so it
// cannot panic on them. The walk counts its depth: a value nested past
// core.MaxValueDepth, or one that holds itself, has no size, and is
// refused (`evaluation_limit`, NUR535).
func sizeOfValue(v core.Value) (int, error) {
	var w core.ValueWalk
	n := sizeOfIn(&w, v)
	if w.Over() {
		return 0, core.ValueTooDeep("Debug.sizeof")
	}
	return n, nil
}

// sizeOfIn is sizeOfValue on the walk w: what a list or a map holds is a
// level below it.
func sizeOfIn(w *core.ValueWalk, v core.Value) int {
	const nodeOverhead = int(unsafe.Sizeof(core.Value{}))
	size := nodeOverhead
	if !core.IsConcrete(&v) {
		return size
	}
	switch {
	case isStringValue(v):
		if s, err := v.AsConcreteString(); err == nil {
			size += len(s)
		}
	case isListValue(v):
		if lst, lerr := core.AsList(v); lerr == nil && !lst.IsNil() {
			for _, e := range lst.Elems() {
				if !w.Enter() {
					return size
				}
				size += sizeOfIn(w, e)
				w.Leave()
			}
		}
	case isMapValue(v):
		if m, merr := core.AsMap(v); merr == nil && m != nil {
			for _, k := range m.Keys() {
				size += len(k)
				if ev, has := m.Get(k); has {
					if !w.Enter() {
						return size
					}
					size += sizeOfIn(w, ev)
					w.Leave()
				}
			}
		}
	}
	return size
}

// isStringValue / isListValue / isMapValue classify a CONCRETE value by
// kind via v.Is (Behavior.Match), so string/list/map LITERAL subtypes
// (e.g. ProperString, whose Parent is not exactly TString) are recognised.
// The IsConcrete guard means carriers and bare type literals (non-concrete,
// even though they share the family Parent) are classified as plain nodes
// and never reach an accessor — the no-panic discipline.
func isStringValue(v core.Value) bool {
	return core.IsConcrete(&v) && v.Is(core.TString)
}

func isListValue(v core.Value) bool {
	return core.IsConcrete(&v) && v.Is(core.TList)
}

func isMapValue(v core.Value) bool {
	return core.IsConcrete(&v) && v.Is(core.TMap)
}
