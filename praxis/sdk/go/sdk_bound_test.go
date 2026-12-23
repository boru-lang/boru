package sdk

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
	udk "github.com/voxgig/udk/go"
)

// The SDKs the language makes are bound to the run (sdk_bound.go,
// NUR565): the model is read through the run's file operations, and every
// request goes through boru:net's Send — the run's network policy, the
// host's transport, the run's context.

// sdkProbeModel routes each entity op of the entity "probe" to a path of
// its own.
const sdkProbeModel = `{"main":{"kit":{"entity":{"probe":{"op":{
	"list":{"targets":[{"parts":["probes"]}]},
	"load":{"targets":[{"parts":["probes","one"]}]},
	"create":{"targets":[{"parts":["probes"]}]},
	"update":{"targets":[{"parts":["probes","one"]}]},
	"remove":{"targets":[{"parts":["probes","one"]}]}}}}}}}`

// sdkTransport answers every request with a canned JSON body, recording
// what it was asked; with block set it answers nothing until the request's
// context ends.
type sdkTransport struct {
	mu    sync.Mutex
	seen  []string
	block bool
}

func (s *sdkTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	s.mu.Lock()
	s.seen = append(s.seen, req.Method+" "+req.URL.String())
	s.mu.Unlock()
	if s.block {
		<-req.Context().Done()
		return nil, req.Context().Err()
	}
	return &http.Response{
		StatusCode: http.StatusOK, Status: "200 OK",
		Header:  http.Header{"Content-Type": {"application/json"}, "X-Two": {"a", "b"}},
		Body:    io.NopCloser(strings.NewReader(`{"id":"one","name":"a"}`)),
		Request: req,
	}, nil
}

func (s *sdkTransport) requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.seen...)
}

// sdkHTTPOps hands out one transport, as a host's HTTPOps does.
type sdkHTTPOps struct{ rt http.RoundTripper }

func (o sdkHTTPOps) Transport(capabilities.TLSProfile, capabilities.ClientIdentity) (http.RoundTripper, error) {
	return o.rt, nil
}

// sdkReg is a registry under pol (none if nil) whose files are files, a
// memory file system holding the model under reg/local/probe.json unless
// model is empty, whose HTTP goes through rt, and whose SDK words look for
// their models under reg (SetRegistry).
func sdkReg(t *testing.T, pol policy.Policy, model string, rt http.RoundTripper) *core.Registry {
	t.Helper()
	r, err := defaultRegistryWithPolicy(pol)
	if err != nil {
		t.Fatal(err)
	}
	r.SetParseFunc(parser.Parse)
	mem := capabilities.NewMem()
	if model != "" {
		if err := mem.WriteFile("reg/local/probe.json", []byte(model), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	praxis.SetHostFileOps(r, mem)
	praxis.SetHostHTTPOps(r, sdkHTTPOps{rt: rt})
	SetRegistry(r, "reg")
	return r
}

func sdkPolicy(t *testing.T, src string) policy.Policy {
	t.Helper()
	p, err := policy.LoadInline(src)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// sdkCode is err's code and the word it names, failing the test when err
// is not a *BoruError itself — the only shape the engine reads as the
// program's error.
func sdkCode(t *testing.T, err error) (string, string) {
	t.Helper()
	be, ok := err.(*core.BoruError)
	if !ok {
		t.Fatalf("err = %v (%T), want a *BoruError", err, err)
	}
	return be.Code, be.Src
}

// sdkWords are the five entity words, each with its probe call.
var sdkWords = []struct{ word, src string }{
	{"list", `list {kind:"api" spec:"probe" entity:"probe"}`},
	{"load", `load {kind:"api" spec:"probe" entity:"probe" query:{id:"one"}}`},
	{"create", `create {kind:"api" spec:"probe" entity:"probe" data:{name:"x"}}`},
	{"update", `update {kind:"api" spec:"probe" entity:"probe" data:{id:"one" name:"y"}}`},
	{"remove", `remove {kind:"api" spec:"probe" entity:"probe" query:{id:"one"}}`},
}

// directMap is the descriptor direct and prepare take: {kind:"api"
// spec:"probe" path:path} and the extra keys kv.
func directMap(path string, kv ...any) core.Value {
	om := core.NewOrderedMap()
	om.Set("kind", core.NewString("api"))
	om.Set("spec", core.NewString("probe"))
	om.Set("path", core.NewString(path))
	for i := 0; i+1 < len(kv); i += 2 {
		om.Set(kv[i].(string), kv[i+1].(core.Value))
	}
	return core.NewMap(om)
}

// Each entity word sends its request through the host's transport, and a
// network policy that refuses it is asked first: the word answers
// permission_denied in its own name, and nothing is sent. Before NUR565
// the request went through http.DefaultClient whatever the policy said.
func TestSDKWordsSendThroughTheRunsPolicy(t *testing.T) {
	rt := &sdkTransport{}
	open := sdkReg(t, nil, sdkProbeModel, rt)
	for _, w := range sdkWords {
		if _, err := seam5Run(open, w.src); err != nil {
			t.Fatalf("%s: %v", w.word, err)
		}
	}
	want := []string{
		"GET http://localhost:8901/probes", "GET http://localhost:8901/probes/one",
		"POST http://localhost:8901/probes", "PUT http://localhost:8901/probes/one",
		"DELETE http://localhost:8901/probes/one",
	}
	if got := rt.requests(); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("the transport saw\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if _, err := directAPIHandler([]core.Value{directMap("/d")}, nil, nil, open); err != nil {
		t.Fatalf("direct: %v", err)
	}

	refused := &sdkTransport{}
	noNet := sdkReg(t, sdkPolicy(t, `{ name: "no-net", scopes: { network: { words: { default: "deny" } } } }`),
		sdkProbeModel, refused)
	for _, w := range sdkWords {
		_, err := seam5Run(noNet, w.src)
		if code, word := sdkCode(t, err); code != "permission_denied" || word != w.word {
			t.Errorf("%s answered %s naming %q, want permission_denied naming %q", w.word, code, word, w.word)
		}
	}
	_, err := directAPIHandler([]core.Value{directMap("/d")}, nil, nil, noNet)
	if code, word := sdkCode(t, err); code != "permission_denied" || word != "direct" {
		t.Errorf("direct answered %s naming %q, want permission_denied naming direct", code, word)
	}
	// prepare sends nothing: the policy has nothing to refuse.
	if _, err := prepareAPIHandler([]core.Value{directMap("/d")}, nil, nil, noNet); err != nil {
		t.Errorf("prepare under a network refusal: %v", err)
	}
	if n := len(refused.requests()); n != 0 {
		t.Fatalf("%d requests went out past the policy", n)
	}
	// A program can catch the refusal by its code.
	out, err := seam5Run(noNet, `do [list {kind:"api" spec:"probe" entity:"probe"}] error [dot code]`)
	if err != nil || len(out) != 1 || out[0].String() != "permission_denied" {
		t.Fatalf("caught = %s, %v; want the code", core.Canon(out), err)
	}
}

// The model is read through the run's file operations: a file policy that
// refuses the read refuses the word, an uninstalled file capability is
// capability_not_installed, and a model that is absent or not a JSON object
// is an empty one, as udk had it. Before NUR565 udk read it with
// os.ReadFile, past the policy.
func TestSDKModelIsReadThroughTheRunsFiles(t *testing.T) {
	for _, tc := range []struct{ name, pol, code string }{
		{"read refused", `{ name: "no-read", scopes: { fileops: { words: { default: "deny" } } } }`, "permission_denied"},
		{"files uninstalled", `{ name: "no-files", scopes: { fileops: { install: false } } }`, "capability_not_installed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rt := &sdkTransport{}
			r := sdkReg(t, sdkPolicy(t, tc.pol), sdkProbeModel, rt)
			_, err := seam5Run(r, sdkWords[0].src)
			if code, word := sdkCode(t, err); code != tc.code || word != "list" {
				t.Fatalf("list answered %s naming %q, want %s naming list", code, word, tc.code)
			}
			if !strings.Contains(err.Error(), "list: model:") {
				t.Errorf("the refusal does not say it was the model's read: %v", err)
			}
			if _, cached := r.SDKCache["probe"]; cached {
				t.Error("an SDK whose model was refused was cached")
			}
			if n := len(rt.requests()); n != 0 {
				t.Errorf("%d requests went out", n)
			}
		})
	}
	for _, tc := range []struct{ name, model string }{
		{"absent", ""}, {"not JSON", "{nope"}, {"null", "null"}, {"an array", "[1]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rt := &sdkTransport{}
			r := sdkReg(t, nil, tc.model, rt)
			if _, err := seam5Run(r, sdkWords[0].src); err != nil {
				t.Fatalf("list: %v", err)
			}
			// With no model, list has no target of the entity's own: udk
			// sends it to the base.
			if got := rt.requests(); len(got) != 1 || got[0] != "GET http://localhost:8901" {
				t.Fatalf("an empty model sent %v", got)
			}
		})
	}
}

// readFails is a file system whose every read fails with err.
type readFails struct {
	capabilities.FileOps
	err error
}

func (f readFails) ReadFile(string) ([]byte, error) { return nil, f.err }

// A refusal past the depth bound from a mounted handler goes up as it is
// (NUR535); a file capability the host did not install answers as that;
// any other failed read is an empty model.
func TestSDKModelReadFailures(t *testing.T) {
	mgr := udk.NewUniversalManager(nil)
	r := seam5Reg(t)
	deep := core.ValueTooDeep("read")
	praxis.SetHostFileOps(r, readFails{err: deep})
	if _, err := readSDKModel(r, mgr, "probe", "list"); err != deep {
		t.Fatalf("a depth refusal came back as %v", err)
	}
	praxis.SetHostFileOps(r, readFails{err: &praxis.NotInstalledError{}})
	if _, err := readSDKModel(r, mgr, "probe", "list"); err == nil {
		t.Fatal("an uninstalled file capability answered a model")
	} else if code, _ := sdkCode(t, err); code != "capability_not_installed" {
		t.Fatalf("an uninstalled file capability answered %s", code)
	}
	praxis.SetHostFileOps(r, readFails{err: errors.New("disk on fire")})
	if model, err := readSDKModel(r, mgr, "probe", "list"); err != nil || len(model) != 0 {
		t.Fatalf("a failed read answered %v, %v; want an empty model", model, err)
	}
}

// A request the SDK makes ends when the run's context does: the word ends
// `cancelled` at the run's deadline. Before NUR565 a 5 s run waited for as
// long as the server took.
func TestSDKWordsEndWithTheRun(t *testing.T) {
	r := sdkReg(t, nil, sdkProbeModel, &sdkTransport{block: true})
	toks, err := parser.Parse(sdkWords[0].src)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = core.NewTop(r).RunContext(ctx, toks)
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("list held the run %v past its 100 ms deadline", took)
	}
	if code, _ := sdkCode(t, err); code != "cancelled" || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("list answered %v, want cancelled", err)
	}
}

// The SDK's fetch does what udk's own default fetch does: the method
// defaults to GET, a string body is the request's body, string headers are
// set and others dropped; the response is the status, the status text, the
// headers lower-cased (several values joined), the body, and its JSON.
func TestSDKFetchAnswersAsUDKsDefault(t *testing.T) {
	var seen *http.Request
	var seenBody string
	rt := roundTrip(func(req *http.Request) (*http.Response, error) {
		seen = req
		if req.Body != nil {
			b, _ := io.ReadAll(req.Body)
			seenBody = string(b)
		}
		body := `{"id":"one"}`
		if req.URL.Path == "/empty" {
			body = ""
		}
		return &http.Response{StatusCode: 201, Status: "201 Created",
			Header: http.Header{"X-Two": {"a", "b"}, "Content-Type": {"application/json"}},
			Body:   io.NopCloser(strings.NewReader(body)), Request: req}, nil
	})
	r := sdkReg(t, nil, sdkProbeModel, rt)
	call := &sdkCall{r: r, word: "direct"}
	res, err := call.fetch("http://localhost:8901/x", map[string]any{
		"body":    "payload",
		"headers": map[string]any{"x-text": "yes", "x-number": 1},
	})
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if seen.Method != http.MethodGet || seenBody != "payload" ||
		seen.Header.Get("x-text") != "yes" || seen.Header.Get("x-number") != "" {
		t.Fatalf("sent %s %q with headers %v", seen.Method, seenBody, seen.Header)
	}
	headers, _ := res["headers"].(map[string]any)
	data, _ := res["json"].(func() any)
	if res["status"] != 201 || res["statusText"] != "Created" || res["body"] != `{"id":"one"}` ||
		headers["x-two"] != "a, b" || headers["content-type"] != "application/json" ||
		data == nil || data().(map[string]any)["id"] != "one" {
		t.Fatalf("answered %v", res)
	}
	res, err = call.fetch("http://localhost:8901/empty", map[string]any{"method": "DELETE"})
	if err != nil || seen.Method != http.MethodDelete || res["json"].(func() any)() != nil {
		t.Fatalf("an empty answer: %v, %v (sent %s)", res, err, seen.Method)
	}
	if call.err != nil {
		t.Fatalf("a fetch that answered kept %v", call.err)
	}
	// A request that cannot be made is the word's fetch_error, and kept.
	_, err = call.fetch("http://localhost:8901/x", map[string]any{"method": "BAD METHOD"})
	if code, word := sdkCode(t, err); code != "fetch_error" || word != "direct" || call.err != err {
		t.Fatalf("a bad method answered %s naming %q (kept %v)", code, word, call.err)
	}
}

// roundTrip adapts a function to an http.RoundTripper.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// direct answers a request udk could not make up ({ok:false err:…}) as the
// word's error, not as a value it cannot convert.
func TestDirectAnswersUDKsFailureAsAnError(t *testing.T) {
	r := seam5Reg(t)
	sdk := plantSDK6(t, r)
	sdk.directRes = map[string]any{"ok": false, "err": errors.New("no auth")}
	if _, err := directAPIHandler([]core.Value{apiMap6()}, nil, nil, r); err == nil || err.Error() != "direct: no auth" {
		t.Fatalf("direct answered %v, want its failure", err)
	}
}
