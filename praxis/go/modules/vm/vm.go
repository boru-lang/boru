// Package vm is boru:vm, the Vm namespace: run a program's source in a
// sandbox — a registry of its own, under a policy — and read back its
// result, or parse it, or check it, without running it.
//
//	Vm.run "1 add 2"                    # 3, under the 'sandbox' profile
//	{scopes: …} "10 sub 3" Vm.run-with  # 7, under the policy given as data
//	Vm.run-sandbox "5 mul 7"            # 35, the built-in 'sandbox' profile
//	Vm.run-compute "1 add 2"            # 3, the built-in 'compute' profile
//	Vm.parse "1 add 2"                  # the quoted token list; nothing runs
//	Vm.check "1 add 2"                  # {ok: true errors: 0 warnings: 0 diagnostics: []}
//
// Vm.run-with's first position is the source and its second the policy:
// on the stack the source is on top, as above, and written after the word
// the source comes first — `Vm.run-with "10 sub 3" {scopes: …}`.
//
// A sandbox is a registry of the language, and which language is its
// host's to say: [Module] takes a [Host], which builds the registry each
// sandbox runs on under the policy the sandbox is given. The module wires
// it to the importing program — the importer's parser, its count of
// nested evaluations and the hooks that observe its run — and runs the
// source there. Whatever policy the sandbox is given is composed with the
// importer's (praxis.HostPolicy), so every check in the sandbox must pass
// both: a sandbox cannot grant what its importer is denied. Sandboxes nest
// as deep as the composed policy allows (limits.maxSubEngineDepth, 8 where
// none is set), and a sandbox cannot exit its host: an exit its program
// asks for is an error at the boundary.
//
// A sandbox reaches what the program that runs it reaches, less what its
// policy leaves out, and never more. The registry its host builds comes
// with the host's own file operations, streams, clock and transport; the
// module puts in their place the ones of the registry running the word
// (praxis/go/loader's Lend): its file access as it stands, under the
// sandbox's policy; its streams and the one reader over its input; its
// clock and HTTP transport; its formats; and a table store only where it
// has one. So the files a host gives a program, a mount, the program's
// in-memory file system and the model a check runs a module body's writes
// in are the sandbox's files too. A sandbox has no environment, no script
// arguments and no terminal but what its host builds it with.
//
// A host offers the module with a resolver:
//
//	r.Modules.Resolver = pure.NativeResolver(vm.Module(vm.Host{Sandbox: build}))
//
// after which `import "boru:vm"` binds Vm. The module's Go words live on
// a home of their own (pure.ModuleHome); the source a sandbox runs runs on
// the registry the host built for it.
package vm

import (
	"fmt"

	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/loader"
	"github.com/boru-lang/boru/praxis/go/policy"
	pure "github.com/boru-lang/boru/pure/go"
)

// Host is the language a sandbox runs, as its host lends it.
type Host struct {
	// Sandbox builds the registry a sandbox runs on: a registry of the
	// language as the host builds one for a program, under pol (nil for
	// none: the host's default), offering the host's modules to `import`
	// (Modules.Resolver). The policy is installed on it
	// (praxis.SetHostPolicy) before any capability a policy wraps. The
	// module gives it the importer's parser, nests it under the registry
	// running the word, lends it what that registry reaches in place of
	// what it was built with (praxis/go/loader's Lend: file access under
	// pol, streams, the reader over the input, clock, HTTP transport,
	// formats, a table store only where that registry has one), hands it
	// the hooks that observe the importer's run (core's
	// Registry.InheritObserveHooks) and marks it ready, refusing it if
	// that leaves it with an error (core's Registry.Err), then gives it
	// its root context. A registry the host has already marked ready and
	// given its root context is left as it is. An error is the sandbox's
	// refusal.
	//
	// The kernel holds the words a sandbox runs to pol; its imports are
	// the resolver's to admit. A resolver that reads the registry's policy
	// holds them to pol's modules scope too (lang's does); one that does
	// not, such as pure.NativeResolver, admits every module it offers, and
	// what those modules' words may do is then left to the checks the
	// words make.
	Sandbox func(pol policy.Policy) (*core.Registry, error)
}

// Module returns boru:vm, its sandboxes built by h. The module is refused
// at its import where h lends no sandbox, or where the importer has no
// parser to read a sandbox's source with.
func Module(h Host) pure.NativeModule {
	return pure.NativeModule{
		Name:     "vm",
		Build:    func(parent *core.Registry) (core.ModuleDesc, error) { return build(h, parent) },
		Docs:     docs(),
		Examples: examples(),
	}
}

// build makes boru:vm for parent, the importing registry: its natives on a
// home of their own, each exported by a wrapper under Vm.
func build(h Host, parent *core.Registry) (core.ModuleDesc, error) {
	if h.Sandbox == nil {
		return core.ModuleDesc{}, fmt.Errorf("vm: the host lends no sandbox")
	}
	if parent.ParseFunc == nil {
		return core.ModuleDesc{}, fmt.Errorf("vm: parser not configured")
	}
	return pure.BuildNative(parent, "boru:vm", "Vm", natives(h, parent), func(home *core.Registry) *core.OrderedMap {
		// vm-run-with takes code + policy map. Its wrapper uses TAny params
		// (rather than the underlying TString + TMap signature) because the
		// dotted-form dispatch via `Vm.run-with` matches against the FnDef's
		// own signature, and we want the dotted form to dispatch against
		// any-typed args (the native validates types itself). It is the one
		// stack-only wrapper (BarrierPos 0).
		runWithSig := pure.TypeSig([]*core.Type{core.TAny, core.TAny}, core.TAny)
		runWithSig.StackOnly = true

		exports := core.NewOrderedMap()
		exports.Set("run", pure.WrapTyped("vm-run", home, core.TAny, core.TString))
		exports.Set("run-with", pure.Wrap("vm-run-with", home, runWithSig))
		exports.Set("run-sandbox", pure.WrapTyped("vm-run-sandbox", home, core.TAny, core.TString))
		exports.Set("run-compute", pure.WrapTyped("vm-run-compute", home, core.TAny, core.TString))
		exports.Set("parse", pure.WrapTyped("vm-parse", home, core.TAny, core.TString))
		exports.Set("check", pure.WrapTyped("vm-check", home, core.TAny, core.TString))
		return exports
	})
}

// natives builds the module's words. Each run word:
//
//  1. Resolves the policy (a built-in profile, or one built from the
//     supplied map).
//  2. Composes it with the importer's, so the sandbox can grant itself
//     nothing the importer is denied.
//  3. Has the host build a registry under the composed policy.
//  4. Parses the source with the importer's parser.
//  5. Runs it on a fresh engine.
//  6. Returns the last value on the residual stack to the caller.
//
// The handlers are closures over parent, the importing registry, for its
// policy and its parser.
func natives(h Host, parent *core.Registry) []core.NativeFunc {
	return []core.NativeFunc{
		{
			Name: "vm-run",
			Signatures: []core.Signature{{
				Args: []*core.Type{core.TString},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, caller *core.Registry) ([]core.Value, error) {
					code, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					pol, err := policyLoad("sandbox")
					if err != nil {
						return nil, fmt.Errorf("running Vm.run: load sandbox: %w", err)
					}
					return runInSubEngine(h, parent, caller, "Vm.run", code, pol)
				}),
				Returns:    []*core.Type{core.TAny},
				BarrierPos: -1,
			}},
		},
		{
			Name: "vm-run-sandbox",
			Signatures: []core.Signature{{
				Args: []*core.Type{core.TString},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, caller *core.Registry) ([]core.Value, error) {
					code, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					pol, err := policyLoad("sandbox")
					if err != nil {
						return nil, fmt.Errorf("running Vm.run-sandbox: %w", err)
					}
					return runInSubEngine(h, parent, caller, "Vm.run-sandbox", code, pol)
				}),
				Returns:    []*core.Type{core.TAny},
				BarrierPos: -1,
			}},
		},
		{
			Name: "vm-run-compute",
			Signatures: []core.Signature{{
				Args: []*core.Type{core.TString},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, caller *core.Registry) ([]core.Value, error) {
					code, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					pol, err := policyLoad("compute")
					if err != nil {
						return nil, fmt.Errorf("running Vm.run-compute: %w", err)
					}
					return runInSubEngine(h, parent, caller, "Vm.run-compute", code, pol)
				}),
				Returns:    []*core.Type{core.TAny},
				BarrierPos: -1,
			}},
		},
		{
			// vm-parse — boru source → inspectable structure, a step
			// below Vm.run: parse and return the token/value sequence
			// as a QUOTED list (it never auto-evaluates), without
			// running anything. The element shapes are the engine's
			// own parse values (words, literals, structural markers)
			// and are implementation-defined for now — see
			// design/legacy/PARSING.10.ignore §3. Parse errors raise
			// [boru/parse_error] with the same message the CLI prints.
			Name: "vm-parse",
			// Pure parse of the literal (see Debug.parse): the dry-pass
			// mirror flags top-level malformed source at check time.
			Signatures: func() []core.Signature {
				h := func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
					code, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					tokens, perr := parent.ParseFunc(code)
					if perr != nil {
						return nil, r.BoruError("parse_error",
							fmt.Sprintf("Vm.parse: %v", perr), "Vm.parse")
					}
					lst := core.NewList(tokens)
					core.SetQuoted(&lst, true)
					return []core.Value{lst}, nil
				}
				return []core.Signature{{
					Args:       []*core.Type{core.TString},
					Impl:       core.Go(h),
					ReturnsFn:  check.DryPassReturns(h, core.TList),
					Returns:    []*core.Type{core.TList},
					BarrierPos: -1,
				}}
			}(),
		},
		{
			Name: "vm-run-with",
			Signatures: []core.Signature{{
				Args: []*core.Type{core.TString, core.TMap},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, caller *core.Registry) ([]core.Value, error) {
					code, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					pol, err := policyFromMapValue(args[1])
					if err != nil {
						if core.IsValueTooDeep(err) {
							return nil, err
						}
						return nil, fmt.Errorf("running Vm.run-with: %w", err)
					}
					return runInSubEngine(h, parent, caller, "Vm.run-with", code, pol)
				}),
				Returns:    []*core.Type{core.TAny},
				BarrierPos: -1,
			}},
		},
		{
			// vm-check — static type-check WITHOUT running. Returns a result
			// map { ok, errors, warnings, diagnostics } describing what the
			// checker found; it never raises for ill-typed or malformed input
			// (a syntax error rides back as one error-severity diagnostic), so
			// callers get one uniform shape to inspect.
			Name: "vm-check",
			Signatures: []core.Signature{{
				Args: []*core.Type{core.TString},
				Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, caller *core.Registry) ([]core.Value, error) {
					code, err := args[0].AsConcreteString()
					if err != nil {
						return nil, err
					}
					res, err := checkInSubEngine(h, parent, caller, code)
					if err != nil {
						return nil, err
					}
					return []core.Value{res}, nil
				}),
				Returns:    []*core.Type{core.TMap},
				ReturnsFn:  checkReportReturns,
				BarrierPos: -1,
			}},
		},
	}
}

// checkReportReturns surfaces the FIXED report shape the word always
// builds (checkResultValue) as record-schema carriers, so field reads
// (`(Vm.check src).ok`) narrow instead of ending dynamic(Any). All claims
// are dynamic (gradual); diagnostics stays a plain List and sites a plain
// Map — their interiors are value-dependent.
func checkReportReturns(_ []core.Value, _ *core.Registry) []core.Value {
	fields := core.NewOrderedMap()
	fields.Set("ok", core.NewTypeLiteral(core.TBoolean))
	fields.Set("errors", core.NewTypeLiteral(core.TInteger))
	fields.Set("warnings", core.NewTypeLiteral(core.TInteger))
	fields.Set("diagnostics", core.NewTypeLiteral(core.TList))
	return []core.Value{core.NewDynamicCarrierValue(core.NewRecordType(fields))}
}

// runInSubEngine has h build a registry under pol, parses src with the
// parent's parse func, runs it, and returns the last residual stack value
// to the parent. The parent's policy is composed with pol so every check
// in the sub-engine must pass BOTH layers — the sub-engine cannot grant
// anything the parent denies, regardless of how pol's rules are written.
//
// This replaces the earlier rule-comparison RequireSubset check, which
// only inspected scope defaults and could be bypassed by a parent policy
// with default-allow plus a specific deny rule (see PR #99 review
// feedback). Composing structurally is sound because it routes every
// dispatch through both policies — there is no path for a child rule to
// lift a parent deny.
//
// caller is the registry whose engine is running the word — parent itself
// in the importing program, a fork of it in an `await` branch. What the
// sandbox nests is counted on caller's stack, and its depth read there.
func runInSubEngine(h Host, parent, caller *core.Registry, word, src string, pol policy.Policy) ([]core.Value, error) {
	effective := pol
	if parentPol := praxis.HostPolicy(parent); parentPol != nil {
		effective = policy.Compose(parentPol, pol)
	}
	if err := enterSandbox(caller, word, effective); err != nil {
		return nil, err
	}
	defer caller.LeaveSandbox()
	subReg, err := sandbox(h, parent, caller, effective)
	if err != nil {
		return nil, err
	}

	tokens, err := parent.ParseFunc(src)
	if err != nil {
		return nil, fmt.Errorf("vm: parse: %w", err)
	}
	subReg.Source = src
	// The composed policy is enforced per dispatch by the tree-walker's
	// policyGateWord.
	eng := core.NewTop(subReg)
	eng.SetSource(src)
	stack, err := eng.Run(tokens)
	if err != nil {
		// An `IO.exit` raised INSIDE the sub-engine must not escape as an
		// exit request: the driver at the top would honour it and terminate
		// the HOST process, so `Vm.run-sandbox` would be a sandbox escape —
		// the one thing it exists to prevent. Convert it to an ordinary
		// error at the boundary. The code survives in the message so the
		// caller can still see what the sub-program asked for; it just has
		// no authority to make it happen.
		if code, isExit := core.ExitCode(err); isExit {
			return nil, fmt.Errorf("vm: sub-program requested exit with code %d "+
				"(a sub-engine cannot exit its host)", code)
		}
		return nil, err
	}
	if len(stack) == 0 {
		return []core.Value{core.NewNone()}, nil
	}
	// Return the last value as the result on the parent stack.
	return []core.Value{stack[len(stack)-1]}, nil
}

// enterSandbox counts one more sandbox in progress on caller's stack, or
// refuses it with evaluation_limit where the policy the sandbox would run
// under allows no more: limits.maxSubEngineDepth, 8 where no policy on the
// way down sets one (policy.DefaultMaxSubEngineDepth). On nil the caller
// owes a LeaveSandbox.
//
// The limit is the composed policy's, so it is the smallest any enclosing
// sandbox was given: a sandbox can lower the depth left for what it runs
// and cannot raise it. It was declared, composed and displayed from the
// start, and read nowhere — a program that ran itself in a sandbox, with
// the grant to do so again, was 2,366 sandboxes deep and held 5.9 GB when
// it was stopped by hand (NUR536). A sandbox is a registry of its own,
// about 1.6 MB, so the kernel's count of runs is no bound on it in time.
//
// The depth is the stack's (core's nesting_levels.go): shared by a sandbox
// with what it runs, handed on to an `await` branch, and not to a timer's
// body, which runs when the sandbox that set it is done.
func enterSandbox(caller *core.Registry, word string, pol policy.Policy) error {
	limit := policy.DefaultMaxSubEngineDepth
	if pol != nil {
		limit = pol.Limits().MaxSubEngineDepth
	}
	if depth := caller.SandboxDepth(); depth >= limit {
		// The count's refusal (core's RefuseLevel): it leaves through every
		// sandbox on the way out as the one error, whatever word ran each.
		return caller.RefuseLevel(
			fmt.Sprintf("%s: sandbox nested %d deep — the policy allows %d (limits.maxSubEngineDepth)",
				word, depth+1, limit),
			word,
			"check for a program that runs itself in a sandbox; the limit is the smallest limits.maxSubEngineDepth "+
				"of the policies on the way down, and a policy that sets none sets "+
				fmt.Sprint(policy.DefaultMaxSubEngineDepth))
	}
	caller.EnterSandbox()
	return nil
}

// sandbox has h build a sandbox's registry under pol and wires it to the
// importing program: the parent's parser, the caller's count of nested
// evaluations, what the caller reaches and the parent's observe hooks;
// then marks it ready, refusing it where that leaves it with an error, and
// gives it its root context — both of which do nothing to a registry the
// host has already readied. Shared by run and check so the two stay
// configured identically — only what they DO with the registry differs.
func sandbox(h Host, parent, caller *core.Registry, pol policy.Policy) (*core.Registry, error) {
	subReg, err := h.Sandbox(pol)
	if err != nil {
		return nil, fmt.Errorf("vm: init sub-engine: %w", err)
	}
	subReg.SetParseFunc(parent.ParseFunc)
	// The sub-program runs inside the word that asked for it — on the
	// caller's goroutine, further down its stack — so what it nests is
	// counted where the caller's nesting is, and a program that reaches the
	// sub-engine word again from inside one is one recursion, not a fresh
	// allowance a level (core's evalstack.go). The caller, not the registry
	// that imported boru:vm: in an `await` branch the two are different
	// registries on different goroutines, and counting a branch's sandbox
	// on the importer's count wrote one count from two goroutines.
	subReg.NestUnder(caller)
	// The host built the registry as it builds a program's, with file
	// operations, streams, a clock and a transport of its own. The
	// sandbox takes the caller's instead, its file access under pol: what
	// a host or the program itself has put between the program and the
	// system is between the sandbox and the system too. The caller, as
	// above: an `await` branch writes to streams of its own.
	loader.Lend(subReg, caller)
	// A coverage run armed on the parent records the sub-engine's rows too.
	subReg.InheritObserveHooks(parent)
	subReg.MarkReady()
	if err := subReg.Err(); err != nil {
		return nil, fmt.Errorf("vm: init sub-engine: %w", err)
	}
	subReg.InitRootContext()
	return subReg, nil
}

// checkInSubEngine runs src through the static type-checker in a fresh
// sub-engine WITHOUT executing it, and returns a result map
// { ok, errors, warnings, diagnostics }. Diagnostics are reported as data
// rather than raised, so an ill-typed or malformed program yields a
// well-formed result the caller can inspect.
//
// The check runs under the PARENT's effective policy (not the sandbox
// profile Vm.run defaults to): the useful question is "does this check out
// under MY capabilities", and it stays safe because the sub-engine can
// never exceed the parent's policy and check mode suppresses every
// side-effecting handler anyway (only def/import/type/macro run for real).
//
// A check is a sandbox for depth, as a run is: it builds the same registry
// and runs what the check pass runs for real (enterSandbox).
func checkInSubEngine(h Host, parent, caller *core.Registry, src string) (core.Value, error) {
	pol := praxis.HostPolicy(parent)
	if err := enterSandbox(caller, "Vm.check", pol); err != nil {
		return core.Value{}, err
	}
	defer caller.LeaveSandbox()
	subReg, err := sandbox(h, parent, caller, pol)
	if err != nil {
		return core.Value{}, err
	}
	tokens, perr := parent.ParseFunc(src)
	if perr != nil {
		// A syntax error is itself a check finding, not a raised error:
		// surface it as one error-severity diagnostic so callers get the
		// same shape they get for a type error.
		return checkResultValue(false, []core.CheckDiagnostic{{
			Code: "parse_error", Detail: perr.Error(), Severity: core.SeverityError,
		}}), nil
	}
	subReg.Source = src
	defer subReg.Check.Begin()()
	eng := core.NewTop(subReg)
	eng.SetSource(src)
	_, runErr := eng.Run(tokens)
	subReg.RescueForwardRefDiagnostics()
	subReg.Check.EmitUnusedDefDiagnostics()

	diags := subReg.Check.Diagnostics
	// A hard check error that left no diagnostic still reports ok:false with
	// a synthesized entry so the result is never silently empty.
	if runErr != nil && len(diags) == 0 {
		diags = []core.CheckDiagnostic{{
			Code: "check_error", Detail: runErr.Error(), Severity: core.SeverityError,
		}}
	}
	ok := runErr == nil
	for _, d := range diags {
		if d.Severity == core.SeverityError {
			ok = false
		}
	}
	return checkResultValue(ok, diags), nil
}

// checkResultValue builds the { ok, errors, warnings, diagnostics } map
// Vm.check returns. Each diagnostic is a map
// { code, detail, word, row, col, severity }.
func checkResultValue(ok bool, diags []core.CheckDiagnostic) core.Value {
	errors, warnings := 0, 0
	list := make([]core.Value, 0, len(diags))
	for _, d := range diags {
		switch d.Severity {
		case core.SeverityError:
			errors++
		case core.SeverityWarning:
			warnings++
		}
		dm := core.NewOrderedMap()
		dm.Set("code", core.NewString(d.Code))
		dm.Set("detail", core.NewString(d.Detail))
		dm.Set("word", core.NewString(d.Word))
		dm.Set("row", core.NewInteger(int64(d.Row)))
		dm.Set("col", core.NewInteger(int64(d.Col)))
		dm.Set("severity", core.NewString(severityString(d.Severity)))
		list = append(list, core.NewMap(dm))
	}
	m := core.NewOrderedMap()
	m.Set("ok", core.NewBoolean(ok))
	m.Set("errors", core.NewInteger(int64(errors)))
	m.Set("warnings", core.NewInteger(int64(warnings)))
	m.Set("diagnostics", core.NewList(list))
	return core.NewMap(m)
}

// severityString renders a CheckSeverity for the result map, mapping the
// empty (unset) severity to "info" — the same default lang.CheckSummary
// applies when tallying.
func severityString(s core.CheckSeverity) string {
	if s == "" {
		return "info"
	}
	return string(s)
}

// policyFromMapValue converts a boru Map value (as received in a
// Vm.run-with arg) into a policy.Policy. A map nested past
// core.MaxValueDepth, or one that holds itself, has no Go form, and is
// refused (`evaluation_limit`): never read as an empty policy, which
// allows everything.
func policyFromMapValue(v core.Value) (policy.Policy, error) {
	if !core.IsConcrete(&v) {
		return nil, fmt.Errorf("policy map cannot be a type literal or carrier")
	}
	if _, err := core.RequireConcreteMap(v, "Vm.run-with policy"); err != nil {
		return nil, err
	}
	// Convert the boru map to a generic map[string]any for the policy loader.
	// RequireConcreteMap has already established that v is a concrete map
	// backed by an OrderedMap payload, so the conversion, where it is not
	// refused, yields a map[string]any (see pure.ValueToAnyStrict's TMap
	// arm) — the assertion cannot fail, so no unreachable error arm is left
	// to guard (ADR-005).
	a, err := pure.ValueToAnyStrict(v, "Vm.run-with")
	if err != nil {
		return nil, err
	}
	asMap, _ := a.(map[string]any)
	return policy.FromMap(asMap)
}
