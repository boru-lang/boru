package modules

import (
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/boru-lang/boru/lang/go/native"
)

// listenerOf is the netListener of the Listener value name holds on reg.
func listenerOf(t *testing.T, reg *native.Registry, name string) *netListener {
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
func holdTurn(t *testing.T, reg *native.Registry, nl *netListener) <-chan error {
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
func TestNetServedListenerKeepsItsTurn(t *testing.T) {
	for name, serve := range map[string]string{
		"serve-raw": `def srv (Net.serve-raw {tcp: 0  host: "127.0.0.1"} ([c:Any] => [ Net.send-bytes (convert Bytes "hi\n") c ]))`,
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
