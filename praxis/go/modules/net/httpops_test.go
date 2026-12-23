package net

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
)

// stubTransport serves a canned response without touching the network,
// recording the request it saw.
type stubTransport struct {
	seen   *http.Request
	status int
	body   string
}

func (s *stubTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	s.seen = req
	return &http.Response{
		StatusCode: s.status,
		Header:     http.Header{"Content-Type": []string{"text/plain"}},
		Body:       io.NopCloser(strings.NewReader(s.body)),
		Request:    req,
	}, nil
}

// stubHTTPOps hands out a fixed transport, or fails.
type stubHTTPOps struct {
	rt  http.RoundTripper
	err error
}

func (s stubHTTPOps) Transport(_ capabilities.TLSProfile, _ capabilities.ClientIdentity) (http.RoundTripper, error) {
	return s.rt, s.err
}

// fetch routes through the installed transport: the request never
// reaches the network, and the canned response is what comes back.
func TestFetchUsesInstalledTransport(t *testing.T) {
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	rt := &stubTransport{status: 201, body: "hello from the stub"}
	praxis.SetHostHTTPOps(r, stubHTTPOps{rt: rt})

	ft := MintFetchTypes(r)
	out, fErr := ft.fetchStringHandler(
		[]core.Value{core.NewString("https://stub.invalid/thing")}, nil, nil, r)
	if fErr != nil {
		t.Fatalf("fetch: %v", fErr)
	}
	if rt.seen == nil {
		t.Fatal("installed transport was never called")
	}
	if got := rt.seen.URL.String(); got != "https://stub.invalid/thing" {
		t.Errorf("transport saw url %q", got)
	}
	m, _ := core.AsMap(out[0])
	if m == nil {
		t.Fatal("expected a map-backed response")
	}
	status, _ := m.Get("status")
	if n, _ := core.AsInteger(status); n != 201 {
		t.Errorf("status = %v, want 201", status)
	}
	body, _ := m.Get("body")
	if s, _ := core.AsString(body); s != "hello from the stub" {
		t.Errorf("body = %q", s)
	}
}

// Negative: an HTTPOps that declines fails the fetch with a transport
// error, and — because the transport is resolved BEFORE the C1 effect
// fence — the attempt is provably unsent and stays off the ledger.
func TestFetchTransportErrorIsUnsent(t *testing.T) {
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	praxis.SetHostHTTPOps(r, stubHTTPOps{err: errors.New("no transport for you")})

	ft := MintFetchTypes(r)
	_, fErr := ft.fetchStringHandler(
		[]core.Value{core.NewString("https://stub.invalid/thing")}, nil, nil, r)
	if fErr == nil {
		t.Fatal("expected a transport error")
	}
	// The code must be `transport` (NETWORK-CLIENTS.0.md §8.2), not a
	// bare error that would surface to guests as internal_error — the
	// point is that `do […] error [case …]` can discriminate it.
	if !strings.Contains(fErr.Error(), "transport") ||
		!strings.Contains(fErr.Error(), "no transport for you") {
		t.Errorf("error = %v, want it to name the transport failure", fErr)
	}
	var ae *core.BoruError
	if !errors.As(fErr, &ae) {
		t.Fatalf("error is %T, want a coded *BoruError", fErr)
	}
	if ae.Code != "transport" {
		t.Errorf("error code = %q, want \"transport\"", ae.Code)
	}
}

// The strict accessor's SUCCESS path, and the nil-Data guard. A type
// literal has Data == nil (lang/go/CLAUDE.md, "Type literals have nil
// Data"), so an accessor reaching one must read a miss rather than
// panic — the TestTypeLiteralNoPanic discipline applied to this family.
func TestFetchAccessorHandlers(t *testing.T) {
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	ft := MintFetchTypes(r)

	om := core.NewOrderedMap()
	om.Set("status", core.NewInteger(200))
	resp := core.NewMap(om)
	resp.SetParent(ft.Response)

	// getr succeeds on a present field (the miss half is pinned by the
	// spec rows; this is the half they cannot reach through `do/error`).
	out, gErr := fetchGetrHandler([]core.Value{core.NewAtom("status"), resp}, nil, nil, r)
	if gErr != nil || len(out) != 1 {
		t.Fatalf("getr on a present field: %v %v", out, gErr)
	}
	if n, _ := core.AsInteger(out[0]); n != 200 {
		t.Errorf("getr = %v, want 200", out[0])
	}

	// A type literal carries no map: every accessor must degrade, not
	// panic.
	lit := core.NewTypeLiteral(ft.Response)
	if got, hErr := fetchGetHandler([]core.Value{core.NewAtom("status"), lit}, nil, nil, r); hErr != nil ||
		len(got) != 1 || !core.IsBareTypeNode(&got[0]) {
		t.Errorf("dot on a type literal = %v %v, want none", got, hErr)
	}
	if _, sErr := fetchGetrHandler([]core.Value{core.NewAtom("status"), lit}, nil, nil, r); sErr == nil {
		t.Error("getr on a type literal must raise, not panic")
	}
	if got, hErr := fetchHasHandler([]core.Value{core.NewAtom("status"), lit}, nil, nil, r); hErr != nil ||
		len(got) != 1 {
		t.Fatalf("has on a type literal: %v %v", got, hErr)
	} else if b, _ := core.AsBoolean(got[0]); b {
		t.Error("has on a type literal must be false")
	}
}
