package net

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// The network's waits take no step, so the run's own looks at its context
// never see an end that comes during one. Each word that waits on the
// network ends with the run's context instead (Registry.OnRunEnd, or the
// context itself where the wait takes one), and the run ends `cancelled`.

// netReg is the registry runNetSteps runs on.
func netReg(t *testing.T) *core.Registry {
	t.Helper()
	reg, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	reg.ParseFunc = parser.Parse
	return reg
}

// mustRunNet runs steps on reg and fails the test on an error.
func mustRunNet(t *testing.T, reg *core.Registry, steps ...string) []core.Value {
	t.Helper()
	out, err := runNetStepsOn(t, reg, steps)
	if err != nil {
		t.Fatalf("%v: %v", steps, err)
	}
	return out
}

// runCancelled runs src on reg under a context cancelled 50 ms in, and
// fails unless the run ends `cancelled` within 500 ms of the cancel.
func runCancelled(t *testing.T, reg *core.Registry, src string) {
	t.Helper()
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cancelled := make(chan time.Time, 1)
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancelled <- time.Now()
		cancel()
	}()
	_, err = core.NewTop(reg).RunContext(ctx, prog)
	after := time.Since(<-cancelled)
	wantNetCode(t, err, "cancelled")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want it to reach context.Canceled", err)
	}
	if after > 500*time.Millisecond {
		t.Fatalf("the wait ended %v after the cancel", after)
	}
}

// wantNetCode fails unless err is a boru error with the code.
func wantNetCode(t *testing.T, err error, code string) {
	t.Helper()
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != code {
		t.Fatalf("err = %v, want %s", err, code)
	}
}

// netPair is a listener on the loopback, a socket connected to it, and the
// socket accept gave for it: nothing is sent either way.
var netPair = []string{
	`import "boru:net"`,
	`def ln (Net.listen {tcp: 0  host: "127.0.0.1"})`,
	`def addr (join "" ["127.0.0.1:" (convert String (Net.addr ln).port)])`,
	`def sock (Net.connect-raw {tcp: addr})`,
	`def peer (Net.accept ln)`,
}

// fillSocket writes to the program's `sock` until a write waits: its peer
// does not read, so what the system buffers for the connection fills. When
// a send waits is the system's own. On Linux and macOS a send waits once
// the buffers are full, whatever its size. Windows takes a send whole,
// whatever its size, while the socket is within its send quota or has one
// send buffered (Microsoft's account of Winsock's send buffering, KB
// 214397), so the first sends on a connection never wait there: the one
// 64 MiB send this test made of a fresh connection returned at once on
// Windows, and the run it was to wait in ended with nothing to cancel.
func fillSocket(t *testing.T, reg *core.Registry) {
	t.Helper()
	sc, ok := asSocket(mustRunNet(t, reg, `sock`)[0])
	if !ok {
		t.Fatal("sock is not a Socket")
	}
	chunk := make([]byte, 64<<10)
	for range 1 << 14 {
		if err := sc.conn.SetWriteDeadline(time.Now().Add(250 * time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		_, err := sc.conn.Write(chunk)
		if err == nil {
			continue
		}
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("filling the socket: %v", err)
		}
		if err := sc.conn.SetWriteDeadline(time.Time{}); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatal("a peer that does not read took a gibibyte and no send waited")
}

// A program waiting on the network is ended by its context: an accept with
// no one connecting, with a deadline and without; a receive with nothing
// sent, by each of the three words; a send to a peer that does not read;
// and a call whose peer does not answer. After each, what the run left
// works on: the Listener accepts and the Socket receives as before — but
// an Endpoint whose exchange the end cut short is closed, not left to pair
// the next request with this one's reply.
func TestNetWaitsEndWithTheRun(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup []string
		wait  string
		after []string
	}{
		{"accept", netPair, `Net.accept ln`,
			[]string{`def again (Net.connect-raw {tcp: addr})`, `Net.accept ln {within: 5000}`}},
		{"accept within", netPair, `Net.accept ln {within: 60000}`,
			[]string{`def again (Net.connect-raw {tcp: addr})`, `Net.accept ln`}},
		{"recv", netPair, `Net.recv sock 10`,
			[]string{`Net.send-bytes (convert Bytes "hi") peer`, `Net.recv-bytes sock 2 {within: 5000}`}},
		{"recv-bytes", netPair, `Net.recv-bytes sock 10`,
			[]string{`Net.send-bytes (convert Bytes "hi") peer`, `Net.recv sock 2 {within: 5000}`}},
		{"recv-until", netPair, `Net.recv-until sock (convert Bytes "\n")`,
			[]string{`Net.send-bytes (convert Bytes "hi\n") peer`, `Net.recv-until sock (convert Bytes "\n") {within: 5000}`}},
		{"send-bytes", netPair, `Net.send-bytes big sock`, nil},
		{"call", []string{
			`import "boru:net"`,
			`def ln (Net.listen {tcp: 0  host: "127.0.0.1"})`,
			`def addr (join "" ["127.0.0.1:" (convert String (Net.addr ln).port)])`,
			`def ep (Net.connect {tcp: addr  codec: Net.lines})`,
			`def peer (Net.accept ln)`,
		}, `call {line: "x"} ep`, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			reg := netReg(t)
			// More than the loopback's buffers hold, sent on a socket
			// whose buffers are full already (fillSocket): a send to a
			// peer that does not read waits, on every system.
			reg.Defs.Push("big", pure.NewBytes(make([]byte, 64<<20)))
			mustRunNet(t, reg, c.setup...)
			if c.name == "send-bytes" {
				fillSocket(t, reg)
			}
			runCancelled(t, reg, c.wait)
			if c.after != nil {
				mustRunNet(t, reg, c.after...)
			}
			if c.name == "call" {
				_, err := runNetStepsOn(t, reg, []string{`call {line: "y"} ep {timeout: 5000}`})
				wantNetCode(t, err, "closed")
			}
		})
	}
}

// A dial and a TLS handshake end with the run's context too: the dial is
// made under it, and the handshake, the client's and the server's.
func TestNetConnectEndsWithTheRun(t *testing.T) {
	t.Run("dial", func(t *testing.T) {
		saved := netDial
		t.Cleanup(func() { netDial = saved })
		netDial = func(ctx context.Context, _ *net.Dialer, _, _ string) (net.Conn, error) {
			<-ctx.Done() // a dial the peer never answers
			return nil, ctx.Err()
		}
		reg := netReg(t)
		mustRunNet(t, reg, `import "boru:net"`)
		runCancelled(t, reg, `Net.connect-raw {tcp: "127.0.0.1:9"}`)
	})
	t.Run("client handshake", func(t *testing.T) {
		reg, caPEM := tlsListenReg(t)
		reg.ParseFunc = parser.Parse
		reg.Defs.Push("capem", core.NewString(caPEM))
		// A peer that takes the connection and never answers the hello.
		mustRunNet(t, reg, netPair[:3]...)
		runCancelled(t, reg, `Net.connect-raw {tcp: addr  tls: {ca: capem}}`)
	})
	t.Run("server handshake", func(t *testing.T) {
		reg, _ := tlsListenReg(t)
		reg.ParseFunc = parser.Parse
		mustRunNet(t, reg, `import "boru:net"`,
			`def ln (Net.listen {tcp: 0  host: "127.0.0.1"  tls: {identity: srv/q}})`,
			`def port (Net.addr ln).port`)
		// A client that connects and never says hello.
		port, _ := mustRunNet(t, reg, `port`)[0].AsConcreteInteger()
		conn, err := net.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.FormatInt(port, 10)))
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		runCancelled(t, reg, `Net.accept ln`)
	})
}

// A server is the work of the run that started it: when that run's
// context ends — after the run is over, as a host's deferred cancel does —
// its listener closes, so no one connects again, and a connection it
// serves is closed. A handler the end cut short is not reported as failed.
// Under the live context the server serves.
//
// Each case first has the server answer on the connection, so the end
// closes a connection the server has accepted and serves. A connection
// still waiting to be accepted when the listener closes is reset by the
// system instead (a read sees "connection reset", not its end): a dial
// alone does not wait for the accept, and the test then raced the
// server's accept loop.
func TestNetServersEndWithTheRun(t *testing.T) {
	for name, tc := range map[string]struct {
		src string
		// ask is what the client writes once connected (nothing where the
		// server speaks first), and answer what it then reads back.
		ask, answer string
	}{
		"serve-raw": {
			src: `import "boru:net"
			def ln (Net.serve-raw {tcp: 0  host: "127.0.0.1"} ([c:Any] => [ Net.send-bytes (convert Bytes "up") c  Net.recv c 10 ]))
			(Net.addr ln).port`,
			answer: "up",
		},
		"listen with a codec": {
			src: `import "boru:net"
			def svc (service {})
			add {} ([req:Map state:Any] => [ "ok" ]) svc
			def ln (Net.listen {tcp: 0  host: "127.0.0.1"  codec: Net.lines} svc)
			(Net.addr ln).port`,
			ask:    "ping\n",
			answer: "ok\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			reg := netReg(t)
			var errOut bytes.Buffer
			reg.ErrOutput = &errOut
			prog, err := parser.Parse(tc.src)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			out, err := core.NewTop(reg).RunContext(ctx, prog)
			if err != nil || len(out) != 1 {
				t.Fatalf("starting the server: %v / %v", out, err)
			}
			port, _ := out[0].AsConcreteInteger()
			addr := net.JoinHostPort("127.0.0.1", strconv.FormatInt(port, 10))
			served, err := net.Dial("tcp", addr)
			if err != nil {
				t.Fatalf("the server does not serve under its live context: %v", err)
			}
			defer served.Close()
			_ = served.SetDeadline(time.Now().Add(5 * time.Second))
			if tc.ask != "" {
				if _, err := io.WriteString(served, tc.ask); err != nil {
					t.Fatalf("writing to the server: %v", err)
				}
			}
			got := make([]byte, len(tc.answer))
			if _, err := io.ReadFull(served, got); err != nil || string(got) != tc.answer {
				t.Fatalf("the server does not serve under its live context: read %q, %v", got, err)
			}

			cancel()
			// The connection it served is closed: a read sees its end.
			_ = served.SetReadDeadline(time.Now().Add(2 * time.Second))
			if _, err := served.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
				t.Fatalf("the connection was not closed with the run: %v", err)
			}
			// And the listener: a dial is refused once it has closed.
			deadline := time.Now().Add(2 * time.Second)
			for {
				c, err := net.Dial("tcp", addr)
				if err != nil {
					break
				}
				_ = c.Close()
				if time.Now().After(deadline) {
					t.Fatal("the server still accepts after its run's context ended")
				}
				time.Sleep(10 * time.Millisecond)
			}
			if strings.Contains(errOut.String(), "handler error") {
				t.Fatalf("the end was reported as a failure: %q", errOut.String())
			}
		})
	}
}
