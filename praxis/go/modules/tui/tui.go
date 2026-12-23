// Package tui is boru:tui, a program's terminal: the Tier-1 raw-terminal
// words over the Terminal handle (open, close, dims, read-event,
// deliver-events, print-at, clear, show, title and bell); the widget words
// that build a view as plain data (text, rows, cols, box, list-view,
// table, input, viewport, spacer, style, edit and focusable); the app
// runtime that folds events through an app's update and renders its pure
// view (run, serve and quit); and the pure text helpers (colorize,
// strip-ansi and text-width).
//
// It is praxis's, not pure's (design/CLI-BASE-LAYER.0.md §3.3): the
// terminal is the host's. A host registers a backend on a registry
// ([RegisterHost], with a [Spec] whose Open makes a tuikit.Backend), and
// the words find it there when they run; with none registered, every word
// that needs a terminal raises no_backend, the natural state of a test
// harness and of a host without a terminal. The words that take a
// terminal over answer to the host's policy (its terminal scope), and
// serve answers to its network scope as well, before it listens.
//
// A host offers the module with a resolver:
//
//	r.Modules.Resolver = pure.NativeResolver(tui.Module())
//
// after which `import "boru:tui"` binds Tui. A registry builds the module
// at its first import, over a home registry of its own that holds the
// module's words and nothing else (pure.ModuleHome). Its words run on the
// registry of the program that calls them, so they reach that registry's
// backend, policy and processes, and an app's update and view run there.
package tui

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	netmod "github.com/boru-lang/boru/praxis/go/modules/net"
	"github.com/boru-lang/boru/praxis/go/policy"
	"github.com/boru-lang/boru/praxis/go/tuikit"
	pure "github.com/boru-lang/boru/pure/go"
)

// Tier-1 raw-terminal words for boru:tui — the executable slice of
// design/TUI.0.md §4 (Stage P1 of design/legacy/TUI-IMPLEMENTATION-PLAN.0.ignore):
//
//	open {mouse: Bool title: "…"}        -> Terminal      (terminal.open gated)
//	close <Terminal>                                       (restore; idempotent)
//	dims <Terminal>                       -> {cols rows}
//	read-event <Terminal> ({within: ms})  -> Map | None    (None on deadline)
//	print-at <Terminal> <x> <y> <text> ({style})           (offscreen grid)
//	clear <Terminal>                                       (offscreen grid)
//	show <Terminal>                                        (present the grid)
//	title <Terminal> <s>   /  bell <Terminal>
//
// The words draw into a double buffer: print-at/clear mutate an
// offscreen grid, show hands the full frame to the backend (which owns
// any diffing). The terminal itself is HOST-INJECTED via RegisterHost
// (the host-state capability pattern) — with no backend registered every
// entry word raises `no_backend`, which is the natural state of the spec
// harness and of hosts without a terminal. Error vocabulary: `closed`
// (operations on a closed Terminal or end of input), `no_backend`,
// `terminal` (backend operation failures), `tui_error` (usage).
// The app runtime (Tui.run/serve — the Tier-2 driver loop) is Stage P3+;
// nothing here starts a goroutine.

// TTerminal is the opaque terminal handle. FixedID 5011 — next free in
// the 5000-band after Socket 5009 / Listener 5010. Pinned in
// fixedid_stability_test.go.
var TTerminal = registerTuiType("Ideal/Terminal", 5011, terminalBehavior{})

func registerTuiType(path string, id int, b core.TypeBehavior) *core.Type {
	t, err := core.Builtin.RegisterType(path, id, "boru:tui", b)
	if err != nil {
		basic.RecordTypeInitError(fmt.Errorf("tui: register %s: %w", path, err))
	}
	return t
}

// termState wraps one opened backend surface: the offscreen grid the
// drawing words mutate (guarded by mu — handles are sendable, so two
// processes may hold one), and a closed latch so double-close is a no-op.
type termState struct {
	id         string
	backend    tuikit.Backend
	mu         sync.Mutex
	grid       *tuikit.Frame
	closed     atomic.Bool
	delivering atomic.Bool
}

// newTerminalValue wraps the backend b as a Terminal for a program on r,
// its ID — which the program sees (Terminal<TM_…>) — from r's stream.
func newTerminalValue(r *core.Registry, b tuikit.Backend, info tuikit.Info) core.Value {
	ts := &termState{
		id:      r.GenerateID("TM_"),
		backend: b,
		grid:    tuikit.NewFrame(info.Cols, info.Rows),
	}
	return core.NewExtension(TTerminal, ts)
}

func asTerminal(v core.Value) (*termState, bool) {
	ep, ok := v.Data().(core.ExtensionPayload)
	if !ok {
		return nil, false
	}
	ts, ok := ep.Body.(*termState)
	return ts, ok
}

func (ts *termState) close() error {
	if ts.closed.Swap(true) {
		return nil
	}
	return ts.backend.Close()
}

type terminalBehavior struct{}

func (terminalBehavior) Match(v core.Value, t *core.Type) bool {
	return core.DefaultBehavior.Match(v, t)
}

func (terminalBehavior) Equal(a, b core.Value) bool {
	ta, oka := asTerminal(a)
	tb, okb := asTerminal(b)
	if !oka || !okb {
		return core.DefaultBehavior.Equal(a, b)
	}
	return ta == tb
}

func (terminalBehavior) Format(v core.Value) string {
	if ts, ok := asTerminal(v); ok {
		state := ""
		if ts.closed.Load() {
			state = " closed"
		}
		return "Terminal<" + ts.id + state + ">"
	}
	return "Terminal"
}

// ---- host backend registration (design/TUI.0.md §4.3) ----

// Spec describes a host-provided terminal backend. Open is called
// once per Tui.open and must return a fresh (or freshly reusable)
// Backend; failures surface to the boru caller as `terminal` errors.
type Spec struct {
	// Name identifies the backend in diagnostics ("tty", "virtual", …).
	Name string
	// Open constructs the backend surface. Required.
	Open func() (tuikit.Backend, error)
}

// CapHost is the registry capability slot holding the host-registered
// terminal backend. Per-registry — no process global. One backend per
// registry (TUI.0.md §4.3); a second registration errors.
//
// A language whose module bodies run on registries of their own names
// the slot among the slots a body inherits from its importer (lang's
// ModuleInheritedCaps), so a body resolves the same backend.
const CapHost = "engine.tui.host"

type tuiHostState struct {
	mu   sync.Mutex
	spec *Spec
}

func tuiHostStateFor(r *core.Registry, create bool) *tuiHostState {
	if s, ok, _ := core.Cap[*tuiHostState](r, CapHost); ok && s != nil {
		return s
	}
	if !create {
		return nil
	}
	s := &tuiHostState{}
	_ = r.Capabilities.Set(CapHost, s)
	return s
}

// RegisterHost installs a terminal backend on reg — the embedder
// seam of design/TUI.0.md §4.3. Registration may happen before or after
// the program imports "boru:tui": the words resolve the backend at
// dispatch time, not at module build, so there is no replay step
// (register before the program runs if it loads TUI apps as file
// modules — the module sub-registry snapshots the slot at import).
func RegisterHost(reg *core.Registry, spec Spec) error {
	if spec.Name == "" {
		return fmt.Errorf("register tui backend: name must not be empty")
	}
	if spec.Open == nil {
		return fmt.Errorf("register tui backend %q: open must not be nil", spec.Name)
	}
	state := tuiHostStateFor(reg, true)
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.spec != nil {
		return fmt.Errorf("register tui backend %q: backend %q already registered", spec.Name, state.spec.Name)
	}
	state.spec = &spec
	return nil
}

func hostTuiSpec(r *core.Registry) *Spec {
	state := tuiHostStateFor(r, false)
	if state == nil {
		return nil
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	return state.spec
}

// ---- policy ----

func checkTuiPolicy(r *core.Registry, word, op string) error {
	if r == nil {
		return nil
	}
	pol := praxis.HostPolicy(r)
	if pol == nil {
		return nil
	}
	args := policy.Args{}
	if !pol.Installed("terminal") {
		return praxis.PolicyRefusal(r, word, &policy.Denied{
			Code:    policy.CodeCapabilityNotInstalled,
			Scope:   "terminal",
			Op:      op,
			Profile: pol.Name(),
			Blame:   "terminal.install=false",
			Args:    args,
		})
	}
	return praxis.PolicyRefusal(r, word, pol.Check("terminal", op, args))
}

// tuiAltScreenReserved enforces the §11.7 reservation: `alt-screen:`
// is an accepted option KEY today so the inline tier can land without
// a breaking opts change, but only the current behaviour (true, the
// alt-screen takeover) is implemented — false is declined loudly.
func tuiAltScreenReserved(mp core.ReadMap, word string, r *core.Registry) error {
	v, ok := mp.Get("alt-screen")
	if !ok {
		return nil
	}
	b, err := v.AsConcreteBoolean()
	if err != nil {
		return r.BoruError("tui_error", word+": alt-screen: must be a Boolean", word)
	}
	if !b {
		return r.BoruError("unsupported", word+": alt-screen: false (the inline tier) is reserved but not yet implemented — see TUI.0.md §9", word)
	}
	return nil
}

// mapTuiErr converts a backend failure into the `terminal` error code —
// the transport analog of boru:net's MapTransportErr vocabulary.
func mapTuiErr(r *core.Registry, word string, err error) error {
	return r.BoruError("terminal", word+": "+err.Error(), word)
}

// ---- guards and option parsing ----

func tuiTerm(args []core.Value, word string, r *core.Registry) (*termState, error) {
	ts, ok := asTerminal(args[0])
	if !ok {
		return nil, r.BoruError("tui_error", word+": expected a Terminal, got "+args[0].Parent().String(), word)
	}
	return ts, nil
}

func tuiOpenTerm(args []core.Value, word string, r *core.Registry) (*termState, error) {
	ts, err := tuiTerm(args, word, r)
	if err != nil {
		return nil, err
	}
	if ts.closed.Load() {
		return nil, r.BoruError("closed", word+": terminal is closed", word)
	}
	return ts, nil
}

// tuiOptString / tuiOptBoolean read an optional key from an options map,
// erroring on a present-but-wrong-typed value (boru:net's RecvDeadline
// convention: absent is fine, malformed is a hard error).
func tuiOptString(mp core.ReadMap, key string) (string, error) {
	v, ok := mp.Get(key)
	if !ok {
		return "", nil
	}
	s, err := v.AsConcreteString()
	if err != nil {
		return "", fmt.Errorf("%s: must be a String", key)
	}
	return s, nil
}

func tuiOptBoolean(mp core.ReadMap, key string) (bool, error) {
	v, ok := mp.Get(key)
	if !ok {
		return false, nil
	}
	b, err := v.AsConcreteBoolean()
	if err != nil {
		return false, fmt.Errorf("%s: must be a Boolean", key)
	}
	return b, nil
}

// styleFromMap projects a style map ({fg bg bold italic underline
// reverse}, TUI.0.md §3.3) onto tuikit.Style. Unknown keys are ignored;
// wrong-typed known keys are errors.
func styleFromMap(v core.Value, word string, r *core.Registry) (tuikit.Style, error) {
	st := tuikit.Style{}
	mp, _ := core.AsMap(v)
	if mp == nil {
		return st, r.BoruError("tui_error", word+": style must be a Map", word)
	}
	var err error
	if st.FG, err = tuiOptString(mp, "fg"); err == nil {
		st.BG, err = tuiOptString(mp, "bg")
	}
	if err == nil {
		st.Bold, err = tuiOptBoolean(mp, "bold")
	}
	if err == nil {
		st.Italic, err = tuiOptBoolean(mp, "italic")
	}
	if err == nil {
		st.Underline, err = tuiOptBoolean(mp, "underline")
	}
	if err == nil {
		st.Reverse, err = tuiOptBoolean(mp, "reverse")
	}
	if err != nil {
		return tuikit.Style{}, r.BoruError("tui_error", word+": "+err.Error(), word)
	}
	return st, nil
}

// eventToMap projects a decoded backend event onto the plain tagged map
// shapes of TUI.0.md §2.4 (minus `init`, which is the Tier-2 driver's).
func eventToMap(ev tuikit.Event) core.Value {
	m := core.NewOrderedMap()
	m.Set("tag", core.NewString(ev.Tag))
	switch ev.Tag {
	case "key":
		m.Set("key", core.NewString(ev.Key))
		m.Set("char", core.NewString(ev.Char))
		mods := make([]core.Value, 0, len(ev.Mods))
		for _, mod := range ev.Mods {
			mods = append(mods, core.NewString(mod))
		}
		m.Set("mods", core.NewList(mods))
	case "resize":
		m.Set("cols", core.NewInteger(int64(ev.Cols)))
		m.Set("rows", core.NewInteger(int64(ev.Rows)))
	case "mouse":
		m.Set("kind", core.NewString(ev.Kind))
		m.Set("x", core.NewInteger(int64(ev.X)))
		m.Set("y", core.NewInteger(int64(ev.Y)))
	case "paste":
		m.Set("text", core.NewString(ev.Text))
	case "focus":
		m.Set("gained", core.NewBoolean(ev.Gained))
	}
	return core.NewMap(m)
}

// ---- word handlers ----

func tuiOpenHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	if err := checkTuiPolicy(r, "open", "open"); err != nil {
		return nil, err
	}
	opts := tuikit.OpenOpts{}
	if len(args) > 0 {
		mp, _ := core.AsMap(args[0])
		if mp == nil {
			return nil, r.BoruError("tui_error", "open: options must be a Map", "open")
		}
		var err error
		if opts.Mouse, err = tuiOptBoolean(mp, "mouse"); err == nil {
			opts.Title, err = tuiOptString(mp, "title")
		}
		if err != nil {
			return nil, r.BoruError("tui_error", "open: "+err.Error(), "open")
		}
		if err := tuiAltScreenReserved(mp, "open", r); err != nil {
			return nil, err
		}
	}
	backend, info, err := acquireTuiBackend(r, "open", opts)
	if err != nil {
		return nil, err
	}
	return []core.Value{newTerminalValue(r, backend, info)}, nil
}

func tuiCloseHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	ts, err := tuiTerm(args, "close", r)
	if err != nil {
		return nil, err
	}
	if cErr := ts.close(); cErr != nil {
		return nil, mapTuiErr(r, "close", cErr)
	}
	return nil, nil
}

func tuiDimsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	ts, err := tuiOpenTerm(args, "dims", r)
	if err != nil {
		return nil, err
	}
	cols, rows, sErr := ts.backend.Size()
	if sErr != nil {
		return nil, mapTuiErr(r, "dims", sErr)
	}
	m := core.NewOrderedMap()
	m.Set("cols", core.NewInteger(int64(cols)))
	m.Set("rows", core.NewInteger(int64(rows)))
	return []core.Value{core.NewMap(m)}, nil
}

func tuiReadEventHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	ts, err := tuiOpenTerm(args, "read-event", r)
	if err != nil {
		return nil, err
	}
	if ts.delivering.Load() {
		return nil, r.BoruError("tui_error", "read-event: events are being delivered to a process (deliver-events owns the stream)", "read-event")
	}
	dur, has, dErr := netmod.RecvDeadline(args, 1)
	if dErr != nil {
		return nil, r.BoruError("tui_error", "read-event: "+dErr.Error(), "read-event")
	}
	events := ts.backend.Events()
	// The wait ends with the run's context too: it takes no step, so the
	// run's own looks at its context would never see the end.
	ended := r.RunContext().Done()
	var timeout <-chan time.Time // nil, and never ready, without a deadline
	if has {
		timer := time.NewTimer(dur)
		defer timer.Stop()
		timeout = timer.C
	}
	select {
	case ev, ok := <-events:
		if !ok {
			return nil, r.BoruError("closed", "read-event: terminal input has ended", "read-event")
		}
		return []core.Value{eventToMap(ev)}, nil
	case <-timeout:
		return []core.Value{core.NewTypeLiteral(core.TNone)}, nil
	case <-ended:
		return nil, r.RunCancelled()
	}
}

// tuiDeliverEventsHandler is the Tier-1 ACTIVE delivery mode
// (TUI.0.md §11.3 revisited, design plan follow-on): decoded events
// flow to a process mailbox instead of being pulled via read-event, so
// a Tier-1 program can fold terminal input together with its other
// messages the actor way. One delivery per terminal at a time;
// read-event declines while a delivery owns the stream. Delivery stops
// when the terminal closes (the event channel ends) or the target
// process dies (Send fails), the latter releasing the stream for a new
// deliver-events or read-event.
func tuiDeliverEventsHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	ts, err := tuiOpenTerm(args, "deliver-events", r)
	if err != nil {
		return nil, err
	}
	proc, ok := content.PidProcess(args[1])
	if !ok {
		return nil, r.BoruError("tui_error", "deliver-events: expected a Pid target, got "+args[1].Parent().String(), "deliver-events")
	}
	if !ts.delivering.CompareAndSwap(false, true) {
		return nil, r.BoruError("tui_error", "deliver-events: events are already being delivered", "deliver-events")
	}
	go func() {
		defer ts.delivering.Store(false)
		defer func() {
			if rec := recover(); rec != nil { //covergate:allow delivery-pump recover body: the loop only selects on channels and calls Process.Send, both panic-free by construction (§modules)
				_ = rec
			}
		}()
		events := ts.backend.Events()
		done := proc.Done()
		for {
			select {
			case ev, ok := <-events:
				if !ok {
					return // the terminal closed
				}
				// a send to a dead process silently drops (BEAM), so
				// liveness is watched via Done below, not the error
				_ = proc.Send(eventToMap(ev))
			case <-done:
				return // the target died: release the stream
			}
		}
	}()
	return nil, nil
}

func tuiPrintAtHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	ts, err := tuiOpenTerm(args, "print-at", r)
	if err != nil {
		return nil, err
	}
	x64, xErr := args[1].AsConcreteInteger()
	if xErr != nil {
		return nil, r.BoruError("tui_error", "print-at: x must be an Integer", "print-at")
	}
	y64, yErr := args[2].AsConcreteInteger()
	if yErr != nil {
		return nil, r.BoruError("tui_error", "print-at: y must be an Integer", "print-at")
	}
	text, tErr := args[3].AsConcreteString()
	if tErr != nil {
		return nil, r.BoruError("tui_error", "print-at: text must be a String", "print-at")
	}
	st := tuikit.Style{}
	if len(args) > 4 {
		if st, err = styleFromMap(args[4], "print-at", r); err != nil {
			return nil, err
		}
	}
	// Cells carry real terminal widths (same idiom as render.go's
	// drawText): wide runes take two columns with a Width -1
	// continuation cell, combining marks join the previous cell.
	ts.mu.Lock()
	x, y := int(x64), int(y64)
	start := x
	for _, rn := range text {
		w := tuikit.RuneWidth(rn)
		if w == 0 {
			if x-1 >= start {
				if c, ok := ts.grid.At(x-1, y); ok && c.Content != "" {
					c.Content += string(rn)
					ts.grid.Set(x-1, y, c)
				}
			}
			continue
		}
		if x+w > ts.grid.Cols {
			break
		}
		ts.grid.Set(x, y, tuikit.Cell{Content: string(rn), Width: int8(w), Style: st})
		if w == 2 {
			ts.grid.Set(x+1, y, tuikit.Cell{Content: "", Width: -1, Style: st})
		}
		x += w
	}
	ts.mu.Unlock()
	return nil, nil
}

func tuiClearHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	ts, err := tuiOpenTerm(args, "clear", r)
	if err != nil {
		return nil, err
	}
	ts.mu.Lock()
	ts.grid = tuikit.NewFrame(ts.grid.Cols, ts.grid.Rows)
	ts.mu.Unlock()
	return nil, nil
}

func tuiShowHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	ts, err := tuiOpenTerm(args, "show", r)
	if err != nil {
		return nil, err
	}
	ts.mu.Lock()
	frame := ts.grid.Clone()
	ts.mu.Unlock()
	if pErr := ts.backend.Present(frame); pErr != nil {
		return nil, mapTuiErr(r, "show", pErr)
	}
	return nil, nil
}

func tuiTitleHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	ts, err := tuiOpenTerm(args, "title", r)
	if err != nil {
		return nil, err
	}
	s, sErr := args[1].AsConcreteString()
	if sErr != nil {
		return nil, r.BoruError("tui_error", "title: expected a String", "title")
	}
	if tErr := ts.backend.SetTitle(s); tErr != nil {
		return nil, mapTuiErr(r, "title", tErr)
	}
	return nil, nil
}

func tuiBellHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	ts, err := tuiOpenTerm(args, "bell", r)
	if err != nil {
		return nil, err
	}
	if bErr := ts.backend.Bell(); bErr != nil {
		return nil, mapTuiErr(r, "bell", bErr)
	}
	return nil, nil
}

func tuiNoReturns(_ []core.Value, _ *core.Registry) []core.Value { return nil }

// tuiNatives lists everything the module's home holds: the Tier-1
// terminal words below plus the Tier-2 pure words (widgets.go) and
// the app runtime (run.go).
func tuiNatives() []core.NativeFunc {
	all := tuiTier1Natives()
	all = append(all, tuiWidgetNatives()...)
	all = append(all, tuiRunNatives()...)
	all = append(all, tuiServeNatives()...)
	all = append(all, tuiUtilNatives()...)
	return all
}

// tuiTier1Natives lists the Tier-1 raw-terminal words.
func tuiTier1Natives() []core.NativeFunc {
	T := func(ts ...*core.Type) []*core.Type { return ts }
	return []core.NativeFunc{
		{Name: "open", Signatures: []core.Signature{
			{Args: T(core.TMap), Impl: core.Go(tuiOpenHandler), Returns: T(TTerminal),
				ReturnsFn: tuiOpenMirror(), BarrierPos: -1},
		}},
		{Name: "close", Signatures: []core.Signature{
			{Args: T(TTerminal), Impl: core.Go(tuiCloseHandler), Returns: T(),
				ReturnsFn: tuiNoReturns, BarrierPos: -1},
		}},
		{Name: "dims", Signatures: []core.Signature{
			{Args: T(TTerminal), Impl: core.Go(tuiDimsHandler), Returns: T(core.TMap), BarrierPos: -1},
		}},
		{Name: "read-event", Signatures: []core.Signature{
			{Args: T(TTerminal, core.TMap), Impl: core.Go(tuiReadEventHandler), Returns: T(core.TAny), BarrierPos: -1},
			{Args: T(TTerminal), Impl: core.Go(tuiReadEventHandler), Returns: T(core.TAny), BarrierPos: -1},
		}},
		{Name: "deliver-events", Signatures: []core.Signature{
			{Args: T(TTerminal, content.TPid), Impl: core.Go(tuiDeliverEventsHandler), Returns: T(),
				ReturnsFn: tuiNoReturns, BarrierPos: -1},
		}},
		{Name: "print-at", Signatures: []core.Signature{
			{Args: T(TTerminal, core.TInteger, core.TInteger, core.TString, core.TMap),
				Impl: core.Go(tuiPrintAtHandler), Returns: T(), ReturnsFn: tuiNoReturns, BarrierPos: -1},
			{Args: T(TTerminal, core.TInteger, core.TInteger, core.TString),
				Impl: core.Go(tuiPrintAtHandler), Returns: T(), ReturnsFn: tuiNoReturns, BarrierPos: -1},
		}},
		{Name: "clear", Signatures: []core.Signature{
			{Args: T(TTerminal), Impl: core.Go(tuiClearHandler), Returns: T(),
				ReturnsFn: tuiNoReturns, BarrierPos: -1},
		}},
		{Name: "show", Signatures: []core.Signature{
			{Args: T(TTerminal), Impl: core.Go(tuiShowHandler), Returns: T(),
				ReturnsFn: tuiNoReturns, BarrierPos: -1},
		}},
		{Name: "title", Signatures: []core.Signature{
			{Args: T(TTerminal, core.TString), Impl: core.Go(tuiTitleHandler), Returns: T(),
				ReturnsFn: tuiNoReturns, BarrierPos: -1},
		}},
		{Name: "bell", Signatures: []core.Signature{
			{Args: T(TTerminal), Impl: core.Go(tuiBellHandler), Returns: T(),
				ReturnsFn: tuiNoReturns, BarrierPos: -1},
		}},
	}
}

// owner is the module's reference: the mint owner of its home.
const owner = "boru:tui"

// newHome makes the module's home: a registry that holds the given
// natives and nothing else. A variable so a test can make it fail
// (design/TEST-SEAMS.10.md).
var newHome = pure.ModuleHome

// Module returns boru:tui.
func Module() pure.NativeModule {
	return pure.NativeModule{Name: "tui", Build: build, Docs: docs(), Examples: examples()}
}

// build makes boru:tui for parent: the words in a home of their own
// behind trivial-delegation wrappers, plus the Terminal type literal (so
// `x is Tui.Terminal` works after import).
func build(parent *core.Registry) (core.ModuleDesc, error) {
	natives := tuiNatives()
	home, err := newHome(owner, natives...)
	if err != nil {
		return core.ModuleDesc{}, err
	}
	exports := pure.WrapNatives(natives, home)
	exports.Set("Terminal", core.NewTypeLiteral(TTerminal))
	return pure.NativeDesc(parent, "Tui", home, exports), nil
}
