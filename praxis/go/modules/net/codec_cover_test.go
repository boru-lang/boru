package net

import (
	"errors"
	"math"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/process"
	pure "github.com/boru-lang/boru/pure/go"
)

// Direct unit coverage for codec.go's package-level pieces: the
// codec plumbing (invokeFn / resolveCodec / readDecodeStep), the
// listen/connect option validation, the HTTP router matchers, the
// built-in codec edge branches, and the JSON <-> Value converters.
// Positive shapes are paired with the rejected ones per lang/go/CLAUDE.md;
// the session-loop and endpoint-transport arms live in
// codec_cover2_test.go.

// newCodecTestRegistry builds the same registry shape runNetSteps uses,
// so the codec's package-level functions can be driven directly.
func newCodecTestRegistry(t *testing.T) *core.Registry {
	t.Helper()
	reg, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	reg.ParseFunc = parser.Parse
	return reg
}

// emptyService is an in-process Service with an empty state, which cannot
// fail.
func emptyService(t *testing.T) core.Value {
	t.Helper()
	svc, err := process.NewServiceValue(nil)
	if err != nil {
		t.Fatalf("NewServiceValue(nil): %v", err)
	}
	return svc
}

// runNetStepsReg is runNetSteps returning the registry too, so a test can
// keep driving package-level functions against values the steps produced.
func runNetStepsReg(t *testing.T, steps []string) (*core.Registry, []core.Value, error) {
	t.Helper()
	reg := newCodecTestRegistry(t)
	engine := core.NewTop(reg)
	var result []core.Value
	for _, step := range steps {
		vals, pErr := parser.Parse(step)
		if pErr != nil {
			return reg, nil, pErr
		}
		var err error
		result, err = engine.Run(vals)
		if err != nil {
			return reg, nil, err
		}
	}
	return reg, result, nil
}

// codecTestMap builds a concrete Map value from key/value pairs.
func codecTestMap(pairs ...any) core.Value {
	m := core.NewOrderedMap()
	for i := 0; i+1 < len(pairs); i += 2 {
		m.Set(pairs[i].(string), pairs[i+1].(core.Value))
	}
	return core.NewMap(m)
}

// goFnErr builds a 1-arg Go-backed codec function that always errors.
func goFnErr(msg string) core.Value {
	return goFn("err-fn", 1, func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		return nil, errors.New(msg)
	})
}

// goFnConst builds a 1-arg Go-backed codec function returning a fixed value.
func goFnConst(v core.Value) core.Value {
	return goFn("const-fn", 1, func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		return []core.Value{v}, nil
	})
}

// ---- invokeFn ----

func TestInvokeFnDirectArms(t *testing.T) {
	reg := newCodecTestRegistry(t)

	// Not a function at all.
	if _, err := invokeFn(reg, "call", core.NewInteger(1), core.NewInteger(2)); err == nil ||
		!strings.Contains(err.Error(), "not a function") {
		t.Errorf("non-function codec entry must be rejected, got %v", err)
	}

	// A Go handler error propagates.
	if _, err := invokeFn(reg, "call", goFnErr("boom"), core.NewInteger(1)); err == nil ||
		!strings.Contains(err.Error(), "boom") {
		t.Errorf("Go handler error must propagate, got %v", err)
	}

	// A Go handler with no results yields None.
	empty := goFn("empty-fn", 1, func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		return nil, nil
	})
	res, err := invokeFn(reg, "call", empty, core.NewInteger(1))
	if err != nil {
		t.Fatalf("empty Go handler: %v", err)
	}
	if core.IsConcrete(&res) || res.String() != "None" {
		t.Errorf("empty Go handler must yield None, got %v", res)
	}

	// Arity mismatch: neither the Go fast path nor MatchFnSig accepts it.
	two := goFn("two-fn", 2, func(_ []core.Value, _ map[string]core.Value, _ []core.Value, _ *core.Registry) ([]core.Value, error) {
		return nil, nil
	})
	if _, err := invokeFn(reg, "call", two, core.NewInteger(1)); err == nil ||
		!strings.Contains(err.Error(), "does not accept 1 argument") {
		t.Errorf("arity mismatch must be rejected, got %v", err)
	}

	// Positive: the Go fast path returns the handler's last result.
	res, err = invokeFn(reg, "call", goFnConst(core.NewString("ok")), core.NewInteger(1))
	if err != nil {
		t.Fatalf("const Go handler: %v", err)
	}
	if s, sErr := core.AsString(res); sErr != nil || s != "ok" {
		t.Errorf("const Go handler = %v, want ok", res)
	}
}

func TestInvokeFnBoruArms(t *testing.T) {
	// A boru-authored codec function whose body fails at run time.
	reg, vals, err := runNetStepsReg(t, []string{`([b:Any] => [zzz-undefined-codec-word])`})
	if err != nil {
		t.Fatalf("build failing lambda: %v", err)
	}
	fn := vals[len(vals)-1]
	if _, iErr := invokeFn(reg, "call", fn, core.NewInteger(1)); iErr == nil {
		t.Error("failing boru codec body must surface its error")
	}

	// A boru-authored codec function producing no values yields None.
	reg2, vals2, err := runNetStepsReg(t, []string{`([b:Any] => [b drop])`})
	if err != nil {
		t.Fatalf("build empty lambda: %v", err)
	}
	fn2 := vals2[len(vals2)-1]
	res, iErr := invokeFn(reg2, "call", fn2, core.NewInteger(1))
	if iErr != nil {
		t.Fatalf("empty boru codec body: %v", iErr)
	}
	if core.IsConcrete(&res) || res.String() != "None" {
		t.Errorf("empty boru codec body must yield None, got %v", res)
	}
}

// ---- resolveCodec ----

func TestResolveCodecArms(t *testing.T) {
	reg := newCodecTestRegistry(t)

	// Not a map at all.
	if _, err := resolveCodec(reg, core.NewInteger(3), "listen"); err == nil ||
		!strings.Contains(err.Error(), "codec") {
		t.Errorf("non-map codec must be rejected, got %v", err)
	}

	// Missing encode: (decode alone is not enough).
	if _, err := resolveCodec(reg, codecTestMap("decode", goFnConst(needMap(1))), "listen"); err == nil ||
		!strings.Contains(err.Error(), "decode: and encode:") {
		t.Errorf("codec without encode must be rejected, got %v", err)
	}

	// Positive: a {decode encode} pair resolves, defaulting the client side.
	cf, err := resolveCodec(reg, codecTestMap(
		"decode", goFnConst(needMap(1)),
		"encode", goFnConst(pure.NewBytes([]byte("x")))), "listen")
	if err != nil {
		t.Fatalf("minimal codec must resolve: %v", err)
	}
	out, iErr := invokeFn(reg, "call", cf.encodeReq, core.NewInteger(1))
	if iErr != nil {
		t.Fatalf("defaulted encode-req: %v", iErr)
	}
	if b, ok := pure.AsBytes(out); !ok || string(b) != "x" {
		t.Errorf("encode-req must default to encode, got %v", out)
	}
}

// ---- readDecodeStep ----

func TestReadDecodeStepShapes(t *testing.T) {
	// Not a map.
	if step := readDecodeStep(core.NewInteger(1)); step.invalid == "" {
		t.Error("non-map decode result must be invalid")
	}
	// {need: n} — a concrete need is a valid continuation.
	if step := readDecodeStep(codecTestMap("need", core.NewInteger(4))); !step.need || step.invalid != "" {
		t.Errorf("{need: 4} must read as need, got %+v", step)
	}
	// {need: Integer} — a type literal is not a byte count.
	if step := readDecodeStep(codecTestMap("need", core.NewTypeLiteral(core.TInteger))); step.invalid == "" {
		t.Error("non-concrete need: must be invalid")
	}
	// A map with neither need: nor msg:.
	if step := readDecodeStep(codecTestMap("foo", core.NewInteger(1))); step.invalid == "" ||
		!strings.Contains(step.invalid, "msg") {
		t.Errorf("decode result without msg: must be invalid, got %+v", step)
	}
	// Positive: {msg rest}.
	step := readDecodeStep(msgRest(core.NewString("m"), []byte("tail")))
	if step.invalid != "" || step.need || string(step.rest) != "tail" {
		t.Errorf("{msg rest} must read cleanly, got %+v", step)
	}
}

// ---- listen {codec} svc / connect argument validation ----

func TestListenSvcHandlerArgErrors(t *testing.T) {
	reg := newCodecTestRegistry(t)
	svc := emptyService(t)

	// Second argument must be a Service.
	if _, err := listenSvcHandler([]core.Value{codecTestMap(), core.NewInteger(1)}, nil, nil, reg); err == nil ||
		!strings.Contains(err.Error(), "Service") {
		t.Errorf("non-Service arg must be rejected, got %v", err)
	}
	// Options must be a concrete map.
	if _, err := listenSvcHandler([]core.Value{core.NewTypeLiteral(core.TMap), svc}, nil, nil, reg); err == nil {
		t.Error("type-literal options must be rejected")
	}
	// codec: present but not a codec map.
	if _, err := listenSvcHandler([]core.Value{
		codecTestMap("tcp", core.NewInteger(0), "codec", core.NewInteger(9)), svc}, nil, nil, reg); err == nil ||
		!strings.Contains(err.Error(), "codec") {
		t.Errorf("bad codec must be rejected, got %v", err)
	}
	// A valid codec but an unbindable port: the Tier-1 listen error surfaces.
	if _, err := listenSvcHandler([]core.Value{
		codecTestMap("tcp", core.NewInteger(-1), "codec", makeLinesCodec()), svc}, nil, nil, reg); err == nil ||
		!strings.Contains(err.Error(), "port") {
		t.Errorf("bad port must surface the listen error, got %v", err)
	}
}

func TestConnectHandlerArgErrors(t *testing.T) {
	reg := newCodecTestRegistry(t)

	// Options must be a concrete map.
	if _, err := connectHandler([]core.Value{core.NewTypeLiteral(core.TMap)}, nil, nil, reg); err == nil {
		t.Error("type-literal options must be rejected")
	}
	// A codec: is required.
	if _, err := connectHandler([]core.Value{
		codecTestMap("tcp", core.NewString("127.0.0.1:1"))}, nil, nil, reg); err == nil ||
		!strings.Contains(err.Error(), "codec") {
		t.Errorf("missing codec must be rejected, got %v", err)
	}
	// codec: present but not a codec map.
	if _, err := connectHandler([]core.Value{
		codecTestMap("tcp", core.NewString("127.0.0.1:1"), "codec", core.NewInteger(1))}, nil, nil, reg); err == nil ||
		!strings.Contains(err.Error(), "codec") {
		t.Errorf("bad codec must be rejected, got %v", err)
	}
	// A valid codec but a bad dial target: the Tier-1 connect-raw error surfaces.
	if _, err := connectHandler([]core.Value{
		codecTestMap("tcp", core.NewInteger(9), "codec", makeLinesCodec())}, nil, nil, reg); err == nil ||
		!strings.Contains(err.Error(), "host:port") {
		t.Errorf("integer dial target must surface the connect-raw error, got %v", err)
	}
}

// ---- HTTP router: httpShape / matchPathTemplate / withMeta ----

func TestHTTPShapeArms(t *testing.T) {
	// Not a map.
	if _, _, ok := httpShape(core.NewString("x")); ok {
		t.Error("non-map message must not look like HTTP")
	}
	// A map without method/path.
	if _, _, ok := httpShape(codecTestMap("line", core.NewString("x"))); ok {
		t.Error("map without method/path must not look like HTTP")
	}
	// method present but not a String.
	if _, _, ok := httpShape(codecTestMap(
		"method", core.NewInteger(1), "path", core.NewString("/x"))); ok {
		t.Error("non-string method must not look like HTTP")
	}
	// Positive.
	m, p, ok := httpShape(codecTestMap(
		"method", core.NewString("GET"), "path", core.NewString("/x")))
	if !ok || m != "GET" || p != "/x" {
		t.Errorf("httpShape = %q %q %v, want GET /x true", m, p, ok)
	}
}

func TestMatchPathTemplateArms(t *testing.T) {
	// Named splat binds the joined remainder.
	params, ok := matchPathTemplate("/files/*rest", "/files/a/b")
	if !ok {
		t.Fatal("/files/*rest must match /files/a/b")
	}
	mp, _ := core.AsMap(params)
	if v, _ := mp.Get("rest"); core.ValToString(v) != "a/b" {
		t.Errorf("*rest = %v, want a/b", v)
	}
	// Anonymous splat defaults to `rest`, and matches an exhausted path.
	params, ok = matchPathTemplate("/files/*", "/files")
	if !ok {
		t.Fatal("/files/* must match /files")
	}
	mp, _ = core.AsMap(params)
	if v, _ := mp.Get("rest"); core.ValToString(v) != "" {
		t.Errorf("anonymous * on exhausted path = %v, want empty", v)
	}
	// Template longer than the path.
	if _, ok := matchPathTemplate("/a/b", "/a"); ok {
		t.Error("/a/b must not match /a")
	}
	// Path longer than the template.
	if _, ok := matchPathTemplate("/a", "/a/b"); ok {
		t.Error("/a must not match /a/b")
	}
	// Literal segment mismatch.
	if _, ok := matchPathTemplate("/a/:id", "/b/1"); ok {
		t.Error("/a/:id must not match /b/1")
	}
	// Root template: both sides split to nothing.
	if _, ok := matchPathTemplate("/", "/"); !ok {
		t.Error("/ must match /")
	}
	// Positive :param binding.
	params, ok = matchPathTemplate("/todos/:id", "/todos/7")
	if !ok {
		t.Fatal("/todos/:id must match /todos/7")
	}
	mp, _ = core.AsMap(params)
	if v, _ := mp.Get("id"); core.ValToString(v) != "7" {
		t.Errorf(":id = %v, want 7", v)
	}
}

func TestWithMetaNonMapMessage(t *testing.T) {
	// A scalar message is wrapped as {msg: ...} so routing still works.
	out := withMeta(core.NewString("ping"), core.Value{}, nil)
	mp, _ := core.AsMap(out)
	if mp == nil {
		t.Fatal("withMeta must produce a map")
	}
	if v, ok := mp.Get("msg"); !ok || core.ValToString(v) != "ping" {
		t.Errorf("wrapped scalar = %v, want msg: ping", out)
	}
	// A map message copies fields and takes overrides + @peer.
	peer := codecTestMap("host", core.NewString("h"))
	out = withMeta(codecTestMap("a", core.NewInteger(1)), peer,
		map[string]core.Value{"path": core.NewString("/p")})
	mp, _ = core.AsMap(out)
	if _, ok := mp.Get("a"); !ok {
		t.Error("withMeta must copy message fields")
	}
	if _, ok := mp.Get("@peer"); !ok {
		t.Error("withMeta must attach @peer for a concrete peer")
	}
	if v, _ := mp.Get("path"); core.ValToString(v) != "/p" {
		t.Error("withMeta must apply overrides")
	}
}

// ---- built-in codec branch arms ----

func TestLinesCodecArms(t *testing.T) {
	reg := newCodecTestRegistry(t)
	cf, err := resolveCodec(reg, makeLinesCodec(), "t")
	if err != nil {
		t.Fatal(err)
	}
	// No newline yet: ask for more bytes.
	res, dErr := invokeFn(reg, "call", cf.decode, pure.NewBytes([]byte("abc")))
	if dErr != nil {
		t.Fatal(dErr)
	}
	if step := readDecodeStep(res); !step.need {
		t.Errorf("partial line must return {need}, got %v", res)
	}
	// A map reply without line: renders via ValToString.
	out, eErr := invokeFn(reg, "call", cf.encode, codecTestMap("a", core.NewInteger(1)))
	if eErr != nil {
		t.Fatal(eErr)
	}
	if b, ok := pure.AsBytes(out); !ok || !strings.HasSuffix(string(b), "\n") || !strings.Contains(string(b), "a") {
		t.Errorf("map-without-line encode = %v", out)
	}
	// A non-string, non-map scalar reply renders via ValToString.
	out, eErr = invokeFn(reg, "call", cf.encode, core.NewInteger(42))
	if eErr != nil {
		t.Fatal(eErr)
	}
	if b, ok := pure.AsBytes(out); !ok || string(b) != "42\n" {
		t.Errorf("integer encode = %q, want 42\\n", out)
	}
}

func TestJSONLinesCodecArms(t *testing.T) {
	reg := newCodecTestRegistry(t)
	cf, err := resolveCodec(reg, makeJSONLinesCodec(), "t")
	if err != nil {
		t.Fatal(err)
	}
	// No newline yet.
	res, dErr := invokeFn(reg, "call", cf.decode, pure.NewBytes([]byte(`{"a":1}`)))
	if dErr != nil {
		t.Fatal(dErr)
	}
	if step := readDecodeStep(res); !step.need {
		t.Errorf("partial NDJSON frame must return {need}, got %v", res)
	}
	// A malformed frame is a codec error.
	if _, dErr := invokeFn(reg, "call", cf.decode, pure.NewBytes([]byte("{oops\n"))); dErr == nil ||
		!strings.Contains(dErr.Error(), "malformed JSON") {
		t.Errorf("malformed frame must error, got %v", dErr)
	}
	// An unencodable reply (NaN) is a codec error.
	if _, eErr := invokeFn(reg, "call", cf.encode, core.NewFloat(math.NaN())); eErr == nil ||
		!strings.Contains(eErr.Error(), "unencodable") {
		t.Errorf("NaN reply must be unencodable, got %v", eErr)
	}
	// Positive round shape.
	out, eErr := invokeFn(reg, "call", cf.encode, codecTestMap("a", core.NewInteger(1)))
	if eErr != nil {
		t.Fatal(eErr)
	}
	if b, ok := pure.AsBytes(out); !ok || string(b) != "{\"a\":1}\n" {
		t.Errorf("json-lines encode = %q", out)
	}
}

func TestHTTPCodecDecodeArms(t *testing.T) {
	reg := newCodecTestRegistry(t)
	cf, err := resolveCodec(reg, makeHTTPCodec(), "t")
	if err != nil {
		t.Fatal(err)
	}
	// Incomplete head: ask for more.
	res, dErr := invokeFn(reg, "call", cf.decode, pure.NewBytes([]byte("GET /")))
	if dErr != nil {
		t.Fatal(dErr)
	}
	if step := readDecodeStep(res); !step.need {
		t.Errorf("partial request must return {need}, got %v", res)
	}
	// Incomplete body: content-length says more is coming.
	res, dErr = invokeFn(reg, "call", cf.decode,
		pure.NewBytes([]byte("GET / HTTP/1.1\r\ncontent-length: 5\r\n\r\nab")))
	if dErr != nil {
		t.Fatal(dErr)
	}
	if step := readDecodeStep(res); !step.need {
		t.Errorf("short body must return {need}, got %v", res)
	}
	// A bad content-length is a codec error.
	if _, dErr := invokeFn(reg, "call", cf.decode,
		pure.NewBytes([]byte("GET / HTTP/1.1\r\ncontent-length: zz\r\n\r\n"))); dErr == nil ||
		!strings.Contains(dErr.Error(), "content-length") {
		t.Errorf("bad content-length must error, got %v", dErr)
	}
	// A junk request line is a codec error.
	if _, dErr := invokeFn(reg, "call", cf.decode, pure.NewBytes([]byte("JUNK\r\n\r\n"))); dErr == nil ||
		!strings.Contains(dErr.Error(), "malformed request line") {
		t.Errorf("junk request line must error, got %v", dErr)
	}
	// A query string splits off the path and parses pairs (and bare keys).
	res, dErr = invokeFn(reg, "call", cf.decode,
		pure.NewBytes([]byte("GET /a?x=1&flag HTTP/1.1\r\n\r\n")))
	if dErr != nil {
		t.Fatal(dErr)
	}
	step := readDecodeStep(res)
	if step.invalid != "" || step.need {
		t.Fatalf("query request must decode, got %+v", step)
	}
	mp, _ := core.AsMap(step.msg)
	if pv, _ := mp.Get("path"); core.ValToString(pv) != "/a" {
		t.Errorf("path = %v, want /a", step.msg)
	}
	qv, _ := mp.Get("query")
	qm, _ := core.AsMap(qv)
	if v, _ := qm.Get("x"); core.ValToString(v) != "1" {
		t.Errorf("query.x = %v, want 1", qv)
	}
	if v, ok := qm.Get("flag"); !ok || core.ValToString(v) != "" {
		t.Errorf("bare query key must map to empty, got %v", qv)
	}
}

func TestHTTPCodecEncodeArms(t *testing.T) {
	reg := newCodecTestRegistry(t)
	cf, err := resolveCodec(reg, makeHTTPCodec(), "t")
	if err != nil {
		t.Fatal(err)
	}
	// Explicit status + headers + body.
	out, eErr := invokeFn(reg, "call", cf.encode, codecTestMap(
		"status", core.NewInteger(201),
		"headers", codecTestMap("x-token", core.NewString("t1")),
		"body", core.NewString("hi")))
	if eErr != nil {
		t.Fatal(eErr)
	}
	b, _ := pure.AsBytes(out)
	for _, want := range []string{"HTTP/1.1 201 Created", "x-token: t1", "content-length: 2", "hi"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("encoded response missing %q in %q", want, b)
		}
	}
	// A non-no_match error reply maps to 500.
	out, eErr = invokeFn(reg, "call", cf.encode, codecTestMap(
		"error", core.NewString("boom"), "message", core.NewString("m")))
	if eErr != nil {
		t.Fatal(eErr)
	}
	b, _ = pure.AsBytes(out)
	if !strings.Contains(string(b), "HTTP/1.1 500 Internal Server Error") {
		t.Errorf("error reply must map to 500, got %q", b)
	}
	// A Bytes body ships raw with an octet-stream content type.
	out, eErr = invokeFn(reg, "call", cf.encode, codecTestMap(
		"status", core.NewInteger(200), "body", pure.NewBytes([]byte{1, 2, 3})))
	if eErr != nil {
		t.Fatal(eErr)
	}
	b, _ = pure.AsBytes(out)
	if !strings.Contains(string(b), "application/octet-stream") {
		t.Errorf("bytes body must imply octet-stream, got %q", b)
	}
}

func TestHTTPCodecEncodeReqArms(t *testing.T) {
	reg := newCodecTestRegistry(t)
	cf, err := resolveCodec(reg, makeHTTPCodec(), "t")
	if err != nil {
		t.Fatal(err)
	}
	// A request must be a map.
	if _, eErr := invokeFn(reg, "call", cf.encodeReq, core.NewInteger(1)); eErr == nil ||
		!strings.Contains(eErr.Error(), "must be a") {
		t.Errorf("non-map request must be rejected, got %v", eErr)
	}
	// A structured body implies a JSON content type.
	out, eErr := invokeFn(reg, "call", cf.encodeReq, codecTestMap(
		"method", core.NewString("POST"),
		"path", core.NewString("/p"),
		"body", codecTestMap("a", core.NewInteger(1))))
	if eErr != nil {
		t.Fatal(eErr)
	}
	b, _ := pure.AsBytes(out)
	for _, want := range []string{"POST /p HTTP/1.1", "content-type: application/json", `{"a":1}`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("encoded request missing %q in %q", want, b)
		}
	}
}

func TestHTTPCodecDecodeRespArms(t *testing.T) {
	reg := newCodecTestRegistry(t)
	cf, err := resolveCodec(reg, makeHTTPCodec(), "t")
	if err != nil {
		t.Fatal(err)
	}
	// Incomplete response: ask for more.
	res, dErr := invokeFn(reg, "call", cf.decodeResp, pure.NewBytes([]byte("HTTP/1.1 200")))
	if dErr != nil {
		t.Fatal(dErr)
	}
	if step := readDecodeStep(res); !step.need {
		t.Errorf("partial response must return {need}, got %v", res)
	}
	// A bad content-length is a codec error.
	if _, dErr := invokeFn(reg, "call", cf.decodeResp,
		pure.NewBytes([]byte("HTTP/1.1 200 OK\r\ncontent-length: zz\r\n\r\n"))); dErr == nil ||
		!strings.Contains(dErr.Error(), "content-length") {
		t.Errorf("bad content-length must error, got %v", dErr)
	}
	// A junk status line is a codec error.
	if _, dErr := invokeFn(reg, "call", cf.decodeResp, pure.NewBytes([]byte("BAD\r\n\r\n"))); dErr == nil ||
		!strings.Contains(dErr.Error(), "malformed status line") {
		t.Errorf("junk status line must error, got %v", dErr)
	}
}

// ---- renderHTTPBody / httpStatusText ----

func TestRenderHTTPBodyArms(t *testing.T) {
	if b, ct, err := renderHTTPBody(pure.NewBytes([]byte("raw"))); string(b) != "raw" ||
		ct != "application/octet-stream" || err != nil {
		t.Errorf("bytes body = %q %q %v", b, ct, err)
	}
	if b, ct, err := renderHTTPBody(core.NewString("txt")); string(b) != "txt" ||
		!strings.HasPrefix(ct, "text/plain") || err != nil {
		t.Errorf("string body = %q %q %v", b, ct, err)
	}
	if b, ct, err := renderHTTPBody(core.NewTypeLiteral(core.TMap)); b != nil || ct != "" || err != nil {
		t.Errorf("type-literal body = %q %q %v, want empty", b, ct, err)
	}
	// NaN cannot marshal: falls back to ValToString text.
	if b, ct, err := renderHTTPBody(core.NewFloat(math.NaN())); len(b) == 0 ||
		!strings.HasPrefix(ct, "text/plain") || err != nil {
		t.Errorf("NaN body = %q %q %v", b, ct, err)
	}
	if b, ct, err := renderHTTPBody(codecTestMap("a", core.NewInteger(1))); string(b) != `{"a":1}` ||
		ct != "application/json" || err != nil {
		t.Errorf("map body = %q %q %v", b, ct, err)
	}
	// A body that holds itself has no end: refused, never sent as the
	// marker's text.
	if b, ct, err := renderHTTPBody(selfMap()); !core.IsValueTooDeep(err) || b != nil || ct != "" {
		t.Errorf("a body that holds itself = %q %q %v, want the refusal", b, ct, err)
	}
}

func TestHTTPStatusTextTable(t *testing.T) {
	for _, tc := range []struct {
		code int
		want string
	}{
		{200, "OK"}, {201, "Created"}, {204, "No Content"}, {206, "Partial Content"},
		{400, "Bad Request"}, {404, "Not Found"}, {409, "Conflict"},
		{416, "Range Not Satisfiable"}, {500, "Internal Server Error"},
		{418, "Status"},
	} {
		if got := httpStatusText(tc.code); got != tc.want {
			t.Errorf("httpStatusText(%d) = %q, want %q", tc.code, got, tc.want)
		}
	}
}

// ---- JSON <-> Value ----

func TestJSONValueConversionArms(t *testing.T) {
	// null -> None.
	v, err := jsonToValue([]byte("null"))
	if err != nil || core.IsConcrete(&v) || v.String() != "None" {
		t.Errorf("null = %v (%v), want None", v, err)
	}
	// A decimal stays a Float.
	v, err = jsonToValue([]byte("1.5"))
	if err != nil {
		t.Fatal(err)
	}
	if f, fErr := core.AsFloat(v); fErr != nil || f != 1.5 {
		t.Errorf("1.5 = %v, want Float 1.5", v)
	}
	// Arrays convert element-wise.
	v, err = jsonToValue([]byte(`[1, true, "s"]`))
	if err != nil {
		t.Fatal(err)
	}
	lst, lErr := core.AsList(v)
	if lErr != nil || lst.Len() != 3 {
		t.Fatalf("array = %v", v)
	}
	// Objects sort keys deterministically.
	v, err = jsonToValue([]byte(`{"b":2,"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	mp, _ := core.AsMap(v)
	if keys := mp.Keys(); len(keys) != 2 || keys[0] != "a" {
		t.Errorf("object keys = %v, want sorted", mp.Keys())
	}
	// Malformed JSON errors.
	if _, err := jsonToValue([]byte("{")); err == nil {
		t.Error("malformed JSON must error")
	}
	// The defensive default leaf renders as a string.
	dv := anyJSONToValue(7)
	if s, sErr := core.AsString(dv); sErr != nil || s != "7" {
		t.Errorf("default leaf = %v, want \"7\"", dv)
	}
	// A non-concrete value serializes as null.
	data, err := valueToJSON(core.NewTypeLiteral(core.TMap))
	if err != nil || string(data) != "null" {
		t.Errorf("type literal = %q (%v), want null", data, err)
	}
	// Positive: integer-preserving round trip.
	data, err = valueToJSON(codecTestMap("n", core.NewInteger(9)))
	if err != nil || string(data) != `{"n":9}` {
		t.Errorf("map = %q (%v)", data, err)
	}
}

func TestJSONReadyGuardsReaders(t *testing.T) {
	if got := JSONReady(strings.NewReader("x")); got != nil {
		t.Errorf("io.Reader leaf = %v, want nil", got)
	}
	m := map[string]any{"r": strings.NewReader("x"), "n": 1}
	out, ok := JSONReady(m).(map[string]any)
	if !ok || out["r"] != nil || out["n"] != 1 {
		t.Errorf("nested reader = %v", out)
	}
	l := []any{strings.NewReader("x"), "s"}
	outL, ok := JSONReady(l).([]any)
	if !ok || outL[0] != nil || outL[1] != "s" {
		t.Errorf("list reader = %v", outL)
	}
}
