package main

import (
	"go/ast"
	"go/types"
	"sort"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/typeutil"
)

// engineOwn are the kernel's exported functions that reach what
// refusedFields names on the engine's own account, so a pure word may
// call them: each says why. TestRefusedCoreIsComplete holds every other
// exported function that reaches such a field to refusedCore.
var engineOwn = map[string]string{
	"Registry.Register":           "registers a word, which tells the host's registration hook: how a set installs its words",
	"Registry.RegisterNativeFunc": "registers a word, which tells the host's registration hook: how a set installs its words",
	"InstallDef":                  "binds a name, which tells the host's registration hook",
	"InstallFnDef":                "binds a function, which tells the host's registration hook",
	"InstallFrameBinding":         "binds a name in a frame, which tells the host's registration hook",
	"InstallWordExtension":        "extends a word, which tells the host's registration hook",
	"TransplantExtension":         "moves a word's extension, which tells the host's registration hook",
	"NewRegistry":                 "makes a registry, whose streams and services are the host's to set",
	"Registry.ForkConcurrent":     "forks a registry for the engine's concurrency, sharing its parent's services",
}

// loadCore loads the kernel's package from the repository, with its syntax
// and types.
func loadCore(t *testing.T) *packages.Package {
	t.Helper()
	cfg := &packages.Config{
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo,
		Dir:  "../../core/go",
	}
	pkgs, err := packages.Load(cfg, ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) != 1 || pkgs[0].PkgPath != corePath || len(pkgs[0].Errors) > 0 {
		t.Fatalf("loading the kernel: got %d package(s): %v", len(pkgs), pkgs)
	}
	return pkgs[0]
}

// TestRefusedNamesExist: each name the analyser refuses is in the kernel,
// so a rename there cannot leave the gate refusing a name nothing has.
func TestRefusedNamesExist(t *testing.T) {
	pkg := loadCore(t).Types
	reg, ok := pkg.Scope().Lookup("Registry").(*types.TypeName)
	if !ok {
		t.Fatal("core has no Registry")
	}
	for name := range refusedFields {
		if obj, _, _ := types.LookupFieldOrMethod(reg.Type(), true, pkg, name); !isField(obj) {
			t.Errorf("refusedFields: core.Registry has no field %s", name)
		}
	}
	for key := range refusedCore {
		if !kernelHas(pkg, key) {
			t.Errorf("refusedCore: the kernel has no %s", key)
		}
	}
	for key := range engineOwn {
		if !kernelHas(pkg, key) {
			t.Errorf("engineOwn: the kernel has no %s", key)
		}
	}
}

func isField(obj types.Object) bool {
	v, ok := obj.(*types.Var)
	return ok && v.IsField()
}

// kernelHas reports whether the kernel declares key: a package-level name,
// or a method as Type.Method.
func kernelHas(pkg *types.Package, key string) bool {
	typ, method, isMethod := strings.Cut(key, ".")
	obj := pkg.Scope().Lookup(typ)
	if !isMethod || obj == nil {
		return obj != nil
	}
	m, _, _ := types.LookupFieldOrMethod(obj.Type(), true, pkg, method)
	_, ok := m.(*types.Func)
	return ok
}

// TestRefusedCoreIsComplete: each exported function and method of the
// kernel, and each exported variable, that reaches what refusedFields
// names — in its own body, or in an unexported function of the kernel it
// calls — is refused (refusedCore) or the engine's own (engineOwn). An
// exported function it calls is judged by itself: the engine consults the
// host's policy and its registration hook as it runs, and that is the
// kernel's business, not the word's.
func TestRefusedCoreIsComplete(t *testing.T) {
	reach := hostReach(loadCore(t))
	if len(reach) == 0 {
		t.Fatal("no exported function of the kernel reaches the host: the scan is reading nothing")
	}
	var missing []string
	for key, chain := range reach {
		_, refused := refusedCore[key]
		_, own := engineOwn[key]
		if !refused && !own {
			missing = append(missing, key+" (reaches "+chain+")")
		}
	}
	sort.Strings(missing)
	for _, m := range missing {
		t.Errorf("core.%s: refuse it (refusedCore, calls.go) or say why it is the engine's own (engineOwn)", m)
	}
}

// hostReach returns, for each exported function, method and variable of
// the kernel that reaches a refused field, its key as refusedCore spells
// it, and the chain by which it reaches the field.
func hostReach(pkg *packages.Package) map[string]string {
	direct := map[types.Object]string{}         // a unit → the refused field its own code uses
	callees := map[types.Object][]*types.Func{} // a unit → the kernel's functions it calls
	var units []types.Object
	scan := func(unit types.Object, root ast.Node) {
		units = append(units, unit)
		ast.Inspect(root, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Ident:
				if v, ok := pkg.TypesInfo.Uses[n].(*types.Var); ok && v.IsField() && registryField(v) && direct[unit] == "" {
					direct[unit] = "Registry." + v.Name()
				}
			case *ast.CallExpr:
				if f := typeutil.StaticCallee(pkg.TypesInfo, n); f != nil && f.Pkg() == pkg.Types {
					callees[unit] = append(callees[unit], f.Origin())
				}
			}
			return true
		})
	}
	for _, f := range pkg.Syntax {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Body != nil {
					scan(pkg.TypesInfo.Defs[d.Name], d.Body)
				}
			case *ast.GenDecl:
				for _, s := range d.Specs {
					if vs, ok := s.(*ast.ValueSpec); ok {
						for i, name := range vs.Names {
							if i < len(vs.Values) && name.IsExported() {
								scan(pkg.TypesInfo.Defs[name], vs.Values[i])
							}
						}
					}
				}
			}
		}
	}
	reach := map[types.Object]string{}
	for u, field := range direct {
		reach[u] = field
	}
	for changed := true; changed; {
		changed = false
		for _, u := range units {
			if reach[u] != "" {
				continue
			}
			for _, c := range callees[u] {
				if !c.Exported() && reach[c] != "" {
					reach[u] = c.Name() + " → " + reach[c]
					changed = true
					break
				}
			}
		}
	}
	out := map[string]string{}
	for u, chain := range reach {
		if key, ok := exportedKey(u); ok {
			out[key] = chain
		}
	}
	return out
}

// exportedKey is obj's key as refusedCore spells it — Name, or Type.Method
// — when a package outside the kernel can name it.
func exportedKey(obj types.Object) (string, bool) {
	if !obj.Exported() {
		return "", false
	}
	f, ok := obj.(*types.Func)
	if !ok || f.Signature().Recv() == nil {
		return obj.Name(), true
	}
	named := namedOf(f.Signature().Recv().Type())
	if named == nil || !named.Obj().Exported() {
		return "", false
	}
	return named.Obj().Name() + "." + obj.Name(), true
}
