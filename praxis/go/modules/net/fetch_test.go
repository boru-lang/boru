package net

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
)

// testFetchTypes mints a standalone Fetch-family set for direct
// handler calls (production mints one per import, in the module's build).
func testFetchTypes(t *testing.T) FetchModuleTypes {
	t.Helper()
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return MintFetchTypes(r)
}

func TestFetchFunc(t *testing.T) {
	r := testRegistry(t)
	// fetch is boru:net's: register its natives and check its three
	// signatures.
	for _, n := range FetchNatives(MintFetchTypes(r)) {
		r.RegisterNativeFunc(n)
	}
	fn := r.Lookup("fetch")
	if fn == nil {
		t.Fatal("expected word 'fetch' to be registered")
	}
	if len(fn.Signatures) != 3 {
		t.Errorf("expected 3 signatures, got %d", len(fn.Signatures))
	}
}

// A fetch reaches the peer exactly once, while a request rejected BEFORE the
// send (a missing url) provably sends nothing.
func TestFetchSendsOnceAndRejectsBeforeSend(t *testing.T) {
	var hits atomic.Int64
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(200)
	}))
	defer ts.Close()

	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	ft := MintFetchTypes(r)
	if _, err := ft.fetchStringHandler([]core.Value{core.NewString(ts.URL)}, nil, nil, r); err != nil {
		t.Fatal(err)
	}
	if n := hits.Load(); n != 1 {
		t.Errorf("the server saw %d request(s), want exactly 1", n)
	}

	om := core.NewOrderedMap()
	if _, err := ft.doFetch(om, r); err == nil {
		t.Fatal("missing url must error")
	}
	if n := hits.Load(); n != 1 {
		t.Errorf("a pre-send rejection reached the server: %d request(s), want still 1", n)
	}
}

func TestFetchStringHandler(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Custom", "test-value")
		w.WriteHeader(200)
		w.Write([]byte(`{"hello":"world"}`))
	}))
	defer ts.Close()

	result, err := testFetchTypes(t).fetchStringHandler(
		[]core.Value{core.NewString(ts.URL)},
		nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 result, got %d", len(result))
	}

	resp := result[0]
	if resp.Parent().Name() != "Response" {
		t.Errorf("expected a Fetch Response, got %s", resp.Parent())
	}

	m, _ := core.AsMap(resp)

	okVal, _ := m.Get("ok")
	okb, _ := core.AsBoolean(okVal)
	if !okb {
		t.Error("expected ok to be true")
	}

	statusVal, _ := m.Get("status")
	stati, _ := core.AsInteger(statusVal)
	if stati != 200 {
		t.Errorf("expected status 200, got %d", stati)
	}

	bodyVal, _ := m.Get("body")
	bodys, _ := core.AsString(bodyVal)
	if bodys != `{"hello":"world"}` {
		t.Errorf("expected body '{\"hello\":\"world\"}', got %q", bodys)
	}

	urlVal, _ := m.Get("url")
	urls, _ := core.AsString(urlVal)
	if urls != ts.URL {
		t.Errorf("expected url %q, got %q", ts.URL, urls)
	}

	headersVal, _ := m.Get("headers")
	hm, _ := core.AsMap(headersVal)
	xCustom, ok := hm.Get("x-custom")
	if !ok {
		t.Error("expected x-custom header in response")
	} else {
		xcs, _ := core.AsString(xCustom)
		if xcs != "test-value" {
			t.Errorf("expected x-custom 'test-value', got %q", xcs)
		}
	}
}

func TestFetchMapHandler(t *testing.T) {
	var receivedMethod string
	var receivedBody string
	var receivedHeader string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedMethod = r.Method
		receivedHeader = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		receivedBody = string(b)
		w.WriteHeader(201)
		w.Write([]byte("created"))
	}))
	defer ts.Close()

	headers := core.NewOrderedMap()
	headers.Set("Authorization", core.NewString("Bearer token123"))

	reqMap := core.NewOrderedMap()
	reqMap.Set("url", core.NewString(ts.URL))
	reqMap.Set("method", core.NewString("POST"))
	reqMap.Set("headers", core.NewMap(headers))
	reqMap.Set("body", core.NewString(`{"name":"test"}`))

	result, err := testFetchTypes(t).fetchMapHandler(
		[]core.Value{core.NewMap(reqMap)},
		nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	if receivedMethod != "POST" {
		t.Errorf("expected POST, got %q", receivedMethod)
	}
	if receivedHeader != "Bearer token123" {
		t.Errorf("expected 'Bearer token123', got %q", receivedHeader)
	}
	if receivedBody != `{"name":"test"}` {
		t.Errorf("expected body '{\"name\":\"test\"}', got %q", receivedBody)
	}

	resp, _ := core.AsMap(result[0])
	okVal, _ := resp.Get("ok")
	okb, _ := core.AsBoolean(okVal)
	if !okb {
		t.Error("expected ok to be true for 201")
	}
	statusVal, _ := resp.Get("status")
	stati, _ := core.AsInteger(statusVal)
	if stati != 201 {
		t.Errorf("expected status 201, got %d", stati)
	}
	bodyVal, _ := resp.Get("body")
	bodys, _ := core.AsString(bodyVal)
	if bodys != "created" {
		t.Errorf("expected body 'created', got %q", bodys)
	}
}

func TestFetchStringMapHandler(t *testing.T) {
	var receivedMethod string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedMethod = r.Method
		w.WriteHeader(200)
		w.Write([]byte("ok"))
	}))
	defer ts.Close()

	opts := core.NewOrderedMap()
	opts.Set("method", core.NewString("PUT"))

	result, err := testFetchTypes(t).fetchStringMapHandler(
		[]core.Value{core.NewString(ts.URL), core.NewMap(opts)},
		nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	if receivedMethod != "PUT" {
		t.Errorf("expected PUT, got %q", receivedMethod)
	}

	resp, _ := core.AsMap(result[0])
	statusVal, _ := resp.Get("status")
	stati, _ := core.AsInteger(statusVal)
	if stati != 200 {
		t.Errorf("expected status 200, got %d", stati)
	}
}

func TestFetchMissingURL(t *testing.T) {
	reqMap := core.NewOrderedMap()
	reqMap.Set("method", core.NewString("GET"))

	_, err := testFetchTypes(t).fetchMapHandler(
		[]core.Value{core.NewMap(reqMap)},
		nil, nil, nil,
	)
	if err == nil {
		t.Fatal("expected error for missing url")
	}
	if !strings.Contains(err.Error(), "url") {
		t.Errorf("expected error about url, got %q", err.Error())
	}
}

func TestFetchDefaultMethodIsGET(t *testing.T) {
	var receivedMethod string

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedMethod = r.Method
		w.WriteHeader(200)
	}))
	defer ts.Close()

	reqMap := core.NewOrderedMap()
	reqMap.Set("url", core.NewString(ts.URL))

	_, err := testFetchTypes(t).fetchMapHandler(
		[]core.Value{core.NewMap(reqMap)},
		nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if receivedMethod != "GET" {
		t.Errorf("expected GET, got %q", receivedMethod)
	}
}

func TestFetchResponseNotOk(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(404)
		w.Write([]byte("not found"))
	}))
	defer ts.Close()

	result, err := testFetchTypes(t).fetchStringHandler(
		[]core.Value{core.NewString(ts.URL)},
		nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	resp, _ := core.AsMap(result[0])
	okVal, _ := resp.Get("ok")
	okb, _ := core.AsBoolean(okVal)
	if okb {
		t.Error("expected ok to be false for 404")
	}
	statusVal, _ := resp.Get("status")
	stati, _ := core.AsInteger(statusVal)
	if stati != 404 {
		t.Errorf("expected status 404, got %d", stati)
	}
	bodyVal, _ := resp.Get("body")
	bodys, _ := core.AsString(bodyVal)
	if bodys != "not found" {
		t.Errorf("expected body 'not found', got %q", bodys)
	}
}

func TestFetchRedirect(t *testing.T) {
	// Final destination server.
	final := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.Write([]byte("final"))
	}))
	defer final.Close()

	// Redirect server.
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, final.URL, http.StatusMovedPermanently)
	}))
	defer redirect.Close()

	result, err := testFetchTypes(t).fetchStringHandler(
		[]core.Value{core.NewString(redirect.URL)},
		nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	resp, _ := core.AsMap(result[0])
	urlVal, _ := resp.Get("url")
	urls, _ := core.AsString(urlVal)
	if urls != final.URL {
		t.Errorf("expected final url %q, got %q", final.URL, urls)
	}
	bodyVal, _ := resp.Get("body")
	bodys, _ := core.AsString(bodyVal)
	if bodys != "final" {
		t.Errorf("expected body 'final', got %q", bodys)
	}
}

func TestFetchTimeout(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
		w.WriteHeader(200)
	}))
	defer ts.Close()

	reqMap := core.NewOrderedMap()
	reqMap.Set("url", core.NewString(ts.URL))
	reqMap.Set("timeout", core.NewInteger(1)) // 1ms timeout

	_, err := testFetchTypes(t).fetchMapHandler(
		[]core.Value{core.NewMap(reqMap)},
		nil, nil, nil,
	)
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestFetchResponseHeaders(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Request-Id", "abc123")
		w.WriteHeader(200)
		w.Write([]byte("{}"))
	}))
	defer ts.Close()

	result, err := testFetchTypes(t).fetchStringHandler(
		[]core.Value{core.NewString(ts.URL)},
		nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	resp, _ := core.AsMap(result[0])
	headersVal, _ := resp.Get("headers")
	hm, _ := core.AsMap(headersVal)

	ct, ok := hm.Get("content-type")
	if !ok {
		t.Error("expected content-type header")
	} else {
		cts, _ := core.AsString(ct)
		if cts != "application/json" {
			t.Errorf("expected 'application/json', got %q", cts)
		}
	}

	xrid, ok := hm.Get("x-request-id")
	if !ok {
		t.Error("expected x-request-id header")
	} else {
		xrids, _ := core.AsString(xrid)
		if xrids != "abc123" {
			t.Errorf("expected 'abc123', got %q", xrids)
		}
	}
}

func TestFetchResponseType(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
	}))
	defer ts.Close()

	result, err := testFetchTypes(t).fetchStringHandler(
		[]core.Value{core.NewString(ts.URL)},
		nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	resp := result[0]
	// Ideal/Fetch/Response is an Ideal-family kind.
	if !resp.Parent().ConformsTo(core.TIdeal) {
		t.Errorf("expected response to match Ideal, got %s", resp.Parent())
	}
	if resp.Parent().Name() != "Response" {
		t.Errorf("expected Ideal/Fetch/Response, got %s", resp.Parent())
	}
}

func TestFetchServerError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte("internal server error"))
	}))
	defer ts.Close()

	result, err := testFetchTypes(t).fetchStringHandler(
		[]core.Value{core.NewString(ts.URL)},
		nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	resp, _ := core.AsMap(result[0])
	okVal, _ := resp.Get("ok")
	okb, _ := core.AsBoolean(okVal)
	if okb {
		t.Error("expected ok to be false for 500")
	}
	statusVal, _ := resp.Get("status")
	stati, _ := core.AsInteger(statusVal)
	if stati != 500 {
		t.Errorf("expected status 500, got %d", stati)
	}
}
