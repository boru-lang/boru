package host

import (
	"context"
	"fmt"
	"io"
	"slices"

	core "github.com/boru-lang/boru/core/go"
)

// Spec is the shape of a host word's call: the types of its arguments, in
// the order they are written, and what it gives back. Args makes one, and
// its methods add the rest; each returns the changed Spec, so a declaration
// reads as one line:
//
//	host.Args(core.TString).Returns(core.TString)
//	host.Args(core.TAny, core.TAtom).Quote(1).Optional(0).Returns(core.TAny)
type Spec struct {
	args    []*core.Type
	returns []*core.Type
	quoted  []int
	// optional is the position that may be left out, when skips is set.
	optional int
	skips    bool
}

// Args is the Spec of a word that takes arguments of the given types, in
// that order, and gives nothing back. With no types it is a word that
// takes none.
func Args(types ...*core.Type) Spec {
	return Spec{args: slices.Clone(types)}
}

// Returns says the word gives back values of the given types, in that
// order — the values its handler passes to Call.Return. The static check
// types a call by them, and a handler that gives back another number of
// values fails the call.
func (s Spec) Returns(types ...*core.Type) Spec {
	s.returns = slices.Clone(types)
	return s
}

// Quote says the arguments at the given positions are read as written
// rather than evaluated. Declared core.TAtom, such a position takes a bare
// word as the atom of that name, as in `load book`.
func (s Spec) Quote(positions ...int) Spec {
	s.quoted = append(slices.Clone(s.quoted), positions...)
	return s
}

// Optional says the argument at position may be left out: the word then
// has two forms, with it and without. Call.Has tells the handler which it
// was. One position may be optional — an options map written last
// (`greet "ada" {loud: true}`), a query written first (`load {id: 1} book`)
// — and a later call of Optional replaces an earlier one.
func (s Spec) Optional(position int) Spec {
	s.optional, s.skips = position, true
	return s
}

// valid reports what is wrong with the Spec, nil when nothing is.
func (s Spec) valid() error {
	if slices.Contains(s.args, nil) || slices.Contains(s.returns, nil) {
		return fmt.Errorf("a nil type")
	}
	for _, p := range s.quoted {
		if p < 0 || p >= len(s.args) {
			return fmt.Errorf("quoted position %d is not one of its %d arguments", p, len(s.args))
		}
	}
	if p := s.optional; s.skips && (p < 0 || p >= len(s.args)) {
		return fmt.Errorf("optional position %d is not one of its %d arguments", p, len(s.args))
	}
	return nil
}

// command is one word the host declared.
type command struct {
	name string
	spec Spec
	fn   func(*Call) error
}

// Command declares a word of the host's own: name, called in the forward
// form (`name a b`) with arguments of the Spec's types, runs fn.
//
// The handler reads its arguments from the Call and gives values back with
// Call.Return. The error it returns fails the call: a *core.BoruError as it
// is, any other wrapped as a `host_error` whose Unwrap reaches it; either
// is reported at the call's position in the source. A handler that panics
// fails the call with a `host_error` too, and the process goes on.
//
// The static check does not call a handler: it types a call by the Spec.
// The one place a check runs a program's own code is a module body it has
// to load, where values are real and writes go nowhere. There, a word that
// gives nothing back is not called — what it does is an effect — and a
// word that gives values back is called, with Call.Modelled true: a
// handler that changes anything outside the program returns before it
// does.
//
// Declare a word before the first Eval. A module body loaded earlier does
// not have a word declared later.
func (e *Engine) Command(name string, spec Spec, fn func(*Call) error) error {
	if err := e.free("command", name); err != nil {
		return err
	}
	if e.reg.Defs.Has(name) {
		return hostError(fmt.Sprintf("command %s: the name is already bound to a value", name), nil)
	}
	if fn == nil {
		return hostError(fmt.Sprintf("command %s: no handler", name), nil)
	}
	if err := spec.valid(); err != nil {
		return hostError(fmt.Sprintf("command %s: %s", name, err), nil)
	}
	c := &command{name: name, spec: spec, fn: fn}
	e.commands = append(e.commands, c)
	e.reg.RegisterNativeFunc(c.native())
	if e.twin != nil {
		e.twin.RegisterNativeFunc(c.native())
	}
	return setupError(e.reg.Err())
}

// native is the word as the kernel registers it: one signature for the
// call with every argument, and one more for the call without the optional
// argument, where there is one.
func (c *command) native() core.NativeFunc {
	sigs := []core.Signature{c.signature(-1)}
	if c.spec.skips {
		sigs = append(sigs, c.signature(c.spec.optional))
	}
	return core.NativeFunc{Name: c.name, Signatures: sigs}
}

// signature is the form of the call that leaves out the argument at skip;
// none when skip is negative. Every argument is written after the word.
func (c *command) signature(skip int) core.Signature {
	args := make([]*core.Type, 0, len(c.spec.args))
	var quote map[int]bool
	for i, t := range c.spec.args {
		if i == skip {
			continue
		}
		if slices.Contains(c.spec.quoted, i) {
			if quote == nil {
				quote = map[int]bool{}
			}
			quote[len(args)] = true
		}
		args = append(args, t)
	}
	return core.Signature{
		Args: args,
		// Never nil: a signature without declared returns draws a
		// `missing_returns` warning from the static check.
		Returns:    append([]*core.Type{}, c.spec.returns...),
		QuoteArgs:  quote,
		BarrierPos: core.BarrierAllForward,
		Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *Registry) ([]core.Value, error) {
			return c.call(r, args, skip)
		}),
	}
}

// call runs the handler for one call on r.
func (c *command) call(r *Registry, args []core.Value, skip int) (out []core.Value, err error) {
	modelled := r.Check.ModelsEffects()
	if modelled && len(c.spec.returns) == 0 {
		return nil, nil
	}
	call := &Call{name: c.name, reg: r, args: args, skip: skip, modelled: modelled}
	defer func() {
		if p := recover(); p != nil {
			out, err = nil, hostError(fmt.Sprintf("%s: the word's handler panicked: %v", c.name, p), nil)
		}
	}()
	if err := c.fn(call); err != nil {
		return nil, c.failure(r, err)
	}
	if len(call.out) != len(c.spec.returns) {
		return nil, hostError(fmt.Sprintf("%s: the word is declared to give back %d value(s) and its handler gave %d",
			c.name, len(c.spec.returns), len(call.out)), nil)
	}
	return call.out, nil
}

// failure is the error of a call whose handler returned err. A run whose
// context has ended is over whatever the handler says of it: the error is
// the run's `cancelled`, which a handler that left a wait on Call.Context
// could not have built itself.
func (c *command) failure(r *Registry, err error) error {
	if cancelled := r.RunCancelled(); cancelled != nil {
		return cancelled
	}
	if be, ok := err.(*core.BoruError); ok {
		return be
	}
	return hostError(c.name+": "+err.Error(), err)
}

// Call is one call of a host word, as its handler sees it. It is the
// handler's until the handler returns, and is not kept after.
type Call struct {
	name     string
	reg      *Registry
	args     []core.Value
	skip     int
	out      []core.Value
	modelled bool
}

// Name is the word that was called: what a handler shared by several
// words tells them apart by.
func (c *Call) Name() string { return c.name }

// Arg is the argument at position i of the word's Spec. For an optional
// argument that was left out it is None; Has tells the two apart. A
// position the Spec does not have is the handler's mistake, and fails the
// call.
func (c *Call) Arg(i int) core.Value {
	switch {
	case c.skip < 0 || i < c.skip:
		return c.args[i]
	case i == c.skip:
		return core.NewNone()
	}
	return c.args[i-1]
}

// Has reports whether the argument at position i was written: false for
// an optional argument that was left out, and for a position the Spec
// does not have.
func (c *Call) Has(i int) bool {
	n := len(c.args)
	if c.skip >= 0 {
		n++
	}
	return i >= 0 && i < n && i != c.skip
}

// Return gives values back to the program: they are left where the call
// was, the first given first. A handler calls it once with all of them, or
// several times.
func (c *Call) Return(values ...core.Value) {
	c.out = append(c.out, values...)
}

// Context is the context of the run the call is part of: done once the
// host cancels the run or its deadline passes. A handler that waits — on
// the network, on a timer — waits on it as well, and returns its error.
func (c *Call) Context() context.Context { return c.reg.RunContext() }

// In is what the call may read as input: the host's stream, or, inside a
// module body, its importer's.
func (c *Call) In() io.Reader { return c.reg.Input }

// Out is where the call writes output, and ErrOut where it writes what is
// not output: the host's streams, or nowhere when the host passed none and
// while a static check loads the module body the call is in.
func (c *Call) Out() io.Writer { return c.reg.Output }

// ErrOut is where the call writes what is not output. See Out.
func (c *Call) ErrOut() io.Writer { return c.reg.ErrOutput }

// Modelled reports whether the call is part of a static check: made from a
// module body the check is loading, where values are real and effects must
// not happen. A handler that changes anything outside the program returns
// before it does when this is true.
func (c *Call) Modelled() bool { return c.modelled }

// Registry is the registry the call runs on — the program's, or a module
// body's: the way through to the kernel for a handler that needs it.
func (c *Call) Registry() *Registry { return c.reg }
