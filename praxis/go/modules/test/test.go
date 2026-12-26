// Package test is boru:test, the Test and Assert namespaces: unit tests
// and specs, property tests with a shrinker, assertions, and the line
// coverage a program measures of a module.
//
// The module is hybrid. Its body (testBoruPreamble) is boru, built on the
// language a host lends (praxis/go/bodymod): the record types a test is
// described by (TestCase, TestSet, TestSpec, TestResult, PropertySpec,
// PropertyResult) and the spec runner. The words that keep the active
// run, catch a failure and time a case are Go natives the body exports.
// [Module] is the module. A failing property is shrunk twice, each time
// in strict stack form by the reducer (praxis/go/stackform,
// praxis/go/modules/test/shrink): first its generator's program,
// replayed on a registry of the host's language with boru:rand's words
// seeded, then the value it drew. The design is
// design/legacy/PBT-PLAN.10.ignore.
//
// [ArmCoverageCollector] and [CoverageFor] are a runner's (boru test
// --coverage): they collect the rows a run covers and read them back per
// source.
package test

import (
	"fmt"
	"strings"
	"sync"
	"time"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
	randmod "github.com/boru-lang/boru/praxis/go/modules/rand"
	"github.com/boru-lang/boru/praxis/go/modules/test/shrink"
	"github.com/boru-lang/boru/praxis/go/stackform"
	pure "github.com/boru-lang/boru/pure/go"
)

// The pure assertion handlers are NAMED so the sig can wire the same
// function as both the runtime Impl and the check-mode DryPassReturns
// mirror (a provably-failing top-level assertion flags statically).
func assertEqualHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	// args[0] is the forward / first arg (expected), args[1] is the
	// second (actual). Print order: "expected X, got Y".
	expected, actual := args[0], args[1]
	same, err := core.ValuesEqualStrict(expected, actual)
	if err != nil {
		return nil, err
	}
	if !same {
		return nil, r.BoruError("assertion_failure",
			fmt.Sprintf("Assert.equal: expected %s, got %s",
				core.FormatForPrint(expected),
				core.FormatForPrint(actual)),
			"Assert.equal")
	}
	return nil, nil
}

func assertNotEqualHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	same, err := core.ValuesEqualStrict(args[0], args[1])
	if err != nil {
		return nil, err
	}
	if same {
		return nil, r.BoruError("assertion_failure",
			fmt.Sprintf("Assert.not-equal: both sides equal %s",
				core.FormatForPrint(args[0])),
			"Assert.not-equal")
	}
	return nil, nil
}

func assertOkHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if !isTruthy(args[0]) {
		return nil, r.BoruError("assertion_failure",
			fmt.Sprintf("Assert.ok: value is falsy: %s", core.FormatForPrint(args[0])),
			"Assert.ok")
	}
	return nil, nil
}

func assertMatchHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	sub, _ := args[0].AsConcreteString()
	s, _ := args[1].AsConcreteString()
	if !strings.Contains(s, sub) {
		return nil, r.BoruError("assertion_failure",
			fmt.Sprintf("Assert.match: %q does not contain %q", s, sub),
			"Assert.match")
	}
	return nil, nil
}

// testRun is the per-registry state that test/describe/it accumulate
// into. It is created lazily on first call to a test word and stored
// under capTestRun on the parent (caller's) registry — so successive
// test calls from the same Run() append to the same set, and
// `Test.results` returns everything seen so far.
type testRun struct {
	mu       sync.Mutex
	path     []string     // active describe stack
	results  []core.Value // TestResult records, accumulated in order
	failures int          // count of failed test cases
}

const capTestRun = "Test.run.active"

// Module returns boru:test on the language h lends. The module is
// intentionally hybrid:
//
//   - The imperative API (test / describe / it / assert.*) is
//     implemented in Go because it needs to manage the active
//     testRun, catch errors, and time execution.
//   - The declarative pieces (TestCase, TestSet, TestSpec, TestResult
//     record types, plus run-spec) live in boru because they are pure
//     data construction and benefit from reading like a schema.
//
// Both are folded into the `Test` and `Assert` exports so callers
// get one import and two dotted namespaces.
//
// The body (testBoruPreamble) defines the record types and the
// pure-boru spec runner, and exports the two namespaces. It runs on the
// language h lends (praxis/go/bodymod), with the test API written in Go
// — testNatives and coverNatives, which reach the active testRun through
// the importing registry — registered before it, so its exports name
// them. Its home is the descriptor's Src, so an import adopts the record
// and table types the exports carry (TestSet, TestCase, …). The shrinker
// replays a failing generator on a registry of h's language, built for
// the importing registry (seededRegistry). The body imports nothing; the
// language must offer boru:rand's words to a generator that calls them.
//
// Each call answers a module of its own, which parses the body at its
// first import: a host calls Module once and offers what it answers.
func Module(h bodymod.Host) pure.NativeModule {
	body := &bodymod.Module{
		Name: "test",
		Body: testBoruPreamble,
		Natives: func(parent *core.Registry) []core.NativeFunc {
			return append(testNatives(parent, seededRegistry(h, parent)), coverNatives(parent)...)
		},
	}
	return pure.NativeModule{
		Name:     body.Name,
		Build:    func(parent *core.Registry) (core.ModuleDesc, error) { return body.Build(h, parent) },
		Docs:     docs(),
		Examples: examples(),
	}
}

// seededRegistry answers the builder of the registry the shrinker replays
// a failing generator's stack form on: a registry of the whole language,
// built by h for parent, the importing registry — so it holds parent's
// policy and reaches what parent reaches, the form being the program's
// code (bodymod's Host.NewRegistry) — whose word table also holds
// boru:rand's words, bound to a generator of their own seeded with seed,
// under the names its methods dispatch to (rand-int, rand-bool, …;
// randmod.Natives). The form calls the rand words by those names, which a
// registry without them could not dispatch, and the language's other
// words (arithmetic, comparison, the stack words), which a gen body may
// mix with them.
func seededRegistry(h bodymod.Host, parent *core.Registry) func(seed int64) (*core.Registry, error) {
	return func(seed int64) (*core.Registry, error) {
		r, err := h.NewRegistry(parent)
		if err != nil {
			return nil, err
		}
		for _, n := range randmod.Natives(seed) {
			r.RegisterNativeFunc(n)
		}
		return r, nil
	}
}

// activeRun returns the testRun associated with the parent registry,
// lazily creating it on first access: one run however many of the
// registry's forks reach for it first at once (core.CapOrStore).
func activeRun(parent *core.Registry) *testRun {
	run, _ := core.CapOrStore(parent, capTestRun, func() *testRun { return &testRun{} })
	return run
}

// testNatives builds the Go-implemented imperative test API. Words
// are registered into the module sub-registry; their handlers reach
// the active testRun via the captured parent registry. seeded builds the
// registry the shrinker replays a failing generator on (seededRegistry).
func testNatives(parent *core.Registry, seeded func(int64) (*core.Registry, error)) []core.NativeFunc {
	return []core.NativeFunc{
		// describe "name" [body] — push name onto the path, run body,
		// pop. Body errors abort the describe but leave already-
		// recorded results in place.
		{
			Name: "test-describe",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TString, core.TList},
				NoEvalArgs: map[int]bool{1: true},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					name, _ := args[0].AsConcreteString()
					run := activeRun(parent)
					// Run the grouping body with the group name pushed on the path:
					// a sub-engine over the token list.
					runBody := func() error {
						body, err := core.RequireConcreteList(args[1], "Test.describe")
						if err != nil {
							return err
						}
						_, e := core.New(r).Run(body.Elems())
						return e
					}
					run.mu.Lock()
					run.path = append(run.path, name)
					run.mu.Unlock()
					runErr := runBody()
					run.mu.Lock()
					run.path = run.path[:len(run.path)-1]
					run.mu.Unlock()
					if runErr != nil {
						return nil, runErr
					}
					return nil, nil
				}),
				Returns: []*core.Type{}, BarrierPos: -1,
			}},
		},
		// test "name" [body] — run body, record a TestResult. Catches
		// assertion errors so other tests continue.
		{
			Name: "test-test",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TString, core.TList},
				NoEvalArgs: map[int]bool{1: true},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					name, _ := args[0].AsConcreteString()
					run := activeRun(parent)
					// The token list runs in a sub-engine and nets 0 values; an
					// assertion failure raises, runCase records pass/fail.
					body, err := core.RequireConcreteList(args[1], "Test.test")
					if err != nil {
						return nil, err
					}
					run.runCase(r, name, func() error {
						_, e := core.New(r).Run(body.Elems())
						return e
					})
					return nil, nil
				}),
				Returns: []*core.Type{}, BarrierPos: -1,
			}},
		},
		// Test.results — return the accumulated TestResult Table.
		{
			Name: "test-results",
			Signatures: []core.Signature{{
				Args: []*core.Type{},
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return []core.Value{activeRun(parent).asTable()}, nil
				}),
				Returns: []*core.Type{core.TList}, BarrierPos: -1,
			}},
		},
		// Test.reset — clear the active TestRun.
		{
			Name: "test-reset",
			Signatures: []core.Signature{{
				Args: []*core.Type{},
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					run := activeRun(parent)
					run.mu.Lock()
					run.results = nil
					run.failures = 0
					run.path = nil
					run.mu.Unlock()
					return nil, nil
				}),
				Returns: []*core.Type{}, BarrierPos: -1,
			}},
		},
		// Test.summary — return a Record with pass/fail/total counts.
		{
			Name: "test-summary",
			Signatures: []core.Signature{{
				Args: []*core.Type{},
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return []core.Value{activeRun(parent).summary()}, nil
				}),
				Returns:   []*core.Type{core.TMap},
				ReturnsFn: testSummaryShapeReturns, BarrierPos: -1,
			}},
		},
		// Test.report — return a one-line-per-property pass/fail/skip
		// summary String (plus a tally line). §11b.5: the readable CI
		// alternative to the verbose Test.results table.
		{
			Name: "test-report",
			Signatures: []core.Signature{{
				Args: []*core.Type{},
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return []core.Value{activeRun(parent).report()}, nil
				}),
				Returns: []*core.Type{core.TString}, BarrierPos: -1,
			}},
		},
		// Test.fail-count — return the failure count as an integer.
		{
			Name: "test-fail-count",
			Signatures: []core.Signature{{
				Args: []*core.Type{},
				Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					run := activeRun(parent)
					run.mu.Lock()
					n := run.failures
					run.mu.Unlock()
					return []core.Value{core.NewInteger(int64(n))}, nil
				}),
				Returns: []*core.Type{core.TInteger}, BarrierPos: -1,
			}},
		},

		// --- assertions ---
		// All assertion words raise a boru error with code
		// "assertion_failure" when they fail. The enclosing test
		// handler catches the error and records the case as failed.
		// The PURE comparisons (equal / not-equal / ok / match) carry a
		// DryPassReturns mirror: a top-level assertion over concrete
		// literals that provably fails is flagged at `boru check` with the
		// byte-identical failure text. assert-throws runs a BODY, so it is
		// not pure and keeps the runtime-only contract.
		{
			Name: "assert-equal",
			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny, core.TAny},
				Impl: core.Go(assertEqualHandler), ReturnsFn: check.DryPassReturns(assertEqualHandler),
				Returns: []*core.Type{}, BarrierPos: -1,
			}},
		},
		{
			Name: "assert-not-equal",
			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny, core.TAny},
				Impl: core.Go(assertNotEqualHandler), ReturnsFn: check.DryPassReturns(assertNotEqualHandler),
				Returns: []*core.Type{}, BarrierPos: -1,
			}},
		},
		{
			Name: "assert-ok",
			Signatures: []core.Signature{{
				Args: []*core.Type{core.TAny},
				Impl: core.Go(assertOkHandler), ReturnsFn: check.DryPassReturns(assertOkHandler),
				Returns: []*core.Type{}, BarrierPos: -1,
			}},
		},
		{
			Name: "assert-throws",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TList},
				NoEvalArgs: map[int]bool{0: true},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					// Validate BEFORE running, so a non-concrete body raises the
					// shape error before anything runs.
					body, err := core.RequireConcreteList(args[0], "Assert.throws")
					if err != nil {
						return nil, err
					}
					_, runErr := core.New(r).Run(body.Elems())
					if runErr == nil {
						return nil, r.BoruError("assertion_failure",
							"Assert.throws: body did not throw",
							"Assert.throws")
					}
					return nil, nil
				}),
				Returns: []*core.Type{}, BarrierPos: -1,
			}},
		},
		{
			Name: "assert-match",
			Signatures: []core.Signature{{
				Args: []*core.Type{core.TString, core.TString},
				Impl: core.Go(assertMatchHandler), ReturnsFn: check.DryPassReturns(assertMatchHandler),
				Returns: []*core.Type{}, BarrierPos: -1,
			}},
		},
		// --- spec runner (Go side) ---
		// Test.invoke subject-atom inputs-list — call the subject in
		// the parent registry by pushing inputs as tokens and
		// dispatching the word in a sub-engine. Returns the top-of-
		// stack result (or Error value). Runs against `parent` (the
		// caller's registry) — the boru spec runner lives in the test
		// module's sub-registry, but the subject under test is defined
		// in the caller's scope.
		{
			Name: "test-invoke",
			Signatures: []core.Signature{
				{
					Args: []*core.Type{core.TAtom, core.TList},
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
						name, _ := args[0].AsConcreteAtom()
						return invokeSubject(parent, name, args[1])
					}),
					Returns: []*core.Type{core.TAny}, BarrierPos: -1,
				},
				{
					Args: []*core.Type{core.TString, core.TList},
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
						name, _ := args[0].AsConcreteString()
						return invokeSubject(parent, name, args[1])
					}),
					Returns: []*core.Type{core.TAny}, BarrierPos: -1,
				},
			},
		},
		// Test.record name path ok expected actual error duration-ms
		//   — append a TestResult to the active TestRun. Used by the
		//   boru spec runner to assemble results uniformly with the
		//   imperative API.
		{
			Name: "test-record",
			Signatures: []core.Signature{{
				Args: []*core.Type{
					core.TString, core.TList, core.TBoolean,
					core.TAny, core.TAny, core.TAny, core.TInteger,
				},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					// Side-effect suppression (design/legacy/module-fn-checkstate-ownership.1.ignore
					// §5c): test-record accumulates pass/fail outcomes into the run. Once
					// a module-fn body (run-case) runs IN CHECK MODE under the parent pass
					// (§5b), this handler fires during the check pass — it must NOT
					// mutate observable state, or the run that follows starts with the
					// pass's counts (the module-test:38 {passed:1 failed:1} vs
					// {passed:2 failed:0} divergence). Skip the write when the pass
					// suppresses side effects.
					if r != nil && r.Check.SkipsSideEffect() {
						return nil, nil
					}
					name, _ := args[0].AsConcreteString()
					pathList, _ := core.AsList(args[1])
					ok, _ := args[2].AsConcreteBoolean()
					duration, _ := args[6].AsConcreteInteger()
					run := activeRun(parent)
					run.mu.Lock()
					defer run.mu.Unlock()
					path := make([]string, 0, pathList.Len())
					for _, p := range pathList.Elems() {
						s, _ := core.AsString(p)
						path = append(path, s)
					}
					run.results = append(run.results, makeResult(name, path, ok, args[3], args[4], args[5], time.Duration(duration)*time.Millisecond))
					if !ok {
						run.failures++
					}
					return nil, nil
				}),
				Returns: []*core.Type{}, BarrierPos: -1,
			}},
		},
		// Test.prop name gen property → PropertySpec map.
		//   — constructs a PropertySpec with default runs=100, seed=1,
		//   max-shrinks=200. Implemented in Go (not as a boru fn)
		//   because gen/property are List bodies that would otherwise
		//   be auto-evaluated during fn-param binding; this native
		//   uses NoEvalArgs + explicit Quoted=true to preserve the
		//   bodies intact for the Stage-5 reducer / Stage-3 runner.
		{
			Name: "test-prop",
			Signatures: []core.Signature{{
				Args:       []*core.Type{core.TString, core.TList, core.TList},
				NoEvalArgs: map[int]bool{1: true, 2: true},
				Returns:    []*core.Type{core.TMap},
				// The shape carrier flows into run-property's
				// `p:PropertySpec` PARAM as well as field reads: a
				// record-schema carrier unifies with a record-refine
				// param's field-bag pattern by the runtime's open rule
				// (unifyRecordSchemaCarrierVsMap, NUR068), so the claim
				// narrows `p get "runs"` without killing that dispatch —
				// the constraint that used to keep this sig shapeless.
				ReturnsFn:  testPropSpecShapeReturns,
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					name, _ := args[0].AsConcreteString()
					gen := args[1]
					prop := args[2]
					// Mark bodies Quoted so subsequent consumers
					// (e.g. run-property's `get` retrieving them
					// from the map) don't auto-evaluate them.
					core.SetQuoted(&gen, true)
					core.SetEval(&gen, false)
					core.SetQuoted(&prop, true)
					core.SetEval(&prop, false)
					m := core.NewOrderedMap()
					m.Set("name", core.NewString(name))
					m.Set("gen", gen)
					m.Set("property", prop)
					m.Set("runs", core.NewInteger(100))
					m.Set("seed", core.NewInteger(1))
					m.Set("max-shrinks", core.NewInteger(200))
					return []core.Value{core.NewMap(m)}, nil
				}),
			}},
		},
		// Test.check-prop name gen property runs seed max-shrinks
		//   — property-based test driver. Runs the generator body
		//   `runs` times, each iteration with a fresh seeded rand
		//   instance bound as `r`. The property body is called with
		//   the generated value on the stack; it must return Boolean.
		//   On the first false return, records a failure with the
		//   generated input. Returns a PropertyResult Map and also
		//   appends it to the active testRun.
		//
		// The `max-shrinks` arg is reserved for the Stage-5 reducer
		// (PBT-PLAN.10.md) — Stage 3 ignores it and reports the raw
		// failing input verbatim.
		{
			Name: "test-check-prop",
			Signatures: []core.Signature{{
				Args: []*core.Type{
					core.TString,  // name
					core.TList,    // gen body (quoted)
					core.TList,    // property body (quoted)
					core.TInteger, // runs
					core.TInteger, // seed
					core.TInteger, // max-shrinks (consumed by both reducers)
				},
				NoEvalArgs: map[int]bool{1: true, 2: true},
				Returns:    []*core.Type{core.TMap},
				ReturnsFn:  testPropResultShapeReturns,
				BarrierPos: -1,
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
					return runCheckProp(parent, args, seeded)
				}),
			}},
		},
		// Test.skip parks a test WITHOUT running its body — two forms:
		//   Test.skip "name" [body]                         — skip a CASE (the
		//     drop-in for `Test.test "name" [body]`; records ok+skipped).
		//   Test.skip "name" [gen] [prop] runs seed shrinks — skip a PROPERTY
		//     (the drop-in for `Test.check-prop`).
		// Either way the entry still appears in Test.report / Test.results as
		// `skip:`, contributes no failure, and costs nothing to evaluate — so a
		// case can be parked while iterating instead of commented out (§11b.4).
		{
			Name: "test-skip",
			Signatures: []core.Signature{
				{
					// Case form: name + a quoted (never-run) body.
					Args:       []*core.Type{core.TString, core.TList},
					NoEvalArgs: map[int]bool{1: true},
					Returns:    []*core.Type{}, BarrierPos: -1,
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
						name, _ := args[0].AsConcreteString()
						activeRun(parent).skipCase(name)
						return nil, nil
					}),
				},
				{
					// Property form: name + gen + property + runs/seed/shrinks.
					Args: []*core.Type{
						core.TString,  // name
						core.TList,    // gen body (quoted, ignored)
						core.TList,    // property body (quoted, ignored)
						core.TInteger, // runs (ignored)
						core.TInteger, // seed (ignored)
						core.TInteger, // max-shrinks (consumed by both reducers)
					},
					NoEvalArgs: map[int]bool{1: true, 2: true},
					Returns:    []*core.Type{core.TMap},
					ReturnsFn:  testPropResultShapeReturns,
					BarrierPos: -1,
					Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
						return runSkipProp(parent, args)
					}),
				},
			},
		},
	}
}

// ---- check-mode shape ReturnsFns -------------------------------------
//
// The PBT surfaces build FIXED map shapes (check-prop/skip a
// PropertyResult, Test.summary the tally); surfacing the
// shapes as record-schema carriers lets field reads (`p get "runs"`,
// `(… check-prop …) get "ok"`) narrow instead of ending dynamic(Any). All
// claims are dynamic (gradual, guard-discharged); value-dependent fields
// (failing-input / shrunk-input / error — Any by the PropertyResult decl)
// stay dynamic(Any) via the schema's own Any constraint.

// testPropSpecShapeReturns mirrors the PropertySpec record the test-prop
// handler constructs (name/gen/property with the runs/seed/max-shrinks
// defaults), field-for-field in the preamble type's order. gen/property
// are quoted CODE bodies, typed List by the schema.
func testPropSpecShapeReturns(_ []core.Value, _ *core.Registry) []core.Value {
	fields := core.NewOrderedMap()
	fields.Set("name", core.NewTypeLiteral(core.TString))
	fields.Set("gen", core.NewTypeLiteral(core.TList))
	fields.Set("property", core.NewTypeLiteral(core.TList))
	fields.Set("runs", core.NewTypeLiteral(core.TInteger))
	fields.Set("seed", core.NewTypeLiteral(core.TInteger))
	fields.Set("max-shrinks", core.NewTypeLiteral(core.TInteger))
	return []core.Value{core.NewDynamicCarrierValue(core.NewRecordType(fields))}
}

func testPropResultShapeReturns(_ []core.Value, _ *core.Registry) []core.Value {
	fields := core.NewOrderedMap()
	fields.Set("name", core.NewTypeLiteral(core.TString))
	fields.Set("ok", core.NewTypeLiteral(core.TBoolean))
	fields.Set("skipped", core.NewTypeLiteral(core.TBoolean))
	fields.Set("runs", core.NewTypeLiteral(core.TInteger))
	fields.Set("shrunk-source", core.NewTypeLiteral(core.TString))
	fields.Set("shrunk-cost", core.NewTypeLiteral(core.TInteger))
	return []core.Value{core.NewDynamicCarrierValue(core.NewRecordType(fields))}
}

func testSummaryShapeReturns(_ []core.Value, _ *core.Registry) []core.Value {
	fields := core.NewOrderedMap()
	fields.Set("total", core.NewTypeLiteral(core.TInteger))
	fields.Set("passed", core.NewTypeLiteral(core.TInteger))
	fields.Set("failed", core.NewTypeLiteral(core.TInteger))
	return []core.Value{core.NewDynamicCarrierValue(core.NewRecordType(fields))}
}

// runSkipProp records a skipped property result without running the
// generator or property bodies. The skipped entry is ok=true and carries
// a `skipped: true` marker so Test.report renders it as `skip:` and it
// never counts as a failure. See §11b.4.
func runSkipProp(parent *core.Registry, args []core.Value) ([]core.Value, error) {
	name, _ := args[0].AsConcreteString()
	// The same argument contract as Test.check-prop: a skipped property is a
	// drop-in for a checked one, so a count check-prop refuses (`runs < 1`,
	// `max-shrinks < 0`) is refused here too, before the skip is recorded —
	// one word family, one contract (NUR081).
	if len(args) >= 6 {
		runs, _ := args[3].AsConcreteInteger()
		maxShrinks, _ := args[5].AsConcreteInteger()
		if err := requirePropCountFor(parent, "Test.skip", "runs", runs, 1); err != nil {
			return nil, err
		}
		if err := requirePropCountFor(parent, "Test.skip", "max-shrinks", maxShrinks, 0); err != nil {
			return nil, err
		}
	}
	result := core.NewOrderedMap()
	result.Set("name", core.NewString(name))
	result.Set("ok", core.NewBoolean(true))
	result.Set("skipped", core.NewBoolean(true))
	result.Set("runs", core.NewInteger(0))
	resultVal := core.NewMap(result)
	run := activeRun(parent)
	run.mu.Lock()
	run.results = append(run.results, resultVal)
	run.mu.Unlock()
	return []core.Value{resultVal}, nil
}

// storedBodyArg validates a check-prop body arg — a raw list — and yields
// its tokens; the caller builds the throwaway CallBoru sig over them.
func storedBodyArg(arg core.Value, what string) ([]core.Value, error) {
	lst, err := core.RequireConcreteList(arg, what)
	if err != nil {
		return nil, err
	}
	return lst.Slice(), nil
}

// checkPropGenParams / checkPropPropParams are the frames runCheckProp binds
// a body with — the generator's named `r` (the iteration's rand instance),
// the property's one unnamed Any (the generated value on the stack, and
// `args.0`).
var (
	checkPropGenParams  = []core.FnParam{{Name: "r", Type: core.TMap}}
	checkPropPropParams = []core.FnParam{{Type: core.TAny}}
)

// checkPropBody dispatches one check-prop body over inputs: the RAW body (the
// list value the handler received, validated by storedBodyArg; its tokens as
// InvokeBody reads them) through a throwaway CallBoru frame with the given
// params. One dispatcher for the driver's loop and both shrinkers.
func checkPropBody(parent *core.Registry, params []core.FnParam, body core.Value, inputs []core.Value) ([]core.Value, error) {
	// The body's own tokens: a plain list's array is never written. A flex
	// body is live, so it keeps a snapshot.
	toks := core.BodyTokens(body)
	if core.IsFlexList(body) {
		toks = append([]core.Value(nil), toks...)
	}
	sig := &core.FnSig{
		Params:     params,
		Returns:    []*core.Type{core.TAny},
		Impl:       core.Boru(toks),
		BarrierPos: -1,
	}
	return parent.CallBoru(sig, inputs, nil)
}

// requirePropCount validates one of Test.check-prop's numeric arguments
// against its legal range, raising `range_error` — the code REFERENCE.md
// already defines as "a numeric argument outside a word's legal range" —
// when the caller is outside it.
//
// `runs` has a floor of 1. A non-positive count runs the property loop
// zero times, and the driver would then report `{ok: true, runs: 0}`,
// which Test.report prints as a PASS — a vacuous success even when the
// property body is literally `[false]`. That is a caller mistake, so it
// is an ERROR rather than a silent clamp to 1: clamping would run the
// property once and pass, hiding the wrong count instead of naming it.
//
// `max-shrinks` has a floor of 0, because 0 is the documented "do not
// shrink" setting that both reducers already honour (see
// shrinkFailingInput / shrinkFailingProgram); a NEGATIVE value is the
// same class of caller mistake, silently behaving as 0 today.
//
// `seed` is deliberately unconstrained: every integer, negative
// included, is a legal seed for the per-iteration rand instance.
func requirePropCount(parent *core.Registry, name string, got, min int64) error {
	return requirePropCountFor(parent, "Test.check-prop", name, got, min)
}

// requirePropCountFor is requirePropCount blamed on the word that read the
// count — check-prop, or its drop-in skip (NUR081).
func requirePropCountFor(parent *core.Registry, word, name string, got, min int64) error {
	if got < min {
		return parent.BoruError("range_error",
			fmt.Sprintf("%s: %s must be %d or more (got %d)", word, name, min, got),
			word)
	}
	return nil
}

// runCheckProp is the PBT inner loop. Extracted for readability —
// the check-prop native's handler delegates here. seeded builds the
// registry the gen-program shrinker replays on (shrinkFailingProgram).
func runCheckProp(parent *core.Registry, args []core.Value, seeded func(int64) (*core.Registry, error)) ([]core.Value, error) {
	name, _ := args[0].AsConcreteString()
	genBody, err := storedBodyArg(args[1], "Test.check-prop gen")
	if err != nil {
		return nil, err
	}
	if _, err := storedBodyArg(args[2], "Test.check-prop property"); err != nil {
		return nil, err
	}
	runs, _ := args[3].AsConcreteInteger()
	seed, _ := args[4].AsConcreteInteger()
	maxShrinks, _ := args[5].AsConcreteInteger()
	if err := requirePropCount(parent, "runs", runs, 1); err != nil {
		return nil, err
	}
	if err := requirePropCount(parent, "max-shrinks", maxShrinks, 0); err != nil {
		return nil, err
	}

	var (
		failed       bool
		actualRuns   int64
		failingIter  int64 = -1
		failingInput       = core.NewNone()
		failingError       = core.NewNone()
	)

	for i := int64(0); i < runs; i++ {
		actualRuns++

		// Build the per-iteration seeded rand instance. Each
		// iteration uses (seed + i) so failures replay with a
		// known-good sub-seed.
		randMap, err := seededRandInstance(seed + i)
		if err != nil {
			failed = true
			failingIter = i
			failingError = core.NewError(err)
			break
		}

		// Run the generator body with `r` bound to the iteration's rand
		// instance. Body must leave exactly one value on the stack — the
		// generated input.
		genResults, err := checkPropBody(parent, checkPropGenParams, args[1], []core.Value{core.NewMap(randMap)})
		if err != nil {
			failed = true
			failingIter = i
			failingError = core.NewError(err)
			break
		}
		if len(genResults) == 0 {
			failed = true
			failingIter = i
			failingError = core.NewError(parent.BoruError("check_prop_error",
				"generator produced no value", "Test.check-prop"))
			break
		}
		input := genResults[len(genResults)-1]

		// Run the property body via CallBoru with one unnamed param
		// bound to the generated input. The body sees the value on
		// the stack (so stack-form bodies like `[0 gte]` work) AND
		// can reference it via `args.0` (so map-destructuring bodies
		// work). Body must leave a Boolean; anything else is a failure.
		propResults, err := checkPropBody(parent, checkPropPropParams, args[2], []core.Value{input})
		if err != nil {
			failed = true
			failingIter = i
			failingInput = input
			failingError = core.NewError(err)
			break
		}
		if len(propResults) == 0 {
			failed = true
			failingIter = i
			failingInput = input
			failingError = core.NewError(parent.BoruError("check_prop_error",
				"property produced no value", "Test.check-prop"))
			break
		}
		propTop := propResults[len(propResults)-1]
		propBool, err := propTop.AsConcreteBoolean()
		if err != nil {
			failed = true
			failingIter = i
			failingInput = input
			failingError = core.NewError(parent.BoruError("check_prop_error",
				fmt.Sprintf("property returned non-Boolean (%s)", propTop.Parent().String()),
				"Test.check-prop"))
			break
		}
		if !propBool {
			failed = true
			failingIter = i
			failingInput = input
			break
		}
	}

	// Shrinking: on failure, try GEN-PROGRAM shrinking first
	// (mutates the generator's stack form, re-runs the property
	// against each candidate's produced value). If the gen-program
	// reducer can't lower cost (form unrecordable, no improving
	// candidate found), fall back to VALUE-LEVEL shrinking (mutates
	// the failing value directly). The complementary path covers
	// both cases: simple value-shape failures shrink via direct
	// value mutation; structured gen programs shrink via the
	// program-level rewrites.
	shrunkInput := failingInput
	shrunkSource := ""
	shrunkCost := int64(0)
	if failed && !core.IsNone(&failingInput) && failingIter >= 0 {
		genSv, genSrc, genCost, genOK := shrinkFailingProgram(
			parent, seeded, genBody, args[2], seed+failingIter, maxShrinks)
		if genOK {
			shrunkInput = genSv
			shrunkSource = genSrc
			shrunkCost = genCost
			// The program-level rewrites narrow the GENERATOR, never the
			// value its call produces (the generator-semantic rewrites are
			// PBT-PLAN Stage 5's deferred family): `r.int 0 1000` shrinks
			// its bound to the last one that still fails, and the value it
			// draws there is no smaller. The value-level reducer finishes
			// the job over that value, and wins when it costs less.
			if v, src, cost := shrinkFailingInput(parent, genSv, args[2], maxShrinks); src != "" && cost < genCost {
				shrunkInput, shrunkSource, shrunkCost = v, src, cost
			}
		} else {
			shrunkInput, shrunkSource, shrunkCost = shrinkFailingInput(
				parent, failingInput, args[2], maxShrinks)
		}
	}

	// Build the PropertyResult map.
	result := core.NewOrderedMap()
	result.Set("name", core.NewString(name))
	result.Set("ok", core.NewBoolean(!failed))
	result.Set("runs", core.NewInteger(actualRuns))
	result.Set("failing-input", failingInput)
	result.Set("shrunk-input", shrunkInput)
	result.Set("shrunk-source", core.NewString(shrunkSource))
	result.Set("shrunk-cost", core.NewInteger(shrunkCost))
	result.Set("error", failingError)

	// Append to the active test run so Test.results and
	// Test.summary pick this up alongside table-driven tests.
	resultVal := core.NewMap(result)
	run := activeRun(parent)
	run.mu.Lock()
	run.results = append(run.results, resultVal)
	if failed {
		run.failures++
	}
	run.mu.Unlock()

	return []core.Value{resultVal}, nil
}

// shrinkFailingProgram runs gen-program shrinking: compile the gen
// body's StackForm under the failing iteration's seed, then let the
// shrink reducer mutate the form (drop ops, shrink literals, prune
// quote bodies). Each candidate evaluates against a fresh seeded
// rand-equipped registry; the produced value runs through the
// property body via CallBoru. Failure-preserving lower-cost
// candidates win.
//
// Returns the reduced form's eval result, the pretty-printed source,
// and the reduced cost — plus a boolean indicating whether the
// reducer actually improved on the initial form. Callers fall back
// to value-level shrinking when this returns ok=false (e.g. the gen
// body uses non-recordable patterns or no candidate beat the
// initial cost).
//
// failingSeed is the per-iteration sub-seed (typically base-seed +
// iteration-index) that produced the failing input. Every candidate
// eval rebuilds rand state from this seed so replay is deterministic:
// seeded builds each eval registry (seededRegistry).
func shrinkFailingProgram(
	parent *core.Registry,
	seeded func(int64) (*core.Registry, error),
	genBody []core.Value,
	propBody core.Value,
	failingSeed int64,
	maxShrinks int64,
) (shrunkValue core.Value, shrunkSource string, shrunkCost int64, ok bool) {
	if maxShrinks <= 0 {
		return core.NewNone(), "", 0, false
	}

	// Compile the initial gen-body StackForm. Run the gen body in a
	// sub-engine where `r` is bound to a freshly-seeded rand instance
	// (matching what the failing iteration would have done) and a
	// stackform.Recorder is installed to capture the execution.
	randMap, err := seededRandInstance(failingSeed)
	if err != nil {
		return core.NewNone(), "", 0, false
	}
	parent.Defs.Push("r", core.NewMap(randMap))
	_, initialForm, err := stackform.Compile(parent, genBody)
	parent.Defs.Pop("r")
	if err != nil || initialForm == nil || initialForm.Len() == 0 {
		return core.NewNone(), "", 0, false
	}

	policy := shrink.DefaultPolicy()

	// evalFn: build a fresh seeded eval registry, run the candidate
	// form to produce a value, then run the property body against it.
	// Each candidate eval is deterministic (same seed → same rng
	// stream) so the reducer's search space is reproducible.
	evalFn := func(form *stackform.StackForm) shrink.Outcome {
		if form == nil || form.Len() == 0 {
			return shrink.Invalid
		}
		evalReg, err := seeded(failingSeed)
		if err != nil {
			return shrink.Invalid
		}
		vals, err := stackformEval(evalReg, form)
		if err != nil || len(vals) == 0 {
			return shrink.Invalid
		}
		candidateValue := vals[len(vals)-1]
		res, err := checkPropBody(parent, checkPropPropParams, propBody, []core.Value{candidateValue})
		if err != nil || len(res) == 0 {
			return shrink.Invalid
		}
		b, err := res[len(res)-1].AsConcreteBoolean()
		if err != nil {
			return shrink.Invalid
		}
		if !b {
			return shrink.Fail
		}
		return shrink.Pass
	}

	profile := &shrink.Profile{
		MaxSteps: int(maxShrinks),
		Policy:   policy,
	}
	reduced := shrink.Reduce(initialForm, evalFn, profile)

	initialCost := shrink.ShrinkCost(initialForm, policy)
	reducedCost := shrink.ShrinkCost(reduced, policy)
	if reducedCost >= initialCost {
		// No improvement. Caller should fall back to value-level
		// shrinking on the original failing input.
		return core.NewNone(), "", 0, false
	}

	// Materialise the shrunk value by re-evaluating the reduced form.
	evalReg, err := seeded(failingSeed)
	if err != nil {
		return core.NewNone(), "", 0, false
	}
	vals, err := stackformEval(evalReg, reduced)
	if err != nil || len(vals) == 0 {
		return core.NewNone(), "", 0, false
	}
	return vals[len(vals)-1], stackform.Pretty(reduced), int64(reducedCost), true
}

// shrinkFailingInput reduces a property-failing input to a minimal
// counterexample via the shrink package. Used by runCheckProp on
// failure to populate shrunk-input / shrunk-source / shrunk-cost in
// the PropertyResult.
//
// Strategy is value-level shrinking: represent the failing input as
// a stackform.PushLit (or recurse for list/map structure), let the
// shrink package's candidate generators try smaller alternatives,
// and accept each one whose result still makes the property fail.
//
// maxShrinks caps the reducer's outer loop. 0 disables shrinking
// (returns the failing input verbatim). Defaults to 200 when the
// PropertySpec uses the Test.prop constructor.
func shrinkFailingInput(
	parent *core.Registry,
	failingInput core.Value,
	propBody core.Value,
	maxShrinks int64,
) (shrunkInput core.Value, shrunkSource string, shrunkCost int64) {
	shrunkInput = failingInput
	shrunkSource = ""
	shrunkCost = 0
	if maxShrinks <= 0 {
		return
	}

	policy := shrink.DefaultPolicy()
	initialForm := &stackform.StackForm{Ops: []stackform.Op{
		stackform.PushLit{V: failingInput},
	}}

	// evalFn extracts the candidate's top value, pushes it onto a
	// fresh sub-engine on parent, runs the property body, and maps
	// the Boolean result to Outcome. Errors / non-Boolean / missing
	// values → Invalid (reducer rejects).
	evalFn := func(form *stackform.StackForm) shrink.Outcome {
		if form == nil || len(form.Ops) == 0 {
			return shrink.Invalid
		}
		// Extract top-of-stack value from the candidate. Forms here
		// are always shape [PushLit(v)] (possibly nested via
		// shrinkLiteral on a list/map) — Flatten + Run gives the
		// reconstructed value.
		vals, err := stackformEval(parent, form)
		if err != nil || len(vals) == 0 {
			return shrink.Invalid
		}
		candidateValue := vals[len(vals)-1]
		// The main loop's dispatch: the throwaway frame whose unnamed
		// Any param makes `args.0` available inside the property body.
		res, err := checkPropBody(parent, checkPropPropParams, propBody, []core.Value{candidateValue})
		if err != nil || len(res) == 0 {
			return shrink.Invalid
		}
		b, err := res[len(res)-1].AsConcreteBoolean()
		if err != nil {
			return shrink.Invalid
		}
		if !b {
			return shrink.Fail
		}
		return shrink.Pass
	}

	profile := &shrink.Profile{
		MaxSteps: int(maxShrinks),
		Policy:   policy,
	}
	reducedForm := shrink.Reduce(initialForm, evalFn, profile)

	// Extract shrunk input from the reduced form. Should be a
	// single PushLit (or a series that evaluates to one value).
	if reducedForm != nil && len(reducedForm.Ops) > 0 {
		if vals, err := stackformEval(parent, reducedForm); err == nil && len(vals) > 0 {
			shrunkInput = vals[len(vals)-1]
		}
	}
	shrunkSource = stackform.Pretty(reducedForm)
	shrunkCost = int64(shrink.ShrinkCost(reducedForm, policy))
	return
}

// runCase executes one test body, catching errors and recording a
// TestResult under the current describe path.
func (run *testRun) runCase(r *core.Registry, name string, runBody func() error) {
	run.mu.Lock()
	pathCopy := append([]string(nil), run.path...)
	run.mu.Unlock()

	start := time.Now()
	err := runBody()
	elapsed := time.Since(start)

	ok := err == nil
	var errVal core.Value
	if err != nil {
		errVal = core.NewError(err)
		// Surface the failure loudly and NAMED at the point it happens.
		// `Test.test` catches the error so later cases still run, which
		// otherwise leaves the only signal a count (`Test.fail-count`)
		// whose summary-line assertion names nothing about which case
		// failed (voxgig DX report B7). A `FAIL <case> — <reason>` line
		// on stderr makes example-test failures as identifiable as the
		// property drivers' `failing-input`.
		if r != nil && r.ErrOutput != nil {
			label := name
			if len(pathCopy) > 0 {
				label = strings.Join(pathCopy, " / ") + " / " + name
			}
			fmt.Fprintf(r.ErrOutput, "FAIL %s — %s\n", label, firstErrLine(err))
		}
	} else {
		errVal = core.NewNone()
	}
	result := makeResult(name, pathCopy, ok, core.NewNone(), core.NewNone(), errVal, elapsed)

	run.mu.Lock()
	run.results = append(run.results, result)
	if !ok {
		run.failures++
	}
	run.mu.Unlock()
}

// skipCase records a SKIPPED test case: like runCase but the body is never
// run, so the result is ok=true + skipped=true (Test.report renders it `skip:`,
// the tally counts it under skipped, and it never fails the run). This is the
// drop-in for `Test.test "n" [body]` → `Test.skip "n" [body]` to park a case
// while iterating, instead of commenting it out or deleting the body.
func (run *testRun) skipCase(name string) {
	run.mu.Lock()
	pathCopy := append([]string(nil), run.path...)
	run.mu.Unlock()
	pathVals := make([]core.Value, len(pathCopy))
	for i, p := range pathCopy {
		pathVals[i] = core.NewString(p)
	}
	om := core.NewOrderedMap()
	om.Set("name", core.NewString(name))
	om.Set("path", core.NewList(pathVals))
	om.Set("ok", core.NewBoolean(true))
	om.Set("skipped", core.NewBoolean(true))
	om.Set("expected", core.NewNone())
	om.Set("actual", core.NewNone())
	om.Set("error", core.NewNone())
	om.Set("duration-ms", core.NewInteger(0))
	run.mu.Lock()
	run.results = append(run.results, core.NewMap(om))
	run.mu.Unlock()
}

// firstErrLine returns the first line of an error's message. boru errors
// carry a multi-line source extract; the loud per-case FAIL line wants a
// single scannable reason.
func firstErrLine(err error) string {
	msg := err.Error()
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		return msg[:i]
	}
	return msg
}

// makeResult builds a TestResult Map value matching the schema declared
// in the boru preamble (testBoruPreamble).
func makeResult(name string, path []string, ok bool, expected, actual, errVal core.Value, elapsed time.Duration) core.Value {
	pathVals := make([]core.Value, len(path))
	for i, p := range path {
		pathVals[i] = core.NewString(p)
	}
	om := core.NewOrderedMap()
	om.Set("name", core.NewString(name))
	om.Set("path", core.NewList(pathVals))
	om.Set("ok", core.NewBoolean(ok))
	om.Set("expected", expected)
	om.Set("actual", actual)
	om.Set("error", errVal)
	om.Set("duration-ms", core.NewInteger(elapsed.Milliseconds()))
	return core.NewMap(om)
}

// asTable wraps the accumulated results as a TableData value so the
// caller can pipe them through `Report.table`.
func (run *testRun) asTable() core.Value {
	run.mu.Lock()
	defer run.mu.Unlock()
	rec := core.NewOrderedMap()
	rec.Set("name", core.NewTypeLiteral(core.TString))
	rec.Set("path", core.NewTypeLiteral(core.TList))
	rec.Set("ok", core.NewTypeLiteral(core.TBoolean))
	rec.Set("expected", core.NewTypeLiteral(core.TAny))
	rec.Set("actual", core.NewTypeLiteral(core.TAny))
	rec.Set("error", core.NewTypeLiteral(core.TAny))
	rec.Set("duration-ms", core.NewTypeLiteral(core.TInteger))
	rows := make([]core.Value, len(run.results))
	copy(rows, run.results)
	return core.NewValueRaw(core.TList, core.TableData{
		Record: core.RecordTypeInfo{Fields: rec},
		Rows:   rows,
	})
}

// report renders one line per recorded result — `pass:`, `FAIL:`, or
// `skip:` followed by the name (and the error / failing input for
// failures) — plus a trailing `N passed, M failed, K skipped` tally.
// This is the readable CI summary §11b.5 asks for: `Test.results`
// returns the full 7-column table + PropertyResult dumps, which is hard
// to scan in logs.
func (run *testRun) report() core.Value {
	run.mu.Lock()
	defer run.mu.Unlock()
	var b strings.Builder
	passed, failed, skipped := 0, 0, 0
	for _, res := range run.results {
		m, _ := core.AsMap(res)
		if m == nil {
			continue
		}
		name := resultStringField(m, "name")
		switch {
		case resultBoolField(m, "skipped"):
			skipped++
			fmt.Fprintf(&b, "  skip: %s\n", name)
		case resultBoolField(m, "ok"):
			passed++
			fmt.Fprintf(&b, "  pass: %s\n", name)
		default:
			failed++
			detail := resultStringField(m, "error")
			if detail == "" || detail == "none" {
				if fi, ok := m.Get("failing-input"); ok && !core.IsNoneShape(fi) {
					detail = "failing-input: " + fi.String()
				}
			}
			if detail != "" {
				fmt.Fprintf(&b, "  FAIL: %s — %s\n", name, detail)
			} else {
				fmt.Fprintf(&b, "  FAIL: %s\n", name)
			}
		}
	}
	fmt.Fprintf(&b, "%d passed, %d failed", passed, failed)
	if skipped > 0 {
		fmt.Fprintf(&b, ", %d skipped", skipped)
	}
	return core.NewString(b.String())
}

// resultStringField returns the named field rendered as a string, or ""
// when absent / None.
func resultStringField(m core.ReadMap, key string) string {
	v, ok := m.Get(key)
	if !ok || core.IsNoneShape(v) {
		return ""
	}
	if s, err := v.AsConcreteString(); err == nil {
		return s
	}
	return v.String()
}

// resultBoolField returns the named Boolean field, false when absent.
func resultBoolField(m core.ReadMap, key string) bool {
	v, ok := m.Get(key)
	if !ok {
		return false
	}
	b, err := v.AsConcreteBoolean()
	return err == nil && b
}

// summary builds a {total, passed, failed} Map for quick reporting.
func (run *testRun) summary() core.Value {
	run.mu.Lock()
	defer run.mu.Unlock()
	total := len(run.results)
	failed := run.failures
	om := core.NewOrderedMap()
	om.Set("total", core.NewInteger(int64(total)))
	om.Set("passed", core.NewInteger(int64(total-failed)))
	om.Set("failed", core.NewInteger(int64(failed)))
	return core.NewMap(om)
}

// invokeSubject runs a subject word against an input list in the
// parent registry. Shared by the Atom and String overloads of
// test-invoke.
//
// The subject runs through the InvokeBody seam — the word's tokens as the
// body, the inputs as resolved stack data beneath them — rather than on a
// fresh engine of its own: on a compiled run the seam hosts the body as a
// run-time-stamped unit (the VM's token-body host), so `[3] Test.invoke
// double/q` and every `run-spec` case dispatch the subject on the VM instead
// of re-entering the tree-walker once per case (the interp-entry census's
// module-test.tsv L37/L38). A subject the stamp declines — an undefined
// word, a body the compiler cannot lower — takes the seam's interpreter path,
// which raises exactly what the fresh engine raised. Either way an error is
// the invoke's Error VALUE, never a raise.
func invokeSubject(parent *core.Registry, name string, inputArg core.Value) ([]core.Value, error) {
	inputs, err := core.RequireConcreteList(inputArg, "Test.invoke")
	if err != nil {
		return nil, err
	}
	body := core.NewList(dottedWordTokens(name))
	stack, runErr := core.InvokeBody(parent, body, inputs.Slice())
	if runErr != nil {
		return []core.Value{core.NewError(runErr)}, nil
	}
	if len(stack) == 0 {
		return []core.Value{core.NewNone()}, nil
	}
	return []core.Value{stack[len(stack)-1]}, nil
}

// dottedWordTokens returns the token sequence the engine would
// produce for a dotted reference. A plain "foo" lexes to [Word(foo)];
// "MathUtil.sqrt" lexes to [Word(MathUtil), Word(get),
// Atom(sqrt)]. Test.invoke uses this so a spec can name its
// subject as either `sqrt/q` (when the user has imported the
// module's words flat) or `MathUtil.sqrt/q` (the more common
// form, when the user has the bare module import).
func dottedWordTokens(name string) []core.Value {
	parts := strings.Split(name, ".")
	if len(parts) == 1 {
		return []core.Value{core.NewWord(name)}
	}
	out := make([]core.Value, 0, 1+2*(len(parts)-1))
	out = append(out, core.NewWord(parts[0]))
	for _, p := range parts[1:] {
		out = append(out, core.NewWord("dot"), core.NewAtom(p))
	}
	return out
}

// isTruthy mirrors the boru convention used by `if` / `and` / `or`:
// false, none and the None type literal are falsy; everything else is
// truthy. This keeps `Assert.ok` aligned with the language's other
// boolean coercion sites without introducing a new rule.
func isTruthy(v core.Value) bool {
	if core.IsNone(&v) {
		return false
	}
	if v.Parent().ConformsTo(core.TBoolean) {
		b, _ := core.AsBoolean(v)
		return b
	}
	if core.IsBareTypeNode(&v) {
		return false
	}
	return true
}

// testBoruPreamble defines canonical record types and the pure-Boru
// spec runner. It runs inside the test module's sub-registry after
// the Go natives are registered, so the `export` map references both
// Go words (test-test, test-describe, ...) and boru types (TestCase,
// TestSet, TestSpec, TestResult).
//
// Naming convention: Go words use kebab prefixes (test-X) to avoid
// colliding with user-facing names; the export map renames them to
// the dotted form (Test.test, Test.describe, Assert.equal, ...).
const testBoruPreamble = `

# ============================================================
# boru:test — Record / Table types
# ============================================================

# A single test case in a declarative spec.
# - name:    label printed in reports
# - in:      list of inputs pushed in order onto the subject's stack
# - out:     expected top-of-stack result after the subject runs
def TestCase refine Record [name:String in:List out:Any]

# A set of test cases — a Table over TestCase.
def TestSet refine Table (refine Record [name:String in:List out:Any])

# A whole spec: a named group with a subject (atom or dotted-string
# name referring to a word resolvable in the def stack at run time)
# and either inline cases or sub-specs (or both).
# - subject:  Atom or String naming the word under test. Strings
#             support dotted names like "MathUtil.sqrt" so a
#             spec can target a module export without first flat-
#             importing the word.
# - cases:    inline TestSet (may be empty)
# - subs:     list of sub-specs (may be empty)
def TestSpec refine Record [name:String subject:Any cases:List subs:List]

# ============================================================
# Property-based testing (PBT) — Stage 3
# ============================================================
# A PropertySpec describes a property to be checked against
# randomly-generated inputs. The framework runs gen runs
# times, each time with a fresh seeded rand instance bound as
# r inside the gen body; the resulting value is then fed to
# property which must return a Boolean. False or an error in
# any iteration is a failure.
#
# - name:         label for the report.
# - gen:          quoted code body that produces ONE value at
#                 stack top. Receives the iteration's rand
#                 instance via the bound name r.
# - property:     quoted code body that takes the generated
#                 value on the stack and leaves a Boolean.
# - runs:         number of random iterations (default 100).
# - seed:         base PRNG seed; iteration k uses seed+k for
#                 independent replay (default 1).
# - max-shrinks:  cap on the Stage-5 reducer's search depth
#                 (default 200; ignored before Stage 5).
def PropertySpec refine Record [
  name:String
  gen:List
  property:List
  runs:Integer
  seed:Integer
  max-shrinks:Integer
]

# Per-property outcome. The shrunk-* fields are populated by the
# Stage-5 reducer; Stage 3 mirrors the raw failing input there.
def PropertyResult refine Record [
  name:String
  ok:Boolean
  runs:Integer
  failing-input:Any
  shrunk-input:Any
  shrunk-source:String
  shrunk-cost:Integer
  error:Any
]

# Per-case outcome recorded by the runner.
def TestResult refine Record [
  name:String
  path:List
  ok:Boolean
  expected:Any
  actual:Any
  error:Any
  duration-ms:Integer
]

# ============================================================
# Helpers to construct specs declaratively
# ============================================================

# The constructors below deliberately declare [Map], NOT their record
# types (NUR069): the none-vs-Any half of that record is resolved (an
# Any field admits none at every boundary now), but the CallBoru
# asymmetry stands — a module fn's return is never checked interpreted
# (trim-only) while the compiled RET enforces the declared pattern, so
# ANY record annotation here would raise compiled-only errors for a
# non-conforming return the interpreter passes through. Check-mode
# narrowing does not need the annotation: the body residual (make's
# schema carrier / check-prop's shape ReturnsFn) surfaces through the
# declared bare Map on the plain pass (BuildFnBodyReturnsFn's
# record-residual rule, NUR068).
# (named test-case internally: 'case' is a core word and module
# preambles cannot redefine builtins; the export key stays 'case'.)
def test-case fn [[out:Any in:List name:String] [Map] [
  make TestCase {name:name in:in out:out}
]]

def spec fn [[cases:List subject:Any name:String] [Map] [
  make TestSpec {name:name subject:subject cases:cases subs:[]}
]]

def spec-with-subs fn [[subs:List cases:List subject:Any name:String] [Map] [
  make TestSpec {name:name subject:subject cases:cases subs:subs}
]]

# prop is a Go native constructor — see test-prop in the natives
# table. The bodies are NoEvalArgs-protected at the native boundary
# so list literals like [0 100 r.int] survive intact.

# run-property destructures a PropertySpec map and dispatches the
# Go-side check-prop driver. Returns the PropertyResult map.
#
# The gen/property fields are stored Quoted in the map (set by
# Test.prop), so a plain map.get retrieval preserves them as data
# rather than triggering auto-eval as they cross fn boundaries.
#
# Uses FORWARD form for the test-check-prop call so each arg fills
# the corresponding sig position directly (sig[0]=String, sig[1..2]
# =List, sig[3..5]=Integer).
def run-property fn [[| p:PropertySpec] [Map] [
  test-check-prop
    (p get "name")
    (p get "gen")
    (p get "property")
    (p get "runs")
    (p get "seed")
    (p get "max-shrinks")
]]

# ============================================================
# Pure-Boru spec runner
# ============================================================
# run-spec invokes each case's subject with the case inputs, compares
# the result to the case's "out" via deep equality, and records the
# outcome through test-record (Go). Sub-specs run recursively under a
# describe scope so their results inherit the parent spec name in the
# path column.

def run-case fn [[| subject:(Atom tor String) c:TestCase] [] [
  def in quote (c get "in")
  def expected (c get "out")
  def actual (in subject test-invoke)
  def matched (expected actual deq)
  0 None actual expected matched [] (c get "name") test-record
]]

def run-cases fn [[| subject:(Atom tor String) cases:List] [] [
  for (cases size) [
    def _i i
    def c (cases _i get)
    c subject run-case
  ] end
]]

def run-spec fn [[| s:TestSpec] [] [
  [
    def subject (s get "subject")
    def cases quote (s get "cases")
    def subs quote (s get "subs")
    cases subject run-cases
    for (subs size) [
      def _i i
      def subspec (subs _i get)
      subspec run-spec
    ] end
  ] (s get "name") test-describe
]]

# ============================================================
# Exports
# ============================================================

export "Test" {
  # types
  TestCase:        TestCase
  TestSet:         TestSet
  TestSpec:        TestSpec
  TestResult:      TestResult
  PropertySpec:    PropertySpec
  PropertyResult:  PropertyResult

  # spec constructors
  case:           test-case/v
  spec:           spec/v
  spec-with-subs: spec-with-subs/v
  prop:           test-prop/v

  # imperative API (Go)
  describe:    test-describe/v
  test:        test-test/v
  it:          test-test/v
  check-prop:  test-check-prop/v
  skip:        test-skip/v

  # accumulated results
  results:    test-results/v
  summary:    test-summary/v
  report:     test-report/v
  reset:      test-reset/v
  fail-count: test-fail-count/v

  # line coverage of a module-under-test
  cover:      test-cover/v
  coverage:   test-coverage/v

  # spec runner
  run-spec:     run-spec/v
  run-property: run-property/v
  invoke:       test-invoke/v
}

export "Assert" {
  equal:      assert-equal/v
  not-equal:  assert-not-equal/v
  ok:         assert-ok/v
  throws:     assert-throws/v
  match:      assert-match/v
}

`
