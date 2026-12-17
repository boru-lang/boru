package debugserve

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// stepRecorder notes what each stand-in stepping route was handed. The
// routes run on the server's goroutines, so it is locked.
type stepRecorder struct {
	mu   sync.Mutex
	seen []string
}

func (r *stepRecorder) note(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seen = append(r.seen, fmt.Sprintf(format, args...))
}

func (r *stepRecorder) got() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.seen...)
}

// stepHarness mounts stand-in stepping routes the way `boru debug serve
// --step` mounts the real ones (cmd/go/internal/debugcmd): in front of
// the introspection set, each behind the server's exported Auth. The
// real handlers live with the debugger session (cmd/go/internal/debugger)
// and are tested there; these answer the wire shapes and note what each
// request delivered, so the client's stepping verbs make the same round
// trip and are checked here, beside the client.
func stepHarness(t *testing.T, token string) (*httptest.Server, *stepRecorder) {
	t.Helper()
	srv := NewServer(testRegistry(t), token)
	rec := &stepRecorder{}
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pause", srv.Auth(func(w http.ResponseWriter, r *http.Request) {
		rec.note("%s pause", r.Method)
		writeJSON(w, http.StatusOK, StepState{
			State: "paused", Seq: 3, Kind: "call", Row: 2, Detail: "add",
			InBody: true, File: "main.boru", Line: "1 add 2", Stack: "[1 2]",
		})
	}))
	mux.HandleFunc("/debug/action", srv.Auth(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Action string `json:"action"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		rec.note("%s action %s", r.Method, in.Action)
		if in.Action != "step" && in.Action != "next" {
			writeErr(w, http.StatusConflict, "unknown action "+in.Action)
			return
		}
		writeJSON(w, http.StatusOK, StepState{State: "running", Seq: 3})
	}))
	mux.HandleFunc("/debug/break", srv.Auth(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Spec   string `json:"spec"`
			Delete bool   `json:"delete"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		rec.note("%s break %s %v", r.Method, in.Spec, in.Delete)
		verb := "set"
		if in.Delete {
			verb = "deleted"
		}
		writeJSON(w, http.StatusOK, map[string]string{"result": "breakpoint " + verb + " at " + in.Spec})
	}))
	mux.Handle("/", srv.Handler())
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts, rec
}

// TestClientSteppingVerbs: StepPause reads the pause state, StepAction
// posts the action and answers the post-delivery state, StepBreak posts
// the spec and the delete flag and answers the confirmation line — each
// carrying the token through the server's exported Auth.
func TestClientSteppingVerbs(t *testing.T) {
	ts, rec := stepHarness(t, "tok")
	c := NewClient(ts.URL, "tok")

	st, err := c.StepPause()
	if err != nil {
		t.Fatalf("StepPause: %v", err)
	}
	want := StepState{
		State: "paused", Seq: 3, Kind: "call", Row: 2, Detail: "add",
		InBody: true, File: "main.boru", Line: "1 add 2", Stack: "[1 2]",
	}
	if st != want {
		t.Errorf("StepPause = %+v; want %+v", st, want)
	}

	st, err = c.StepAction("next")
	if err != nil || st.State != "running" || st.Seq != 3 {
		t.Errorf("StepAction(next) = %+v, %v; want running at seq 3", st, err)
	}

	line, err := c.StepBreak("main.boru:12", false)
	if err != nil || line != "breakpoint set at main.boru:12" {
		t.Errorf("StepBreak(main.boru:12) = %q, %v", line, err)
	}
	line, err = c.StepBreak("add", true)
	if err != nil || line != "breakpoint deleted at add" {
		t.Errorf("StepBreak(add, delete) = %q, %v", line, err)
	}

	// A route's refusal reaches the caller as an error naming the status.
	if _, err := c.StepAction("bogus"); err == nil || !strings.Contains(err.Error(), "409") {
		t.Errorf("StepAction(bogus) error = %v; want the route's 409", err)
	}

	wantSeen := []string{
		"GET pause",
		"POST action next",
		"POST break main.boru:12 false",
		"POST break add true",
		"POST action bogus",
	}
	if got := rec.got(); !reflect.DeepEqual(got, wantSeen) {
		t.Errorf("the routes were handed %q; want %q", got, wantSeen)
	}
}

// TestClientSteppingRoutesShareTheGate: a route mounted behind the
// exported Auth refuses a wrong token before its handler runs, as the
// introspection routes do — and the client's Defs and Events report that
// refusal as an error.
func TestClientSteppingRoutesShareTheGate(t *testing.T) {
	ts, rec := stepHarness(t, "tok")
	bad := NewClient(ts.URL, "wrong")

	if _, err := bad.StepPause(); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("StepPause with a wrong token: error = %v; want 401", err)
	}
	if _, err := bad.StepAction("step"); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("StepAction with a wrong token: error = %v; want 401", err)
	}
	if _, err := bad.StepBreak("12", false); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("StepBreak with a wrong token: error = %v; want 401", err)
	}
	if got := rec.got(); len(got) != 0 {
		t.Errorf("a refused request reached its handler: %q", got)
	}

	if defs, err := bad.Defs(); err == nil || defs != nil {
		t.Errorf("Defs with a wrong token = %v, %v; want nil and an error", defs, err)
	}
	if evs, err := bad.Events("inv"); err == nil || evs != nil {
		t.Errorf("Events with a wrong token = %v, %v; want nil and an error", evs, err)
	}
}

// refusingTransport fails every round trip, as a transport does when the
// server cannot be reached.
type refusingTransport struct{}

func (refusingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("connection refused")
}

// TestClientTransportError: a request the transport cannot deliver is the
// caller's error, not a status from the server.
func TestClientTransportError(t *testing.T) {
	c := NewClient("http://127.0.0.1:8799", "tok")
	c.http = &http.Client{Transport: refusingTransport{}}
	if _, err := c.Words(); err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Errorf("Words over a refusing transport: error = %v; want the transport's", err)
	}
	if _, err := c.StepPause(); err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Errorf("StepPause over a refusing transport: error = %v; want the transport's", err)
	}
}
