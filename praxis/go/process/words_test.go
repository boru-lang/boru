package process

// The process and service words run as a program runs them: each row is a
// program on a registry of its own (seam5Reg), read as a spec row is read
// (rowPasses) — the result stack in canonical form, or an `ERROR:<text>` the
// error contains. Each refusal sits beside the row it protects.

import (
	"context"
	"errors"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// wordRow is one program and its expected outcome.
type wordRow struct{ src, want string }

// runWordRows runs each row on a registry of its own and shuts down the
// processes the row started.
func runWordRows(t *testing.T, rows []wordRow) {
	t.Helper()
	for _, row := range rows {
		r := seam5Reg(t)
		out, err := seam5Run(r, row.src)
		if r.Procs != nil {
			r.Procs.Shutdown()
		}
		if !rowPasses(out, err, row.want) {
			t.Errorf("%s\n  want %s\n  got  %s", row.src, row.want, outcome(out, err))
		}
	}
}

// The PROCESSES.0.md §10 worked example: a process spawned and registered
// by name, sent tagged maps by that name, answers a request with a reply
// bound through a typed slot, and the caller's receive binds the reply's
// count through its own.
func TestProcessCounterExample(t *testing.T) {
	runWordRows(t, []wordRow{{`
		def counter-loop fn [[n:Integer] [Any] [
		  receive [
		    {cmd: "inc"}            [ counter-loop (n add 1) ]
		    {cmd: "get" reply: Pid} [ send {tag: "count" count: n} reply  counter-loop n ]
		    {cmd: "stop"}           [ 0 ]
		    after 8000 [ 0 ]
		  ]
		]]
		def pid (spawn [ counter-loop 0 ])
		register "counter" pid
		send {cmd: "inc"} "counter"
		send {cmd: "inc"} "counter"
		send {cmd: "get" reply: self} "counter"
		def got (receive [ {tag: "count" count: Integer} [ count ] after 5000 [ -1 ] ])
		send {cmd: "stop"} "counter"
		got`, "2"}})
}

func TestProcessReceive(t *testing.T) {
	runWordRows(t, []wordRow{
		// An `after` clause runs its body when the deadline passes on an
		// empty mailbox…
		{`receive [ {never: 1} [ 'msg' ] after 1 [ 'timed-out' ] ]`, "'timed-out'"},
		// …and a message that arrives first takes its clause.
		{`send {never: 1} (self) receive [ {never: 1} [ 'msg' ] after 1000 [ 'timed-out' ] ]`, "'msg'"},
		// A message no clause routes is refused…
		{`send {a: 1} (self) receive [ {b: 2} [ 0 ] ]`, "ERROR:receive: message matches no clause"},
		// …and one routed to a clause whose slot it fails, with no
		// catch-all to fall to.
		{`send {cmd: "get" reply: 42} (self) receive [ {cmd: "get" reply: Pid} [ 0 ] ]`,
			"ERROR:failed its typed binding slots"},
		{`send {cmd: "get" reply: self} (self) receive [ {cmd: "get" reply: Pid} [ (typeof reply) eq Pid ] ]`, "true"},
		// A slot's type is a type the registry knows.
		{`receive [ {reply: NoSuchType} [ 0 ] after 1 [ 1 ] ]`, `ERROR:pattern field "reply" names unknown type "NoSuchType"`},
	})
}

func TestProcessSendRegisterWhereis(t *testing.T) {
	runWordRows(t, []wordRow{
		// A name no process holds drops the message: send is fire and forget.
		{`send {a: 1} "nobody-home" 'still-alive'`, "'still-alive'"},
		{`register "me" (self) send {a: 1} "me" receive [ {a: 1} [ 'by-name' ] ]`, "'by-name'"},
		{`register "me" (self) (whereis "me") eq (self)`, "true"},
		{`register "me" (self) unregister "me" (whereis "me") eq None`, "true"},
		{`unregister "nobody" (whereis "nobody") eq None`, "true"},
		// A stateful container cannot cross a process boundary, at any depth
		// of the message.
		{`send {payload: (flex [1])} (self)`, "ERROR:send: message contains a mutable Flex"},
		{`send {payload: [1]} (self) receive [ {} [ 'sent' ] ]`, "'sent'"},
	})
}

func TestProcessSpawnOptions(t *testing.T) {
	runWordRows(t, []wordRow{
		{`spawn [ 0 ] {mailbox: -1}`, "ERROR:spawn: opts.mailbox must be a non-negative Integer"},
		{`spawn [ 0 ] {overflow: "explode"}`, `ERROR:spawn: opts.overflow must be "block", "fail" or "drop", got "explode"`},
		{`(typeof (spawn [ 0 ] {mailbox: 0 overflow: "drop"})) eq Pid`, "true"},
	})
}

// A receive's wait ends with the run's context: the cancel lands before the
// wait, which meets the ended context and answers the run's cancellation —
// an ordinary error there would have the handler run.
func TestProcessReceiveEndsWithTheRun(t *testing.T) {
	r := seam5Reg(t)
	defer r.Procs.Shutdown()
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
	if _, err := ensureSelfProc(r); err != nil {
		t.Fatal(err)
	}

	out, err := run(ctx, `testcancel  do [ receive [ {a: 1} [ 0 ] ] ] error [ testtrapped ]`)
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "cancelled" || !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want cancelled", err)
	}
	if out != nil || trapped != 0 {
		t.Fatalf("the run went on past the cancelled receive: answered %v, trapped %d", out, trapped)
	}

	// Positive twin: under a context that lives, the same receive takes the
	// message waiting for it.
	if err := r.Proc.Send(svcCoverMap("a", core.NewInteger(1))); err != nil {
		t.Fatal(err)
	}
	if out, err := run(context.Background(), `do [ receive [ {a: 1} [ 7 ] ] ] error [ testtrapped ]`); err != nil ||
		core.Canon(out) != "7" || trapped != 0 {
		t.Fatalf("a receive under a live context: %v / %v, trapped %d", out, err, trapped)
	}
}

// ---- services ----

func TestServiceHandlers(t *testing.T) {
	const counter = `def svc (service {n: 0}) add {op:"bump"} ([req:Map state:Any] => [ state set n (state.n add 1) drop state.n ]) svc `
	runWordRows(t, []wordRow{
		// A handler is a function.
		{`def svc (service {}) add {op:"x"} "not-a-fn" svc`, "ERROR:add: handler must be a function, got ProperString"},
		{`def svc (service {}) wrap 42 svc`, "ERROR:wrap: handler must be a function, got Integer"},
		// `send` dispatches as `call` does and discards the reply.
		{counter + `send {op:"bump"} svc (state-of svc).n`, "1"},
		{counter + `call {op:"bump"} svc`, "1"},
		// `call`'s options are advisory in-process.
		{counter + `call {op:"bump"} svc {timeout: 5}`, "1"},
		// A wrap runs around every dispatch, outermost.
		{`def svc (service {hits: 0}) add {op:"a"} ([req:Map state:Any] => [ 'A' ]) svc
		  wrap ([req:Map state:Any prior:Any] => [ state set hits (state.hits add 1) drop (prior req) ]) svc
		  [ (call {op:"a"} svc) (call {op:"a"} svc) (state-of svc).hits ]`, "['A' 'A' 2]"},
	})
}

// A handler's typed binding slots decide whether it takes a request routing
// reached: a declining one falls back to a slot-free catch-all, or refuses;
// a request `prior` hands on is held to the slots of the handler it
// reaches; and the reply is the handler's last result.
func TestServiceBindingSlots(t *testing.T) {
	const typed = `def svc (service {}) add {cmd: "get" n: Integer} ([r:Map s:Any] => ['typed']) svc `
	runWordRows(t, []wordRow{
		{typed + `add {} ([r:Map s:Any] => ['any']) svc call {cmd: "get" n: "x"} svc`, "'any'"},
		{typed + `add {} ([r:Map s:Any] => ['any']) svc call {cmd: "get" n: 5} svc`, "'typed'"},
		{typed + `call {cmd: "get" n: "x"} svc`, "ERROR:call: request routed to a handler but failed its typed binding slots"},
		{`def svc (service {}) add {} ([r:Map s:Any] => [1 2]) svc call {} svc`, "2"},
		{`def svc (service {}) add {cmd: "go" n: Integer} ([r:Map s:Any] => [n]) svc
		  add {cmd: "go"} ([r:Map s:Any p:Any] => [p r]) svc call {cmd: "go" n: 1} svc`, "1"},
		{`def svc (service {}) add {cmd: "go" n: Integer} ([r:Map s:Any] => [n]) svc
		  add {cmd: "go"} ([r:Map s:Any p:Any] => [p {cmd: "go"}]) svc call {cmd: "go" n: 1} svc`,
			"ERROR:call: request passed on by prior fails the handler's typed binding slots"},
	})
}

// A handler's signature is chosen as a call's is (NUR535): a test it cannot
// read to its end — a predicate whose body walks a value one past the bound
// — is refused at `call`, for the layering signature and the plain one
// alike, where one short of the bound it answers.
func TestServiceHandlerTestPastTheBound(t *testing.T) {
	deep := func(n string) string {
		return `def x 1 for [0 ` + n + `] [ def x [x] ] def Deep fnpred v:Any [canon x drop v] def svc (service {}) `
	}
	const plain = `add {op:"x"} (fn [[req:Deep state:Any] [Any] [false] [req:Any state:Any] [Any] [true]]) svc call {op:"x"} svc`
	const layered = `add {op:"x"} (fn [[req:Deep state:Any prior:Any] [Any] [false] [req:Any state:Any] [Any] [true]]) svc call {op:"x"} svc`
	runWordRows(t, []wordRow{
		{deep("9999") + plain, "false"},
		{deep("10001") + plain, "ERROR:the value nests deeper than 10000 levels"},
		{deep("9999") + layered, "false"},
		{deep("10001") + layered, "ERROR:the value nests deeper than 10000 levels"},
	})
}

// ServiceStateOf is the state `state-of` answers, and no state for a value
// that is no Service.
func TestServiceStateOf(t *testing.T) {
	r := seam5Reg(t)
	out, err := seam5Run(r, `service {count: 10}`)
	if err != nil || len(out) != 1 {
		t.Fatalf("service: %v, %v", out, err)
	}
	state, ok := ServiceStateOf(out[0])
	if !ok || core.CanonValue(state) != "(flex {count:10})" {
		t.Errorf("ServiceStateOf = %s, %v; want (flex {count:10})", core.CanonValue(state), ok)
	}
	if _, ok := ServiceStateOf(core.NewInteger(10)); ok {
		t.Error("an Integer has a service state")
	}
}

// A call on a remote endpoint goes to its transport, with the call's options.
func TestServiceRemoteCall(t *testing.T) {
	r := seam5Reg(t)
	var gotReq, gotOpts core.Value
	ep := NewRemoteServiceValue(func(_ *core.Registry, req, opts core.Value) ([]core.Value, error) {
		gotReq, gotOpts = req, opts
		return []core.Value{core.NewString("remote-reply")}, nil
	}, nil)
	req := svcCoverMap("op", core.NewString("x"))
	opts := svcCoverMap("timeout", core.NewInteger(5))
	out, err := serviceCallHandler([]core.Value{req, ep, opts}, nil, nil, r)
	if err != nil || core.Canon(out) != "'remote-reply'" {
		t.Fatalf("remote call: %v, %v", out, err)
	}
	if core.CanonValue(gotReq) != `{op:'x'}` || core.CanonValue(gotOpts) != "{timeout:5}" {
		t.Errorf("the transport saw %s %s", core.CanonValue(gotReq), core.CanonValue(gotOpts))
	}
}
