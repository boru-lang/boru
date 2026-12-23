package net

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// The arms the corpus and the behaviour tests do not reach: the module's
// build with a host's words and when its home fails, the HTTP codec's JSON
// body and a request's headers, a Response converted to a List, and an
// identity handle a host teaches the TLS options.

// greetWord is a host word for the tests: greet s answers "hello " + s.
func greetWord(name string) core.NativeFunc {
	return core.NativeFunc{Name: name, Signatures: []core.Signature{{
		Args: []*core.Type{core.TString},
		Impl: core.Go(func(args []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
			s, _ := args[0].AsConcreteString()
			return []core.Value{core.NewString("hello " + s)}, nil
		}),
		Returns: []*core.Type{core.TString}, BarrierPos: -1,
	}}}
}

// A host's words join the module after fetch, with the docs and examples
// the host gives them, and an import runs them as it runs the module's.
func TestModuleWithHostWords(t *testing.T) {
	m := ModuleWith(HostWords{
		Natives:  func() []core.NativeFunc { return []core.NativeFunc{greetWord("greet")} },
		Docs:     map[string]string{"greet": "Greet a name."},
		Examples: map[string][]string{"greet": {`Net.greet "ada"`}},
	})
	if m.Docs["greet"] != "Greet a name." || len(m.Examples["greet"]) != 1 {
		t.Errorf("ModuleWith did not carry the host's docs and examples: %q %q", m.Docs["greet"], m.Examples["greet"])
	}
	if m.Docs["fetch"] == "" {
		t.Error("ModuleWith lost the module's own docs")
	}
	desc, err := m.Resolve(testRegistry(t))
	if err != nil {
		t.Fatal(err)
	}
	net := desc.Exports["Net"]
	if got := strings.Join(net.Keys(), " "); !strings.HasPrefix(got, "fetch greet listen ") {
		t.Errorf("exports begin %q, want fetch, then the host's word, then the sockets", got)
	}
	v, _ := net.Get("greet")
	if fn, ok := core.FnDefOf(v.Data()); !ok || fn.Doc != "Greet a name." || len(fn.Examples) != 1 {
		t.Errorf("Net.greet = %+v, want the host's doc and examples", fn)
	}

	r := testRegistry(t)
	r.SetParseFunc(parser.Parse)
	r.Modules.Resolver = pure.NativeResolver(m)
	program, err := parser.Parse(`import "boru:net" Net.greet "ada"`)
	if err != nil {
		t.Fatal(err)
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil {
		t.Fatal(err)
	}
	if got := core.Canon(out); got != "'hello ada'" {
		t.Errorf("Net.greet answered %s, want 'hello ada'", got)
	}
}

// A host word whose name the kernel refuses fails the build: the module
// registers its words as the language registers any.
func TestModuleRefusesAHostWordItCannotName(t *testing.T) {
	m := ModuleWith(HostWords{
		Natives: func() []core.NativeFunc { return []core.NativeFunc{greetWord("Greet")} },
	})
	_, err := m.Build(testRegistry(t))
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "invalid_word_name" {
		t.Fatalf("Build with a host word named Greet = %v, want invalid_word_name", err)
	}
}

func TestBuildFailsWithItsHome(t *testing.T) {
	saved := newHome
	t.Cleanup(func() { newHome = saved })
	errHome := errors.New("no home")
	newHome = func(string, ...core.NativeFunc) (*core.Registry, error) { return nil, errHome }
	if _, err := Module().Build(testRegistry(t)); !errors.Is(err, errHome) {
		t.Fatalf("Build with a home that fails = %v, want its error", err)
	}
}

// A request whose content type is JSON also arrives decoded, as body-json;
// a body that is not JSON, or one under another content type, arrives as
// its bytes alone.
func TestHTTPCodecDecodesAJSONBody(t *testing.T) {
	reg := newCodecTestRegistry(t)
	cf, err := resolveCodec(reg, makeHTTPCodec(), "t")
	if err != nil {
		t.Fatal(err)
	}
	decode := func(raw string) core.ReadMap {
		t.Helper()
		res, dErr := invokeFn(reg, "call", cf.decode, pure.NewBytes([]byte(raw)))
		if dErr != nil {
			t.Fatal(dErr)
		}
		step := readDecodeStep(res)
		if step.invalid != "" || step.need {
			t.Fatalf("%q must decode, got %+v", raw, step)
		}
		mp, _ := core.AsMap(step.msg)
		return mp
	}
	req := func(contentType, body string) string {
		return "POST /todos HTTP/1.1\r\ncontent-type: " + contentType +
			"\r\ncontent-length: " + strconv.Itoa(len(body)) + "\r\n\r\n" + body
	}

	mp := decode(req("application/json", `{"title":"milk"}`))
	bj, ok := mp.Get("body-json")
	if !ok {
		t.Fatalf("a JSON request has no body-json: %v", mp.Keys())
	}
	if got := core.Canon([]core.Value{bj}); got != "{title:'milk'}" {
		t.Errorf("body-json = %s, want {title:'milk'}", got)
	}
	if _, ok := decode(req("application/json", `{"title":`)).Get("body-json"); ok {
		t.Error("a malformed JSON body must leave body-json out")
	}
	if _, ok := decode(req("text/plain", `{"title":"milk"}`)).Get("body-json"); ok {
		t.Error("a body under another content type must leave body-json out")
	}
	if _, ok := decode("GET / HTTP/1.1\r\ncontent-type: application/json\r\n\r\n").Get("body-json"); ok {
		t.Error("an empty body must leave body-json out")
	}
}

// A request's headers go on the wire as given, their names lower-cased.
func TestHTTPCodecEncodesARequestsHeaders(t *testing.T) {
	reg := newCodecTestRegistry(t)
	cf, err := resolveCodec(reg, makeHTTPCodec(), "t")
	if err != nil {
		t.Fatal(err)
	}
	out, eErr := invokeFn(reg, "call", cf.encodeReq, codecTestMap(
		"method", core.NewString("GET"),
		"path", core.NewString("/q"),
		"headers", codecTestMap("X-Token", core.NewString("t1"), "accept", core.NewString("text/plain"))))
	if eErr != nil {
		t.Fatal(eErr)
	}
	b, _ := pure.AsBytes(out)
	for _, want := range []string{"GET /q HTTP/1.1", "x-token: t1", "accept: text/plain", "host: boru"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("encoded request missing %q in %q", want, b)
		}
	}
	if strings.Contains(string(b), "X-Token") {
		t.Errorf("a header name went on the wire as written, not lower-cased: %q", b)
	}
}

// A Response converts to the Map it carries, and to a List of its values.
func TestResponseConverts(t *testing.T) {
	r := seam5Reg(t)
	resp := core.NewOrderedMap()
	resp.Set("status", core.NewInteger(200))
	resp.Set("body", core.NewString("ok"))
	r.Defs.Push("resp", core.ValueOf(&core.Datum{Parent: MintFetchTypes(r).Response, Data: core.MapPayload{M: resp}}))
	for src, want := range map[string]string{
		"convert Map resp":  "{status:200 body:'ok'}",
		"convert List resp": "[200 'ok']",
	} {
		program, err := parser.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		out, err := core.NewTop(r).Run(program)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if got := core.Canon(out); got != want {
			t.Errorf("%s = %s, want %s", src, got, want)
		}
	}
}

// A host teaches the TLS options a handle that names an identity
// (TLSIdentityHandles): the language's boru:vault teaches its identity
// handle, so a program names a credential it cannot read. A value no
// handle recognises is read as a name, as before.
func TestTLSIdentityHandles(t *testing.T) {
	saved := TLSIdentityHandles
	t.Cleanup(func() { TLSIdentityHandles = saved })
	TLSIdentityHandles = append(saved[:len(saved):len(saved)], func(v core.Value) (string, bool) {
		if n, err := v.AsConcreteInteger(); err == nil && n == 7 {
			return "seven", true
		}
		return "", false
	})
	r := testRegistry(t)
	p, err := ParseTLSOpts(r, core.NewMap(tlsOpt("identity", core.NewInteger(7))), "fetch")
	if err != nil {
		t.Fatal(err)
	}
	if p.Identity != "seven" {
		t.Errorf("a handle the host taught named %q, want seven", p.Identity)
	}
	p, err = ParseTLSOpts(r, core.NewMap(tlsOpt("identity", core.NewString("acme"))), "fetch")
	if err != nil || p.Identity != "acme" {
		t.Errorf("a String past the host's handles = %q, %v, want acme", p.Identity, err)
	}
	if _, err := ParseTLSOpts(r, core.NewMap(tlsOpt("identity", core.NewInteger(8))), "fetch"); err == nil {
		t.Error("a value no handle recognises and no name spells must be refused")
	}
}
