// Package model is boru:model, the Model namespace: a thin boru surface
// over the upstream Go implementation of @voxgig/model
// (github.com/voxgig/model, the repo's go/ module). voxgig/model unifies
// .jsonic source into a single system model, with aontu
// (github.com/rjrodger/aontu), and runs generator "actions" over it, once
// or in a rebuild-on-change watch loop.
//
// A host offers the module with a resolver:
//
//	r.Modules.Resolver = pure.NativeResolver(model.Module())
//
// after which `import "boru:model"` binds Model. A registry builds the
// module at its first import, over a home registry of its own that holds
// the module's words and nothing else (pure.ModuleHome), with the Model
// type minted there from the importing registry's counter. Its words run
// on the registry of the program that calls them.
//
// This package does not re-implement voxgig's pipeline: it assembles a
// model Build and Watch from the library's own exported building blocks
// (NewBuild, NewWatch, ModelProducer, LocalProducer) — exactly what
// vxmodel.New does internally — and drives Run, Start and Stop. The one
// thing it changes is the file system seam: every file read and write goes
// through the run's file operations (praxis.EffectiveFileOps), so a host
// or a test that installs an in-memory file system (capabilities.NewMem)
// runs the whole model — source reads, the <base>/<name>.json write, inline
// source — in memory, touching no disk. vxmodel.New itself cannot do this:
// its ModelSpec exposes no file system seam (only BuildSpec does), which is
// why the module assembles the Build directly. The exception is an aontu
// include, which aontu reads from the disk itself; a model whose source
// may include a file fails to build unless the run's file access is
// unrestricted (praxis.AontuIncludesRefused, NUR560).
//
// Word surface (mirrors voxgig New / Run / Start / Stop):
//
//	Model.new   <spec:Map>   -> Model        construct a model from a spec
//	Model.run   <Model>      -> Map          build once; resolved model + result
//	Model.start <Model>      -> Map          build once, then watch & rebuild
//	Model.stop  <Model>                      end watching
//	Model.model <Model>      -> Map          the unified model (after a build)
//
// Spec Map keys (all optional unless noted):
//
//	src     String   inline .jsonic source (one of src / path is required)
//	path    String   .jsonic file path (read through the file operations)
//	base    String   base directory for @"..." imports and JSON output
//	args    Map       build args passed through to the model
//	dryrun  Boolean   keep writes in an overlay (no file operations writes)
//	order   List      action names, in run order
//	watch   Map       {mod,add,rem} filesystem events that trigger a rebuild
//	actions Map        name -> Function, or name -> {run:Function, step:'pre'|'post'|'all'}
package model

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	pure "github.com/boru-lang/boru/pure/go"
	aontu "github.com/rjrodger/aontu/go"
	vxmodel "github.com/voxgig/model/go"
)

// owner is the module's reference: the mint owner of its home, so the
// Model type is the module's own.
const owner = "boru:model"

// newHome makes the module's home: a registry that holds the given natives
// and nothing else. A variable so a test can make it fail
// (design/TEST-SEAMS.10.md).
var newHome = pure.ModuleHome

// Module returns boru:model.
func Module() pure.NativeModule {
	return pure.NativeModule{
		Name:     "model",
		Build:    build,
		Docs:     docs(),
		Examples: examples(),
	}
}

// The Model carrier type — the inert wrapper around a *modelHandle in an
// ExtensionPayload the kernel never inspects — is minted per import into
// the module's home, from the importing registry's counter (Model handles
// escape to the importer), and threaded to the constructor.

// inlineSeq names inline-source scratch directories uniquely (within the
// active FileOps — disk for the OS backend, memory for a test backend).
var inlineSeq atomic.Int64

// modelHandle is the Go state behind a Model value: the assembled Build and
// Watch, the registry actions call back into (actionReg), action errors
// collected during a build (CallBoru errors cannot flow through the
// vxmodel.Action signature, so they are stashed here and merged into the
// result), and a mutex serialising action callbacks.
//
// actionReg is the registry an action's CallBoru runs on. For Model.run it is
// the live foreground registry (the build runs synchronously on the calling
// goroutine, so that is race-free). For Model.start it is a ForkConcurrent of
// the registry, taken on the foreground goroutine before the watch begins, so
// the watch goroutine's rebuilds run their boru actions on an isolated registry
// that can never race the main interpreter — the same pattern timeout /
// interval / await use (see core/go/fork.go).
type modelHandle struct {
	build     *vxmodel.Build
	watch     *vxmodel.Watch
	reg       *core.Registry
	actionReg *core.Registry
	mu        sync.Mutex
	actErrs   []error
}

// natives are the module's words, which a build registers on its home:
// Model.new makes a Model from a spec Map, Model.run, Model.start and
// Model.model take a Model and answer a Map, and Model.stop takes a Model
// and answers nothing. Each inner name is the export's with a `model-`
// prefix.
func natives(tModel *core.Type) []core.NativeFunc {
	word := func(name string, arg *core.Type, returns []*core.Type, h core.Handler) core.NativeFunc {
		return core.NativeFunc{
			Name: "model-" + name,
			Signatures: []core.Signature{{
				Args:       []*core.Type{arg},
				Returns:    returns,
				BarrierPos: -1,
				Impl:       core.Go(h),
			}},
		}
	}
	return []core.NativeFunc{
		word("new", core.TMap, []*core.Type{tModel}, modelNewHandlerFor(tModel)),
		word("run", tModel, []*core.Type{core.TMap}, modelRunHandler),
		word("start", tModel, []*core.Type{core.TMap}, modelStartHandler),
		word("model", tModel, []*core.Type{core.TMap}, modelModelHandler),
		word("stop", tModel, []*core.Type{}, modelStopHandler),
	}
}

// build makes boru:model for parent: its words on a home of their own,
// exported under Model by trivial-delegation wrappers (pure.Wrap) of the
// same signatures. Model.stop's wrapper declares no results, as its word
// does — an empty list, which the check pass reads as "answers nothing",
// where a nil one would read as unknown.
func build(parent *core.Registry) (core.ModuleDesc, error) {
	home, err := newHome(owner)
	if err != nil {
		return core.ModuleDesc{}, err
	}
	home.Types.AdoptSeqFrom(parent.Types)
	tModel := home.Types.MintType("Model", core.TIdeal)
	ns := natives(tModel)
	if err := pure.RegisterNatives(home, ns...); err != nil { //covergate:allow the natives' names are fixed literals that core.ValidateWordName accepts, the only refusal RegisterNativeFunc records
		return core.ModuleDesc{}, err
	}
	exports := core.NewOrderedMap()
	for _, n := range ns {
		s := n.Signatures[0]
		exports.Set(n.Name[len("model-"):], pure.Wrap(n.Name, home, pure.WrapSig{
			Params:  []core.FnParam{{Type: s.Args[0]}},
			Returns: slices.Clone(s.Returns),
		}))
	}
	return pure.NativeDesc(parent, "Model", home, exports), nil
}

// asModelHandle unwraps a Model value's *modelHandle.
func asModelHandle(v core.Value) (*modelHandle, bool) {
	ep, ok := v.Data().(core.ExtensionPayload)
	if !ok {
		return nil, false
	}
	h, ok := ep.Body.(*modelHandle)
	return h, ok
}

// parsedSpec is the spec Map decoded into the fields the Build assembly needs.
type parsedSpec struct {
	path      string
	base      string
	inlineSrc string
	hasInline bool
	args      map[string]any
	dryrun    bool
	order     []string
	watch     vxmodel.WatchModes
	actions   map[string]vxmodel.ActionDef
}

// modelNewHandler decodes the spec Map, wires a FileOps-backed vxmodel.FS, and
// assembles the model Build/Watch.
func modelNewHandlerFor(tModel *core.Type) core.Handler {
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		if !core.IsConcrete(&args[0]) {
			return nil, r.BoruError("model_bad_spec", "new: spec must be a concrete Map", "new")
		}
		specMap, merr := core.AsMap(args[0])
		if merr != nil {
			return nil, r.BoruError("model_bad_spec", "new: spec must be a Map", "new")
		}

		h := &modelHandle{reg: r, actionReg: r}
		ps, err := parseSpec(specMap, h, r)
		if err != nil {
			return nil, err
		}

		// Every file operation goes through the active boru:io FileOps so a test
		// can run the model on an in-memory FS (capabilities.NewMem).
		fs := &fileOpsFS{ops: praxis.EffectiveFileOps(r), dry: ps.dryrun, mem: map[string][]byte{}}

		path, base := ps.path, ps.base
		if ps.hasInline {
			base = filepath.Join(os.TempDir(), fmt.Sprintf("boru-model-%d-%d", os.Getpid(), inlineSeq.Add(1)))
			path = filepath.Join(base, "model.jsonic")
			if mkErr := fs.MkdirAll(base, 0o755); mkErr != nil {
				return nil, r.BoruError("model_io", "new: inline base dir: "+mkErr.Error(), "new")
			}
			if wErr := fs.WriteFile(path, []byte(ps.inlineSrc), 0o600); wErr != nil {
				return nil, r.BoruError("model_io", "new: write inline source: "+wErr.Error(), "new")
			}
		} else if base == "" {
			base = filepath.Dir(path)
		}

		build := vxmodel.NewBuild(vxmodel.BuildSpec{
			Name:     "model",
			Path:     path,
			Base:     base,
			Args:     ps.args,
			Dryrun:   ps.dryrun,
			Actions:  ps.actions,
			Order:    ps.order,
			Idle:     vxmodel.DefaultIdle,
			Watch:    ps.watch,
			FS:       fs,
			Resolver: newModelResolver(base, praxis.AontuIncludesRefused(r, "new")),
			Res: []vxmodel.ProducerDef{
				{Path: "/", Build: vxmodel.ModelProducer},
				{Path: "/", Build: vxmodel.LocalProducer},
			},
		})
		h.build = build
		h.watch = vxmodel.NewWatch(build, "model", vxmodel.DefaultIdle)

		return []core.Value{core.NewExtension(tModel, h)}, nil
	}
}

// modelResolver unifies a model's source with aontu, as voxgig/model's own
// resolver (AontuResolver) does, with two differences.
//
// It reads a relative include against the model's base directory by
// telling aontu the base (aontuGenerate), where voxgig's resolver
// changes the whole process's working directory for the duration — every
// goroutine of a host's, its other runs included, then resolves a relative
// path against the model's directory. A base that is not a directory on the
// disk leaves voxgig's on the process's own directory; here it is the base
// still, so an include is looked for where the model's own files are.
//
// And it refuses a source that may include a file (@"path") where the run's
// file access is restricted (NUR560): aontu reads an include itself, past
// the file operations every other read of the model goes through. Whether
// it may is decided when the model is made, as the file operations are,
// because a watched model rebuilds on a goroutine of its own, which must
// not read the registry: refused is that decision, nil when includes are
// read. The refusal is one of the build's errors (`errs`), as voxgig's
// resolver reports any failure to unify, in a line that starts with its
// code.
type modelResolver struct {
	base    string
	refused error
}

func newModelResolver(base string, refused error) modelResolver {
	if refused != nil {
		refused = errors.New(pure.FirstCleanLine(refused.Error()))
	}
	return modelResolver{base: base, refused: refused}
}

// aontuGenerate parses, unifies and generates aontu source into generic Go
// data (map[string]any, []any and scalars), reading a relative include
// against base, a directory, rather than the process's working directory:
// the model's own directory is where its includes are found, without the
// process changing directory to get there.
func aontuGenerate(base, src string) (any, error) {
	return aontu.NewWithBase(base).Generate(src)
}

// Resolve implements vxmodel.Resolver.
func (m modelResolver) Resolve(src string) (map[string]any, []error) {
	if m.refused != nil && praxis.AontuIncludes(src) {
		return nil, []error{m.refused}
	}
	out, err := aontuGenerate(m.base, src)
	if err != nil {
		return nil, []error{err}
	}
	if out == nil {
		return map[string]any{}, nil
	}
	resolved, ok := out.(map[string]any)
	if !ok {
		return nil, []error{fmt.Errorf("model did not resolve to an object (got %T)", out)}
	}
	return resolved, nil
}

// parseSpec decodes the spec Map, wiring boru-function actions through
// makeAction. Its args nested past core.MaxValueDepth, or args that hold
// themselves, are refused (`evaluation_limit`), never dropped.
func parseSpec(specMap core.ReadMap, h *modelHandle, r *core.Registry) (parsedSpec, error) {
	var ps parsedSpec

	path, hasPath := mapStr(specMap, "path")
	src, hasSrc := mapStr(specMap, "src")
	switch {
	case hasSrc:
		ps.inlineSrc = src
		ps.hasInline = true
	case hasPath:
		ps.path = path
		if base, ok := mapStr(specMap, "base"); ok {
			ps.base = base
		}
	default:
		return ps, r.BoruErrorHint("model_bad_spec",
			"new: spec needs a 'src' (inline) or 'path' (file) String", "new",
			"e.g. Model.new {src:'service: name: \"orders\"'}")
	}

	if v, ok := specMap.Get("args"); ok && core.IsConcrete(&v) {
		a, err := pure.ValueToAnyStrict(v, "Model.new")
		if err != nil {
			return ps, err
		}
		if m, mok := a.(map[string]any); mok {
			ps.args = m
		}
	}
	if b, ok := mapBool(specMap, "dryrun"); ok {
		ps.dryrun = b
	}
	if order, ok := mapStrList(specMap, "order"); ok {
		ps.order = order
	}
	if w, ok := specMap.Get("watch"); ok && core.IsConcrete(&w) {
		if wm, werr := core.AsMap(w); werr == nil {
			mod, _ := mapBool(wm, "mod")
			add, _ := mapBool(wm, "add")
			rem, _ := mapBool(wm, "rem")
			ps.watch = vxmodel.WatchModes{Mod: mod, Add: add, Rem: rem}
		}
	}

	actions, err := buildActions(specMap, h, r)
	if err != nil {
		return ps, err
	}
	ps.actions = actions
	return ps, nil
}

// buildActions reads the `actions` spec field into a map of vxmodel.ActionDef,
// each wrapping a boru Function.
func buildActions(specMap core.ReadMap, h *modelHandle, r *core.Registry) (map[string]vxmodel.ActionDef, error) {
	av, ok := specMap.Get("actions")
	if !ok {
		return nil, nil
	}
	if !core.IsConcrete(&av) {
		return nil, r.BoruError("model_bad_action", "new: actions must be a Map", "new")
	}
	am, aerr := core.AsMap(av)
	if aerr != nil {
		return nil, r.BoruError("model_bad_action", "new: actions must be a Map", "new")
	}
	out := make(map[string]vxmodel.ActionDef, len(am.Keys()))
	for _, name := range am.Keys() {
		entry, _ := am.Get(name)
		fnVal, step, err := actionFnAndStep(name, entry, r)
		if err != nil {
			return nil, err
		}
		out[name] = makeAction(h, stampActionFn(name, fnVal), step)
	}
	return out, nil
}

// stampActionFn names an action body for the model: the model's own holder
// of the value takes the ACTION name (core.SetFnName — the holder's, never
// written into the definition) — spec lambdas are anonymous, and the name is
// what labels the action. The user's spec value stays plain.
func stampActionFn(name string, fnVal core.Value) core.Value {
	if _, ok := core.FnDefOf(fnVal.Data()); ok && core.FnNameOf(&fnVal) == "" {
		core.SetFnName(&fnVal, name)
	}
	return fnVal
}

// actionFnAndStep resolves one action entry to its Function value and step.
// An entry is either a Function directly (step defaults to post) or a Map
// {run:Function, step:'pre'|'post'|'all'}.
func actionFnAndStep(name string, entry core.Value, r *core.Registry) (core.Value, vxmodel.Step, error) {
	if _, ok := entry.Data().(*core.FnDefInfo); ok {
		return entry, vxmodel.StepPost, nil
	}
	if core.IsConcrete(&entry) {
		if m, err := core.AsMap(entry); err == nil {
			run, hasRun := m.Get("run")
			if !hasRun {
				return core.Value{}, "", r.BoruErrorHint("model_bad_action",
					fmt.Sprintf("new: action %q map needs a 'run' Function", name), "new",
					"e.g. actions:{gen:{run:([m:Any] => [...]), step:'post'}}")
			}
			if _, ok := run.Data().(*core.FnDefInfo); !ok {
				return core.Value{}, "", r.BoruError("model_bad_action",
					fmt.Sprintf("new: action %q 'run' must be a Function", name), "new")
			}
			step := vxmodel.StepPost
			if s, ok := mapStr(m, "step"); ok {
				step = parseStep(s)
			}
			return run, step, nil
		}
	}
	return core.Value{}, "", r.BoruErrorHint("model_bad_action",
		fmt.Sprintf("new: action %q must be a Function or {run:Function}", name), "new",
		"e.g. actions:{summary:([m:Any] => [m size])}")
}

func parseStep(s string) vxmodel.Step {
	switch s {
	case "pre":
		return vxmodel.StepPre
	case "all":
		return vxmodel.StepAll
	default:
		return vxmodel.StepPost
	}
}

// makeAction wraps a boru Function as a vxmodel.Action. The callback hands the
// unified model (as a boru Map) to the function via core.InvokeCallback on
// h.actionReg — the foreground registry for Model.run, an isolated fork for
// Model.start — and reads its result: a Boolean is the OK flag; a Map supplies
// {ok, reload}; anything else (including no result) is treated as OK. An error
// is stashed on the handle (the vxmodel.Action signature has no error return) and
// surfaces in the build result. InvokeCallback is the uniform seam: the action
// runs on the VM when its sig carries a compiled unit (stampActionFn stamps at
// model build), else falls back to the interpreter (CallBoru) — captures and
// ineligible shapes decline the stamp and interpret unchanged.
func makeAction(h *modelHandle, fnVal core.Value, step vxmodel.Step) vxmodel.ActionDef {
	// The fn's own definition is hoisted out of the type-assert so the action
	// closure can hand it to InvokeCallbackFn: a model action written in another
	// module must resolve its free words there (design/FUNCTION-VALUE-SCOPE.0.md).
	fnInfo, _ := fnVal.Data().(*core.FnDefInfo) // read, never written: the payload itself
	return vxmodel.ActionDef{
		Step: step,
		Run: func(mdl map[string]any, _ *vxmodel.Build, _ *vxmodel.BuildContext) vxmodel.ActionResult {
			h.mu.Lock()
			defer h.mu.Unlock()

			modelVal := pure.AnyToValue(mdl)
			sig, mErr := basic.MatchFnSigStrict(fnVal, []core.Value{modelVal}, "action")
			if mErr != nil {
				h.actErrs = append(h.actErrs, fmt.Errorf("action: %w", mErr))
				return vxmodel.ActionResult{OK: false}
			}
			if sig == nil {
				h.actErrs = append(h.actErrs, fmt.Errorf("action: no matching signature (declare one param for the model Map)"))
				return vxmodel.ActionResult{OK: false}
			}
			res, err := core.InvokeCallbackFnAs(h.actionReg, fnInfo, core.FnNameOf(&fnVal), sig, []core.Value{modelVal})
			if err != nil {
				h.actErrs = append(h.actErrs, fmt.Errorf("action: %w", err))
				return vxmodel.ActionResult{OK: false}
			}
			return interpretActionResult(res)
		},
	}
}

// interpretActionResult maps a boru action's result stack to an ActionResult.
func interpretActionResult(res []core.Value) vxmodel.ActionResult {
	if len(res) == 0 {
		return vxmodel.ActionResult{OK: true}
	}
	last := res[len(res)-1]
	if b, err := last.AsConcreteBoolean(); err == nil {
		return vxmodel.ActionResult{OK: b}
	}
	if core.IsConcrete(&last) {
		if m, err := core.AsMap(last); err == nil {
			ok := true
			if v, has := m.Get("ok"); has {
				if bb, berr := v.AsConcreteBoolean(); berr == nil {
					ok = bb
				}
			}
			reload := false
			if v, has := m.Get("reload"); has {
				if bb, berr := v.AsConcreteBoolean(); berr == nil {
					reload = bb
				}
			}
			return vxmodel.ActionResult{OK: ok, Reload: reload}
		}
	}
	return vxmodel.ActionResult{OK: true}
}

func modelRunHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	h, ok := asModelHandle(args[0])
	if !ok {
		return nil, r.BoruError("model_bad_handle", "run: not a Model", "run")
	}
	// Model.run is synchronous on this (foreground) goroutine, so actions can
	// call back into the live registry directly — re-entrant, single-threaded,
	// race-free (the same way each / fold / filter invoke their callbacks).
	h.mu.Lock()
	h.actErrs = nil
	h.actionReg = r
	h.mu.Unlock()
	br := h.watch.Run(false)
	return []core.Value{buildResultValue(br, h)}, nil
}

func modelStartHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	h, ok := asModelHandle(args[0])
	if !ok {
		return nil, r.BoruError("model_bad_handle", "start: not a Model", "start")
	}
	// Watch rebuilds run on a background goroutine, so their boru actions must
	// NOT touch the foreground registry. Fork an isolated registry HERE, on the
	// foreground goroutine (ForkConcurrent's contract: fork while the parent is
	// not concurrently mutating), and route action callbacks to it. Outputs are
	// SyncWriter-wrapped so concurrent prints don't interleave with the main
	// program's. Mirrors timeout / interval (core/go/fork.go).
	fork := r.ForkConcurrent()
	fork.Output = core.NewSyncWriter(r.Output)
	fork.ErrOutput = core.NewSyncWriter(r.ErrOutput)
	h.mu.Lock()
	h.actErrs = nil
	h.actionReg = fork
	h.mu.Unlock()
	br := h.watch.Start()
	return []core.Value{buildResultValue(br, h)}, nil
}

func modelStopHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	h, ok := asModelHandle(args[0])
	if !ok {
		return nil, r.BoruError("model_bad_handle", "stop: not a Model", "stop")
	}
	h.watch.Stop()
	return nil, nil
}

func modelModelHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	h, ok := asModelHandle(args[0])
	if !ok {
		return nil, r.BoruError("model_bad_handle", "model: not a Model", "model")
	}
	if h.build == nil || h.build.Model == nil {
		return nil, r.BoruErrorHint("model_not_built",
			"model: the model has not been built yet", "model",
			"call Model.run (or Model.start) first")
	}
	return []core.Value{pure.AnyToValue(h.build.Model)}, nil
}

// buildResultValue marshals a *vxmodel.BuildResult to a boru Map, merging any
// action errors stashed on the handle during the build.
func buildResultValue(br *vxmodel.BuildResult, h *modelHandle) core.Value {
	om := core.NewOrderedMap()
	ok := br != nil && br.OK && len(h.actErrs) == 0
	om.Set("ok", core.NewBoolean(ok))

	errs := []core.Value{}
	if br != nil {
		for _, e := range br.Errs {
			errs = append(errs, core.NewString(e.Error()))
		}
	}
	for _, e := range h.actErrs {
		errs = append(errs, core.NewString(e.Error()))
	}
	om.Set("errs", core.NewList(errs))

	runlog := []core.Value{}
	if br != nil {
		for _, s := range br.Runlog {
			runlog = append(runlog, core.NewString(s))
		}
	}
	om.Set("runlog", core.NewList(runlog))

	if b := br.Build(); b != nil && b.Model != nil {
		om.Set("model", pure.AnyToValue(b.Model))
	}
	return core.NewMap(om)
}

// ---- FileOps-backed vxmodel.FS ---------------------------------------------

// fileOpsFS adapts boru's boru:io FileOps to the vxmodel.FS seam, so the whole
// model pipeline (source reads, the JSON-model write, inline source) runs on
// whatever FileOps the registry has — disk for the OS backend, memory for a
// test backend. In dryrun mode writes are kept in an in-memory overlay (and
// read back from it) instead of reaching the underlying FileOps, mirroring
// voxgig/model's own dryFS.
type fileOpsFS struct {
	ops capabilities.FileOps
	dry bool
	mu  sync.Mutex
	mem map[string][]byte
}

func (f *fileOpsFS) key(name string) string {
	if resolved, err := f.ops.ResolvePath(name); err == nil {
		return resolved
	}
	return name
}

func (f *fileOpsFS) ReadFile(name string) ([]byte, error) {
	if f.dry {
		f.mu.Lock()
		data, ok := f.mem[f.key(name)]
		f.mu.Unlock()
		if ok {
			out := make([]byte, len(data))
			copy(out, data)
			return out, nil
		}
	}
	return f.ops.ReadFile(name)
}

func (f *fileOpsFS) WriteFile(name string, data []byte, _ os.FileMode) error {
	if f.dry {
		f.mu.Lock()
		cp := make([]byte, len(data))
		copy(cp, data)
		f.mem[f.key(name)] = cp
		f.mu.Unlock()
		return nil
	}
	return f.ops.WriteFile(name, data, 0o644)
}

func (f *fileOpsFS) MkdirAll(path string, _ os.FileMode) error {
	if f.dry {
		return nil
	}
	return f.ops.MkdirAll(path, 0o755)
}

// Stat is best-effort: FileOps has no Stat, so for the OS backend it resolves
// to a real path and os.Stat (giving the real mtime the watch loop needs),
// and otherwise (in-memory FileOps, dryrun overlay) returns a synthetic
// stable FileInfo when the file is readable. A non-existent file errors.
func (f *fileOpsFS) Stat(name string) (os.FileInfo, error) {
	if resolved, err := f.ops.ResolvePath(name); err == nil {
		if fi, serr := os.Stat(resolved); serr == nil {
			return fi, nil
		}
	}
	if _, err := f.ReadFile(name); err != nil {
		return nil, err
	}
	return synthFileInfo{name: filepath.Base(name)}, nil
}

// synthFileInfo is a minimal os.FileInfo for files that exist in a non-OS
// FileOps (no real mtime). Its stable zero ModTime means the watch loop will
// not detect content changes through an in-memory FS — acceptable, since the
// in-memory backend is used by tests that build once.
type synthFileInfo struct{ name string }

func (s synthFileInfo) Name() string     { return s.name }
func (synthFileInfo) Size() int64        { return 0 }
func (synthFileInfo) Mode() os.FileMode  { return 0o644 }
func (synthFileInfo) ModTime() time.Time { return time.Time{} }
func (synthFileInfo) IsDir() bool        { return false }
func (synthFileInfo) Sys() any           { return nil }

// ---- small Map readers ----------------------------------------------------

func mapStr(m core.ReadMap, key string) (string, bool) {
	v, ok := m.Get(key)
	if !ok || !core.IsConcrete(&v) {
		return "", false
	}
	s, err := v.AsConcreteString()
	if err != nil {
		return "", false
	}
	return s, true
}

func mapBool(m core.ReadMap, key string) (bool, bool) {
	v, ok := m.Get(key)
	if !ok {
		return false, false
	}
	b, err := v.AsConcreteBoolean()
	if err != nil {
		return false, false
	}
	return b, true
}

func mapStrList(m core.ReadMap, key string) ([]string, bool) {
	v, ok := m.Get(key)
	if !ok || !core.IsConcrete(&v) {
		return nil, false
	}
	lst, err := core.AsList(v)
	if err != nil {
		return nil, false
	}
	out := make([]string, 0, lst.Len())
	for i := 0; i < lst.Len(); i++ {
		e := lst.Get(i)
		// Atom first: AsConcreteString also accepts atoms (returning the
		// atom's text), so the string arm would otherwise claim every atom
		// and leave the atom arm unreachable. The order is behaviour-
		// preserving — both accessors yield the same text for an atom.
		if a, err := e.AsConcreteAtom(); err == nil {
			out = append(out, a)
			continue
		}
		if s, err := e.AsConcreteString(); err == nil {
			out = append(out, s)
		}
	}
	return out, true
}
