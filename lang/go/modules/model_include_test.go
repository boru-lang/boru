package modules

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/praxis/go/capabilities"
)

// boru:model unifies a model's source with aontu through modelResolver,
// which reads a relative include against the model's base directory and
// refuses an include where the run's file access is restricted (NUR560).

const modelCanary = "CANARY-model-560"

// modelCanaryFile writes an aontu file on the real disk holding the canary
// and returns its path in the form a boru or aontu string splices.
func modelCanaryFile(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "secret.aontu")
	if err := os.WriteFile(p, []byte(`leak: "`+modelCanary+`"`), 0o600); err != nil {
		t.Fatal(err)
	}
	return filepath.ToSlash(p)
}

// TestModelResolverResolve pins each answer of modelResolver.Resolve.
func TestModelResolverResolve(t *testing.T) {
	base := t.TempDir()
	open := newModelResolver(base, nil)
	if open.refused != nil {
		t.Fatalf("no refusal: refused = %v", open.refused)
	}
	if got, errs := open.Resolve("a: 1"); len(errs) != 0 || got["a"] != int64(1) {
		t.Errorf("a: 1 = %#v, %v", got, errs)
	}
	// A source that generates nothing is the empty model.
	if got, errs := open.Resolve("null"); len(errs) != 0 || got == nil || len(got) != 0 {
		t.Errorf("null = %#v, %v; want the empty model", got, errs)
	}
	if got, errs := open.Resolve("[1,2]"); got != nil || len(errs) != 1 ||
		!strings.Contains(errs[0].Error(), "model did not resolve to an object (got []interface {})") {
		t.Errorf("[1,2] = %#v, %v; want the not-an-object error", got, errs)
	}
	if got, errs := open.Resolve("a: 1 a: 2"); got != nil || len(errs) != 1 {
		t.Errorf("a conflict = %#v, %v; want one error", got, errs)
	}

	// The refusal is kept as the first line of the error it is made from,
	// and answers only a source that may include a file.
	r := mcovReg(t)
	native.SetHostFileOps(r, capabilities.NewMem())
	refusal := native.AontuIncludesRefused(r, "new")
	if refusal == nil || !strings.Contains(refusal.Error(), "\n") {
		t.Fatalf("want a multi-line refusal from a restricted registry, got %v", refusal)
	}
	shut := newModelResolver(base, refusal)
	if strings.Contains(shut.refused.Error(), "\n") ||
		!strings.HasPrefix(shut.refused.Error(), "[boru/permission_denied]: aontu: the source contains @") {
		t.Errorf("kept refusal = %q", shut.refused.Error())
	}
	if got, errs := shut.Resolve(`x: @"` + modelCanaryFile(t) + `"`); got != nil || len(errs) != 1 || !errors.Is(errs[0], shut.refused) {
		t.Errorf("include under refusal = %#v, %v", got, errs)
	}
	if got, errs := shut.Resolve("a: 1"); len(errs) != 0 || got["a"] != int64(1) {
		t.Errorf("no include under refusal = %#v, %v", got, errs)
	}
}

// modelRunResult runs a model program ending in `Model.run m` and returns
// its ok flag and errs.
func modelRunResult(t *testing.T, r *native.Registry, src string) (bool, []string) {
	t.Helper()
	out := mcovRun(t, r, src)
	res, err := native.AsMap(out[len(out)-1])
	if err != nil {
		t.Fatalf("run result not a Map: %v", err)
	}
	okV, _ := res.Get("ok")
	ok, _ := okV.AsConcreteBoolean()
	errsV, _ := res.Get("errs")
	lst, err := native.AsList(errsV)
	if err != nil {
		t.Fatalf("errs not a List: %v", err)
	}
	var errs []string
	for i := 0; i < lst.Len(); i++ {
		v := lst.Get(i)
		s, _ := v.AsConcreteString()
		errs = append(errs, s)
	}
	return ok, errs
}

// TestModelIncludeRefused pins a model's include under an in-memory file
// system: the build fails with the refusal among its errors, and the
// included file — present on the disk — is not read.
func TestModelIncludeRefused(t *testing.T) {
	canary := modelCanaryFile(t)
	cases := []struct{ name, spec string }{
		{"inline source", `{src:'svc: @"` + canary + `"'}`},
		{"source file", `{path:'/proj/m.jsonic'}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, mem := mw4Reg(t)
			mem.Files[filepath.FromSlash("/proj/m.jsonic")] = []byte(`svc: @"` + canary + `"`)
			ok, errs := modelRunResult(t, r, mw4Imp+`def m (Model.new `+c.spec+`) (Model.run m)`)
			if ok {
				t.Fatal("ok = true, want false")
			}
			if len(errs) == 0 || !strings.HasPrefix(errs[0], "[boru/permission_denied]: aontu: the source contains @") {
				t.Fatalf("errs = %q, want the refusal first", errs)
			}
			for _, e := range errs {
				if strings.Contains(e, modelCanary) {
					t.Errorf("an error carries the included file's content: %q", e)
				}
			}
			for name, data := range mem.Files {
				if strings.Contains(string(data), modelCanary) && name != filepath.FromSlash("/proj/m.jsonic") {
					t.Errorf("the included file's content reached %s", name)
				}
			}
		})
	}
}

// TestModelIncludeAgainstBase pins where an unrestricted model reads a
// relative include: against the model's base directory, wherever the
// process's working directory is, and without changing it.
func TestModelIncludeAgainstBase(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "m.jsonic"), []byte(`svc: @"part.aontu"`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "part.aontu"), []byte(`name: "orders"`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	r := mcovReg(t)
	out := mcovRun(t, r, mw4Imp+`def m (Model.new {path:'`+filepath.ToSlash(filepath.Join(dir, "m.jsonic"))+`'}) `+
		`Model.run m drop ((Model.model m) get 'svc') get 'name'`)
	if s, err := out[len(out)-1].AsConcreteString(); err != nil || s != "orders" {
		t.Errorf("included name = %v (%v), want orders", out[len(out)-1], err)
	}
	if now, err := os.Getwd(); err != nil || now != cwd {
		t.Errorf("working directory %q after the build, want %q (%v)", now, cwd, err)
	}
}
