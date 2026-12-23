package net

// boru:net applies function values — a codec's directions, a serve-raw
// handler — and chooses the signature it runs as a call would: a test of
// a signature tried before the first that admits the arguments, refused
// past core.MaxValueDepth, is the word's error (NUR535). Before, the
// refusal read as no, and a catch-all after the refused signature took the
// value. And a body that holds itself is refused by the codec that would
// send it, never sent as the marker's text.
//
// Each callback test declares a predicate type, Deep, whose body
// canonicalizes x, a list nested to the depth the registry was built with:
// at the bound a member test of Deep admits every value, and past it the
// test is refused. So a callback whose first signature is over Deep
// answers by that signature at the bound and is refused past it.

import (
	"bytes"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// cbdLevels are the depths each test runs at: at the bound, where the
// signature over Deep answers, and past it, where its test is refused.
var cbdLevels = []int{core.MaxValueDepth - 1, core.MaxValueDepth + 1}

// nestList is the integer 1 inside levels lists: a value whose integer is
// levels deep.
func nestList(levels int) core.Value {
	v := core.NewInteger(1)
	for i := 0; i < levels; i++ {
		v = core.NewList([]core.Value{v})
	}
	return v
}

// cbdReg is a parser-wired registry that holds x, a list levels deep, and
// Deep, the predicate type over it.
func cbdReg(t *testing.T, levels int) *core.Registry {
	t.Helper()
	r := seam5Reg(t)
	r.Defs.Push("x", nestList(levels))
	cbdExec(t, r, `def Deep fnpred v:Any [canon x drop v]`)
	return r
}

// cbdExec runs src on r and answers its stack, a failure failing the
// test.
func cbdExec(t *testing.T, r *core.Registry, src string) []core.Value {
	t.Helper()
	vals, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	out, err := core.NewTop(r).Run(vals)
	if err != nil {
		t.Fatalf("run %q: %v", src, err)
	}
	return out
}

// cbdFn is the one value src builds on r.
func cbdFn(t *testing.T, r *core.Registry, src string) core.Value {
	t.Helper()
	out := cbdExec(t, r, src)
	if len(out) != 1 {
		t.Fatalf("%s: %v", src, out)
	}
	return out[0]
}

// A codec's directions are applied as a call would apply them (invokeFn).
// A client's refused test is call's error as it is, not a net_error
// (codecErr); a server session's is logged and the connection dropped.
func TestCodecDirectionRefusesPastBound(t *testing.T) {
	req := codecTestMap("line", core.NewString("q"))
	okBytes := goFnConst(pure.NewBytes([]byte("q\n")))
	// The signature over Deep answers 1, which no direction may return, so
	// the call fails where it reads the answer: the signature ran.
	const dir = `fn [[b:Deep] [Any] [1] [b:Any] [Any] [(convert Bytes "q")]]`
	for _, levels := range cbdLevels {
		r := cbdReg(t, levels)
		past := levels > core.MaxValueDepth
		check := func(name string, err error, atBound string) {
			t.Helper()
			if past && !core.IsValueTooDeep(err) {
				t.Errorf("%s past the bound: %v; want the refusal", name, err)
			}
			if !past && (err == nil || !strings.Contains(err.Error(), atBound)) {
				t.Errorf("%s at the bound: %v; want %q", name, err, atBound)
			}
		}
		enc := newScriptTransport(&scriptConn{}, codecFuncs{encodeReq: cbdFn(t, r, dir)})
		_, err := enc.dispatch(r, req, core.Value{})
		check("encode-req", err, "codec encode must return Bytes")
		dec := newScriptTransport(&scriptConn{reads: [][]byte{[]byte("r\n")}},
			codecFuncs{encodeReq: okBytes, decodeResp: cbdFn(t, r, dir)})
		_, err = dec.dispatch(r, req, core.Value{})
		check("decode-resp", err, "decode must return a {msg rest} or {need} map")

		var log bytes.Buffer
		r.ErrOutput = &log
		runConnSession(r, &scriptConn{reads: [][]byte{[]byte("x")}},
			codecFuncs{decode: cbdFn(t, r, dir)}, emptyService(t))
		want := "[boru/net] decode must return a {msg rest} or {need} map"
		if past {
			want = "[boru/net] codec decode error: [boru/evaluation_limit]"
		}
		if !strings.Contains(log.String(), want) {
			t.Errorf("the session at %d levels logged %q; want %q", levels, log.String(), want)
		}
	}
	// Any other failure of a client's codec is still a net_error.
	r := newCodecTestRegistry(t)
	enc := newScriptTransport(&scriptConn{}, codecFuncs{encodeReq: goFnErr("enc-fail")})
	if _, err := enc.dispatch(r, req, core.Value{}); err == nil || core.IsValueTooDeep(err) ||
		!strings.Contains(err.Error(), "net_error") {
		t.Errorf("a failing codec: %v; want a net_error", err)
	}
}

// cbdLog is a log a connection's goroutine writes and the test reads.
type cbdLog struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *cbdLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *cbdLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// A serve-raw handler is chosen as a call would choose it: a refused test
// is logged and the connection dropped, where the catch-all answered.
//
// The handler's signature is matched on the connection's goroutine, and a
// predicate type's body runs on the registry that defined it, so the test
// starts the server from Go and leaves that registry alone until the
// connection is done.
func TestServeRawHandlerRefusesPastBound(t *testing.T) {
	for _, levels := range cbdLevels {
		r := cbdReg(t, levels)
		cbdExec(t, r, `import "boru:net"`)
		var log cbdLog
		r.ErrOutput = &log
		h := cbdFn(t, r, `fn [[s:Deep] [Any] [Net.send-bytes (convert Bytes "deep") s] `+
			`[s:Any] [Any] [Net.send-bytes (convert Bytes "any") s]]`)
		lv, err := serveRawHandler([]core.Value{nscMap("tcp", core.NewInteger(0)), h}, nil, nil, r)
		if err != nil {
			t.Fatal(err)
		}
		nl, _ := asListener(lv[0])
		addr, _ := nl.ln.Addr().(*net.TCPAddr)
		conn, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(addr.Port))
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
		got, _ := io.ReadAll(conn)
		_ = conn.Close()
		_ = nl.close()
		want, wantLog := "deep", ""
		if levels > core.MaxValueDepth {
			want, wantLog = "", "[boru/net] connection handler error: [boru/evaluation_limit]"
		}
		if string(got) != want || !strings.Contains(log.String(), wantLog) {
			t.Errorf("at %d levels the client read %q and the server logged %q; want %q and %q",
				levels, got, log.String(), want, wantLog)
		}
	}
}

// A reply or a request whose body holds itself is refused by the codec, as
// it is, not as a codec error — and never sent as the marker's text.
func TestCodecsRefuseABodyPastTheBound(t *testing.T) {
	reg := newCodecTestRegistry(t)
	self := selfMap()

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
	fl := core.NewFlexList(nil)
	fd, _ := core.AsFlexList(fl)
	fd.Elems = append(fd.Elems, fl)
	for name, reply := range map[string]core.Value{
		"a body":                         codecTestMap("status", core.NewInteger(200), "body", self),
		"an error reply":                 codecTestMap("error", core.NewString("boom"), "data", self),
		"a map reply":                    codecTestMap("data", self),
		"a reply that is not a map":      fl,
		"a reply that is the map itself": self,
	} {
		if _, eErr := invokeFn(reg, "call", cf.encode, reply); !core.IsValueTooDeep(eErr) {
			t.Errorf("http reply, %s that holds itself: %v, want the refusal", name, eErr)
		}
	}
	req := codecTestMap("method", core.NewString("POST"), "path", core.NewString("/"), "body", self)
	if _, eErr := invokeFn(reg, "call", cf.encodeReq, req); !core.IsValueTooDeep(eErr) {
		t.Errorf("http request whose body holds itself: %v, want the refusal", eErr)
	}
}
