package host

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"

	// The static check's analysis is the check module's; linking it is what
	// installs it in the kernel.
	_ "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
)

// Registry is the kernel's registry: what a Set installs into, and what a
// word's Go code is handed. It is the kernel's type under the name a host
// reads it by, so a set written against core fits here unchanged.
type Registry = core.Registry

// Set installs something in a registry: a group of words (basic.Register,
// pure.Register), a type family, a capability, a policy. Every set of the
// language is one, and so is a function a host writes.
type Set = func(*Registry) error

// Limits bound what one evaluation may cost. The zero value sets none: the
// kernel's own guards still hold (its nesting limits, its per-scope step
// limit, its tape's ceiling), and the run as a whole may take any number
// of steps. Every registry the engine builds is under them: the program's,
// the static check's and a module body's.
type Limits struct {
	// Steps is the most steps one Eval may take, every nested run and
	// every module body it loads included. Past it the run ends with
	// `evaluation_limit`. Zero or less sets no limit.
	Steps int
	// Depth is the most runs that may be in progress at once, the
	// outermost included: how deep a function may call itself. Zero or
	// less keeps the kernel's default (core.DefaultRunDepthLimit).
	Depth int
	// SourceBytes is the largest source the engine parses: one given to
	// Eval or Check, and one a word hands the engine's parser — a module's
	// file, say. A longer one is refused with `evaluation_limit` before it
	// is parsed. Zero or less sets no limit. The limit is on what a
	// program brings: text a set carries for itself, as a library's
	// module written in boru is, is the set's to read, and is not
	// counted.
	SourceBytes int
	// Stack is the Go stack, in bytes as the kernel estimates it, that the
	// runs in progress at once may hold between them: the other half of
	// the guard Depth is one half of, for a nesting whose every level is
	// large. Past it the run ends with `evaluation_limit`. Zero or less
	// keeps the kernel's default (core.DefaultEvalStackLimit).
	Stack int
	// ScopeSteps is the most steps each scope of a run may take: its top
	// level, and each argument group and body inside it, counted apart.
	// It is the kernel's guard against a scope that never ends, and a
	// host raises it for a program whose one loop is long by design. It
	// does not bound a program — every group starts a count of its own —
	// and Steps does. Zero or less keeps the kernel's defaults
	// (core.DefaultStepLimit, core.DefaultSubStepLimit).
	ScopeSteps int
	// Tape bounds the growth of a run's tape, the room its program and
	// its stack share: the size it starts at, the times it may grow and
	// by how much. A run that needs more ends with `tape_exhausted`. The
	// zero value keeps the kernel's defaults, field by field.
	Tape core.TapeConfig
}

// Options say what an engine is built from. The zero value is the bottom
// of the stack: the kernel's words and no others, output discarded, no
// input, no module, no limit and no capability. A host adds what it means
// to offer.
type Options struct {
	// Install lists the sets of words a program has. They are installed, in
	// order, on every registry the engine builds: the program's, and the
	// one each module body runs on.
	Install []Set
	// Grant lists what the program is allowed: a policy, file access, a
	// module loader. Grants are installed before the sets, on the program's
	// registry and on the one the static check runs on, and on no module
	// body's: a body gets from its importer what the granted loader hands
	// down. A grant that needs a stream reads it off the registry
	// (Input, Output, ErrOutput), which the engine has set, never off the
	// process.
	Grant []Set
	// Modules resolves `import "boru:<name>"`: the modules a program may
	// import (pure.NativeResolver over a list). Nil offers none.
	Modules func(name string, r *Registry) (core.ModuleDesc, error)
	// In is what an input word reads. Nil is an input at its end.
	In io.Reader
	// Out is where an output word writes, and Err where a word writes what
	// is not output. Nil discards. Nothing is written to the process's own
	// streams unless the host passes them here.
	Out, Err io.Writer
	// Limits bound each evaluation.
	Limits Limits
	// Check runs the static check over each source before it runs. A
	// source the check refuses is not run: Eval returns the check's first
	// error, marked ErrRefused.
	Check bool
	// Seed, when not zero, starts the engine's stream of IDs — the names
	// the kernel mints for what a program can see: a process, a timer, a
	// handle, a symbol. The same program under the same seed is then
	// given the same IDs, whatever else runs in the process, and the
	// engine moves no other's stream. A module body mints from its
	// importer's. The static check has a stream of its own started at the
	// same seed, so a check takes none of the run's IDs. Zero mints from
	// the stream every unseeded registry of the process shares, which
	// starts from the clock.
	Seed int64
	// Warn receives the kernel's warnings — a run's tape at 90, 95 and 99
	// percent of its ceiling — with the registry of the run that warned.
	// It is called in the middle of that run, so it must not evaluate on
	// the engine, and a run may fork goroutines, so it must be safe to
	// call from several at once. Nil drops them.
	Warn func(r *Registry, msg string)
}

// engineSlot is the capability slot in which every registry an engine
// builds holds that engine: how BodyBuilder finds it again.
const engineSlot = "host.engine"

// role is what a registry the engine builds is for.
type role int

const (
	forProgram role = iota // the registry programs run on
	forCheck               // the registry the static check runs on
	forBody                // the registry a module body runs on
)

// binding is one name Bind has set, and its value.
type binding struct {
	name  string
	value core.Value
}

// Engine is one boru interpreter: the words a host chose, the words it
// declared itself (Command), the values it bound (Bind), and the
// definitions the sources it evaluated have made.
//
// An engine is not safe for concurrent use. One goroutine uses it at a
// time, and a handler does not call back into the engine that is running
// it. Engines share nothing a program can write, so a host that serves
// several goroutines gives each its own.
type Engine struct {
	opts Options
	// reg is the registry programs run on.
	reg *Registry
	// twin is the registry the static check runs on, built at the first
	// check. A check leaves on its registry the definitions it met, and a
	// module it loaded as the check loads one, so it has a registry of its
	// own, built as the program's was.
	twin *Registry
	// commands are the words the host declared, in order: every registry
	// built from here on has them.
	commands []*command
	// binds are the names Bind has set, in the order each was first set.
	binds []binding
	// diags are what the last static check found.
	diags []core.CheckDiagnostic
}

// New builds an engine from o. It fails when a set fails, with that set's
// own error, as the set returned it.
func New(o Options) (*Engine, error) {
	o.Install = slices.Clone(o.Install)
	o.Grant = slices.Clone(o.Grant)
	if slices.ContainsFunc(o.Install, isNilSet) || slices.ContainsFunc(o.Grant, isNilSet) {
		return nil, hostError("host.New: a nil set in the options", nil)
	}
	e := &Engine{opts: o}
	r, err := e.build(forProgram)
	if err != nil {
		return nil, err
	}
	e.reg = r
	return e, nil
}

func isNilSet(s Set) bool { return s == nil }

// build makes a registry for the given role: the kernel's, with the
// engine's own wiring, the grants where the role has them, the sets and
// the declared words, under the engine's limits, ready to run.
func (e *Engine) build(as role) (*Registry, error) {
	r, err := core.NewRegistry()
	if err == nil {
		err = e.equip(r, as)
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}

// equip installs in r what the role calls for. The engine's wiring comes
// first, so that a grant or a set may replace it — a loader that makes
// module bodies its own way, say.
func (e *Engine) equip(r *Registry, as role) error {
	if as == forProgram {
		e.streams(r)
	}
	steps := []Set{e.wire}
	if as != forBody {
		steps = append(steps, e.opts.Grant...)
	}
	steps = append(steps, e.opts.Install...)
	for _, set := range steps {
		if err := set(r); err != nil {
			return err
		}
	}
	for _, c := range e.commands {
		spec := c.spec
		if as == forCheck {
			spec = spec.seenBy(e.reg, r)
		}
		r.RegisterNativeFunc(c.native(spec))
	}
	if n := e.opts.Limits.Steps; n > 0 {
		r.SetRunStepLimit(n)
	}
	if n := e.opts.Limits.Depth; n > 0 {
		r.SetRunDepthLimit(n)
	}
	if n := e.opts.Limits.Stack; n > 0 {
		r.SetEvalStackLimit(n)
	}
	if n := e.opts.Limits.ScopeSteps; n > 0 {
		r.StepLimit = n
	}
	r.TapeConfig = e.opts.Limits.Tape
	// A module body mints from its importer's stream, which whoever gives
	// the body to its importer hands it (core's InheritObserveHooks) —
	// newBody, or a loader a set installed. The program's registry and
	// the check's start one each.
	if as != forBody && e.opts.Seed != 0 {
		r.SeedIDs(e.opts.Seed)
	}
	r.Warn = e.opts.Warn
	r.MarkReady()
	r.InitRootContext()
	return r.Err()
}

// streams gives the program's registry the host's streams. A stream the
// host did not pass stays as the kernel made it: an input at its end, an
// output that discards.
func (e *Engine) streams(r *Registry) {
	if e.opts.In != nil {
		r.Input = e.opts.In
	}
	if e.opts.Out != nil {
		r.Output = e.opts.Out
	}
	if e.opts.Err != nil {
		r.ErrOutput = e.opts.Err
	}
}

// wire is the engine's own set: the module resolver, the registry a module
// body runs on, the parser a word that reads source calls — a loader of
// module files is one — and the slot BodyBuilder reads.
func (e *Engine) wire(r *Registry) error {
	r.Modules.Resolver = e.opts.Modules
	r.Modules.NewBody = e.newBody
	r.SetParseFunc(e.parse)
	return r.Capabilities.Set(engineSlot, e)
}

// parse reads src as a program: the parser, under the engine's limit on a
// source's size. It is the one way source that is handed over is read on
// an engine's registries, whoever hands it, so the limit holds for a
// module's file as it does for what Eval is given.
func (e *Engine) parse(src string) ([]core.Value, error) {
	if err := e.admit(src); err != nil {
		return nil, err
	}
	return parser.Parse(src)
}

// newBody makes the registry a module body runs on: one built as the
// program's was, without the grants, with the importer's streams and
// observe hooks. An importer that models its effects — a static check, or
// a body a check loaded — has its bodies write nowhere.
func (e *Engine) newBody(parent *Registry) (*Registry, error) {
	b, err := e.build(forBody)
	if err != nil {
		return nil, err
	}
	b.Input, b.Output, b.ErrOutput = parent.Input, parent.Output, parent.ErrOutput
	if parent.Check.IsActive() || parent.Check.ModelsEffects() {
		b.Output, b.ErrOutput = io.Discard, io.Discard
	}
	b.InheritObserveHooks(parent)
	return b, nil
}

// BodyBuilder returns the function that builds a registry for a module
// body as the engine that built r builds one: the sets and the declared
// words, under the engine's limits, without the grants and with no stream.
// It is what a set hands a module loader that makes bodies its own way —
// praxis's file loader takes it as loader.Host.NewRegistry, and gives each
// body its importer's capabilities and streams itself:
//
//	func loads(r *host.Registry) error {
//		loader.Install(r, loader.Host{NewRegistry: host.BodyBuilder(r)})
//		return nil
//	}
//
// For a registry no engine built, the function it returns fails with a
// `host_error`.
func BodyBuilder(r *Registry) func() (*Registry, error) {
	e, _, _ := core.Cap[*Engine](r, engineSlot)
	return func() (*Registry, error) {
		if e == nil {
			return nil, hostError("host.BodyBuilder: the registry is not one a host engine built", nil)
		}
		return e.build(forBody)
	}
}

// Built reports whether an engine built r — the program's registry, the
// static check's or a module body's — which is when BodyBuilder(r) builds
// one. A set that may also be installed on a registry no engine built, as
// a language's own sets are, asks it before it hands a loader BodyBuilder,
// and makes a body its own way where the answer is no.
func Built(r *Registry) bool {
	e, _, _ := core.Cap[*Engine](r, engineSlot)
	return e != nil
}

// Registry is the registry the engine's programs run on: the way through
// to the kernel for what this package does not wrap. What a host installs
// on it after New is on that registry alone — not on a module body's, and
// not on the one the static check runs on — so a word or a type a program
// is to have goes in a set.
func (e *Engine) Registry() *Registry { return e.reg }

// Eval runs src and returns the values it leaves, the first pushed first.
//
// The context is the run's: once it is cancelled or past its deadline the
// run takes no more steps and Eval returns the `cancelled` error, whose
// Unwrap reaches the context's own (errors.Is(err, context.Canceled)). A
// handler that waits on something other than a step watches Call.Context.
//
// Every error Eval returns is a *core.BoruError: the parser's refusal, the
// static check's, a limit's, a word's. An error a word's Go code returned
// without a code is wrapped — as `host_error` for a word the host declared,
// as `runtime_error` for any other — and placed at the word that failed,
// and Unwrap reaches it.
//
// What a source defines stays defined for the sources evaluated after it,
// and what a failed source defined before it failed stays too. A Session
// evaluates a source so that one which fails leaves nothing behind.
//
// A host word's handler may call Eval on the engine that is running it,
// on the goroutine it was called on: the source runs inside the run in
// progress, and counts against the same limits — the steps are one count,
// and an evaluation that asks for itself without end is stopped by the
// limit on nesting. Not while the engine is in a static check: there a
// handler is called only as a module is loaded (Call.Modelled), and an
// evaluation it asks for is refused with a `host_error`.
func (e *Engine) Eval(ctx context.Context, src string) ([]core.Value, error) {
	return e.evaluate(ctx, nil, src, false)
}

// evaluate runs src with the values of stack beneath it: they are what the
// program's first words find on the stack, and those it leaves there are
// the first of what is returned.
//
// With undo set, a source that does not run to its end leaves the two
// registries as it found them (marked): what it had defined is taken
// back, on the program's registry and, where the check runs, on the
// check's, which knew the source whole. An error ends a source so, and so
// does a panic on its way through — the kernel contains a word's, and
// this holds for one it did not. What the source did beyond its registry
// — what it wrote, a file, a message it sent — is done.
func (e *Engine) evaluate(ctx context.Context, stack []core.Value, src string, undo bool) ([]core.Value, error) {
	if err := e.checking(); err != nil {
		return nil, err
	}
	kept := !undo
	if e.opts.Check {
		unchecked, err := e.refusal(ctx, stack, src)
		if err != nil {
			return nil, err
		}
		// What the check found is this source's when its run has ended,
		// though a host word had the engine check another meanwhile.
		defer func(found []core.CheckDiagnostic) {
			e.diags = found
			if !kept {
				unchecked()
			}
		}(e.diags)
	}
	program, err := e.parse(src)
	if err != nil {
		return nil, runError(err, core.SrcPos{}, src)
	}
	if undo {
		before := mark(e.reg)
		defer func() {
			if !kept {
				before.restore(e.reg)
			}
		}()
	}
	// The running source is src until this run ends, and then again the
	// source of the run this one was asked for from, if a host word asked.
	defer func(was string) { e.reg.Source = was }(e.reg.Source)
	e.reg.Source = src
	run := core.NewTop(e.reg)
	run.SetSource(src)
	out, err := run.RunContext(ctx, over(run, stack, program))
	if err != nil {
		return nil, e.sited(boruError(runError(err, reached(run), src)), src)
	}
	kept = true
	return out, nil
}

// over is what run is given to run: program, with the values of stack laid
// beneath it as values already on the stack, which the run does not step
// over again.
func over(run *core.Engine, stack, program []core.Value) []core.Value {
	if len(stack) == 0 {
		return program
	}
	run.StartAt = len(stack)
	all := make([]core.Value, 0, len(stack)+len(program))
	return append(append(all, stack...), program...)
}

// Check runs the static check over src without running it, and returns
// what the check found: errors, warnings and notes, in the order found.
// The error is for a source the check could not get through — one that
// does not parse, one past the size limit, a module body that failed to
// load — and is a *core.BoruError.
//
// The check sees the host's words and binds, and the definitions of the
// sources this engine has checked and then run: on an engine made with
// Options.Check, everything evaluated so far. It knows such a source
// whole, so after one that failed while it ran the check also knows the
// definitions the run did not reach. Nothing src defines is kept, and no
// module src imports stays loaded.
//
// The program proper is not run: no word's Go code is called. A module
// body the program imports is loaded, as the check needs its exports, with
// its writes going nowhere and no input to read; Command says what a
// host's own word sees there.
func (e *Engine) Check(ctx context.Context, src string) ([]core.CheckDiagnostic, error) {
	if err := e.checking(); err != nil {
		return nil, err
	}
	diags, undo, err := e.pass(ctx, nil, src)
	undo()
	return diags, err
}

// checking is the refusal of a source the engine is given while its
// static check is in progress, and nil at any other time. A check runs
// nothing, with one exception: it loads the modules a program imports,
// and a host word that gives a value back is called there
// (Call.Modelled). Such a word's handler may not evaluate on its engine.
// The check's registry holds one pass at a time, and a second begun inside
// the first would end it: the rest of the program would be run where it
// was to be checked.
func (e *Engine) checking() error {
	if e.twin == nil || !e.twin.Check.IsActive() {
		return nil
	}
	return hostError("the engine is in a static check and evaluates nothing until the check ends: a host word that a module calls as it is loaded for the check (Call.Modelled) cannot evaluate on its engine", nil)
}

// Diagnostics returns what the last static check found — the check Eval
// ran under Options.Check, or the last Check — warnings and notes
// included. It is nil before the first check, and after a check that
// refused its source before the pass: one too long, or one that does not
// parse. After an Eval it is what the check of that Eval's source found,
// whatever a host word had the engine check as the source ran.
func (e *Engine) Diagnostics() []core.CheckDiagnostic {
	return slices.Clone(e.diags)
}

// Bind sets name to v: host data as a named value, which a program reads
// as it reads a definition of its own. It is how text from outside reaches
// a program — bound, never spliced into the source.
//
// A name is a word's: it starts with a lower-case letter, and is not a
// word the engine already has. Binding a name again replaces its value,
// and replaces whatever a program had defined under it. The zero
// core.Value is not a value, nor is one built with no type, and each is
// refused.
//
// The static check knows a bound name as follows. Data — none, text,
// numbers and the kernel's other scalars and types, and lists and maps of
// them — it knows as it is. A type a program defined, which a host has
// from an earlier Eval, it knows by the type's name, and data a program
// gave such a type — a number, a text, a list, a map — as that data under
// the type of that name. Of any other value it knows one thing, that it
// is a value or that it is a type. It refuses no use of such a value as a
// value, and the run decides: a function is one, and so is a list with a
// value of a program's type in it. Such a type — one with no name of its
// own — it takes where make and is take a type. Where a program asks
// which type it is — in a function's signature, at a slot for certain
// types only — the check has no answer: its pass fails, or it refuses the
// call. A program that defines the type under a name makes it one the
// check knows.
func (e *Engine) Bind(name string, v core.Value) error {
	if err := e.free("bind", name); err != nil {
		return err
	}
	// None and the kernel's root types stand at the top of the lattice,
	// with nothing above them; any other value has its type there.
	if v == (core.Value{}) || v.Parent() == nil && !core.IsBareTypeNode(&v) {
		return hostError(fmt.Sprintf("bind %s: the zero core.Value is no value", name), nil)
	}
	if i := slices.IndexFunc(e.binds, func(b binding) bool { return b.name == name }); i >= 0 {
		e.binds[i].value = v
	} else {
		e.binds = append(e.binds, binding{name: name, value: v})
	}
	set(e.reg, name, v)
	if e.twin != nil {
		set(e.twin, name, seen(e.reg, e.twin, v))
	}
	return nil
}

// seen is v as the static check is given it: what the check's registry
// binds for a value the host bound on the program's.
//
// Nothing that carries a program's type crosses to the check's registry
// as it is. A type a program defines has an identity, minted on the
// registry the program ran on, and the check's registry mints its own as
// it reads the same source. The two need not agree. The check reads a
// function's body once, where the function is defined, and both arms of
// a branch; a run mints a type each time it reaches one — never, once,
// or on every turn of a loop — and stops where it fails. So an identity
// from one registry, read on the other, is some other type's or none's,
// and a correct program over such a value was refused: "got (Celsius);
// nearest [Celsius]".
//
// What the two registries share is a type's name. So data with no type
// of a program's in it is given as it is (plain); a type the program's
// registry has a name for, as the type the check's registry has under
// that name; and data a program gave such a type, as the same data under
// the check's type of that name. Each is the value itself to the check,
// which reads it as it reads one a program made: it is no model of one,
// which the check takes at fewer slots than the run takes the value.
//
// Of anything else the check is told one thing, whether it is a type or
// a value, because the kernel has no one model for both: a slot for a
// type takes none that is gradual, and a slot for a value takes no type.
// A type is some type, and a value is any value; what a program does
// with either is for the run to decide. A list, a map and a function are
// values, whatever types they hold: they are read and called.
func seen(program, check *Registry, v core.Value) core.Value {
	if plain(v) {
		return v
	}
	if core.IsTypeLiteral(&v) {
		if t := counterpart(program, check, core.TypeNodeOf(v)); t != nil {
			return core.NewTypeLiteral(t)
		}
	}
	if typeOnly(v) {
		return core.NewCarrier(core.TType)
	}
	if t := counterpart(program, check, v.Parent()); t != nil && plain(core.MintRetagged(&v, kernelOf(v.Parent()))) {
		return core.MintRetagged(&v, t)
	}
	return core.NewDynamicCarrier(core.TAny)
}

// typeOnly reports whether v is a type and nothing a program reads as
// data: a type's name, or what the kernel takes for a type's body other
// than a function and a typed list or map.
func typeOnly(v core.Value) bool {
	return core.IsTypeBody(&v) && !v.Parent().Equal(core.TFunction) &&
		!core.IsTypedList(&v) && !core.IsTypedMap(&v)
}

// counterpart is the type the check's registry has under the name by
// which the program's registry has t: nil when the name is not t's on
// the program's registry, or is no type's on the check's.
func counterpart(program, check *Registry, t *core.Type) *core.Type {
	name := t.Name()
	if own := program.LookupTypeName(name); own == nil || core.IDOf(own) != core.IDOf(t) {
		return nil
	}
	return check.LookupTypeName(name)
}

// plain reports whether v is data with no type of a program's in it:
// none, a scalar or a type of the kernel's, or a list or a map of such,
// typed or not. It walks v with a list of its own, so a value nested
// deeply costs no stack.
func plain(v core.Value) bool {
	rest := []core.Value{v}
	for len(rest) > 0 {
		v, rest = rest[len(rest)-1], rest[:len(rest)-1]
		if core.IsNoneShape(v) {
			continue
		}
		// What a value carries beside its content: the type it was
		// ascribed, and the type of a typed list's or map's elements.
		if v.AscribedType() != nil {
			return false
		}
		if of, ok := v.ElemConstraint(); ok {
			rest = append(rest, of)
		}
		t := v.Parent()
		switch data := v.Data().(type) {
		case nil:
			// A type as a value, or a value known by its type alone.
			if t = core.TypeNodeOf(v); !kernels(t) {
				return false
			}
		case core.ListPayload:
			if !t.Equal(core.TList) {
				return false
			}
			rest = append(rest, data.Elems...)
		case core.MapPayload:
			if !t.Equal(core.TMap) || data.M == nil {
				return false
			}
			for _, key := range data.M.Keys() {
				item, _ := data.M.Get(key)
				rest = append(rest, item)
			}
		case core.ChildTypeInfo:
			if !t.Equal(core.TList) && !t.Equal(core.TMap) {
				return false
			}
			rest = append(append(rest, data.Child), data.Elements...)
			for _, entry := range data.Entries {
				rest = append(rest, entry.Value)
			}
		default:
			if !kernels(t) || !t.ConformsTo(core.TScalar) {
				return false
			}
		}
	}
	return true
}

// kernels reports whether t is a type of the kernel's own: the one the
// kernel has under t's name. Those are every registry's; a type made of
// others, as a union is, has no name there, and no other type is the
// same type on two registries.
func kernels(t *core.Type) bool {
	return t != nil && t.Equal(core.Builtin.LookupBuiltinByName(t.Name()))
}

// kernelOf is the nearest type of the kernel's own that t is or descends
// from, nil for a type that descends from none.
func kernelOf(t *core.Type) *core.Type {
	for t != nil && !kernels(t) {
		t = t.Parent()
	}
	return t
}

// set makes v the one value bound to name on r.
func set(r *Registry, name string, v core.Value) {
	r.Defs.Delete(name)
	core.InstallDef(r, name, v)
}

// free reports whether name can be given to a new word or a bound value:
// nil when it can, and otherwise the error that says why not, in the
// terms of op.
func (e *Engine) free(op, name string) error {
	// The kernel's rule for a word's name: not empty, starting with a
	// lower-case letter (a capitalised name is a type's), spellable in
	// source.
	if err := core.ValidateWordName(name); err != nil {
		return setupError(err)
	}
	if e.reg.IsBuiltinWord(name) {
		return &core.BoruError{Code: "reserved_word",
			Detail: fmt.Sprintf("%s %s: '%s' is a built-in word and cannot be redefined", op, name, name)}
	}
	return nil
}

// admit refuses a source past the size limit.
func (e *Engine) admit(src string) error {
	if limit := e.opts.Limits.SourceBytes; limit > 0 && len(src) > limit {
		return &core.BoruError{Code: "evaluation_limit",
			Detail: fmt.Sprintf("the source is %d bytes, past the host's limit of %d", len(src), limit)}
	}
	return nil
}

// refusal is the error for a source the static check refuses, nil for one
// it passes. A source it passes is about to run, so what the check learnt
// of its definitions is kept for the next check; undo takes it back, for
// a source whose run then fails. A source it refuses is taken back here.
func (e *Engine) refusal(ctx context.Context, stack []core.Value, src string) (undo func(), err error) {
	diags, undo, err := e.pass(ctx, stack, src)
	if err == nil {
		err = refused(diags, src)
	}
	if err != nil {
		undo()
	}
	return undo, err
}

// pass runs the static pass over src on the engine's twin, with the
// values of stack beneath it as the check is given them (seen), and
// returns what it found. The twin is left with the definitions the pass
// met, and undo puts it back as it was before the pass.
func (e *Engine) pass(ctx context.Context, stack []core.Value, src string) (diags []core.CheckDiagnostic, undo func(), err error) {
	e.diags = nil
	program, err := e.parse(src)
	if err != nil {
		return nil, func() {}, runError(err, core.SrcPos{}, src)
	}
	if e.twin == nil {
		twin, err := e.build(forCheck)
		if err != nil {
			return nil, func() {}, setupError(err)
		}
		for _, b := range e.binds {
			set(twin, b.name, seen(e.reg, twin, b.value))
		}
		e.twin = twin
	}
	t := e.twin
	before := mark(t)
	known := make([]core.Value, len(stack))
	for i := range stack {
		known[i] = seen(e.reg, t, stack[i])
	}
	t.Source = src
	end := t.Check.Begin()
	core.ResetCheckFnCarrierBinds(t)
	pass := core.NewTop(t)
	pass.SetSource(src)
	_, err = pass.RunContext(ctx, over(pass, known, program))
	at := reached(pass)
	// The fn bodies queued for analysis, the forward references the pass
	// has since seen defined, and the end-of-pass findings all read the
	// pass's state, so they come before it ends.
	core.RunPendingFnBodyChecks(t)
	t.RescueForwardRefDiagnostics()
	t.Check.EmitUnusedDefDiagnostics()
	t.Check.EmitLateBindingHints()
	end()
	e.diags = slices.Clone(t.Check.Diagnostics)
	return slices.Clone(e.diags), func() { before.restore(t) }, runError(err, at, src)
}

// marked is what a source can leave on a registry: the definitions, the
// types a program defined, the context stack, the modules loaded, and the
// type kinds a module's import registered.
//
// They go back together or the registry is no longer one a program could
// have made. With the definitions put back alone, a type's name would stay
// taken, and the source that defined it would be refused the next time it
// was read. A module the source loaded goes with the types: its types went
// into the table as it was imported and come out with the rest, and an
// import that finds the module loaded puts nothing back.
//
// The types go back into the registry's own table (core.TypeTable.Restore),
// which keeps its counter: every module the registry has loaded mints its
// identities from that counter, and a registry given another table counts
// apart from them. The count is not put back, so no identity is given out
// twice, whatever a source that was taken back had made.
type marked struct {
	defs     core.EntriesSnapshot
	types    *core.TypeTable
	contexts []*core.StoreInstanceInfo
	loaded   map[string]core.ModuleDesc
	kinds    []*core.Ideal
}

// mark takes r's state for a later restore.
func mark(r *Registry) marked {
	names := r.Ideals.Names()
	kinds := make([]*core.Ideal, len(names))
	for i, name := range names {
		kinds[i] = r.Ideals.Get(name)
	}
	return marked{
		defs:     r.Defs.SnapshotEntries(),
		types:    r.Types.Clone(),
		contexts: r.Contexts.Snapshot(),
		loaded:   maps.Clone(r.Modules.Loaded),
		kinds:    kinds,
	}
}

// restore puts r back as it was when m was taken, m being spent by it. The
// kinds go back as a registry of their own, in the order they were
// registered, since one cannot be taken out of a registry.
func (m marked) restore(r *Registry) {
	r.Defs.RestoreEntriesSnapshot(m.defs)
	r.Types.Restore(m.types)
	r.Contexts.Restore(m.contexts)
	r.Modules.Loaded = m.loaded
	r.Ideals = core.NewIdealRegistry()
	for _, kind := range m.kinds {
		r.Ideals.Register(kind)
	}
}
