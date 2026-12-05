package modules

// A module word that applies a function value — FnUtil's combinators, a
// grammar's action, a codec's directions, a serve-raw handler, a model
// action, a TUI app's update and view — chooses the signature it runs as a
// call would, and a test of a signature tried before the first that admits
// the arguments, refused past core.MaxValueDepth, is the word's error
// (NUR535). Before, the refusal read as no, and a catch-all after the
// refused signature took the value.
//
// Each test declares a predicate type, Deep, whose body canonicalizes x, a
// list nested to the depth the registry was built with: at the bound a
// member test of Deep admits every value, and past it the test is refused.
// So a callback whose first signature is over Deep answers by that
// signature at the bound and is refused past it, where main answered by
// the catch-all.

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
	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/lang/go/tuikit"
	parser "github.com/boru-lang/boru/parser/go"
)

// cbdLevels are the depths each test runs at: at the bound, where the
// signature over Deep answers, and past it, where its test is refused.
var cbdLevels = []int{core.MaxValueDepth - 1, core.MaxValueDepth + 1}

// cbdSetup gives r x, a list levels deep, and Deep, the predicate type
// over it.
func cbdSetup(t *testing.T, r *native.Registry, levels int) *native.Registry {
	t.Helper()
	r.Defs.Push("x", depthNestList(levels))
	mcovRun(t, r, `def Deep fnpred v:Any [canon x drop v]`)
	return r
}

// cbdReg is a resolver-wired registry set up at levels.
func cbdReg(t *testing.T, levels int) *native.Registry {
	t.Helper()
	return cbdSetup(t, mcovReg(t), levels)
}

// cbdFn is the one value src builds on r.
func cbdFn(t *testing.T, r *native.Registry, src string) native.Value {
	t.Helper()
	out := mcovRun(t, r, src)
	if len(out) != 1 {
		t.Fatalf("%s: %v", src, out)
	}
	return out[0]
}

// cbdExec runs src on r.
func cbdExec(t *testing.T, r *native.Registry, src string) ([]native.Value, error) {
	t.Helper()
	vals, err := parser.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return native.NewTop(r).Run(vals)
}

// cbdRun runs src at the bound, where it answers atBound, and past it,
// where it raises the refusal.
func cbdRun(t *testing.T, name, src, atBound string) {
	t.Helper()
	out, err := cbdExec(t, cbdReg(t, core.MaxValueDepth-1), src)
	if err != nil || len(out) == 0 || native.ValToString(out[len(out)-1]) != atBound {
		t.Errorf("%s at the bound: %v, %v; want %s", name, out, err, atBound)
	}
	if out, err := cbdExec(t, cbdReg(t, core.MaxValueDepth+1), src); !core.IsValueTooDeep(err) {
		t.Errorf("%s past the bound: %v, %v; want the refusal", name, out, err)
	}
}

// FnUtil applies its operands as a call would (invokeFnUtil): here
// compose's outer function.
func TestFnUtilOperandRefusesPastBound(t *testing.T) {
	cbdRun(t, "FnUtil.compose", `import "boru:fn-util" `+
		`def k fn [[p:Deep] [Any] [false] [p:Any] [Any] [true]] `+
		`def i fn [[v:Any] [Any] [v]] def h (FnUtil.compose k/v i/v) end (h 1)`, "false")
}

// A grammar's action and matcher are applied as a call would apply them
// (callParseFn), and a refused test is the parse's error.
func TestParseActionRefusesPastBound(t *testing.T) {
	cbdRun(t, "Parse.action", pcovImports+`def g Parse.grammar `+
		`Parse.action g '@op:o:INC' (fn [[nd:Deep] [Any] [7] [nd:Any] [Any] [8]]) `+
		`Parse.abnf g 'op = "inc" / "dec"' {start:'op'} def op (Parse.parser g) end parse op 'inc'`, "7")
	// The matcher over Deep claims the source; the catch-all claims none.
	cbdRun(t, "Parse.matcher", pcovImports+`def g Parse.grammar `+
		`Parse.matcher g zed 1000000 (fn [[rest:Deep] [Any] [{src:'zz' tin:'#ZED' val:9}] [rest:Any] [Any] [None]]) `+
		`Parse.rule g val {open:[{s:'#ZED' a:([nd:Any] => [42])}]} def zk (Parse.parser g) end parse zk 'zz'`, "42")
}

// A mounted file system's handler is chosen as a call would choose it, and
// its refused test is the read's error as it is, not a read_error: it is
// no failure of the file's (fileOpError).
func TestMountedReadRefusesPastBound(t *testing.T) {
	cbdRun(t, "IO.read", `import "boru:io" `+
		`def k fn [[p:Deep] [String] ['deny'] [p:Any] [String] ['allow']] `+
		`IO.mount {read: k/v} size (IO.read (make Pathon "x"))`, "4")
}

// A codec's directions are applied as a call would apply them (invokeFn).
// A client's refused test is call's error as it is, not a net_error
// (codecErr); a server session's is logged and the connection dropped.
func TestCodecDirectionRefusesPastBound(t *testing.T) {
	req := codecTestMap("line", native.NewString("q"))
	okBytes := goFnConst(native.NewBytesValue([]byte("q\n")))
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
		_, err := enc.dispatch(r, req, native.Value{})
		check("encode-req", err, "codec encode must return Bytes")
		dec := newScriptTransport(&scriptConn{reads: [][]byte{[]byte("r\n")}},
			codecFuncs{encodeReq: okBytes, decodeResp: cbdFn(t, r, dir)})
		_, err = dec.dispatch(r, req, native.Value{})
		check("decode-resp", err, "decode must return a {msg rest} or {need} map")

		var log bytes.Buffer
		r.ErrOutput = &log
		runConnSession(r, &scriptConn{reads: [][]byte{[]byte("x")}},
			codecFuncs{decode: cbdFn(t, r, dir)}, native.NewServiceValue(nil))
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
	if _, err := enc.dispatch(r, req, native.Value{}); err == nil || core.IsValueTooDeep(err) ||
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
		mcovRun(t, r, `import "boru:net"`)
		var log cbdLog
		r.ErrOutput = &log
		h := cbdFn(t, r, `fn [[s:Deep] [Any] [Net.send-bytes (convert Bytes "deep") s] `+
			`[s:Any] [Any] [Net.send-bytes (convert Bytes "any") s]]`)
		lv, err := serveRawHandler([]native.Value{nscMap("tcp", native.NewInteger(0)), h}, nil, nil, r)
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

// A model action is applied as a call would apply it: its refused test is
// an error of the build's, where the catch-all answered.
func TestModelActionRefusesPastBound(t *testing.T) {
	src := mw4Imp + `def m (Model.new {src:'a: 1', ` +
		`actions:{k:(fn [[p:Deep] [Any] [false] [p:Any] [Any] [true]])}}) (Model.run m)`
	for _, levels := range cbdLevels {
		r, _ := mw4Reg(t)
		out := mcovRun(t, cbdSetup(t, r, levels), src)
		res, err := native.AsMap(out[len(out)-1])
		if err != nil {
			t.Fatalf("run result not a Map: %v", err)
		}
		okV, _ := res.Get("ok")
		errsV, _ := res.Get("errs")
		ok, _ := okV.AsConcreteBoolean()
		refused := strings.Contains(native.ValToString(errsV), "action: [boru/evaluation_limit]")
		if ok || refused != (levels > core.MaxValueDepth) {
			t.Errorf("at %d levels: ok %v, errs %s", levels, ok, native.ValToString(errsV))
		}
	}
}

// A TUI app's update and view are applied as a call would apply them: a
// refused test is run's error.
func TestTuiCallbackRefusesPastBound(t *testing.T) {
	for _, c := range []struct {
		name, src string
		atBound   int64
	}{
		{"update", `Tui.run {init: 0  view: ([s:Any] => [Tui.spacer])  ` +
			`update: (fn [[s:Deep e:Map] [Any] [Tui.quit 1] [s:Any e:Map] [Any] [Tui.quit 2]])}`, 1},
		{"view", `Tui.run {init: 5  update: ([s:Any e:Map] => [ case e.key [ "q" [ drop Tui.quit s ] s ] ])  ` +
			`view: (fn [[s:Deep] [Any] [Tui.spacer] [s:Any] [Any] [raise "the catch-all"]])}`, 5},
	} {
		for _, levels := range cbdLevels {
			vb := tuikit.NewVirtualBackend(4, 2)
			vb.Inject(tuikit.Event{Tag: "key", Key: "q", Char: "q"})
			reg := cbdSetup(t, trcRegWithBackend(t, vb), levels)
			out, err := runTuiStepsOn(t, reg, []string{`import "boru:tui"`, c.src})
			if levels > core.MaxValueDepth {
				if !core.IsValueTooDeep(err) {
					t.Errorf("%s past the bound: %v, %v; want the refusal", c.name, out, err)
				}
				continue
			}
			if err != nil || len(out) == 0 {
				t.Errorf("%s at the bound: %v, %v", c.name, out, err)
				continue
			}
			if n, nErr := out[len(out)-1].AsConcreteInteger(); nErr != nil || n != c.atBound {
				t.Errorf("%s at the bound: %v; want %d", c.name, out, c.atBound)
			}
		}
	}
}
