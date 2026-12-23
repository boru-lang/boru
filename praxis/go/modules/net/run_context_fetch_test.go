package net

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
)

// A fetch is made under the run's context: one whose server has not
// answered, and one whose body has not finished coming, each end when the
// run's context does, and the run ends `cancelled`. Under a live context a
// fetch answers as before.
func TestFetchEndsWithTheRun(t *testing.T) {
	release := make(chan struct{})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/ok":
			_, _ = w.Write([]byte("ok"))
			return
		case "/body":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("part"))
			w.(http.Flusher).Flush()
		}
		select {
		case <-release:
		case <-req.Context().Done():
		}
	}))
	defer ts.Close()
	defer close(release)

	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	// fetch is boru:net's, which this package cannot import: the word here
	// calls its handler, inside the run, as Net.fetch does.
	ft := MintFetchTypes(r)
	var url string
	r.RegisterNativeFunc(core.NativeFunc{Name: "fetchprobe", Signatures: []core.Signature{{
		Args: []*core.Type{},
		Impl: core.Go(func(_ []core.Value, _ map[string]core.Value, _ []core.Value, reg *core.Registry) ([]core.Value, error) {
			return ft.fetchStringHandler([]core.Value{core.NewString(url)}, nil, nil, reg)
		}),
		Returns: []*core.Type{ft.Response},
	}}})
	fetch := func(ctx context.Context, path string) ([]core.Value, error) {
		url = ts.URL + path
		return core.NewTop(r).RunContext(ctx, []core.Value{core.NewWord("fetchprobe")})
	}
	if out, err := fetch(context.Background(), "/ok"); err != nil || len(out) != 1 {
		t.Fatalf("a fetch under a live context: %v / %v", out, err)
	}
	for _, path := range []string{"/headers", "/body"} {
		t.Run(path, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cancelled := make(chan time.Time, 1)
			go func() {
				time.Sleep(50 * time.Millisecond)
				cancelled <- time.Now()
				cancel()
			}()
			_, err := fetch(ctx, path)
			after := time.Since(<-cancelled)
			var be *core.BoruError
			if !errors.As(err, &be) || be.Code != "cancelled" || !errors.Is(err, context.Canceled) {
				t.Fatalf("err = %v, want cancelled", err)
			}
			if after > 500*time.Millisecond {
				t.Fatalf("the fetch ended %v after the cancel", after)
			}
		})
	}
}
