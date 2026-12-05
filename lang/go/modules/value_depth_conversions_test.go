package modules

// A module that hands a value to Go code as Go data, where that data is
// what the module acts on — a sandbox's policy, a model's args, a reply on
// the wire, a vault option, a TUI frame, a custom grammar's token, node
// and result — converts it with the form that refuses a value nested past
// core.MaxValueDepth, or one that holds itself (`evaluation_limit`). The
// lenient form gives one marker in the value's place, and a module that
// used it acted on the marker: Vm.run-with read a policy that held such a
// value as an empty policy, which allows every word (NUR535).

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/lang/go/tuikit"
	tabnas "github.com/tabnas/parser/go"
)

// depthSelfMap is a flex map that holds itself under "self".
func depthSelfMap() native.Value {
	om := native.NewOrderedMap()
	self := native.NewFlexMap(om)
	om.Set("self", self)
	return self
}

// depthAnyNest is the integer 1 inside levels slices: Go data whose
// integer is levels deep.
func depthAnyNest(levels int) any {
	var v any = 1.0
	for i := 0; i < levels; i++ {
		v = []any{v}
	}
	return v
}

// isRefusal reports err is the refusal of a value past the bound, as the
// engine raises it.
func isRefusal(err error) bool {
	return err != nil && (core.IsValueTooDeep(err) || strings.Contains(err.Error(), "evaluation_limit"))
}

// A deny policy refuses the code. The same policy holding a map that holds
// itself is refused as a policy: before, it ran the code with no rules.
func TestVmRunWithRefusesAPolicyPastTheBound(t *testing.T) {
	r := pcovReg(t)
	err := pcovErr(t, r, `import "boru:vm" {scopes:{engine:{words:{default:'deny'}}}} "10 sub 3" Vm.run-with`)
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("a deny policy: %v, want permission denied", err)
	}
	err = pcovErr(t, r, `import "boru:vm" def p (flex {}) p set 'self' p drop
{scopes:{engine:{words:{default:'deny' rules:[{allow:['add'] where:{a:[p]}}]}}}} "10 sub 3" Vm.run-with`)
	if !isRefusal(err) {
		t.Fatalf("a deny policy that holds a map that holds itself: %v, want the refusal", err)
	}
	pm := native.NewOrderedMap()
	pm.Set("scopes", depthSelfMap())
	if _, err := policyFromMapValue(native.NewMap(pm)); !core.IsValueTooDeep(err) {
		t.Fatalf("policyFromMapValue: %v, want the refusal, unwrapped", err)
	}
}

// A model's args are handed to the build as Go data: args that hold
// themselves are refused, not dropped.
func TestModelNewRefusesArgsPastTheBound(t *testing.T) {
	r := pcovReg(t)
	if err := pcovErr(t, r, `import "boru:model" Model.new {src:'x: 1' args:{k:1}}`); err != nil {
		t.Fatalf("Model.new with args: %v", err)
	}
	err := pcovErr(t, r, `import "boru:model" def a (flex {}) a set 'self' a drop Model.new {src:'x: 1' args:a}`)
	if !isRefusal(err) {
		t.Fatalf("Model.new with args that hold themselves: %v, want the refusal", err)
	}
}

// A vault option is handed to the backend: one that holds itself is
// refused before the backend is looked up.
func TestVaultRefusesAnOptionPastTheBound(t *testing.T) {
	r := pcovReg(t)
	err := pcovErr(t, r, `import "boru:vault" Vault.verify {k:1}`)
	if err == nil || !strings.Contains(err.Error(), "no_backend") {
		t.Fatalf("Vault.verify with no backend: %v, want no_backend", err)
	}
	err = pcovErr(t, r, `import "boru:vault" def a (flex {}) a set 'self' a drop Vault.verify {k:a}`)
	if !isRefusal(err) {
		t.Fatalf("Vault.verify with an option that holds itself: %v, want the refusal", err)
	}
}

// A reply or a request whose body holds itself is refused by the codec, as
// it is, not as a codec error — and never sent as the marker's text.
func TestCodecsRefuseABodyPastTheBound(t *testing.T) {
	reg := newCodecTestRegistry(t)
	self := depthSelfMap()

	jl, err := resolveCodec(reg, makeJSONLinesCodec(), "t")
	if err != nil {
		t.Fatal(err)
	}
	if _, eErr := invokeFn(reg, "call", jl.encode, self); !core.IsValueTooDeep(eErr) {
		t.Errorf("json-lines reply that holds itself: %v, want the refusal, unwrapped", eErr)
	}

	cf, err := resolveCodec(reg, makeHTTPCodec(), "t")
	if err != nil {
		t.Fatal(err)
	}
	fl := native.NewFlexList(nil)
	fd, _ := core.AsFlexList(fl)
	fd.Elems = append(fd.Elems, fl)
	for name, reply := range map[string]native.Value{
		"a body":                         codecTestMap("status", native.NewInteger(200), "body", self),
		"an error reply":                 codecTestMap("error", native.NewString("boom"), "data", self),
		"a map reply":                    codecTestMap("data", self),
		"a reply that is not a map":      fl,
		"a reply that is the map itself": self,
	} {
		if _, eErr := invokeFn(reg, "call", cf.encode, reply); !core.IsValueTooDeep(eErr) {
			t.Errorf("http reply, %s that holds itself: %v, want the refusal", name, eErr)
		}
	}
	req := codecTestMap("method", native.NewString("POST"), "path", native.NewString("/"), "body", self)
	if _, eErr := invokeFn(reg, "call", cf.encodeReq, req); !core.IsValueTooDeep(eErr) {
		t.Errorf("http request whose body holds itself: %v, want the refusal", eErr)
	}
}

// A view tree that holds itself is refused, by the local paint and by the
// wire's, before it is laid out or sent.
func TestTuiPaintsRefuseATreePastTheBound(t *testing.T) {
	r := mcovReg(t)
	if err := localPaint(r, "run", tuikit.NewVirtualBackend(20, 4))(depthSelfMap(), 20, 4); !core.IsValueTooDeep(err) {
		t.Errorf("the local paint of a tree that holds itself: %v, want the refusal", err)
	}
	if err := tuiWirePaint(r, nil)(depthSelfMap(), 20, 4); !core.IsValueTooDeep(err) {
		t.Errorf("the wire's paint of a tree that holds itself: %v, want the refusal", err)
	}
}

// A custom grammar's token value that holds itself is refused, and the
// refusal goes up as it is, not as a syntax error. A node handed to an
// action, and the parse's result, are refused one level past the bound.
func TestCustomGrammarRefusesDataPastTheBound(t *testing.T) {
	r := pcovReg(t)
	err := pcovErr(t, r, pcovImports+`
def p (flex {}) p set 'self' p drop
def g Parse.grammar
Parse.matcher g zed 1000000 ([rest:String] => [if (rest eq 'zz') [{src:'zz' val:p}] [None]])
Parse.rule g val {open:[{s:'#TX' a:([nd:Any] => ['TX-HIT'])}]}
def zt (Parse.parser g)
end
parse zt 'zz'`)
	if !isRefusal(err) || strings.Contains(err.Error(), "parse_syntax_error") {
		t.Fatalf("a token value that holds itself: %v, want the refusal, not a syntax error", err)
	}

	_, g := w8ParseGrammar()
	g.r = r
	act := g.wrapAction(mcovFilterFn())
	act(&tabnas.Rule{Node: depthAnyNest(core.MaxValueDepth + 1)}, nil)
	if !core.IsValueTooDeep(g.firstErr) {
		t.Fatalf("a node a level past the bound: %v, want the refusal", g.firstErr)
	}

	if out, err := parseResult(depthAnyNest(core.MaxValueDepth)); err != nil || len(out) != 1 {
		t.Fatalf("a result at the bound: %v, %v", out, err)
	}
	if _, err := parseResult(depthAnyNest(core.MaxValueDepth + 1)); !core.IsValueTooDeep(err) {
		t.Fatalf("a result a level past the bound: %v, want the refusal", err)
	}
}
