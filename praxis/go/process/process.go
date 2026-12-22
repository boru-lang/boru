package process

import (
	"fmt"
	"sort"
	"strconv"
	"time"

	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/policy"
	"github.com/boru-lang/boru/praxis/go/process/internal/patrun"
)

// BEAM-style process words — the language surface of design/PROCESSES.0.md
// phase 1: `spawn` / `self` / `send` / `receive` / `register` / `whereis` /
// `unregister`, plus the opaque `Pid` handle type. The runtime substrate
// (ProcessRuntime, Process, the bounded mailbox) lives in core/go/process.go;
// this file owns the words: patrun clause routing for `receive`, the
// immutable-only `send` rule, and the `process`-scope capability gate on
// `spawn`.
//
// Message-passing semantics (deliberate divergences noted):
//   - Messages are DEEP-COPIED at `send` (core.CloneValue): plain List/Map
//     payloads ARE mutated in place by `set` in today's boru, so zero-copy
//     sharing across goroutines (the PROCESSES.0.md §6 aspiration) is not
//     yet safe for containers. Scalars, Bytes, and handles still share
//     (CloneValue shares immutable payloads), so the common cases stay
//     cheap. Stateful containers (Store / Object / Table / Flex / Array)
//     are REJECTED (`not_sendable`) rather than silently snapshotted.
//   - Mailboxes are BOUNDED (default 1024) with a "block" / "fail" /
//     "drop" overflow policy per spawn (SERVICES.0.md §8.1).
//   - `receive` is consume-front + patrun dispatch (no selective receive).

// InstallProcess installs the process words: spawn, self, send (to a Pid
// or to a registered name), receive, register, whereis and unregister.
// The set is installed once per registry (core's Install), under
// "praxis/process".
func InstallProcess(r *core.Registry) error {
	return r.Install("praxis/process", func(r *core.Registry) error {
		for _, n := range processNatives {
			r.RegisterNativeFunc(n)
		}
		return nil
	})
}

// processNatives is the process words.
var processNatives = []core.NativeFunc{
	{
		Name: "spawn",
		Signatures: []core.Signature{
			// spawn [body] {opts} — opts: {mailbox: Integer, overflow: "block"|"fail"|"drop"}.
			{Args: []*core.Type{core.TList, core.TMap}, Impl: core.Go(spawnHandler), Returns: []*core.Type{content.TPid},
				BarrierPos: -1, NoEvalArgs: map[int]bool{0: true}},
			// spawn [body] — start a process running body; returns its Pid.
			{Args: []*core.Type{core.TList}, Impl: core.Go(spawnHandler), Returns: []*core.Type{content.TPid},
				BarrierPos: -1, NoEvalArgs: map[int]bool{0: true}},
		},
	},
	{
		Name: "self",
		Signatures: []core.Signature{
			// self — the current process's pid (the implicit main process at top level).
			{Args: []*core.Type{}, Impl: core.Go(selfHandler), Returns: []*core.Type{content.TPid}, BarrierPos: -1},
		},
	},
	{
		Name: "send",
		Signatures: []core.Signature{
			// send <msg> <pid> — async enqueue. Statement form: returns
			// nothing (divergence from the RFC's "returns the message" —
			// sends overwhelmingly stand alone, and a returned message
			// strands on the stack).
			{Args: []*core.Type{core.TAny, content.TPid}, Impl: core.Go(sendHandler), Returns: []*core.Type{}, BarrierPos: -1},
			// send <msg> <name> — to a registered process name (String or Atom).
			{Args: []*core.Type{core.TAny, core.TString}, Impl: core.Go(sendHandler), Returns: []*core.Type{}, BarrierPos: -1},
			{Args: []*core.Type{core.TAny, core.TAtom}, Impl: core.Go(sendHandler), Returns: []*core.Type{}, BarrierPos: -1},
		},
	},
	{
		Name: "receive",
		Signatures: []core.Signature{
			// receive [ {pat} [body] … (after <ms> [body]) ] — take the front
			// mailbox message and dispatch it by clause.
			//
			// CompileRunsBodyOnRegistry (S2b, 2026-09-26): the handler runs
			// the chosen clause body on a sub-engine over the ENCLOSING
			// registry (runClauseBody → New(r).Run) in both modes, and the
			// check pass never runs it (no RunInCheck, no ReturnsFn — the
			// result is the declared Any), so the VM's run is the first run
			// and the replay-hazard screen does not apply. The recorder
			// honours the flag at the top-level statement position
			// (runsBodyOnRegistryAtModuleScope), and at a nested one only for a
			// clause list naming nothing the program or registry knows
			// (registryBodyNamesNothingKnown): inside a fn a clause body naming
			// a param used to bake as inert data and resolve the name against
			// the registry — `undefined word` compiled where the interpreter
			// answered — and now declines.
			//
			// CompileDynBody beside it (2026-09-26, the sweep's `receive` ×
			// module-export cell): a COMPUTED clause list — a module fn's
			// returned list, tokens that exist only at run time — lowers to
			// the dyn-body backstop's CALL_NATIVE under DynEnv, because the
			// handler's runtime execution (parse the clauses, pop the
			// mailbox, run the chosen body in a sub-engine over the
			// registry) IS the interpreter's; its result is the body's own
			// count, variadic. The two flags split on the operand: a literal
			// list takes the registry-body rule, a computed one the backstop.
			{Args: []*core.Type{core.TList}, Impl: core.Go(receiveHandler), Returns: []*core.Type{core.TAny},
				BarrierPos: -1, NoEvalArgs: map[int]bool{0: true}},
		},
	},
	{
		Name: "register",
		Signatures: []core.Signature{
			// register <name> <pid> — bind a name in the shared process
			// registry. Returns nothing (`spawn […] register "name"` leaves
			// the stack clean).
			{Args: []*core.Type{core.TString, content.TPid}, Impl: core.Go(registerHandler), Returns: []*core.Type{}, BarrierPos: -1},
			{Args: []*core.Type{core.TAtom, content.TPid}, Impl: core.Go(registerHandler), Returns: []*core.Type{}, BarrierPos: -1},
		},
	},
	{
		Name: "whereis",
		Signatures: []core.Signature{
			// whereis <name> — the registered Pid, or None.
			{Args: []*core.Type{core.TString}, Impl: core.Go(whereisHandler), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
			{Args: []*core.Type{core.TAtom}, Impl: core.Go(whereisHandler), Returns: []*core.Type{core.TAny}, BarrierPos: -1},
		},
	},
	{
		Name: "unregister",
		Signatures: []core.Signature{
			// unregister <name> — remove a name binding (missing names are a no-op).
			{Args: []*core.Type{core.TString}, Impl: core.Go(unregisterHandler), Returns: []*core.Type{}, BarrierPos: -1},
			{Args: []*core.Type{core.TAtom}, Impl: core.Go(unregisterHandler), Returns: []*core.Type{}, BarrierPos: -1},
		},
	},
}

// checkProcessPolicy gates `spawn` behind the `process` capability scope
// (PROCESSES.0.md §7), mirroring fetch.go::checkFetchPolicy. No policy
// installed → allow (the historical default).
func checkProcessPolicy(r *core.Registry) error {
	if r == nil {
		return nil
	}
	pol := praxis.HostPolicy(r)
	if pol == nil {
		return nil
	}
	if !pol.Installed("process") {
		return praxis.PolicyRefusal(r, "spawn", &policy.Denied{
			Code:    policy.CodeCapabilityNotInstalled,
			Scope:   "process",
			Op:      "spawn",
			Profile: pol.Name(),
			Blame:   "process.install=false",
		})
	}
	return praxis.PolicyRefusal(r, "spawn", pol.Check("process", "spawn", policy.Args{}))
}

// procRuntime returns the registry's shared process runtime, creating one
// defensively for registries not built by core.NewRegistry (test fixtures).
func procRuntime(r *core.Registry) *core.ProcessRuntime {
	if r.Procs == nil {
		r.Procs = core.NewProcessRuntime()
	}
	return r.Procs
}

// ensureSelfProc returns the process this registry's goroutine runs as,
// lazily creating the implicit main process for a top-level registry (so a
// top-level program can `self`/`receive` replies from actors it spawned —
// the PROCESSES.0.md §10 shape).
func ensureSelfProc(r *core.Registry) (*core.Process, error) {
	if r.Proc != nil {
		return r.Proc, nil
	}
	rt := procRuntime(r)
	p := core.NewProcessWithID(rt, r.GenerateID("P_"), core.DefaultMailboxBound, core.OverflowBlock)
	if err := rt.Insert(p); err != nil {
		return nil, r.BoruError("process_error", "process runtime is shut down", "self")
	}
	r.Proc = p
	return p, nil
}

func spawnHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if err := checkProcessPolicy(r); err != nil {
		return nil, err
	}
	bodyList, err := core.RequireConcreteList(args[0], "spawn")
	if err != nil {
		return nil, err
	}
	tokens := bodyList.Slice() // the spawned goroutine's own copy
	bound := core.DefaultMailboxBound
	overflow := core.OverflowBlock
	if len(args) >= 2 {
		if opts, _ := core.AsMap(args[1]); opts != nil {
			if v, ok := opts.Get("mailbox"); ok {
				n, cErr := v.AsConcreteInteger()
				if cErr != nil || n < 0 {
					return nil, r.BoruError("spawn_error", "spawn: opts.mailbox must be a non-negative Integer (0 = unbounded)", "spawn")
				}
				bound = int(n)
			}
			if v, ok := opts.Get("overflow"); ok {
				s := core.ValToString(v)
				switch s {
				case core.OverflowBlock, core.OverflowFail, core.OverflowDrop:
					overflow = s
				default:
					return nil, r.BoruError("spawn_error",
						fmt.Sprintf("spawn: opts.overflow must be %q, %q or %q, got %q",
							core.OverflowBlock, core.OverflowFail, core.OverflowDrop, s), "spawn")
				}
			}
		}
	}

	rt := procRuntime(r)
	// Fork now, on the caller's goroutine (the ForkConcurrent contract),
	// so the body runs on an isolated registry.
	fork := r.ForkConcurrent()
	fork.Output = rt.SyncOutput(r.Output)
	fork.ErrOutput = rt.SyncOutput(r.ErrOutput)
	p := core.NewProcessWithID(rt, r.GenerateID("P_"), bound, overflow)
	fork.Proc = p
	if err := rt.Insert(p); err != nil {
		return nil, r.BoruError("spawn_error", "spawn: process runtime is shut down", "spawn")
	}

	go func() {
		defer func() {
			// "Let it crash" per process: a panic or error terminates only
			// this process; the host and sibling processes are untouched.
			if rec := recover(); rec != nil {
				fmt.Fprintf(fork.ErrOutput, "[boru/process] %s crashed: %v\n", p.ID, rec)
			}
			rt.Remove(p)
			p.Close()
		}()
		_, runErr := core.New(fork).Run(tokens)
		if runErr != nil {
			fmt.Fprintf(fork.ErrOutput, "[boru/process] %s exited with error: %v\n", p.ID, runErr)
		}
	}()

	return []core.Value{content.NewPid(p)}, nil
}

func selfHandler(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	p, err := ensureSelfProc(r)
	if err != nil {
		return nil, err
	}
	return []core.Value{content.NewPid(p)}, nil
}

// resolveSendTarget resolves a Pid / registered-name target. A dead or
// unknown target returns nil — `send` is fire-and-forget (BEAM semantics).
func resolveSendTarget(r *core.Registry, v core.Value) *core.Process {
	if p, ok := content.AsPid(v); ok {
		return p
	}
	name := core.ValToString(v)
	if p, ok := procRuntime(r).Whereis(name); ok {
		return p
	}
	return nil
}

// sendableViolation walks a message value and returns the offending type
// name when it contains a stateful mutable container, or "" when the
// message is sendable. Plain List/Map are sendable (they are deep-copied
// at the boundary); Store / Object / Table / Flex nodes are declined.
//
// The walk counts its depth (value_depth.go). A flex map reads as a plain
// map here (the copy at the boundary makes it safe), so one that holds
// itself has no end: a message nested past the bound is refused with
// send's evaluation_limit, as the copy would refuse it.
func sendableViolation(v core.Value) (string, error) {
	var w valueWalk
	bad := w.sendable(v)
	if err := w.Refused("send"); err != nil {
		return "", err
	}
	return bad, nil
}

// valueWalk is one walk's count: sendable's recursive steps are its
// methods, so each continues the count of the walk that reached it (never
// a count started inside a walk; core/go/CLAUDE.md "Walking a value").
type valueWalk struct{ core.ValueWalk }

// sendable is sendableViolation at one level of its walk.
func (w *valueWalk) sendable(v core.Value) string {
	switch d := v.Data().(type) {
	case *core.StoreInstanceInfo:
		return "Store"
	case core.ClassInstanceInfo:
		return "Object"
	case core.TableData:
		return "Table"
	case *core.FlexListData:
		return "Flex"
	case core.ListPayload:
		for _, e := range d.Elems {
			if s := w.sendableIn(e); s != "" {
				return s
			}
		}
	case core.MapPayload:
		if d.M != nil {
			for _, k := range d.M.Keys() {
				e, _ := d.M.Get(k)
				if s := w.sendableIn(e); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

// sendableIn is sendable a level down: "" — the walk over — past the bound.
func (w *valueWalk) sendableIn(v core.Value) string {
	if !w.Enter() {
		return ""
	}
	s := w.sendable(v)
	w.Leave()
	return s
}

func sendHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	msg := args[0]
	bad, err := sendableViolation(msg)
	if err != nil {
		return nil, err
	}
	if bad != "" {
		return nil, r.BoruErrorHint("not_sendable",
			fmt.Sprintf("send: message contains a mutable %s, which cannot cross a process boundary", bad),
			"send", "messages must be immutable values (scalars, Bytes, plain List/Map, Pid); convert stateful containers first")
	}
	target := resolveSendTarget(r, args[1])
	if target == nil {
		return nil, nil // dead/unknown target: silently dropped
	}
	// Deep-copy at the boundary so the receiver can never observe the
	// sender mutating a shared container (see the file comment).
	copied, err := core.CloneValue(msg)
	if err != nil {
		return nil, err
	}
	// A full mailbox holds the sender no longer than its run.
	if err := target.SendContext(r.RunContext(), copied); err != nil {
		if err == core.ErrMailboxOverload {
			return nil, r.BoruError("overload", "send: target mailbox is full", "send")
		}
		if cErr := r.RunCancelled(); cErr != nil {
			return nil, cErr
		}
		return nil, r.BoruError("process_error", "send: "+err.Error(), "send")
	}
	return nil, nil
}

func registerHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	name := core.ValToString(args[0])
	p, ok := content.AsPid(args[1])
	if !ok {
		return nil, r.BoruError("process_error", "register: expected a Pid, got "+args[1].Parent().String(), "register")
	}
	if name == "" {
		return nil, r.BoruError("process_error", "register: name must be non-empty", "register")
	}
	if err := procRuntime(r).RegisterName(name, p); err != nil {
		return nil, r.BoruError("process_error", "register: "+err.Error(), "register")
	}
	return nil, nil
}

func whereisHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	name := core.ValToString(args[0])
	if p, ok := procRuntime(r).Whereis(name); ok {
		return []core.Value{content.NewPid(p)}, nil
	}
	return []core.Value{core.NewTypeLiteral(core.TNone)}, nil
}

func unregisterHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	procRuntime(r).UnregisterName(core.ValToString(args[0]))
	return nil, nil
}

// ---- receive: clause parsing + two-layer dispatch ----
//
// A clause pattern is a Map whose CONCRETE-SCALAR fields are patrun
// routing tags and whose TYPE-LITERAL fields (`reply: Pid`, `n: Integer`)
// are binding slots — once patrun routes to a clause, the message's named
// fields are type-checked against the slots and bound into the clause
// body's scope (PROCESSES.0.md §3 "clause matching: routing vs. binding").

type recvBind struct {
	name string
	t    *core.Type
}

type recvClause struct {
	route   map[string]string // scalar routing tags (patrun subject keys)
	binds   []recvBind        // name:Type binding slots
	body    []core.Value
	isCatch bool // zero routing tags (matches any message)
}

type recvAfter struct {
	ms   int64
	body []core.Value
}

// parseReceiveClauses walks the raw clause list: `{pat} [body]` pairs plus
// an optional trailing `after <ms> [body]`.
func parseReceiveClauses(r *core.Registry, list core.Value) ([]recvClause, *recvAfter, error) {
	ll, err := core.RequireConcreteList(list, "receive")
	if err != nil {
		return nil, nil, err
	}
	elems := ll.Slice()
	var clauses []recvClause
	var after *recvAfter
	for i := 0; i < len(elems); i++ {
		e := elems[i]
		// `after <ms> [body]` — the timeout clause.
		if w, ok := e.Data().(core.WordInfo); ok && w.Name == "after" {
			if i+2 >= len(elems) {
				return nil, nil, r.BoruError("receive_error", "receive: `after` needs <ms> and [body]", "receive")
			}
			ms, cErr := elems[i+1].AsConcreteInteger()
			if cErr != nil || ms < 0 {
				return nil, nil, r.BoruError("receive_error", "receive: `after` deadline must be a non-negative Integer literal", "receive")
			}
			bodyList, bErr := core.RequireConcreteList(elems[i+2], "receive")
			if bErr != nil {
				return nil, nil, r.BoruError("receive_error", "receive: `after` body must be a list", "receive")
			}
			after = &recvAfter{ms: ms, body: bodyList.Slice()}
			i += 2
			continue
		}
		// `{pattern} [body]` pair.
		if !core.IsConcrete(&e) || !e.Parent().ConformsTo(core.TMap) {
			return nil, nil, r.BoruError("receive_error",
				"receive: expected a {pattern} map (or `after`), got "+e.Parent().String(), "receive")
		}
		if i+1 >= len(elems) {
			return nil, nil, r.BoruError("receive_error", "receive: pattern has no [body]", "receive")
		}
		bodyList, bErr := core.RequireConcreteList(elems[i+1], "receive")
		if bErr != nil {
			return nil, nil, r.BoruError("receive_error", "receive: clause body must be a list", "receive")
		}
		body := bodyList.Slice()
		clause, cErr := splitClausePattern(r, e, "receive", "receive_error")
		if cErr != nil {
			return nil, nil, cErr
		}
		clause.body = body
		clauses = append(clauses, clause)
		i++
	}
	if len(clauses) == 0 && after == nil {
		return nil, nil, r.BoruError("receive_error", "receive: needs at least one clause", "receive")
	}
	return clauses, after, nil
}

// splitClausePattern splits a clause pattern map into routing tags
// (concrete Scalars) and binding slots (type literals). Anything else is
// a loud error, matching patrun's pattern strictness. It is the ONE clause
// pattern reading: `receive` (op "receive") and a service `add` (op "add")
// both call it, so a pattern means the same thing to either (NUR064). A raw
// map (receive's clause list is NoEvalArgs) spells a slot's type as a word;
// an evaluated one (add's) as a type literal.
func splitClausePattern(r *core.Registry, pat core.Value, op, code string) (recvClause, error) {
	mp, err := core.RequireConcreteMap(pat, op)
	if err != nil {
		return recvClause{}, err
	}
	c := recvClause{route: map[string]string{}}
	for _, k := range mp.Keys() {
		v, _ := mp.Get(k)
		// The clause list is NoEvalArgs (raw), so a type name in the
		// pattern map arrives as an unevaluated Word — resolve it against
		// the active type bindings/builtins (`reply: Pid`, `n: Integer`).
		if w, ok := v.Data().(core.WordInfo); ok {
			t := r.LookupTypeName(w.Name) // user `def Foo …` type bindings
			if t == nil {
				t = core.TypeNameTable()[w.Name] // builtin / external names (Pid, Integer, …)
			}
			if t != nil {
				c.binds = append(c.binds, recvBind{name: k, t: core.NodeOf(t)})
				continue
			}
			return recvClause{}, r.BoruErrorHint(code,
				fmt.Sprintf("%s: pattern field %q names unknown type %q", op, k, w.Name),
				op, "route on top-level scalar tags ({cmd: \"inc\"}); bind typed fields ({reply: Pid})")
		}
		switch {
		case core.IsConcrete(&v) && v.Parent().ConformsTo(core.TScalar):
			c.route[k] = core.ValToString(v)
		case core.IsTypeLiteral(&v):
			t := core.ValueType(v)
			if t == nil { //covergate:allow IsTypeLiteral(v) implies a bare type node, so core.ValueType returns a non-nil pointer; the t==nil default cannot fire (§native)
				t = core.TAny
			}
			c.binds = append(c.binds, recvBind{name: k, t: core.NodeOf(t)})
		default:
			return recvClause{}, r.BoruErrorHint(code,
				fmt.Sprintf("%s: pattern field %q must be a Scalar routing tag or a Type binding slot, got %s", op, k, v.Parent().String()),
				op, "route on top-level scalar tags ({cmd: \"inc\"}); bind typed fields ({reply: Pid})")
		}
	}
	c.isCatch = len(c.route) == 0
	return c, nil
}

// routeMessage picks the clause for msg: patrun most-specific-wins over
// the scalar routing tags. Returns the clause index, or -1.
func routeMessage(clauses []recvClause, msg core.Value) int {
	pm := patrun.New()
	seen := map[string]bool{}
	for idx, c := range clauses {
		sig := routeSig(c.route)
		if seen[sig] {
			continue // first clause with identical tags wins
		}
		seen[sig] = true
		h := strconv.Itoa(idx)
		pm.Add(c.route, &h)
	}
	subj := map[string]string{}
	if core.IsConcrete(&msg) && msg.Parent().ConformsTo(core.TMap) {
		if mp, _ := core.AsMap(msg); mp != nil {
			for _, k := range mp.Keys() {
				v, _ := mp.Get(k)
				if core.IsConcrete(&v) && v.Parent().ConformsTo(core.TScalar) {
					subj[k] = core.ValToString(v)
				}
			}
		}
	}
	h, found := pm.Find(subj)
	if !found || h == nil {
		return -1
	}
	idx, err := strconv.Atoi(*h)
	if err != nil { //covergate:allow patrun handles are strconv.Itoa(idx) stored by routeMessage itself, so Atoi on a returned handle cannot fail (§native)
		return -1
	}
	return idx
}

func routeSig(route map[string]string) string {
	keys := make([]string, 0, len(route))
	for k := range route {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	s := ""
	for _, k := range keys {
		s += k + "\x00" + route[k] + "\x00"
	}
	return s
}

// bindSlots type-checks and collects a clause's binding slots against the
// message. ok=false means the message does not satisfy the slots.
func bindSlots(slots []recvBind, msg core.Value) ([]recvBinding, bool) {
	if len(slots) == 0 {
		return nil, true
	}
	if !core.IsConcrete(&msg) || !msg.Parent().ConformsTo(core.TMap) {
		return nil, false
	}
	mp, _ := core.AsMap(msg)
	if mp == nil {
		return nil, false
	}
	out := make([]recvBinding, 0, len(slots))
	for _, b := range slots {
		v, ok := mp.Get(b.name)
		if !ok {
			return nil, false
		}
		if !b.t.Equal(core.TAny) && !v.Is(b.t) {
			return nil, false
		}
		out = append(out, recvBinding{name: b.name, val: v})
	}
	return out, true
}

type recvBinding struct {
	name string
	val  core.Value
}

// runClauseBody runs a clause body with the bound fields installed as
// frame bindings (shadowing, torn down afterwards).
func runClauseBody(r *core.Registry, binds []recvBinding, body []core.Value) ([]core.Value, error) {
	return withSlotBindings(r, binds, func() ([]core.Value, error) {
		return core.New(r).Run(body)
	})
}

// withSlotBindings runs code with a clause's bound fields installed as frame
// bindings (shadowing, torn down afterwards) — a receive clause's body and a
// service handler's run alike (NUR064).
func withSlotBindings(r *core.Registry, binds []recvBinding, code func() ([]core.Value, error)) ([]core.Value, error) {
	for _, b := range binds {
		core.InstallFrameBinding(r, b.name, b.val)
	}
	res, err := code()
	for i := len(binds) - 1; i >= 0; i-- {
		core.UninstallDef(r, binds[i].name)
	}
	return res, err
}

func receiveHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	clauses, after, err := parseReceiveClauses(r, args[0])
	if err != nil {
		return nil, err
	}
	p, err := ensureSelfProc(r)
	if err != nil {
		return nil, err
	}
	var msg core.Value
	var got bool
	// The wait ends with the run's context: a receive takes no step, so the
	// run's own looks at its context would never see the end.
	ctx := r.RunContext()
	if after != nil {
		msg, got, err = p.PopFrontContext(ctx, time.Duration(after.ms)*time.Millisecond, true)
	} else {
		msg, got, err = p.PopFrontContext(ctx, 0, false)
	}
	if err != nil {
		if cErr := r.RunCancelled(); cErr != nil {
			return nil, cErr
		}
		return nil, r.BoruError("process_error", "receive: "+err.Error(), "receive")
	}
	if !got {
		// Deadline passed with an empty mailbox → the `after` body.
		return runClauseBody(r, nil, after.body)
	}

	idx := routeMessage(clauses, msg)
	if idx < 0 {
		return nil, r.BoruErrorHint("no_match",
			"receive: message matches no clause: "+core.ValToString(msg),
			"receive", "add a catch-all {} clause to accept unmatched messages")
	}
	binds, ok := bindSlots(clauses[idx].binds, msg)
	if !ok {
		// Routing matched but a binding slot declined (missing field or
		// type mismatch) — fall back to a catch-all clause if one exists.
		fell := false
		for i, c := range clauses {
			if c.isCatch && len(c.binds) == 0 && i != idx {
				idx, binds, fell = i, nil, true
				break
			}
		}
		if !fell {
			return nil, r.BoruErrorHint("no_match",
				"receive: message routed to a clause but failed its typed binding slots: "+core.ValToString(msg),
				"receive", "binding slots ({reply: Pid}) require the field present and of the slot type")
		}
	}
	return runClauseBody(r, binds, clauses[idx].body)
}
