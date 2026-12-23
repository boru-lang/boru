package net

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/policy"
)

// Send asks the run's network policy before anything goes out, and a
// refusal is coded and names the word that asked (NUR565: the SDK words'
// requests reached the network past the policy).
func TestSendAsksThePolicyFirst(t *testing.T) {
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer ts.Close()
	elsewhere, err := policy.LoadInline(`{
		name: "elsewhere-only"
		scopes: { network: { words: { default: "deny", rules: [
			{ allow: ["connect"], where: { host: ["api.example.com"] } }
		] } } }
	}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		pol  policy.Policy
		code string
	}{
		{"sandbox", loadPolicy(t, "sandbox"), "capability_not_installed"},
		{"another host only", elsewhere, "permission_denied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := defaultRegistryWithPolicy(tc.pol)
			if err != nil {
				t.Fatal(err)
			}
			req, err := http.NewRequest(http.MethodGet, ts.URL+"/x", nil)
			if err != nil {
				t.Fatal(err)
			}
			reply, err := Send(r, "list", req)
			var be *core.BoruError
			if !errors.As(err, &be) || be.Code != tc.code {
				t.Fatalf("err = %v, want %s", err, tc.code)
			}
			if be.Src != "list" {
				t.Errorf("the refusal names %q, not the word that asked", be.Src)
			}
			if reply != nil {
				t.Errorf("a refusal answered %+v", reply)
			}
		})
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("the server saw %d requests past the policy", n)
	}
}

// Send goes through the host's transport, under the run's context: the
// request a transport is handed carries the run's context, not the one the
// caller built it with, and a transport the host declines is a coded,
// unsent `transport` error.
func TestSendUsesTheHostsTransport(t *testing.T) {
	r := testRegistry(t)
	rt := &stubTransport{status: 202, body: "from the stub"}
	praxis.SetHostHTTPOps(r, stubHTTPOps{rt: rt})
	type key struct{}
	req, err := http.NewRequestWithContext(context.WithValue(context.Background(), key{}, "caller's"),
		http.MethodPost, "https://stub.invalid/thing", strings.NewReader("payload"))
	if err != nil {
		t.Fatal(err)
	}
	reply, err := Send(r, "create", req)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if reply.StatusCode != 202 || string(reply.Body) != "from the stub" || reply.URL.String() != "https://stub.invalid/thing" {
		t.Fatalf("answered %d %q from %v", reply.StatusCode, reply.Body, reply.URL)
	}
	if rt.seen == nil || rt.seen.Context().Value(key{}) != nil {
		t.Fatal("the transport was handed the caller's context, not the run's")
	}
	if got, _ := io.ReadAll(rt.seen.Body); string(got) != "payload" || rt.seen.Method != http.MethodPost {
		t.Errorf("the transport saw %s with body %q", rt.seen.Method, got)
	}

	declined := testRegistry(t)
	praxis.SetHostHTTPOps(declined, stubHTTPOps{err: errors.New("no transport for you")})
	_, err = Send(declined, "create", req)
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "transport" || !strings.Contains(err.Error(), "create: tls: no transport for you") {
		t.Fatalf("err = %v, want a transport error naming create", err)
	}
}

// A request Send makes ends when the run's context does, and the run ends
// `cancelled` — the wait does not outlast the run's timeout (NUR565: an SDK
// word held a 5 s run for as long as its server took).
func TestSendEndsWithTheRun(t *testing.T) {
	release := make(chan struct{})
	ts := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		select {
		case <-release:
		case <-req.Context().Done():
		}
	}))
	defer ts.Close()
	defer close(release)

	r := testRegistry(t)
	var sendErr error
	r.RegisterNativeFunc(core.NativeFunc{Name: "sendprobe", Signatures: []core.Signature{{
		Args: []*core.Type{},
		Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
			req, err := http.NewRequest(http.MethodGet, ts.URL+"/slow", nil)
			if err != nil {
				return nil, err
			}
			_, sendErr = Send(reg, "list", req)
			return nil, sendErr
		}),
	}}})
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := core.NewTop(r).RunContext(ctx, []core.Value{core.NewWord("sendprobe")})
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("the run took %v past its 100 ms deadline", took)
	}
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "cancelled" || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v (Send: %v), want cancelled", err, sendErr)
	}
}

// noRequestTransport answers as a host's transport may: with a response
// that does not carry the request it answers.
type noRequestTransport struct{}

func (noRequestTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Status: "200 OK", Header: http.Header{},
		Body: io.NopCloser(strings.NewReader("ok"))}, nil
}

// The client records the request that answered only when the transport
// does; when a host's transport answers with no Request, fetch's url is the
// one it asked, where it used to dereference the missing Request and panic.
func TestFetchOverATransportThatSetsNoRequest(t *testing.T) {
	r := testRegistry(t)
	praxis.SetHostHTTPOps(r, stubHTTPOps{rt: noRequestTransport{}})
	out, err := MintFetchTypes(r).fetchStringHandler(
		[]core.Value{core.NewString("https://stub.invalid/asked")}, nil, nil, r)
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	m, _ := core.AsMap(out[0])
	if m == nil {
		t.Fatalf("fetch answered %v, not a map", out[0])
	}
	u, _ := m.Get("url")
	if s, _ := core.AsString(u); s != "https://stub.invalid/asked" {
		t.Fatalf("url = %v, want the URL asked", u)
	}
	b, _ := m.Get("body")
	if s, _ := core.AsString(b); s != "ok" {
		t.Fatalf("body = %v", b)
	}
}
