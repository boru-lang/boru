package process

// Coverage for process.go (design/TEST-SEAMS.10.md discipline): direct handler calls with crafted args drive the error arms
// the boru surface cannot reach deterministically (runtime shutdown, full
// mailboxes, crafted payloads), and seam5Run drives the clause-parsing and
// routing arms from source. Per lang/go/CLAUDE.md every negative case is
// paired with the positive behaviour it protects.

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

func wantProcErr(t *testing.T, err error, sub string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), sub) {
		t.Fatalf("want error containing %q, got %v", sub, err)
	}
}

// procCoverClauses builds a well-formed `receive` clause list —
// [{cmd:"x"} [1]] — for driving receiveHandler past the parse phase.
func procCoverClauses() core.Value {
	om := core.NewOrderedMap()
	om.Set("cmd", core.NewString("x"))
	return core.NewList([]core.Value{core.NewMap(om), core.NewList([]core.Value{core.NewInteger(1)})})
}

// ---- Pid type registration + behavior ----

func TestProcessCoverRegisterPidTypeDuplicate(t *testing.T) {
	saved := basic.SwapTypeInitErrs(nil)
	t.Cleanup(func() { basic.SwapTypeInitErrs(saved) })
	if tt := content.RegisterPidType(); tt != nil {
		t.Fatalf("duplicate Ideal/Pid registration must return nil, got %v", tt)
	}
	err := basic.TypeInitError()
	if err == nil || !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("expected already-registered init error, got %v", err)
	}
}

func TestProcessCoverPidBehaviorFormatEqual(t *testing.T) {
	rt := core.NewProcessRuntime()
	p1 := core.NewProcess(rt, 4, core.OverflowBlock)
	p2 := core.NewProcess(rt, 4, core.OverflowBlock)
	b := content.PidBehavior{}

	if got := b.Format(content.NewPid(p1)); !strings.HasPrefix(got, "Pid<P_") {
		t.Errorf("Format(pid) = %q, want a Pid<P_…> rendering", got)
	}
	// A Pid-typed value with no process handle (the bare type literal)
	// falls back to the plain type name.
	if got := b.Format(core.NewTypeLiteral(content.TPid)); got != "Pid" {
		t.Errorf("Format(type literal) = %q, want \"Pid\"", got)
	}

	if !b.Equal(content.NewPid(p1), content.NewPid(p1)) {
		t.Error("two handles to the same process must be Equal")
	}
	if b.Equal(content.NewPid(p1), content.NewPid(p2)) {
		t.Error("handles to distinct processes must not be Equal")
	}
	if b.Equal(content.NewPid(p1), core.NewInteger(1)) {
		t.Error("pid vs non-pid must fall to the default Equal (false)")
	}
}

// ---- policy / runtime plumbing ----

func TestProcessCoverPolicyNilRegistry(t *testing.T) {
	if err := checkProcessPolicy(nil); err != nil {
		t.Fatalf("nil registry must allow spawn: %v", err)
	}
}

func TestProcessCoverProcRuntimeLazyCreate(t *testing.T) {
	r := &core.Registry{} // not built by core.NewRegistry: Procs starts nil
	rt := procRuntime(r)
	if rt == nil || r.Procs != rt {
		t.Fatalf("procRuntime must create and pin a runtime, got %v (Procs %v)", rt, r.Procs)
	}
	if procRuntime(r) != rt {
		t.Fatal("second procRuntime call must return the same runtime")
	}
}

func TestProcessCoverSelfLazyMainAndShutdown(t *testing.T) {
	// Positive: `self` lazily creates the implicit main process and pins it.
	r := seam5Reg(t)
	out, err := selfHandler(nil, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("self: %v / %v", out, err)
	}
	p, ok := content.AsPid(out[0])
	if !ok || r.Proc != p {
		t.Fatalf("self must return the registry's own process, got %v", out[0])
	}
	out2, err := selfHandler(nil, nil, nil, r)
	if err != nil {
		t.Fatal(err)
	}
	if p2, _ := content.AsPid(out2[0]); p2 != p {
		t.Error("repeated self must return the same process")
	}

	// Negative: a shut-down runtime refuses to create the main process.
	r2 := seam5Reg(t)
	r2.Procs.Shutdown()
	_, err = selfHandler(nil, nil, nil, r2)
	wantProcErr(t, err, "shut down")
}

// ---- spawn ----

func TestProcessCoverSpawnDeniedByPolicy(t *testing.T) {
	r, err := defaultRegistryWithPolicy(loadPolicy(t, "sandbox"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = spawnHandler([]core.Value{core.NewList([]core.Value{core.NewInteger(0)})}, nil, nil, r)
	if err == nil {
		t.Fatal("sandbox policy must deny spawn")
	}
	// The gate codes the refusal (praxis/go/policy_error.go), so what escapes
	// is a dispatchable BoruError rather than the internal *policy.Denied.
	var ae *core.BoruError
	if !errors.As(err, &ae) {
		t.Fatalf("expected a coded BoruError, got %T (%v)", err, err)
	}
}

func TestProcessCoverSpawnNonConcreteBody(t *testing.T) {
	r := seam5Reg(t)
	_, err := spawnHandler([]core.Value{core.NewTypeLiteral(core.TList)}, nil, nil, r)
	wantProcErr(t, err, "expected a concrete list")
}

func TestProcessCoverSpawnValidOpts(t *testing.T) {
	// The positive twin of TestProcessSpawnBadOptsRejected: in-range
	// mailbox and overflow opts are accepted and the body runs.
	r := seam5Reg(t)
	opts := core.NewOrderedMap()
	opts.Set("mailbox", core.NewInteger(2))
	opts.Set("overflow", core.NewString(core.OverflowDrop))
	out, err := spawnHandler([]core.Value{core.NewList([]core.Value{core.NewInteger(0)}), core.NewMap(opts)}, nil, nil, r)
	if err != nil {
		t.Fatalf("spawn with valid opts: %v", err)
	}
	p, ok := content.AsPid(out[0])
	if !ok {
		t.Fatalf("spawn must return a Pid, got %v", out)
	}
	select {
	case <-p.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("spawned body did not finish")
	}
}

func TestProcessCoverSpawnAfterShutdown(t *testing.T) {
	r := seam5Reg(t)
	r.Procs.Shutdown()
	_, err := spawnHandler([]core.Value{core.NewList([]core.Value{core.NewInteger(0)})}, nil, nil, r)
	wantProcErr(t, err, "shut down")
}

func TestProcessCoverSpawnCrashIsolation(t *testing.T) {
	// "Let it crash": a panic inside a spawned body terminates only that
	// process, reports on ErrOutput, and never reaches the host goroutine.
	r := seam5Reg(t)
	var buf bytes.Buffer
	r.ErrOutput = &buf
	r.RegisterNativeFunc(core.NativeFunc{
		Name: "cover-proc-boom",
		Signatures: []core.Signature{{
			Args: []*core.Type{},
			Impl: core.Go(func([]core.Value, map[string]core.Value, []core.Value, *core.Registry) ([]core.Value, error) {
				panic("cover-proc-boom detonated")
			}),
			Returns:    []*core.Type{},
			BarrierPos: -1,
		}},
	})
	out, err := spawnHandler([]core.Value{core.NewList([]core.Value{core.NewWord("cover-proc-boom")})}, nil, nil, r)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := content.AsPid(out[0])
	if !ok {
		t.Fatalf("spawn must return a Pid, got %v", out)
	}
	select {
	case <-p.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("crashed process did not close")
	}
	if got := buf.String(); !strings.Contains(got, "crashed") {
		t.Errorf("crash must be reported on ErrOutput, got %q", got)
	}
}

func TestProcessCoverSpawnBodyErrorReported(t *testing.T) {
	r := seam5Reg(t)
	var buf bytes.Buffer
	r.ErrOutput = &buf
	out, err := spawnHandler([]core.Value{core.NewList([]core.Value{core.NewWord("cover-no-such-word")})}, nil, nil, r)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := content.AsPid(out[0])
	if !ok {
		t.Fatalf("spawn must return a Pid, got %v", out)
	}
	select {
	case <-p.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("failing process did not close")
	}
	if got := buf.String(); !strings.Contains(got, "exited with error") {
		t.Errorf("body error must be reported on ErrOutput, got %q", got)
	}
}

// ---- send ----

func TestProcessCoverSendableViolations(t *testing.T) {
	cases := []struct {
		name string
		v    core.Value
		want string
	}{
		{"object", core.ValueOf(&core.Datum{Parent: core.TMap, Data: core.ClassInstanceInfo{}}), "Object"},
		{"table", core.ValueOf(&core.Datum{Parent: core.TMap, Data: core.TableData{}}), "Table"},
		{"flex", core.ValueOf(&core.Datum{Parent: core.TList, Data: &core.FlexListData{}}), "Flex"},
		{"store-in-list", core.NewList([]core.Value{
			core.NewInteger(1),
			core.ValueOf(&core.Datum{Parent: core.TStore, Data: &core.StoreInstanceInfo{}}),
		}), "Store"},
		{"clean-list", core.NewList([]core.Value{core.NewInteger(1), core.NewString("a")}), ""},
	}
	for _, c := range cases {
		if got, err := sendableViolation(c.v); err != nil || got != c.want {
			t.Errorf("%s: sendableViolation = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestProcessCoverSendOverloadAndShutdown(t *testing.T) {
	r := seam5Reg(t)
	rt := core.NewProcessRuntime()

	// "fail" policy on a full mailbox surfaces as the overload error.
	full := core.NewProcess(rt, 1, core.OverflowFail)
	if err := full.Send(core.NewInteger(1)); err != nil {
		t.Fatal(err)
	}
	_, err := sendHandler([]core.Value{core.NewInteger(2), content.NewPid(full)}, nil, nil, r)
	wantProcErr(t, err, "mailbox is full")

	// A blocked send that cannot make progress after runtime shutdown
	// surfaces as a generic process_error.
	blocked := core.NewProcess(rt, 1, core.OverflowBlock)
	if err := blocked.Send(core.NewInteger(1)); err != nil {
		t.Fatal(err)
	}
	rt.Shutdown()
	_, err = sendHandler([]core.Value{core.NewInteger(2), content.NewPid(blocked)}, nil, nil, r)
	wantProcErr(t, err, "shut down")
}

// A send waiting for room in a full mailbox, whose run's context ends
// meanwhile, ends the run there: it delivers nothing, and it answers the
// cancelled error rather than an error the program could trap and go on
// from. The target is a process made here, which nothing ends when the
// context does, so the send's own wake is what ends it. The "send" program
// of lang/go's TestRunContextEndsWaits waits on a process it spawned, which
// the same cancel ends: when the cancel lands before that send waits, the
// target closes first and the send is dropped, so that program reaches this
// arm only when it is quick enough.
func TestProcessCoverSendEndsWithTheRun(t *testing.T) {
	r := seam5Reg(t)
	rt := core.NewProcessRuntime()
	defer rt.Shutdown()
	full := core.NewProcess(rt, 1, core.OverflowBlock)
	if err := full.Send(core.NewInteger(1)); err != nil {
		t.Fatal(err)
	}
	r.Defs.Push("target", content.NewPid(full))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	trapped := 0
	r.Register("testcancel", core.Signature{
		Args: []*core.Type{},
		Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			cancel()
			return nil, nil
		}), BarrierPos: 0,
	})
	r.Register("testtrapped", core.Signature{
		Args: []*core.Type{},
		Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			trapped++
			return nil, nil
		}), BarrierPos: 0,
	})
	run := func(ctx context.Context, src string) ([]core.Value, error) {
		t.Helper()
		toks, err := parser.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		return core.NewTop(r).RunContext(ctx, toks)
	}

	// The run looks at its context every 1024 steps, and the few between
	// the cancel and the send pass no look: the send meets the ended
	// context in its wait. A send that answered an ordinary error there
	// would have the handler run.
	out, err := run(ctx, `testcancel  do [ send 2 target  1 ] error [ testtrapped ]`)
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "cancelled" || !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want cancelled", err)
	}
	if out != nil || trapped != 0 {
		t.Fatalf("the run went on past the cancelled send: answered %v, trapped %d", out, trapped)
	}
	if n := full.MailboxDepth(); n != 1 {
		t.Fatalf("the cancelled send delivered: the mailbox holds %d", n)
	}

	// Positive twin: under a context that lives, the same send waits for
	// room and delivers once the target takes a message.
	live, stop := context.WithCancel(context.Background())
	defer stop()
	taken := make(chan error, 1)
	go func() {
		time.Sleep(20 * time.Millisecond)
		_, _, err := full.PopFront(0, true)
		taken <- err
	}()
	if out, err := run(live, `do [ send 3 target  1 ] error [ testtrapped ]`); err != nil || len(out) != 1 {
		t.Fatalf("a send under a live context: %v / %v", out, err)
	}
	if err := <-taken; err != nil {
		t.Fatal(err)
	}
	if n := full.MailboxDepth(); n != 1 || trapped != 0 {
		t.Fatalf("the live send left %d messages (want 1), trapped %d", n, trapped)
	}
}

// ---- register / whereis ----

func TestProcessCoverRegisterErrors(t *testing.T) {
	r := seam5Reg(t)

	// A Pid-typed value with no process handle (the bare literal) is refused.
	_, err := registerHandler([]core.Value{core.NewString("cover-name"), core.NewTypeLiteral(content.TPid)}, nil, nil, r)
	wantProcErr(t, err, "expected a Pid")

	p := core.NewProcess(procRuntime(r), 4, core.OverflowBlock)
	_, err = registerHandler([]core.Value{core.NewString(""), content.NewPid(p)}, nil, nil, r)
	wantProcErr(t, err, "non-empty")

	// Positive twin: a valid registration resolves via whereis.
	if _, err := registerHandler([]core.Value{core.NewString("cover-reg"), content.NewPid(p)}, nil, nil, r); err != nil {
		t.Fatalf("valid register: %v", err)
	}
	out, err := whereisHandler([]core.Value{core.NewString("cover-reg")}, nil, nil, r)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := content.AsPid(out[0]); !ok || got != p {
		t.Fatalf("whereis must return the registered pid, got %v", out)
	}

	// RegisterName refuses after runtime shutdown.
	r2 := seam5Reg(t)
	p2 := core.NewProcess(procRuntime(r2), 4, core.OverflowBlock)
	r2.Procs.Shutdown()
	_, err = registerHandler([]core.Value{core.NewString("late"), content.NewPid(p2)}, nil, nil, r2)
	wantProcErr(t, err, "shut down")
}

// ---- receive: clause parsing ----

func TestProcessCoverReceiveClauseParseErrors(t *testing.T) {
	cases := []struct{ src, want string }{
		{`receive [ after 5 ]`, "needs <ms> and [body]"},
		{`receive [ after "soon" [ 0 ] ]`, "non-negative Integer"},
		{`receive [ after 5 6 ]`, "`after` body must be a list"},
		{`receive [ 5 [ 0 ] ]`, "expected a {pattern} map"},
		{`receive [ {a: 1} ]`, "pattern has no [body]"},
		{`receive [ {a: 1} 5 ]`, "clause body must be a list"},
		{`receive []`, "needs at least one clause"},
		{`receive [ {a: [1 2]} [ 0 ] ]`, "Scalar routing tag or a Type binding slot"},
	}
	for _, c := range cases {
		r := seam5Reg(t)
		_, err := seam5Run(r, c.src)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want error containing %q, got %v", c.src, c.want, err)
		}
	}
}

func TestProcessCoverReceiveNonConcreteClauseList(t *testing.T) {
	r := seam5Reg(t)
	_, err := receiveHandler([]core.Value{core.NewTypeLiteral(core.TList)}, nil, nil, r)
	wantProcErr(t, err, "expected a concrete list")
}

func TestProcessCoverSplitClausePattern(t *testing.T) {
	r := seam5Reg(t)

	// Non-concrete pattern map is refused.
	if _, err := splitClausePattern(r, core.NewTypeLiteral(core.TMap), "receive", "receive_error"); err == nil {
		t.Fatal("type-literal pattern must be refused")
	}

	// Positive twin: scalar tags route, type literals bind.
	om := core.NewOrderedMap()
	om.Set("cmd", core.NewString("go"))
	om.Set("reply", core.NewTypeLiteral(content.TPid))
	c, err := splitClausePattern(r, core.NewMap(om), "receive", "receive_error")
	if err != nil {
		t.Fatal(err)
	}
	if c.route["cmd"] != "go" || len(c.binds) != 1 || c.binds[0].name != "reply" {
		t.Fatalf("unexpected split: %+v", c)
	}
	if c.isCatch {
		t.Error("a clause with routing tags must not be catch-all")
	}
}

// ---- receive: routing + binding ----

func TestProcessCoverReceiveDuplicateRouteFirstWins(t *testing.T) {
	r := seam5Reg(t)
	if _, err := seam5Run(r, `send {cmd: "a"} (self)`); err != nil {
		t.Fatal(err)
	}
	out, err := seam5Run(r, `receive [ {cmd: "a"} [ "one" ] {cmd: "a"} [ "two" ] ]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("expected 1 result, got %v", out)
	}
	s, sErr := core.AsString(out[0])
	if sErr != nil || s != "one" {
		t.Errorf("first clause with identical tags must win, got %v (%v)", out[0], sErr)
	}
}

func TestProcessCoverReceiveBindFailureFallsToCatchAll(t *testing.T) {
	// Routing matches the typed clause, but the message is MISSING the
	// bound field — receive must fall back to the catch-all clause.
	r := seam5Reg(t)
	if _, err := seam5Run(r, `send {cmd: "get"} (self)`); err != nil {
		t.Fatal(err)
	}
	out, err := seam5Run(r, `receive [ {cmd: "get" reply: Pid} [ "typed" ] {} [ "fallback" ] ]`)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("expected 1 result, got %v", out)
	}
	s, sErr := core.AsString(out[0])
	if sErr != nil || s != "fallback" {
		t.Errorf("binding failure must fall to the catch-all, got %v (%v)", out[0], sErr)
	}
}

func TestProcessCoverBindClauseRefusals(t *testing.T) {
	c := recvClause{binds: []recvBind{{name: "n", t: core.TInteger}}}

	// A non-map message cannot satisfy binding slots.
	if _, ok := bindSlots(c.binds, core.NewInteger(7)); ok {
		t.Error("non-map message must refuse binding slots")
	}
	// Map-conforming value with no OrderedMap payload (AsMap returns nil).
	if _, ok := bindSlots(c.binds, core.ValueOf(&core.Datum{Parent: core.TMap, Data: core.TableData{}})); ok {
		t.Error("map-typed value without an OrderedMap payload must refuse")
	}
	// Field missing.
	missing := core.NewOrderedMap()
	missing.Set("other", core.NewInteger(1))
	if _, ok := bindSlots(c.binds, core.NewMap(missing)); ok {
		t.Error("message missing the bound field must refuse")
	}
	// Field present with the wrong type.
	wrong := core.NewOrderedMap()
	wrong.Set("n", core.NewString("x"))
	if _, ok := bindSlots(c.binds, core.NewMap(wrong)); ok {
		t.Error("field of the wrong type must refuse")
	}
	// Positive twin: matching message binds the field.
	good := core.NewOrderedMap()
	good.Set("n", core.NewInteger(3))
	binds, ok := bindSlots(c.binds, core.NewMap(good))
	if !ok || len(binds) != 1 || binds[0].name != "n" {
		t.Fatalf("matching message must bind, got %v ok=%v", binds, ok)
	}
}

// ---- receive: runtime failure arms ----

func TestProcessCoverReceiveRuntimeErrors(t *testing.T) {
	// ensureSelfProc failure: runtime already down, no main process yet.
	r1 := seam5Reg(t)
	r1.Procs.Shutdown()
	_, err := receiveHandler([]core.Value{procCoverClauses()}, nil, nil, r1)
	wantProcErr(t, err, "shut down")

	// PopFront failure: live process, but the runtime shuts down under it.
	r2 := seam5Reg(t)
	p := core.NewProcess(r2.Procs, 4, core.OverflowBlock)
	if err := r2.Procs.Insert(p); err != nil {
		t.Fatal(err)
	}
	r2.Proc = p
	r2.Procs.Shutdown()
	_, err = receiveHandler([]core.Value{procCoverClauses()}, nil, nil, r2)
	wantProcErr(t, err, "receive: ")
}
