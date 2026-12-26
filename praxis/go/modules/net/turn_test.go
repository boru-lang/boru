package net

import (
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
)

// listenerOf is the netListener of the Listener value name holds on reg.
func listenerOf(t *testing.T, reg *core.Registry, name string) *netListener {
	t.Helper()
	nl, ok := asListener(mustRunNet(t, reg, name)[0])
	if !ok {
		t.Fatalf("%s is not a Listener", name)
	}
	return nl
}

// holdTurn starts `Net.accept ln` on a fork of reg, in a run with no
// context, and returns once that accept holds the Listener's turn; its
// answer comes on the channel.
func holdTurn(t *testing.T, reg *core.Registry, nl *netListener) <-chan error {
	t.Helper()
	fork := reg.ForkConcurrent()
	done := make(chan error, 1)
	go func() {
		_, err := runNetStepsOn(t, fork, []string{`Net.accept ln`})
		done <- err
	}()
	deadline := time.Now().Add(5 * time.Second)
	for len(nl.turn) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the accept never took the Listener's turn")
		}
		time.Sleep(time.Millisecond)
	}
	return done
}

// Accepts on one Listener take turns, so the deadline one sets reaches no
// other. An accept that waits for the turn ends `cancelled` with its run's
// context, or `timeout` when its {within:} runs out first. Meanwhile the
// accept that holds the turn, another run's that asked for no deadline,
// waits on, and takes the next connection. Before the turn, the past
// deadline a cancel sets ended that accept too, `timeout`.
func TestNetAcceptsTakeTurns(t *testing.T) {
	reg := netReg(t)
	mustRunNet(t, reg, netPair[:3]...)
	nl := listenerOf(t, reg, "ln")
	addr, _ := mustRunNet(t, reg, "addr")[0].AsConcreteString()

	holder := holdTurn(t, reg, nl)
	runCancelled(t, reg, `Net.accept ln`)
	_, err := runNetStepsOn(t, reg, []string{`Net.accept ln {within: 50}`})
	wantNetCode(t, err, "timeout")
	select {
	case err := <-holder:
		t.Fatalf("the accept that holds the turn ended with the others: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	select {
	case err := <-holder:
		if err != nil {
			t.Fatalf("the accept that holds the turn: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the accept that holds the turn never took the connection")
	}
	if len(nl.turn) != 0 {
		t.Fatal("an accept that is over still holds the turn")
	}
}

// A server's loop holds its Listener's turn while it serves. An accept the
// program makes on a served Listener waits for the turn, until its
// {within:} runs out or its run ends, and the server serves on. Before the
// turn, the deadline either set ended the server's accept loop.
//
// Each server reads the client's line before it answers. A raw handler
// that answered and returned with the line unread had its connection
// closed over input nobody took, which the system answers with a reset,
// and on Windows a reset takes with it what the peer had not yet read:
// the client lost its "hi" there now and then (wsarecv: an established
// connection was aborted), in the daily build of 2026-12-23 and in one
// after it.
func TestNetServedListenerKeepsItsTurn(t *testing.T) {
	for name, serve := range map[string]string{
		"serve-raw": `def srv (Net.serve-raw {tcp: 0  host: "127.0.0.1"} ([c:Any] => [
			(Net.recv-until c (convert Bytes "\n") {within: 5000}) drop
			Net.send-bytes (convert Bytes "hi\n") c ]))`,
		"listen with a codec": `def svc (service {})
			add {} ([req:Map state:Any] => [ "hi" ]) svc
			def srv (Net.listen {tcp: 0  host: "127.0.0.1"  codec: Net.lines} svc)`,
	} {
		t.Run(name, func(t *testing.T) {
			reg := netReg(t)
			mustRunNet(t, reg, `import "boru:net"`, serve)
			port, _ := mustRunNet(t, reg, `(Net.addr srv).port`)[0].AsConcreteInteger()
			addr := net.JoinHostPort("127.0.0.1", strconv.FormatInt(port, 10))

			_, err := runNetStepsOn(t, reg, []string{`Net.accept srv {within: 50}`})
			wantNetCode(t, err, "timeout")
			runCancelled(t, reg, `Net.accept srv`)

			conn, err := net.Dial("tcp", addr)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if _, err := conn.Write([]byte("x\n")); err != nil {
				t.Fatal(err)
			}
			_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
			got := make([]byte, 3)
			if _, err := io.ReadFull(conn, got); err != nil || string(got) != "hi\n" {
				t.Fatalf("the server does not serve after the accepts: %q, %v", got, err)
			}
		})
	}
}

// waitTurn waits until want accepts hold the Listener's turn: 1 or 0.
func waitTurn(t *testing.T, nl *netListener, want int, what string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(nl.turn) != want {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
		time.Sleep(time.Millisecond)
	}
}

// The turn covers the accept, not the TLS handshake after it, which is the
// connection's own: a client that connects and never sends its ClientHello
// holds that accept only. Another run's accept on the Listener takes the
// turn meanwhile, and the next connection with it.
func TestNetTLSHandshakeHoldsNoTurn(t *testing.T) {
	r, caPEM := tlsListenReg(t)
	lv, addr := listenTLS(t, r, nscMap("identity", core.NewAtom("srv")))
	nl, _ := asListener(lv)

	stalled := make(chan error, 1)
	go func() {
		_, err := acceptHandler([]core.Value{lv}, nil, nil, r.ForkConcurrent())
		stalled <- err
	}()
	waitTurn(t, nl, 1, "the accept never took the Listener's turn")
	silent, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close()
	waitTurn(t, nl, 0, "the accept kept the Listener's turn through the TLS handshake")

	next := make(chan error, 1)
	go func() {
		fork := r.ForkConcurrent()
		out, err := acceptHandler([]core.Value{lv, nscMap("within", core.NewInteger(5000))}, nil, nil, fork)
		if err == nil {
			_, _ = closeHandler(out, nil, nil, fork)
		}
		next <- err
	}()
	cli, err := connectRawHandler([]core.Value{nscMap("tcp", core.NewString(addr), "within", core.NewInteger(5000),
		"tls", nscMap("ca", core.NewString(caPEM)))}, nil, nil, r)
	if err != nil {
		t.Fatalf("a client after the stalled one: %v", err)
	}
	defer func() { _, _ = closeHandler(cli, nil, nil, r) }()
	if err := <-next; err != nil {
		t.Fatalf("the accept after the stalled handshake: %v", err)
	}
	select {
	case err := <-stalled:
		t.Fatalf("the stalled handshake's accept ended with the other: %v", err)
	default:
	}
	// The stalled accept waits on its own client, and ends with it.
	_ = silent.Close()
	select {
	case err := <-stalled:
		if err == nil {
			t.Fatal("a handshake whose client closed answered a Socket")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the stalled accept did not end with its client")
	}
}
