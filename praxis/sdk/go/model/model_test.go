package model

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
)

// Coverage for model.go — the boru:model module (Model.new / run / start
// / stop / model), the spec decoding (parseSpec, buildActions,
// actionFnAndStep, parseStep), the action bridge (makeAction,
// interpretActionResult), the FileOps-backed vxmodel.FS (fileOpsFS,
// synthFileInfo), and the small Map readers — each positive path paired
// with the loud rejection.

// TestRunInlineMemFS pins the inline-src happy path end to end on
// the in-memory FS: Model.new decodes the spec, the build reads the scratch
// source and writes <base>/model.json, and Model.model returns the unified
// model afterwards.
func TestRunInlineMemFS(t *testing.T) {
	r, mem := memRegistry(t)
	if !okFlag(t, r, imp+`def m (Model.new {src:'a: 1 b: 2'}) (Model.run m) get 'ok'`) {
		t.Fatal("inline run ok flag = false, want true")
	}
	// The build wrote the unified model JSON into the mem FS scratch dir.
	found := false
	for name := range mem.Files {
		if strings.HasSuffix(name, "model.json") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a model.json written to the mem FS, files: %v", mem.Files)
	}

	r2, _ := memRegistry(t)
	out := run(t, r2, imp+`def m (Model.new {src:'a: 1 b: 2'}) Model.run m drop (Model.model m) get 'b'`)
	if n, err := out[len(out)-1].AsConcreteInteger(); err != nil || n != 2 {
		t.Errorf("Model.model b = %v (%v), want 2", out[len(out)-1], err)
	}
}

// TestPathBaseDefault pins the path-source arm: with no base, the
// base defaults to the source file's directory (and the model resolves).
func TestPathBaseDefault(t *testing.T) {
	r, mem := memRegistry(t)
	mem.Files[filepath.FromSlash("/proj/m.jsonic")] = []byte("svc: name: 'orders'")
	out := run(t, r, imp+
		`def m (Model.new {path:'/proj/m.jsonic'}) Model.run m drop ((Model.model m) get 'svc') get 'name'`)
	if s, err := out[len(out)-1].AsConcreteString(); err != nil || s != "orders" {
		t.Errorf("path model name = %v (%v), want orders", out[len(out)-1], err)
	}
}

// TestSpecFields pins the optional spec decoders: base, args,
// dryrun, order and watch all decode without error, and dryrun keeps the
// model.json write in the overlay (no mem-FS write).
func TestSpecFields(t *testing.T) {
	r, mem := memRegistry(t)
	mem.Files[filepath.FromSlash("/proj/m.jsonic")] = []byte("n: 1")
	ok := okFlag(t, r, imp+
		`def m (Model.new {path:'/proj/m.jsonic', base:'/proj', dryrun:true, args:{k:'v'}, order:['gen'], watch:{mod:true add:false rem:true}, actions:{gen:([mod:Any] => [true])}}) (Model.run m) get 'ok'`)
	if !ok {
		t.Fatal("spec-fields run ok = false, want true")
	}
	if _, wrote := mem.Files[filepath.FromSlash("/proj/model.json")]; wrote {
		t.Error("dryrun must keep the model.json write in the overlay, not the FileOps")
	}
}

// TestActionSteps pins the actionFnAndStep map form with each step
// spelling (pre / all / post / unknown-defaults-to-post) plus the direct
// Function form.
func TestActionSteps(t *testing.T) {
	r, _ := memRegistry(t)
	ok := okFlag(t, r, imp+`def m (Model.new {src:'a: 1', actions:{
		p:{run:([mod:Any] => [true]), step:'pre'},
		q:{run:([mod:Any] => [true]), step:'all'},
		s:{run:([mod:Any] => [true]), step:'post'},
		z:{run:([mod:Any] => [true]), step:'later'},
		d:([mod:Any] => [true])}}) (Model.run m) get 'ok'`)
	if !ok {
		t.Error("stepped actions run ok = false, want true")
	}
}

// TestActionResults pins interpretActionResult: no result → OK,
// Boolean → the flag, Map → {ok reload} (with non-Boolean fields ignored),
// any other value → OK.
func TestActionResults(t *testing.T) {
	cases := []struct {
		name, body string
		wantOK     bool
	}{
		{"empty result is ok", `([mod:Any] => [mod drop])`, true},
		{"boolean true", `([mod:Any] => [true])`, true},
		{"boolean false fails", `([mod:Any] => [false])`, false},
		{"map ok true reload", `([mod:Any] => [{ok:true reload:true}])`, true},
		{"map ok false", `([mod:Any] => [{ok:false}])`, false},
		{"map non-boolean ok ignored", `([mod:Any] => [{ok:1 reload:2}])`, true},
		{"non-boolean non-map is ok", `([mod:Any] => [42])`, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, _ := memRegistry(t)
			src := imp + `def m (Model.new {src:'a: 1', actions:{x:` + c.body + `}}) (Model.run m) get 'ok'`
			if got := okFlag(t, r, src); got != c.wantOK {
				t.Errorf("run ok = %v, want %v", got, c.wantOK)
			}
		})
	}
}

// TestActionErrors pins the makeAction failure arms: an action
// whose signature cannot bind the model Map, and an action whose body
// raises — both fail the build and surface in errs.
func TestActionErrors(t *testing.T) {
	r, _ := memRegistry(t)
	out := run(t, r, imp+
		`def m (Model.new {src:'a: 1', actions:{two:([a:Any b:Any] => [true])}}) (Model.run m)`)
	res, err := core.AsMap(out[len(out)-1])
	if err != nil {
		t.Fatalf("run result not a Map: %v", err)
	}
	okV, _ := res.Get("ok")
	if b, _ := okV.AsConcreteBoolean(); b {
		t.Error("arity-mismatched action: ok = true, want false")
	}
	errsV, _ := res.Get("errs")
	if lst, lerr := core.AsList(errsV); lerr != nil || lst.Len() == 0 ||
		!strings.Contains(lst.Get(0).String(), "no matching signature") {
		t.Errorf("errs should carry the no-matching-signature message, got %v", errsV)
	}

	r2, _ := memRegistry(t)
	out = run(t, r2, imp+
		`def m (Model.new {src:'a: 1', actions:{boom:([mod:Any] => [no-such-word-wave4])}}) (Model.run m)`)
	res, err = core.AsMap(out[len(out)-1])
	if err != nil {
		t.Fatalf("run result not a Map: %v", err)
	}
	okV, _ = res.Get("ok")
	if b, _ := okV.AsConcreteBoolean(); b {
		t.Error("raising action: ok = true, want false")
	}
	errsV, _ = res.Get("errs")
	if lst, lerr := core.AsList(errsV); lerr != nil || lst.Len() == 0 ||
		!strings.Contains(lst.Get(0).String(), "action:") {
		t.Errorf("errs should carry the action error, got %v", errsV)
	}
}

// TestSpecRejections pins the loud spec failures of Model.new.
func TestSpecRejections(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"no source", `Model.new {}`, "model_bad_spec"},
		{"actions not a map value", `Model.new {src:'a:1', actions:42}`, "model_bad_action"},
		{"actions type literal", `Model.new {src:'a:1', actions:Integer}`, "model_bad_action"},
		{"action entry scalar", `Model.new {src:'a:1', actions:{x:42}}`, "model_bad_action"},
		{"action map missing run", `Model.new {src:'a:1', actions:{x:{step:'pre'}}}`, "model_bad_action"},
		{"action run not a function", `Model.new {src:'a:1', actions:{x:{run:42}}}`, "model_bad_action"},
		{"model before build", `Model.model (Model.new {src:'a:1'})`, "model_not_built"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, _ := memRegistry(t)
			err := errOf(t, r, imp+c.src)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %v does not contain %q", err, c.want)
			}
		})
	}
}

// TestConflictErrs pins buildResultValue's error marshalling: a
// unification conflict fails the build and lands in errs.
func TestConflictErrs(t *testing.T) {
	r, _ := memRegistry(t)
	out := run(t, r, imp+`def m (Model.new {src:'a: 1 a: 2'}) (Model.run m)`)
	res, err := core.AsMap(out[len(out)-1])
	if err != nil {
		t.Fatalf("run result not a Map: %v", err)
	}
	okV, _ := res.Get("ok")
	if b, _ := okV.AsConcreteBoolean(); b {
		t.Error("conflicting source: ok = true, want false")
	}
	errsV, _ := res.Get("errs")
	if lst, lerr := core.AsList(errsV); lerr != nil || lst.Len() == 0 {
		t.Errorf("conflicting source should report errs, got %v", errsV)
	}
}

// TestStartStop pins the watch path: Model.start builds once on a
// forked registry (ok result), Model.stop ends the watch, and a second stop
// is a safe no-op.
func TestStartStop(t *testing.T) {
	r, mem := memRegistry(t)
	mem.Files[filepath.FromSlash("/proj/m.jsonic")] = []byte("n: 1")
	ok := okFlag(t, r, imp+
		`def m (Model.new {path:'/proj/m.jsonic', base:'/proj', actions:{tick:([mod:Any] => [true])}}) (Model.start m) get 'ok'`)
	if !ok {
		t.Fatal("start ok = false, want true")
	}
	run(t, r, `Model.stop m`)
	run(t, r, `Model.stop m`) // idempotent
}

// TestBadHandles pins asModelHandle's rejections through every
// word handler: a non-Extension value and an Extension wrapping a foreign
// body are both loud model_bad_handle errors, never panics.
func TestBadHandles(t *testing.T) {
	r := newRegistry(t)
	notModel := core.NewInteger(7)
	foreign := core.NewExtension(core.TMap, "not-a-model-handle")
	handlers := map[string]core.Handler{
		"run":   modelRunHandler,
		"start": modelStartHandler,
		"stop":  modelStopHandler,
		"model": modelModelHandler,
	}
	for name, h := range handlers {
		for _, bad := range []core.Value{notModel, foreign} {
			func() {
				defer func() {
					if rec := recover(); rec != nil {
						t.Fatalf("%s(%v) panicked: %v", name, bad, rec)
					}
				}()
				_, err := h([]core.Value{bad}, nil, nil, r)
				if err == nil || !strings.Contains(err.Error(), "model_bad_handle") {
					t.Errorf("%s(%v): error %v, want model_bad_handle", name, bad, err)
				}
			}()
		}
	}
}

// TestNewHandlerRejections pins modelNewHandlerFor's direct arg
// guards: a Map type literal (non-concrete) and a non-Map concrete value.
func TestNewHandlerRejections(t *testing.T) {
	r := newRegistry(t)
	h := modelNewHandlerFor(core.TMap)
	if _, err := h([]core.Value{core.NewTypeLiteral(core.TMap)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "model_bad_spec") {
		t.Errorf("type-literal spec: %v, want model_bad_spec", err)
	}
	if _, err := h([]core.Value{core.NewInteger(3)}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "model_bad_spec") {
		t.Errorf("non-map spec: %v, want model_bad_spec", err)
	}
}

// failOps is a FileOps whose every operation fails — the seam for the
// model_io arms of the inline-source scratch setup.
type failOps struct{ failMkdir bool }

func (f *failOps) ReadFile(string) ([]byte, error)    { return nil, errors.New("read declined") }
func (f *failOps) Chown(string, int, int, bool) error { return errors.New("chown declined") }
func (f *failOps) XattrGet(string, string) ([]byte, error) {
	return nil, errors.New("xattr declined")
}
func (f *failOps) XattrSet(string, string, []byte) error { return errors.New("xattr declined") }
func (f *failOps) XattrList(string) ([]string, error) {
	return nil, errors.New("xattr declined")
}
func (f *failOps) XattrRemove(string, string) error { return errors.New("xattr declined") }
func (f *failOps) TempFile(string, string) (string, error) {
	return "", errors.New("temp declined")
}
func (f *failOps) TempDir(string, string) (string, error) {
	return "", errors.New("temp declined")
}
func (f *failOps) Statfs(string) (capabilities.FsInfo, error) {
	return capabilities.FsInfo{}, errors.New("statfs declined")
}
func (f *failOps) Watch(string, capabilities.WatchOpts) (<-chan capabilities.WatchEvent, func() error, error) {
	return nil, nil, errors.New("watch declined")
}
func (f *failOps) Open(string, capabilities.OpenOpts) (capabilities.FileHandle, error) {
	return nil, errors.New("open declined")
}
func (f *failOps) Lock(string, bool, bool) (io.Closer, error) {
	return nil, errors.New("lock declined")
}
func (f *failOps) Mmap(string, int64, int, bool) (capabilities.MmapRegion, error) {
	return nil, errors.New("mmap declined")
}
func (f *failOps) WriteFile(string, []byte, os.FileMode) error {
	return errors.New("write declined")
}
func (f *failOps) MkdirAll(string, os.FileMode) error {
	if f.failMkdir {
		return errors.New("mkdir declined")
	}
	return nil
}
func (f *failOps) ResolvePath(string) (string, error) { return "", errors.New("no resolve") }

func (f *failOps) Stat(string, bool) (capabilities.FileInfo, error) {
	return capabilities.FileInfo{}, errors.New("stat declined")
}
func (f *failOps) ReadDir(string) ([]capabilities.FileInfo, error) {
	return nil, errors.New("readdir declined")
}
func (f *failOps) Remove(string, bool) error       { return errors.New("remove declined") }
func (f *failOps) Rename(string, string) error     { return errors.New("rename declined") }
func (f *failOps) Symlink(string, string) error    { return errors.New("symlink declined") }
func (f *failOps) Link(string, string) error       { return errors.New("link declined") }
func (f *failOps) Chmod(string, os.FileMode) error { return errors.New("chmod declined") }
func (f *failOps) Chtimes(string, time.Time, time.Time) error {
	return errors.New("chtimes declined")
}
func (f *failOps) Truncate(string, int64) error { return errors.New("truncate declined") }

// TestInlineIOFailures pins the model_io arms: a failing MkdirAll
// and a failing WriteFile during inline scratch setup are loud errors.
func TestInlineIOFailures(t *testing.T) {
	r := newRegistry(t)
	praxis.SetHostFileOps(r, &failOps{failMkdir: true})
	if err := errOf(t, r, imp+`Model.new {src:'a: 1'}`); err == nil ||
		!strings.Contains(err.Error(), "model_io") || !strings.Contains(err.Error(), "mkdir declined") {
		t.Errorf("mkdir failure: %v, want model_io", err)
	}

	r2 := newRegistry(t)
	praxis.SetHostFileOps(r2, &failOps{})
	if err := errOf(t, r2, imp+`Model.new {src:'a: 1'}`); err == nil ||
		!strings.Contains(err.Error(), "model_io") || !strings.Contains(err.Error(), "write declined") {
		t.Errorf("write failure: %v, want model_io", err)
	}
}

// TestFileOpsFSDry pins the dryrun overlay of fileOpsFS: writes
// land in (and reads come back from) the overlay; misses fall through to the
// underlying FileOps; MkdirAll is a no-op.
func TestFileOpsFSDry(t *testing.T) {
	mem := capabilities.NewMem()
	mem.Files[filepath.FromSlash("/proj/under.txt")] = []byte("under")
	f := &fileOpsFS{ops: mem, dry: true, mem: map[string][]byte{}}

	if err := f.WriteFile("/proj/out.txt", []byte("over"), 0o600); err != nil {
		t.Fatalf("dry write: %v", err)
	}
	if _, ok := mem.Files[filepath.FromSlash("/proj/out.txt")]; ok {
		t.Error("dry write must not reach the underlying FileOps")
	}
	got, err := f.ReadFile("/proj/out.txt")
	if err != nil || string(got) != "over" {
		t.Errorf("dry read-back = %q (%v), want over", got, err)
	}
	// The returned slice is a copy: mutating it must not change the overlay.
	got[0] = 'X'
	if again, _ := f.ReadFile("/proj/out.txt"); string(again) != "over" {
		t.Error("dry ReadFile must return an independent copy")
	}
	// Overlay miss falls through to the underlying FileOps.
	under, err := f.ReadFile("/proj/under.txt")
	if err != nil || string(under) != "under" {
		t.Errorf("dry fall-through read = %q (%v), want under", under, err)
	}
	if err := f.MkdirAll("/proj/sub", 0o755); err != nil {
		t.Errorf("dry MkdirAll: %v", err)
	}
	if len(mem.Dirs) != 0 {
		t.Error("dry MkdirAll must not reach the underlying FileOps")
	}
}

// TestFileOpsFSDelegate pins the non-dry delegation and the
// key() resolve-failure fallback.
func TestFileOpsFSDelegate(t *testing.T) {
	mem := capabilities.NewMem()
	f := &fileOpsFS{ops: mem, mem: map[string][]byte{}}
	if err := f.WriteFile("/d/a.txt", []byte("x"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if got, err := f.ReadFile("/d/a.txt"); err != nil || string(got) != "x" {
		t.Errorf("read = %q (%v), want x", got, err)
	}
	if err := f.MkdirAll("/d/sub", 0o755); err != nil || !mem.Dirs[filepath.FromSlash("/d/sub")] {
		t.Errorf("MkdirAll should delegate (err %v, dirs %v)", err, mem.Dirs)
	}
	if k := f.key("/d/a.txt"); k != filepath.FromSlash("/d/a.txt") {
		t.Errorf("key resolved = %q", k)
	}
	// A FileOps whose ResolvePath fails: key falls back to the raw name.
	ff := &fileOpsFS{ops: &failOps{}, mem: map[string][]byte{}}
	if k := ff.key("raw-name"); k != "raw-name" {
		t.Errorf("key fallback = %q, want raw-name", k)
	}
}

// TestFileOpsFSDryStaysInHandle: a non-dry write/mkdir reaches the
// underlying FileOps; a dryrun write stays in the handle's overlay and a
// dryrun mkdir creates nothing.
func TestFileOpsFSDryStaysInHandle(t *testing.T) {
	mem := capabilities.NewMem()
	f := &fileOpsFS{ops: mem, mem: map[string][]byte{}}
	if err := f.WriteFile("/d/a.txt", []byte("x"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := f.MkdirAll("/d/sub", 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if data, err := mem.ReadFile("/d/a.txt"); err != nil || string(data) != "x" {
		t.Errorf("a non-dry write must reach the underlying ops: %q / %v", data, err)
	}
	if _, err := mem.Stat("/d/sub", true); err != nil {
		t.Errorf("a non-dry mkdir must reach the underlying ops: %v", err)
	}

	fd := &fileOpsFS{ops: mem, dry: true, mem: map[string][]byte{}}
	if err := fd.WriteFile("/d/b.txt", []byte("y"), 0o600); err != nil {
		t.Fatalf("dry write: %v", err)
	}
	if err := fd.MkdirAll("/d/sub2", 0o755); err != nil {
		t.Fatalf("dry mkdir: %v", err)
	}
	if _, err := mem.ReadFile("/d/b.txt"); err == nil {
		t.Error("a dry write must not reach the underlying ops")
	}
	if data, err := fd.ReadFile("/d/b.txt"); err != nil || string(data) != "y" {
		t.Errorf("a dry write is read back from the handle: %q / %v", data, err)
	}
	if _, err := mem.Stat("/d/sub2", true); err == nil {
		t.Error("a dry mkdir must not reach the underlying ops")
	}
}

// TestStat pins the three Stat arms: a real OS file (real
// FileInfo), an in-memory file (synthetic FileInfo), and a missing file
// (error) — plus every synthFileInfo accessor.
func TestStat(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real.txt")
	if err := os.WriteFile(real, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	fOS := &fileOpsFS{ops: capabilities.NewDefault(), mem: map[string][]byte{}}
	fi, err := fOS.Stat(real)
	if err != nil || fi.Size() != 3 {
		t.Errorf("os Stat = %v (%v), want size 3", fi, err)
	}

	mem := capabilities.NewMem()
	mem.Files[filepath.FromSlash("/m/x.txt")] = []byte("hello")
	fMem := &fileOpsFS{ops: mem, mem: map[string][]byte{}}
	fi, err = fMem.Stat("/m/x.txt")
	if err != nil {
		t.Fatalf("mem Stat: %v", err)
	}
	if fi.Name() != "x.txt" || fi.Size() != 0 || fi.Mode() != 0o644 ||
		!fi.ModTime().IsZero() || fi.IsDir() || fi.Sys() != nil {
		t.Errorf("synthetic FileInfo fields off: %v %v %v %v %v %v",
			fi.Name(), fi.Size(), fi.Mode(), fi.ModTime(), fi.IsDir(), fi.Sys())
	}
	if _, err := fMem.Stat("/m/missing.txt"); err == nil {
		t.Error("Stat of a missing in-memory file must error")
	}
}

// TestMapReaders pins mapStr / mapBool / mapStrList across the
// present / absent / wrong-type / mixed-element arms.
func TestMapReaders(t *testing.T) {
	om := core.NewOrderedMap()
	om.Set("s", core.NewString("hi"))
	om.Set("i", core.NewInteger(4))
	om.Set("b", core.NewBoolean(true))
	om.Set("lit", core.NewTypeLiteral(core.TString))
	om.Set("mixed", core.NewList([]core.Value{
		core.NewString("a"), core.NewAtom("b"), core.NewInteger(9),
	}))

	if s, ok := mapStr(om, "s"); !ok || s != "hi" {
		t.Errorf("mapStr s = %q %v", s, ok)
	}
	if _, ok := mapStr(om, "absent"); ok {
		t.Error("mapStr absent should be false")
	}
	if _, ok := mapStr(om, "i"); ok {
		t.Error("mapStr on an Integer should be false")
	}
	if _, ok := mapStr(om, "lit"); ok {
		t.Error("mapStr on a type literal should be false")
	}

	if b, ok := mapBool(om, "b"); !ok || !b {
		t.Errorf("mapBool b = %v %v", b, ok)
	}
	if _, ok := mapBool(om, "absent"); ok {
		t.Error("mapBool absent should be false")
	}
	if _, ok := mapBool(om, "i"); ok {
		t.Error("mapBool on an Integer should be false")
	}

	if lst, ok := mapStrList(om, "mixed"); !ok || len(lst) != 2 || lst[0] != "a" || lst[1] != "b" {
		t.Errorf("mapStrList mixed = %v %v, want [a b] (Integer skipped)", lst, ok)
	}
	if _, ok := mapStrList(om, "absent"); ok {
		t.Error("mapStrList absent should be false")
	}
	if _, ok := mapStrList(om, "i"); ok {
		t.Error("mapStrList on an Integer should be false")
	}
}
