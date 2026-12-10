package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

// Calls is the purity gate's analyser (design/CLI-BASE-LAYER.0.md §3.3,
// part 3). In a non-test file of a pure package it refuses:
//
//   - what reaches the host: core.Registry's streams, hooks and services
//     (refusedFields), the capability store and its methods, and the
//     kernel's functions that reach those for their caller (refusedCore);
//   - what reaches the process's streams or the clock: fmt's Print and
//     Scan functions, the built-in print and println, and context's
//     deadlines (refusedStd);
//   - a write to a package-level variable after initialisation: an
//     assignment or an increment to it, to a field or element of it or
//     through it; its address taken; delete, clear or copy into it; an
//     append onto it, which can write the array it holds; a method with
//     a pointer receiver called on it, which takes its address; and any
//     method of a sync or sync/atomic value held in it.
//
// Initialisation is a package-level variable's initialiser and the body of
// an init function, but for the function literals in them, which may run
// later. The one exemption is a cache that cannot change a result, marked
// with a `//puritygate:cache <why>` comment on its declaration, or on the
// line above it; a mark at the end of a line marks that line's
// declaration alone. A mark without its reason, a mark on no
// package-level variable, and a mark on a variable nothing writes after
// initialisation are refused too, so a mark says something true where it
// stands.
//
// What it does not see: a write through a copy of the variable's value —
// a slice or map held in a local, or a pointer passed on, to a function
// or as the receiver of a method of what the variable points to, which
// it leaves alone because most such methods only read (a compiled
// regexp's) — and a write in a function that only an init function
// calls. The imports a pure package may make (part 2) keep what such a
// write could reach small.
var Calls = &analysis.Analyzer{
	Name:     "puritycalls",
	Doc:      "refuse, in a pure package, what reaches the host, the process's streams or the clock, and writes to package-level variables after initialisation",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      runCalls,
}

// corePath is the kernel's package.
const corePath = "github.com/boru-lang/boru/core/go"

// cacheMark starts the comment that marks a package-level variable as a
// cache that cannot change a result.
const cacheMark = "//puritygate:cache"

// The rules a refusal cites.
const (
	hostless   = "a pure word reaches neither the host's streams nor its services; a word that does is an effectful one"
	streamless = "a pure word reads no stream and no clock; it computes its answer from its arguments"
	stateless  = "a pure word shares no state across the process; a cache that cannot change a result is marked " + cacheMark + " <why>"
)

// refusedFields are core.Registry's fields that reach the host: its
// streams, its hooks and the services it installs.
var refusedFields = map[string]string{
	"Output":         "the program's output stream",
	"ErrOutput":      "the program's error stream",
	"Input":          "the program's input stream",
	"Warn":           "the host's warning hook",
	"OnRegisterHook": "the host's registration hook",
	"Capabilities":   "the host's capability store",
	"Manager":        "the host's SDK manager",
	"SDKCache":       "the host's SDK instances",
}

// refusedCore are the kernel's package-level names, and its methods
// (Type.Method), that reach what refusedFields names for their caller.
// Every method of core.CapabilityRegistry is refused besides. The tests
// hold the list complete: each exported function of the kernel that
// reaches such a field is on it, or on the test's list of the engine's
// own (TestRefusedCoreIsComplete).
var refusedCore = map[string]string{
	"CapabilityRegistry":           "is the host's capability store",
	"NewCapabilityRegistry":        "makes a capability store",
	"Cap":                          "reads a capability the host installed",
	"CapPolicy":                    "names the host's policy capability",
	"LookupWordChecker":            "reads the host's policy",
	"LookupModuleCallChecker":      "reads the host's policy",
	"NoteCheckFnCarrierBind":       "keeps the check pass's table in the capability store",
	"CheckFnCarrierBind":           "reads the check pass's table in the capability store",
	"CheckFnCarrierBoundName":      "reads the check pass's table in the capability store",
	"DropCheckFnCarrierBind":       "keeps the check pass's table in the capability store",
	"ResetCheckFnCarrierBinds":     "keeps the check pass's table in the capability store",
	"PrintHandler":                 "writes to the program's output stream",
	"PrintstrHandler":              "writes to the program's output stream",
	"TraceHandler":                 "writes to the program's output stream",
	"Registry.InheritObserveHooks": "shares the host's hooks into another registry",
}

// refusedStd are the functions of the standard-library packages a pure
// package may import (allowedStd) that reach the process's streams or
// the clock.
var refusedStd = map[string]string{
	"fmt.Print":                 "writes to the process's standard output",
	"fmt.Printf":                "writes to the process's standard output",
	"fmt.Println":               "writes to the process's standard output",
	"fmt.Scan":                  "reads the process's standard input",
	"fmt.Scanf":                 "reads the process's standard input",
	"fmt.Scanln":                "reads the process's standard input",
	"context.WithDeadline":      "reads the clock",
	"context.WithDeadlineCause": "reads the clock",
	"context.WithTimeout":       "reads the clock",
	"context.WithTimeoutCause":  "reads the clock",
}

func runCalls(pass *analysis.Pass) (any, error) {
	c := &callsPass{pass: pass, marked: map[*types.Var]bool{}, written: map[*types.Var]bool{}}
	tests := map[*ast.File]bool{}
	for _, f := range pass.Files {
		if strings.HasSuffix(pass.Fset.File(f.Pos()).Name(), "_test.go") {
			tests[f] = true
			continue
		}
		c.readMarks(f)
	}
	in := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	nodes := []ast.Node{
		(*ast.Ident)(nil), (*ast.SelectorExpr)(nil), (*ast.AssignStmt)(nil),
		(*ast.IncDecStmt)(nil), (*ast.RangeStmt)(nil), (*ast.UnaryExpr)(nil),
		(*ast.CallExpr)(nil),
	}
	in.WithStack(nodes, func(n ast.Node, push bool, stack []ast.Node) bool {
		if push && !tests[stack[0].(*ast.File)] {
			c.visit(n, initialising(stack))
		}
		return true
	})
	stale := []*types.Var{}
	for v := range c.marked {
		if !c.written[v] {
			stale = append(stale, v)
		}
	}
	slices.SortFunc(stale, func(a, b *types.Var) int { return cmp.Compare(a.Pos(), b.Pos()) })
	for _, v := range stale {
		pass.Reportf(v.Pos(), "%s is marked as a cache, but nothing writes it after initialisation: drop the mark", v.Name())
	}
	return nil, nil
}

// callsPass is one package's run of the analyser.
type callsPass struct {
	pass    *analysis.Pass
	marked  map[*types.Var]bool // the package-level variables marked as caches
	written map[*types.Var]bool // the marked ones written after initialisation
}

// readMarks finds the cache marks in f: each must carry its reason and
// stand on, or on the line above, the declaration of package-level
// variables, which it marks. A mark on a declaration's line marks that
// declaration and not the next line's.
func (c *callsPass) readMarks(f *ast.File) {
	fset := c.pass.Fset
	specs := map[int][]*ast.ValueSpec{} // a line → the var specs that start there
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, s := range gd.Specs {
			vs := s.(*ast.ValueSpec)
			line := fset.Position(vs.Pos()).Line
			specs[line] = append(specs[line], vs)
		}
	}
	for _, g := range f.Comments {
		for _, cm := range g.List {
			reason, ok := strings.CutPrefix(cm.Text, cacheMark)
			if !ok {
				continue
			}
			if strings.TrimSpace(reason) == "" || strings.TrimLeft(reason, " \t") == reason {
				c.pass.Reportf(cm.Pos(), "a cache mark carries its reason: %s <why the cache cannot change a result>", cacheMark)
				continue
			}
			line := fset.Position(cm.Pos()).Line
			marked := specs[line]
			if len(marked) == 0 {
				marked = specs[line+1]
			}
			if len(marked) == 0 {
				c.pass.Reportf(cm.Pos(), "a cache mark stands on a package-level variable's declaration, or on the line above it")
				continue
			}
			for _, vs := range marked {
				for _, name := range vs.Names {
					if v, ok := c.pass.TypesInfo.Defs[name].(*types.Var); ok {
						c.marked[v] = true
					}
				}
			}
		}
	}
}

// initialising reports whether the innermost node of stack runs while the
// package initialises: in a package-level declaration, or in the body of
// an init function, and not in a function literal, which may run later.
func initialising(stack []ast.Node) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		switch fn := stack[i].(type) {
		case *ast.FuncLit:
			return false
		case *ast.FuncDecl:
			return fn.Recv == nil && fn.Name.Name == "init"
		}
	}
	return true
}

func (c *callsPass) visit(n ast.Node, init bool) {
	info := c.pass.TypesInfo
	switch n := n.(type) {
	case *ast.Ident:
		if why := refusal(info.Uses[n]); why != "" {
			c.pass.Reportf(n.Pos(), "%s", why)
		}
	case *ast.SelectorExpr:
		c.selector(n, init)
	case *ast.AssignStmt:
		if n.Tok != token.DEFINE {
			for _, lhs := range n.Lhs {
				c.write(lhs, init, "writes")
			}
		}
	case *ast.IncDecStmt:
		c.write(n.X, init, "writes")
	case *ast.RangeStmt:
		if n.Tok == token.ASSIGN {
			for _, e := range []ast.Expr{n.Key, n.Value} {
				if e != nil {
					c.write(e, init, "writes")
				}
			}
		}
	case *ast.UnaryExpr:
		if n.Op == token.AND {
			c.write(n.X, init, "takes the address of")
		}
	case *ast.CallExpr:
		// The analyser runs on type-checked code only (it does not run
		// despite errors), where each of these builtins has its first
		// argument: the one written.
		if id, ok := ast.Unparen(n.Fun).(*ast.Ident); ok {
			if b, ok := info.Uses[id].(*types.Builtin); ok {
				switch b.Name() {
				case "delete", "clear", "copy":
					c.write(n.Args[0], init, b.Name()+" writes")
				case "append":
					c.write(n.Args[0], init, "append can write the array of")
				}
			}
		}
	}
}

// refusal says why a pure package may not use obj, or returns "" when it
// may.
func refusal(obj types.Object) string {
	switch o := obj.(type) {
	case nil:
		return ""
	case *types.Builtin:
		if o.Name() == "print" || o.Name() == "println" {
			return fmt.Sprintf("the built-in %s writes to the process's standard error: %s", o.Name(), streamless)
		}
		return ""
	case *types.Var:
		if o = o.Origin(); o.IsField() {
			if registryField(o) {
				return fmt.Sprintf("core.Registry's %s is %s: %s", o.Name(), refusedFields[o.Name()], hostless)
			}
			return ""
		}
	case *types.Func:
		o = o.Origin()
		if recv := o.Signature().Recv(); recv != nil {
			named := namedOf(recv.Type())
			if named == nil || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != corePath {
				return ""
			}
			key := named.Obj().Name() + "." + o.Name()
			if named.Obj().Name() == "CapabilityRegistry" {
				return fmt.Sprintf("core.%s reaches the host's capability store: %s", key, hostless)
			}
			if why, ok := refusedCore[key]; ok {
				return fmt.Sprintf("core.%s %s: %s", key, why, hostless)
			}
			return ""
		}
		if o.Pkg() != nil {
			if why, ok := refusedStd[o.Pkg().Path()+"."+o.Name()]; ok {
				return fmt.Sprintf("%s.%s %s: %s", o.Pkg().Name(), o.Name(), why, streamless)
			}
		}
		obj = o
	}
	if obj.Pkg() != nil && obj.Pkg().Path() == corePath && obj.Parent() == obj.Pkg().Scope() {
		if why, ok := refusedCore[obj.Name()]; ok {
			return fmt.Sprintf("core.%s %s: %s", obj.Name(), why, hostless)
		}
	}
	return ""
}

// registryField reports whether field is one of core.Registry's fields
// that reach the host.
func registryField(field *types.Var) bool {
	if field.Pkg() == nil || field.Pkg().Path() != corePath || refusedFields[field.Name()] == "" {
		return false
	}
	reg, ok := field.Pkg().Scope().Lookup("Registry").(*types.TypeName)
	if !ok {
		return false
	}
	st, ok := reg.Type().Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for i := 0; i < st.NumFields(); i++ {
		if st.Field(i) == field {
			return true
		}
	}
	return false
}

// selector refuses a method of a package-level variable that can write it:
// one with a pointer receiver, called on the variable itself, which takes
// its address, and any method of a sync or sync/atomic value it holds.
func (c *callsPass) selector(sel *ast.SelectorExpr, init bool) {
	s, ok := c.pass.TypesInfo.Selections[sel]
	if !ok || s.Kind() != types.MethodVal || init {
		return
	}
	v := rootVar(c.pass.TypesInfo, sel.X)
	if v == nil {
		return
	}
	if named := namedOf(s.Recv()); named != nil && named.Obj().Pkg() != nil {
		if p := named.Obj().Pkg().Path(); p == "sync" || p == "sync/atomic" {
			c.writeVar(sel, v, "calls "+named.Obj().Name()+"."+sel.Sel.Name+" on")
			return
		}
	}
	_, recvIsPointer := s.Obj().(*types.Func).Signature().Recv().Type().(*types.Pointer)
	_, holdsPointer := c.pass.TypesInfo.TypeOf(sel.X).Underlying().(*types.Pointer)
	if recvIsPointer && !holdsPointer {
		c.writeVar(sel, v, "takes the address of, to call "+sel.Sel.Name+" on,")
	}
}

// namedOf is the named type t is, or points to, or nil.
func namedOf(t types.Type) *types.Named {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, _ := types.Unalias(t).(*types.Named)
	return n
}

// write refuses what writes the location e names, after initialisation,
// when it is a package-level variable or part of one.
func (c *callsPass) write(e ast.Expr, init bool, verb string) {
	if init {
		return
	}
	if v := rootVar(c.pass.TypesInfo, e); v != nil {
		c.writeVar(e, v, verb)
	}
}

// writeVar refuses a write to the package-level variable v at node, unless
// v is a marked cache.
func (c *callsPass) writeVar(node ast.Node, v *types.Var, verb string) {
	if c.marked[v] {
		c.written[v] = true
		return
	}
	c.pass.Reportf(node.Pos(), "%s package-level variable %s after initialisation: %s", verb, v.Name(), stateless)
}

// rootVar is the package-level variable the location e is in — the
// variable itself, a field, element or slice of it, or what it points
// to or holds — or nil when e is in no package-level variable.
func rootVar(info *types.Info, e ast.Expr) *types.Var {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		case *ast.TypeAssertExpr:
			e = x.X
		case *ast.SelectorExpr:
			if s, ok := info.Selections[x]; ok {
				if s.Kind() != types.FieldVal {
					return nil
				}
				e = x.X
				continue
			}
			return packageVar(info.Uses[x.Sel]) // a qualified identifier: pkg.V
		case *ast.Ident:
			return packageVar(info.Uses[x])
		default:
			return nil
		}
	}
}

// packageVar is obj when it is a package-level variable, or nil.
func packageVar(obj types.Object) *types.Var {
	v, ok := obj.(*types.Var)
	if !ok || v.IsField() || v.Pkg() == nil || v.Parent() != v.Pkg().Scope() {
		return nil
	}
	return v
}
