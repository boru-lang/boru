package net

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	check "github.com/boru-lang/boru/check/go"
	core "github.com/boru-lang/boru/core/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	"github.com/boru-lang/boru/praxis/go/policy"
	"github.com/boru-lang/boru/praxis/go/process"
	pure "github.com/boru-lang/boru/pure/go"
)

// Tier-1 low-level sockets for boru:net — the executable slice of
// design/NETWORK-SERVERS.0.md §4 and design/NETWORK-CLIENTS.0.md §4:
//
//	listen {tcp: <port> host: "…"}       -> Listener     (network.listen gated)
//	accept <Listener>                    -> Socket        (blocks)
//	connect-raw {tcp: "host:port"}       -> Socket        (network.connect gated)
//	serve-raw {tcp: <port>} [handler]    -> Listener      (accept-loop + per-conn actor)
//	recv <Socket> <n> ({within: ms})     -> Bytes         (up to n; n=0 → whatever arrives)
//	recv-bytes <Socket> <n> ({within})   -> Bytes         (exactly n)
//	recv-until <Socket> <delim> ({within}) -> Bytes       (through delim, delim stripped)
//	send-bytes <Bytes> <Socket>                            (write all)
//	shutdown <Socket> <half>                               ("read"/"write"/"both")
//	close <Socket|Listener|Endpoint>
//	peer <Socket>                        -> {host port}
//	peer-cert <Socket>                   -> the verified peer certificate, or None
//
// Passive (pull) reads only — active mode (`set-active`) is a deferred
// follow-on (design/legacy/NETWORK-IMPLEMENTATION-PLAN.0.ignore §1). Every recv*
// honours an optional `{within: <ms>}` deadline, raising `timeout`, so a
// slow peer cannot pin an actor forever. Peer disconnect raises `closed`
// — catch it with `do […] error [ case [ [get code eq "closed"] […] … ] ]`.

// TSocket / TListener are the opaque connection handles. FixedIDs
// 5009/5010 — next free in the 5000-band after Pid 5007 / Service 5008
// (5003/5005/5006 are retired). Pinned in fixedid_stability_test.go.
var (
	TSocket   = registerNetType("Ideal/Socket", 5009, socketBehavior{})
	TListener = registerNetType("Ideal/Listener", 5010, listenerBehavior{})
)

func registerNetType(path string, id int, b core.TypeBehavior) *core.Type {
	t, err := core.Builtin.RegisterType(path, id, "boru:net", b)
	if err != nil {
		basic.RecordTypeInitError(fmt.Errorf("net: register %s: %w", path, err))
	}
	return t
}

// socketConn wraps one OS connection: a buffered reader (recv-until /
// recv-bytes need lookahead), separate read/write mutexes (full-duplex:
// one actor may stream out while another reads), and a closed latch.
type socketConn struct {
	id     string
	conn   net.Conn
	br     *bufio.Reader
	rmu    sync.Mutex
	wmu    sync.Mutex
	closed atomic.Bool
}

// newSocketValue wraps conn as a Socket for a program on r, its ID — which
// the program sees (Socket<SK_…>) — from r's stream.
func newSocketValue(r *core.Registry, conn net.Conn) core.Value {
	sc := &socketConn{
		id:   r.GenerateID("SK_"),
		conn: conn,
		br:   bufio.NewReader(conn),
	}
	return core.NewExtension(TSocket, sc)
}

func asSocket(v core.Value) (*socketConn, bool) {
	ep, ok := v.Data().(core.ExtensionPayload)
	if !ok {
		return nil, false
	}
	sc, ok := ep.Body.(*socketConn)
	return sc, ok
}

func (sc *socketConn) close() error {
	if sc.closed.Swap(true) {
		return nil
	}
	return sc.conn.Close()
}

// netListener wraps a bound listen socket plus the id its Format shows.
type netListener struct {
	id string
	ln net.Listener
	// deadlineOn is what `accept {within: ms}` sets its deadline on. It
	// is normally ln itself, but a tls.NewListener wrapper does NOT
	// forward SetDeadline — without keeping the bound listener here,
	// turning on TLS would silently take {within:} away from accept.
	deadlineOn net.Listener
	// closed latches so double-close is a no-op and the serve-raw accept
	// loop can distinguish deliberate shutdown from accept errors.
	closed atomic.Bool
	// turn lets one accept at a time wait on the Listener (takeTurn). A
	// Listener's deadline is the listener's, not one Accept call's: the
	// deadline an accept sets — its {within:}, or the past one its run's end
	// sets — would reach every other accept in flight, and time out a run
	// that asked for neither. Holding the turn, an accept is the only one.
	// A server's loop holds it for as long as it serves.
	turn chan struct{}
}

func newListenerValue(ln net.Listener) core.Value {
	return newListenerValueOn(ln, ln)
}

// newListenerValueOn is newListenerValue for a wrapped listener:
// `accept` reads from ln and sets deadlines on deadlineOn.
func newListenerValueOn(ln, deadlineOn net.Listener) core.Value {
	nl := &netListener{id: core.GenerateID("LS_"), ln: ln, deadlineOn: deadlineOn, turn: make(chan struct{}, 1)}
	return core.NewExtension(TListener, nl)
}

func asListener(v core.Value) (*netListener, bool) {
	ep, ok := v.Data().(core.ExtensionPayload)
	if !ok {
		return nil, false
	}
	nl, ok := ep.Body.(*netListener)
	return nl, ok
}

// takeTurn waits for the Listener's turn: while ctx lives, and until
// deadline when it is not zero. Its error is ctx's, or
// os.ErrDeadlineExceeded when the deadline came first.
func (nl *netListener) takeTurn(ctx context.Context, deadline time.Time) error {
	var expired <-chan time.Time
	if !deadline.IsZero() {
		timer := time.NewTimer(time.Until(deadline))
		defer timer.Stop()
		expired = timer.C
	}
	select {
	case nl.turn <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-expired:
		return os.ErrDeadlineExceeded
	}
}

// giveTurn hands the Listener's turn on.
func (nl *netListener) giveTurn() { <-nl.turn }

// acceptOnTurn takes the Listener's turn and, holding it, accepts the next
// connection: by deadline when it is not zero, and until the run ends. dl
// sets the Listener's deadline, and is nil for a Listener that takes none.
// One accept at a time waits on a Listener, so the deadline this one sets
// reaches no other; deadline counts the wait for the turn. The turn goes
// back as acceptOnTurn returns, and every deadline it set on the Listener
// is cleared first: a handshake after it is the connection's own, and
// holds no other accept however long its client takes.
func (nl *netListener) acceptOnTurn(r *core.Registry, dl interface{ SetDeadline(time.Time) error }, deadline time.Time) (net.Conn, error) {
	if tErr := nl.takeTurn(r.RunContext(), deadline); tErr != nil {
		if cErr := r.RunCancelled(); cErr != nil {
			return nil, cErr
		}
		return nil, mapNetErr(r, "accept", tErr)
	}
	defer nl.giveTurn()
	if !deadline.IsZero() {
		if sErr := dl.SetDeadline(deadline); sErr != nil {
			return nil, mapNetErr(r, "accept", sErr)
		}
		// Clear the deadline before the turn goes, so the next accept on
		// the Listener blocks indefinitely again (the documented default).
		defer func() { _ = dl.SetDeadline(time.Time{}) }()
	}
	// The wait takes no step, so the run's end reaches it as a deadline
	// in the past; the Listener is the program's, and stays open.
	ended := r.OnRunEnd(func() {
		if dl != nil {
			_ = dl.SetDeadline(time.Now())
		}
	})
	conn, err := nl.ln.Accept()
	if ended() {
		closeConn(conn)
		if dl != nil {
			_ = dl.SetDeadline(time.Time{})
		}
		return nil, r.RunCancelled()
	}
	if err != nil {
		return nil, mapNetErr(r, "accept", err)
	}
	return conn, nil
}

func (nl *netListener) close() error {
	if nl.closed.Swap(true) {
		return nil
	}
	return nl.ln.Close()
}

type socketBehavior struct{}

func (socketBehavior) Match(v core.Value, t *core.Type) bool {
	return core.DefaultBehavior.Match(v, t)
}
func (socketBehavior) Equal(a, b core.Value) bool {
	sa, oka := asSocket(a)
	sb, okb := asSocket(b)
	if !oka || !okb {
		return core.DefaultBehavior.Equal(a, b)
	}
	return sa == sb
}
func (socketBehavior) Format(v core.Value) string {
	if sc, ok := asSocket(v); ok {
		state := ""
		if sc.closed.Load() {
			state = " closed"
		}
		return "Socket<" + sc.id + state + ">"
	}
	return "Socket"
}

type listenerBehavior struct{}

func (listenerBehavior) Match(v core.Value, t *core.Type) bool {
	return core.DefaultBehavior.Match(v, t)
}
func (listenerBehavior) Equal(a, b core.Value) bool {
	la, oka := asListener(a)
	lb, okb := asListener(b)
	if !oka || !okb {
		return core.DefaultBehavior.Equal(a, b)
	}
	return la == lb
}
func (listenerBehavior) Format(v core.Value) string {
	if nl, ok := asListener(v); ok {
		return "Listener<" + nl.ln.Addr().String() + ">"
	}
	return "Listener"
}

// CheckNetPolicy gates a socket word behind the network capability scope
// (NETWORK-SERVERS.0.md §9): op is "listen" (bind) or "connect" (dial).
// Mirrors fetch.go::CheckFetchPolicy.
func CheckNetPolicy(r *core.Registry, word, op, host string, port int) error {
	if r == nil {
		return nil
	}
	pol := praxis.HostPolicy(r)
	if pol == nil {
		return nil
	}
	args := policy.Args{"host": host, "port": port}
	if !pol.Installed("network") {
		return praxis.PolicyRefusal(r, word, &policy.Denied{
			Code:    policy.CodeCapabilityNotInstalled,
			Scope:   "network",
			Op:      op,
			Profile: pol.Name(),
			Blame:   "network.install=false",
			Args:    args,
		})
	}
	return praxis.PolicyRefusal(r, word, pol.Check("network", op, args))
}

// ---- option parsing ----

// netAddrOpts reads a {tcp: … host: …} / {unix: …} options map. tcp: is
// an Integer port (listen) or a "host:port" String (dial); unix: a path.
type netAddrOpts struct {
	network string // "tcp" or "unix"
	addr    string // dial/bind address
	host    string // policy host (dial: remote host; listen: bind host)
	port    int
	// tlsProfile is the parsed `tls: {…}` sub-map on a DIAL; serverTLS
	// is its listen-side counterpart (only one is ever populated, chosen
	// by which side parseNetAddr was called for). hasTLS distinguishes
	// "no tls: key" from "tls: {}" (the latter means TLS with defaults,
	// which is the documented spelling in NETWORK-CLIENTS.0.md §5).
	tlsProfile capabilities.TLSProfile
	serverTLS  capabilities.ServerTLSProfile
	hasTLS     bool
}

// parseTLSSubMap reads the optional `tls:` key shared by the dial and
// bind paths, using the SAME parsers fetch uses so the surfaces cannot
// disagree about what an option means. `listening` picks the side: a
// listener presents a certificate and may demand one, a dial verifies
// one and may present one, and each rejects the other's keys by name.
func parseTLSSubMap(r *core.Registry, mp core.ReadMap, word string, listening bool, out *netAddrOpts) error {
	tv, ok := mp.Get("tls")
	if !ok {
		return nil
	}
	if listening {
		prof, err := ParseServerTLSOpts(r, tv, word)
		if err != nil {
			return err
		}
		out.serverTLS = prof
		out.hasTLS = true
		return nil
	}
	prof, err := ParseTLSOpts(r, tv, word)
	if err != nil {
		return err
	}
	out.tlsProfile = prof
	out.hasTLS = true
	return nil
}

func parseNetAddr(r *core.Registry, v core.Value, word string, listening bool) (netAddrOpts, error) {
	mp, err := core.RequireConcreteMap(v, word)
	if err != nil {
		return netAddrOpts{}, err
	}
	if uv, ok := mp.Get("unix"); ok {
		path, sErr := uv.AsConcreteString()
		if sErr != nil || path == "" {
			return netAddrOpts{}, r.BoruError("net_error", word+": unix: must be a socket path", word)
		}
		out := netAddrOpts{network: "unix", addr: path, host: "unix:" + path}
		// A unix socket can carry TLS too, and — more to the point —
		// silently DROPPING a tls: option here would be the same
		// mislead ParseTLSOpts rejects unknown keys to prevent.
		if err := parseTLSSubMap(r, mp, word, listening, &out); err != nil {
			return netAddrOpts{}, err
		}
		return out, nil
	}
	tv, ok := mp.Get("tcp")
	if !ok {
		return netAddrOpts{}, r.BoruError("net_error", word+": options need tcp: (or unix:)", word)
	}
	if listening {
		port, iErr := tv.AsConcreteInteger()
		if iErr != nil || port < 0 || port > 65535 {
			return netAddrOpts{}, r.BoruError("net_error", word+": tcp: must be a port Integer (0–65535)", word)
		}
		host := ""
		if hv, ok := mp.Get("host"); ok {
			host, _ = hv.AsConcreteString()
		}
		out := netAddrOpts{
			network: "tcp",
			addr:    net.JoinHostPort(host, strconv.FormatInt(port, 10)),
			host:    host,
			port:    int(port),
		}
		if err := parseTLSSubMap(r, mp, word, listening, &out); err != nil {
			return netAddrOpts{}, err
		}
		return out, nil
	}
	addr, sErr := tv.AsConcreteString()
	if sErr != nil || addr == "" {
		return netAddrOpts{}, r.BoruError("net_error", word+`: tcp: must be a "host:port" String`, word)
	}
	host, portStr, splitErr := net.SplitHostPort(addr)
	port := 0
	if splitErr == nil {
		port, _ = strconv.Atoi(portStr)
	} else {
		host = addr
	}
	out := netAddrOpts{network: "tcp", addr: addr, host: host, port: port}
	if err := parseTLSSubMap(r, mp, word, listening, &out); err != nil {
		return netAddrOpts{}, err
	}
	return out, nil
}

// RecvDeadline reads an optional trailing `{within: <ms>}` options map.
func RecvDeadline(args []core.Value, at int) (time.Duration, bool, error) {
	if len(args) <= at {
		return 0, false, nil
	}
	mp, _ := core.AsMap(args[at])
	if mp == nil {
		return 0, false, nil
	}
	v, ok := mp.Get("within")
	if !ok {
		return 0, false, nil
	}
	ms, err := v.AsConcreteInteger()
	if err != nil || ms < 0 {
		return 0, false, fmt.Errorf("within: must be a non-negative Integer (milliseconds)")
	}
	return time.Duration(ms) * time.Millisecond, true, nil
}

// mapNetErr converts a Go network error into the closed/timeout/transport
// error vocabulary the RFCs specify. It delegates to MapTransportErr, the
// classifier fetch uses, so the socket words and fetch raise the SAME code
// for the same wire condition (design/NETWORK-CLIENTS.0.md §8.2).
func mapNetErr(r *core.Registry, word string, err error) error {
	return MapTransportErr(r, word, err)
}

// ---- handlers ----

func listenHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	opts, err := parseNetAddr(r, args[0], "listen", true)
	if err != nil {
		return nil, err
	}
	if err := CheckNetPolicy(r, "listen", "listen", opts.host, opts.port); err != nil {
		return nil, err
	}
	// Resolve the credential BEFORE binding: a listener bound and then
	// abandoned because the identity was misspelled leaves the port
	// held until GC, and the program sees a confusing second failure.
	var tlsCfg *tls.Config
	if opts.hasTLS {
		if pErr := CheckServerTLSPolicy(r, opts.serverTLS, opts.host, opts.port); pErr != nil {
			return nil, pErr
		}
		cfg, cErr := TLSServerConfigForProfile(r, opts.serverTLS, "listen")
		if cErr != nil {
			return nil, listenTLSErr(r, cErr)
		}
		tlsCfg = cfg
	}
	ln, lErr := net.Listen(opts.network, opts.addr)
	if lErr != nil {
		return nil, r.BoruError("transport", "listen: "+lErr.Error(), "listen")
	}
	if tlsCfg != nil {
		// TLS is a socket OPTION, not a separate API: the wrapped
		// listener still yields plain Sockets and every socket word
		// works on them unchanged (NETWORK-SERVERS.0.md §4.4). The bound
		// listener stays reachable so `accept {within:}` keeps working —
		// the TLS wrapper does not forward SetDeadline.
		return []core.Value{newListenerValueOn(tls.NewListener(ln, tlsCfg), ln)}, nil
	}
	return []core.Value{newListenerValue(ln)}, nil
}

// listenTLSErr codes the server-config failures. A coded error from the
// identity resolver passes through unchanged; the capabilities-package
// sentinels describe a malformed option, so they read as net_error
// rather than as a transport fault nobody wrote.
func listenTLSErr(r *core.Registry, err error) error {
	var coded *core.BoruError
	if errors.As(err, &coded) {
		return err
	}
	return r.BoruError("net_error", "listen: "+err.Error(), "listen")
}

func acceptHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	nl, ok := asListener(args[0])
	if !ok {
		return nil, r.BoruError("net_error", "accept: expected a Listener, got "+args[0].Parent().String(), "accept")
	}
	within, has, dErr := RecvDeadline(args, 1)
	if dErr != nil {
		return nil, r.BoruError("net_error", "accept: "+dErr.Error(), "accept")
	}
	dl, canDeadline := nl.deadlineOn.(interface{ SetDeadline(time.Time) error })
	if has && !canDeadline {
		return nil, r.BoruError("net_error", "accept: this Listener does not support {within: ms}", "accept")
	}
	var deadline time.Time
	if has {
		deadline = time.Now().Add(within)
	}
	conn, err := nl.acceptOnTurn(r, dl, deadline)
	if err != nil {
		return nil, err
	}
	// Finish the handshake before the Socket escapes, mirroring the dial
	// side: a `recv` must never return plaintext from a peer that was
	// never authenticated, and a `require-client:` rejection belongs at
	// `accept` rather than surfacing later as an opaque read error. The
	// turn is given back by now: a client that stalls its handshake holds
	// this accept only.
	if hErr := tlsServerHandshake(r.RunContext(), conn, within, has); hErr != nil {
		closeConn(conn)
		if cErr := r.RunCancelled(); cErr != nil {
			return nil, cErr
		}
		return nil, mapNetErr(r, "accept", hErr)
	}
	return []core.Value{newSocketValue(r, conn)}, nil
}

// closeConn closes a connection a word will not hand on, if it has one.
func closeConn(conn net.Conn) {
	if conn != nil {
		_ = conn.Close()
	}
}

// tlsServerHandshake completes the server side of the handshake on an
// accepted connection, if it is a TLS one at all. `within` bounds it:
// without a deadline a peer that opens a connection and then says
// nothing would pin the acceptor indefinitely — the same denial the
// recv words' {within:} exists to prevent. ctx bounds it as well: it is the
// run's, and the handshake ends with it.
func tlsServerHandshake(ctx context.Context, conn net.Conn, within time.Duration, hasDeadline bool) error {
	tconn, ok := conn.(*tls.Conn)
	if !ok {
		return nil
	}
	if hasDeadline {
		// As on the dial side, SetDeadline's error is redundant: it
		// fails only on an already-closed connection, which Handshake
		// then reports properly and more specifically.
		_ = tconn.SetDeadline(time.Now().Add(within))
	}
	if err := tconn.HandshakeContext(ctx); err != nil {
		return err
	}
	if hasDeadline {
		_ = tconn.SetDeadline(time.Time{})
	}
	return nil
}

func connectRawHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	opts, err := parseNetAddr(r, args[0], "connect-raw", false)
	if err != nil {
		return nil, err
	}
	if err := CheckNetPolicy(r, "connect-raw", "connect", opts.host, opts.port); err != nil {
		return nil, err
	}
	within, has, dErr := RecvDeadline(args, 0) // within: may ride the same options map
	if dErr != nil {
		return nil, r.BoruError("net_error", "connect-raw: "+dErr.Error(), "connect-raw")
	}
	dialer := net.Dialer{}
	if has {
		dialer.Timeout = within
	}
	if opts.hasTLS {
		if pErr := CheckTLSPolicy(r, opts.tlsProfile, opts.host, opts.port); pErr != nil {
			return nil, pErr
		}
	}
	ctx := r.RunContext()
	conn, cErr := netDial(ctx, &dialer, opts.network, opts.addr)
	if cErr != nil {
		// The run's context ended the dial: the run ends, `cancelled`.
		if rErr := r.RunCancelled(); rErr != nil {
			return nil, rErr
		}
		return nil, mapNetErr(r, "connect-raw", cErr)
	}
	if opts.hasTLS {
		tconn, tErr := tlsClientConn(ctx, r, conn, opts, within, has)
		if tErr != nil {
			_ = conn.Close()
			return nil, tErr
		}
		conn = tconn
	}
	return []core.Value{newSocketValue(r, conn)}, nil
}

// netDial makes connect-raw's connection under the run's context. It is a
// seam: a dial on the loopback does not wait, and a test of a dial the
// run's end cuts short stands one that does in its place.
var netDial = func(ctx context.Context, d *net.Dialer, network, addr string) (net.Conn, error) {
	return d.DialContext(ctx, network, addr)
}

// tlsClientConn wraps a dialled connection in a TLS client and completes
// the handshake before the Socket escapes, so a `recv` never returns
// plaintext from a connection whose peer was never verified. TLS is a
// socket OPTION, not a separate API (NETWORK-SERVERS.0.md §4.4): the
// returned Socket is the same type with the same words.
func tlsClientConn(ctx context.Context, r *core.Registry, conn net.Conn, opts netAddrOpts, within time.Duration, hasDeadline bool) (net.Conn, error) {
	cfg, err := TLSConfigForProfile(r, opts.tlsProfile, "connect-raw")
	if err != nil {
		return nil, err
	}
	if cfg.ServerName == "" && !cfg.InsecureSkipVerify {
		// Unlike http.Transport, a raw dial has no URL to derive SNI
		// and the verified name from — without this every TLS socket
		// would fail verification.
		cfg.ServerName = opts.host
	}
	tconn := tls.Client(conn, cfg)
	if hasDeadline {
		// SetDeadline's error is deliberately dropped: it fails only on
		// an already-closed connection, and this one was just dialled.
		// Were it somehow closed, Handshake below reports that properly
		// — checking here would only produce a second, less specific
		// error for the same condition.
		_ = tconn.SetDeadline(time.Now().Add(within))
	}
	if hErr := tconn.HandshakeContext(ctx); hErr != nil {
		if cErr := r.RunCancelled(); cErr != nil {
			return nil, cErr
		}
		return nil, mapNetErr(r, "connect-raw", hErr)
	}
	if hasDeadline {
		// The connect deadline bounds the handshake only; recv/send
		// carry their own {within:}. Same reasoning as above — a
		// failure here means a dead conn, which the next recv reports
		// as `closed`.
		_ = tconn.SetDeadline(time.Time{})
	}
	return tconn, nil
}

// serveRawHandler — `serve-raw {tcp: port} [handler]`: bind, then run an
// accept loop on its own goroutine, spawning one handler invocation per
// connection, each on its own forked registry, each recovered — one
// connection crashing dies alone (NETWORK-SERVERS.0.md §4.4).
func serveRawHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	handler := args[1]
	fnInfo, ok := core.FnDefOf(handler.Data())
	if !ok {
		return nil, r.BoruError("net_error", "serve-raw: handler must be a function taking the connection Socket", "serve-raw")
	}
	lv, err := listenHandler(args[:1], nil, nil, r)
	if err != nil {
		return nil, err
	}
	nl, _ := asListener(lv[0])

	// Fork ON THE CALLER'S GOROUTINE (the ForkConcurrent contract); the
	// accept loop owns this fork and forks it again per connection.
	//
	// Fork from the handler's DEFINING registry, not from the caller's: the
	// handler body's free words resolve where it was WRITTEN
	// (design/FUNCTION-VALUE-SCOPE.0.md), so a `serve-raw` handler exported by
	// a module must see that module's private helpers. Forking is what makes
	// this safe to do here rather than just passing the module registry along —
	// the per-connection goroutines each get their own cloned Defs/Types and a
	// private context layer, so they never share mutable state with the module
	// or with each other. The fork inherits the DEFINING registry's
	// capabilities, which a module body already inherited from its importer at
	// load time, so this widens nothing.
	//
	// Writers stay the CALLER's (below): output belongs to the program that
	// started the server, not to whichever module supplied the handler.
	forkBase, _ := core.FnHome(r, fnInfo)
	acceptorFork := forkBase.ForkConcurrent()
	acceptorFork.Output = r.Output
	acceptorFork.ErrOutput = r.ErrOutput
	rt := r.Procs
	if rt != nil {
		acceptorFork.Output = rt.SyncOutput(r.Output)
		acceptorFork.ErrOutput = rt.SyncOutput(r.ErrOutput)
	}

	// The server is the work of the run that started it: when that run's
	// context ends, the listener closes and the loop below with it.
	stopWatch := context.AfterFunc(acceptorFork.RunContext(), func() { _ = nl.close() })
	// The loop holds the Listener's turn while it serves: an accept the
	// program makes on it waits for the server to stop, and no deadline it
	// sets ends the loop.
	nl.turn <- struct{}{}

	go func() {
		defer nl.giveTurn()
		defer stopWatch()
		defer func() {
			if rec := recover(); rec != nil { //covergate:allow acceptor-goroutine recover body: the loop calls only Accept on a listener serveRawHandler itself minted (failure is an error at the covered 404 arm, never a panic) plus panic-free ForkConcurrent/newSocketValue (§native)
				fmt.Fprintf(acceptorFork.ErrOutput, "[boru/net] acceptor crashed: %v\n", rec)
			}
		}()
		for {
			conn, aErr := nl.ln.Accept()
			if aErr != nil {
				return // listener closed (deliberately or fatally) — loop ends
			}
			// The acceptor goroutine owns acceptorFork and is idle here,
			// so forking it per connection honours the fork contract.
			connFork := acceptorFork.ForkConcurrent()
			sock := newSocketValue(connFork, conn)
			go func() {
				defer func() {
					if rec := recover(); rec != nil { //covergate:allow per-connection recover body: MatchFnSigStrict is nil-safe and CallBoru runs the handler in a NewTop sub-engine whose own recover converts body panics to internal_error BoruErrors, which flow through the covered error-logging arm (§native)
						fmt.Fprintf(connFork.ErrOutput, "[boru/net] connection handler crashed: %v\n", rec)
					}
					if sc, ok := asSocket(sock); ok {
						_ = sc.close()
					}
				}()
				// Handshake HERE, on the per-connection goroutine, not in
				// the accept loop above: a peer that connects and then
				// stalls must cost one goroutine, not the whole
				// acceptor. The handler therefore never sees a Socket
				// whose peer is unauthenticated.
				if hErr := tlsServerHandshake(connFork.RunContext(), conn, 0, false); hErr != nil {
					fmt.Fprintf(connFork.ErrOutput, "[boru/net] TLS handshake failed: %v\n", hErr)
					return
				}
				sig, mErr := basic.MatchFnSigStrict(handler, []core.Value{sock}, "serve-raw")
				if mErr != nil {
					fmt.Fprintf(connFork.ErrOutput, "[boru/net] connection handler error: %v\n", mErr)
					return
				}
				if sig == nil {
					fmt.Fprintf(connFork.ErrOutput, "[boru/net] serve-raw handler does not accept a Socket argument\n")
					return
				}
				// InvokeCallbackFn runs the handler on this connection's fork,
				// with its captures: the fork is of the handler's own module, so
				// core.FnHome keeps the call here.
				if _, hErr := core.InvokeCallbackFn(connFork, fnInfo, sig, []core.Value{sock}); hErr != nil {
					// `closed` is the normal end of a connection, and
					// `cancelled` the end of the run that serves it;
					// anything else is a real handler failure worth logging.
					var ae *core.BoruError
					if !errors.As(hErr, &ae) || ae.Code != "closed" && ae.Code != "cancelled" {
						fmt.Fprintf(connFork.ErrOutput, "[boru/net] connection handler error: %v\n", hErr)
					}
				}
			}()
		}
	}()
	return lv, nil
}

func recvHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	sc, ok := asSocket(args[0])
	if !ok {
		return nil, r.BoruError("net_error", "recv: expected a Socket, got "+args[0].Parent().String(), "recv")
	}
	n, nErr := args[1].AsConcreteInteger()
	if nErr != nil || n < 0 {
		return nil, r.BoruError("net_error", "recv: byte count must be a non-negative Integer (0 = whatever is available)", "recv")
	}
	within, has, dErr := RecvDeadline(args, 2)
	if dErr != nil {
		return nil, r.BoruError("net_error", "recv: "+dErr.Error(), "recv")
	}
	sc.rmu.Lock()
	defer sc.rmu.Unlock()
	if err := setReadDeadline(sc, within, has); err != nil {
		return nil, mapNetErr(r, "recv", err)
	}
	size := n
	if size == 0 {
		size = 4096
	}
	buf := make([]byte, size)
	ended := r.OnRunEnd(sc.interruptRead)
	read, err := sc.br.Read(buf)
	if ended() {
		return nil, r.RunCancelled()
	}
	if read > 0 {
		return []core.Value{pure.NewBytes(buf[:read])}, nil
	}
	if err != nil {
		return nil, mapNetErr(r, "recv", err)
	}
	return []core.Value{pure.NewBytes(nil)}, nil
}

func recvBytesHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	sc, ok := asSocket(args[0])
	if !ok {
		return nil, r.BoruError("net_error", "recv-bytes: expected a Socket, got "+args[0].Parent().String(), "recv-bytes")
	}
	n, nErr := args[1].AsConcreteInteger()
	if nErr != nil || n < 0 {
		return nil, r.BoruError("net_error", "recv-bytes: byte count must be a non-negative Integer", "recv-bytes")
	}
	within, has, dErr := RecvDeadline(args, 2)
	if dErr != nil {
		return nil, r.BoruError("net_error", "recv-bytes: "+dErr.Error(), "recv-bytes")
	}
	sc.rmu.Lock()
	defer sc.rmu.Unlock()
	if err := setReadDeadline(sc, within, has); err != nil {
		return nil, mapNetErr(r, "recv-bytes", err)
	}
	buf := make([]byte, n)
	ended := r.OnRunEnd(sc.interruptRead)
	_, err := io.ReadFull(sc.br, buf)
	if ended() {
		return nil, r.RunCancelled()
	}
	if err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, r.BoruError("closed", "recv-bytes: connection closed mid-frame", "recv-bytes")
		}
		return nil, mapNetErr(r, "recv-bytes", err)
	}
	return []core.Value{pure.NewBytes(buf)}, nil
}

func recvUntilHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	sc, ok := asSocket(args[0])
	if !ok {
		return nil, r.BoruError("net_error", "recv-until: expected a Socket, got "+args[0].Parent().String(), "recv-until")
	}
	delim, ok := pure.AsBytes(args[1])
	if !ok || len(delim) == 0 {
		return nil, r.BoruError("net_error", "recv-until: delimiter must be a non-empty Bytes (e.g. convert Bytes \"\\n\")", "recv-until")
	}
	within, has, dErr := RecvDeadline(args, 2)
	if dErr != nil {
		return nil, r.BoruError("net_error", "recv-until: "+dErr.Error(), "recv-until")
	}
	sc.rmu.Lock()
	defer sc.rmu.Unlock()
	if err := setReadDeadline(sc, within, has); err != nil {
		return nil, mapNetErr(r, "recv-until", err)
	}
	ended := r.OnRunEnd(sc.interruptRead)
	out, err := readUntil(sc.br, delim)
	if ended() {
		return nil, r.RunCancelled()
	}
	if err == nil {
		return []core.Value{pure.NewBytes(out)}, nil
	}
	if errors.Is(err, errClosedMidLine) {
		// Peer closed mid-line: surface `closed` — a framing loop
		// treats the partial tail as a broken frame.
		return nil, r.BoruError("closed", "recv-until: connection closed before delimiter", "recv-until")
	}
	return nil, mapNetErr(r, "recv-until", err)
}

// errClosedMidLine is readUntil's answer for a peer that closed after some
// bytes of a line and before its delimiter.
var errClosedMidLine = errors.New("closed before the delimiter")

// readUntil reads up to and through delim, and answers what came before
// it.
func readUntil(br *bufio.Reader, delim []byte) ([]byte, error) {
	var out []byte
	last := delim[len(delim)-1]
	for {
		chunk, err := br.ReadBytes(last)
		out = append(out, chunk...)
		if err == nil && bytes.HasSuffix(out, delim) {
			return out[:len(out)-len(delim)], nil
		}
		if err != nil {
			if errors.Is(err, io.EOF) && len(out) > 0 {
				return nil, errClosedMidLine
			}
			return nil, err
		}
	}
}

// interruptRead makes a read under way on the socket return: the run that
// waits in it has ended (Registry.OnRunEnd). The next recv sets the
// deadline it reads under afresh.
func (sc *socketConn) interruptRead() { _ = sc.conn.SetReadDeadline(time.Now()) }

func setReadDeadline(sc *socketConn, within time.Duration, has bool) error {
	if has {
		return sc.conn.SetReadDeadline(time.Now().Add(within))
	}
	return sc.conn.SetReadDeadline(time.Time{})
}

func sendBytesHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	data, ok := pure.AsBytes(args[0])
	if !ok {
		return nil, r.BoruError("net_error", "send-bytes: expected Bytes, got "+args[0].Parent().String(), "send-bytes")
	}
	sc, ok := asSocket(args[1])
	if !ok {
		return nil, r.BoruError("net_error", "send-bytes: expected a Socket, got "+args[1].Parent().String(), "send-bytes")
	}
	sc.wmu.Lock()
	defer sc.wmu.Unlock()
	// A write to a peer that does not read waits once the buffers fill: the
	// run's end reaches it as a deadline in the past, cleared after, so
	// the next send waits as long as it must. What was written of the
	// bytes is on the wire, and a TLS socket refuses every later write.
	ended := r.OnRunEnd(func() { _ = sc.conn.SetWriteDeadline(time.Now()) })
	_, err := sc.conn.Write(data)
	if ended() {
		_ = sc.conn.SetWriteDeadline(time.Time{})
		return nil, r.RunCancelled()
	}
	if err != nil {
		return nil, mapNetErr(r, "send-bytes", err)
	}
	return nil, nil
}

func shutdownHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	sc, ok := asSocket(args[0])
	if !ok {
		return nil, r.BoruError("net_error", "shutdown: expected a Socket, got "+args[0].Parent().String(), "shutdown")
	}
	half := core.ValToString(args[1])
	tcp, isTCP := sc.conn.(*net.TCPConn)
	if !isTCP {
		return nil, r.BoruError("net_error", "shutdown: half-close is only supported on TCP sockets", "shutdown")
	}
	var err error
	switch half {
	case "read":
		err = tcp.CloseRead()
	case "write":
		err = tcp.CloseWrite()
	case "both":
		err = sc.close()
	default:
		return nil, r.BoruError("net_error", `shutdown: half must be "read", "write" or "both"`, "shutdown")
	}
	if err != nil {
		return nil, mapNetErr(r, "shutdown", err)
	}
	return nil, nil
}

func closeHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	switch {
	case args[0].Parent().ConformsTo(TSocket):
		if sc, ok := asSocket(args[0]); ok {
			_ = sc.close()
			return nil, nil
		}
	case args[0].Parent().ConformsTo(TListener):
		if nl, ok := asListener(args[0]); ok {
			_ = nl.close()
			return nil, nil
		}
	case args[0].Parent().ConformsTo(content.TService):
		if closer := process.ServiceCloser(args[0]); closer != nil {
			_ = closer()
			return nil, nil
		}
		return nil, r.BoruError("net_error", "close: this Service is not a network endpoint", "close")
	}
	return nil, r.BoruError("net_error", "close: expected a Socket, Listener or Endpoint", "close")
}

func addrHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	nl, ok := asListener(args[0])
	if !ok {
		return nil, r.BoruError("net_error", "addr: expected a Listener, got "+args[0].Parent().String(), "addr")
	}
	return []core.Value{addrMap(nl.ln.Addr())}, nil
}

// addrMap renders a listener's or a peer's address as {host port}. A
// Unix-domain address is a PATH, never host:port: off Windows SplitHostPort
// fails on it and the whole path became the host, but a Windows path holds a
// drive colon (`C:\…\s.sock`), which it split into host "C". So a unix
// network is never split, on any host.
func addrMap(a net.Addr) core.Value {
	host, port := a.String(), 0
	if !strings.HasPrefix(a.Network(), "unix") {
		if h, p, err := net.SplitHostPort(host); err == nil {
			host = h
			port, _ = strconv.Atoi(p)
		}
	}
	m := core.NewOrderedMap()
	m.Set("host", core.NewString(host))
	m.Set("port", core.NewInteger(int64(port)))
	return core.NewMap(m)
}

func peerHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	sc, ok := asSocket(args[0])
	if !ok {
		return nil, r.BoruError("net_error", "peer: expected a Socket, got "+args[0].Parent().String(), "peer")
	}
	return []core.Value{addrMap(sc.conn.RemoteAddr())}, nil
}

// peerCertHandler — `peer-cert <Socket>`: the verified peer certificate
// as a Map, or None when the connection is not TLS or the peer
// presented nothing.
//
// This is what makes `require-client:` useful rather than merely
// restrictive: the TLS layer proves the peer holds a key chaining to a
// trusted CA, and this word hands the resulting identity to boru so the
// AUTHORIZATION decision — which client may do what — can be written in
// the language rather than baked into the host.
//
// Only the VERIFIED chain is surfaced. `tls.ConnectionState.PeerCertificates`
// is populated even when verification was not required, so reading it
// unconditionally would hand a program an unauthenticated name that
// looks exactly like an authenticated one.
func peerCertHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	sc, ok := asSocket(args[0])
	if !ok {
		return nil, r.BoruError("net_error", "peer-cert: expected a Socket, got "+args[0].Parent().String(), "peer-cert")
	}
	tconn, isTLS := sc.conn.(*tls.Conn)
	if !isTLS {
		return []core.Value{core.NewNone()}, nil
	}
	state := tconn.ConnectionState()
	if len(state.VerifiedChains) == 0 || len(state.VerifiedChains[0]) == 0 {
		return []core.Value{core.NewNone()}, nil
	}
	return []core.Value{certValue(state.VerifiedChains[0][0])}, nil
}

// certValue projects an X.509 leaf onto the fields an authorization
// rule actually reads. Names stay Strings (a DN is text, and the
// distinguished-name grammar is not something boru should have to
// parse); validity is Instants so `TimeUtil.now` comparisons work; the
// serial is a String because it is a 20-octet integer that does not fit
// an Integer.
func certValue(cert *x509.Certificate) core.Value {
	m := core.NewOrderedMap()
	m.Set("subject", core.NewString(cert.Subject.String()))
	m.Set("common-name", core.NewString(cert.Subject.CommonName))
	m.Set("issuer", core.NewString(cert.Issuer.String()))
	m.Set("serial", core.NewString(cert.SerialNumber.String()))
	m.Set("not-before", content.NewInstant(cert.NotBefore))
	m.Set("not-after", content.NewInstant(cert.NotAfter))
	names := make([]core.Value, 0, len(cert.DNSNames))
	for _, n := range cert.DNSNames {
		names = append(names, core.NewString(n))
	}
	m.Set("dns-names", core.NewList(names))
	emails := make([]core.Value, 0, len(cert.EmailAddresses))
	for _, e := range cert.EmailAddresses {
		emails = append(emails, core.NewString(e))
	}
	m.Set("emails", core.NewList(emails))
	return core.NewMap(m)
}

// netNoReturns is the check-mode shape of the statement-form socket
// words (send-bytes / shutdown / close): they produce no values.
func netNoReturns(_ []core.Value, _ *core.Registry) []core.Value { return nil }

// netAddrMirror is the check-mode guaranteed-error mirror for a word
// whose options map is an ADDRESS: it runs parseNetAddr — the handler's
// own first step, and a pure one (it reads the map and formats an
// address; it opens nothing) — so a refusal decided by the literal
// options is reported at check time with the byte-identical code and
// detail. Reusing the handler's validator rather than restating its
// messages is the point: the two cannot drift, down to the en dash in
// "0–65535".
//
// The gate is DeepConcreteOptions, never plain concreteness: `{tcp: p}`
// for a computed p is a concrete Map whose field is a carrier, and
// parseNetAddr would read that carrier as a malformed port and flag a
// correct program. The corpus is full of such rows (`{tcp: (join …)}`),
// and so are the shipped example apps.
func netAddrMirror(word string, listening bool, result *core.Type) core.ReturnsFunc {
	return check.MirrorReturns(word, check.DeepConcreteOptions,
		func(args []core.Value, r *core.Registry) error {
			_, err := parseNetAddr(r, args[0], word, listening)
			return err
		},
		check.ReturnsStatic(result))
}

// socketNatives lists the Tier-1 words build registers.
func socketNatives() []core.NativeFunc {
	T := func(ts ...*core.Type) []*core.Type { return ts }
	return []core.NativeFunc{
		{Name: "listen", Signatures: []core.Signature{
			{Args: T(core.TMap), Impl: core.Go(listenHandler), Returns: T(TListener),
				ReturnsFn: netAddrMirror("listen", true, TListener), BarrierPos: -1},
		}},
		{Name: "accept", Signatures: []core.Signature{
			{Args: T(TListener, core.TMap), Impl: core.Go(acceptHandler), Returns: T(TSocket), BarrierPos: -1},
			{Args: T(TListener), Impl: core.Go(acceptHandler), Returns: T(TSocket), BarrierPos: -1},
		}},
		{Name: "connect-raw", Signatures: []core.Signature{
			{Args: T(core.TMap), Impl: core.Go(connectRawHandler), Returns: T(TSocket),
				ReturnsFn: netAddrMirror("connect-raw", false, TSocket), BarrierPos: -1},
		}},
		{Name: "serve-raw", Signatures: []core.Signature{
			{Args: T(core.TMap, core.TAny), Impl: core.Go(serveRawHandler), Returns: T(TListener),
				BarrierPos: -1},
		}},
		{Name: "recv", Signatures: []core.Signature{
			{Args: T(TSocket, core.TInteger, core.TMap), Impl: core.Go(recvHandler), Returns: T(pure.TBytes), BarrierPos: -1},
			{Args: T(TSocket, core.TInteger), Impl: core.Go(recvHandler), Returns: T(pure.TBytes), BarrierPos: -1},
		}},
		{Name: "recv-bytes", Signatures: []core.Signature{
			{Args: T(TSocket, core.TInteger, core.TMap), Impl: core.Go(recvBytesHandler), Returns: T(pure.TBytes), BarrierPos: -1},
			{Args: T(TSocket, core.TInteger), Impl: core.Go(recvBytesHandler), Returns: T(pure.TBytes), BarrierPos: -1},
		}},
		{Name: "recv-until", Signatures: []core.Signature{
			{Args: T(TSocket, pure.TBytes, core.TMap), Impl: core.Go(recvUntilHandler), Returns: T(pure.TBytes), BarrierPos: -1},
			{Args: T(TSocket, pure.TBytes), Impl: core.Go(recvUntilHandler), Returns: T(pure.TBytes), BarrierPos: -1},
		}},
		{Name: "send-bytes", Signatures: []core.Signature{
			{Args: T(pure.TBytes, TSocket), Impl: core.Go(sendBytesHandler), Returns: T(),
				ReturnsFn: netNoReturns, BarrierPos: -1},
		}},
		{Name: "shutdown", Signatures: []core.Signature{
			{Args: T(TSocket, core.TString), Impl: core.Go(shutdownHandler), Returns: T(),
				ReturnsFn: netNoReturns, BarrierPos: -1},
		}},
		{Name: "close", Signatures: []core.Signature{
			{Args: T(core.TAny), Impl: core.Go(closeHandler), Returns: T(),
				ReturnsFn: netNoReturns, BarrierPos: -1},
		}},
		{Name: "peer", Signatures: []core.Signature{
			{Args: T(TSocket), Impl: core.Go(peerHandler), Returns: T(core.TMap), BarrierPos: -1},
		}},
		{Name: "peer-cert", Signatures: []core.Signature{
			// The verified peer certificate, or None on a plain socket
			// (hence Any, not Map, in the return position).
			{Args: T(TSocket), Impl: core.Go(peerCertHandler), Returns: T(core.TAny), BarrierPos: -1},
		}},
		{Name: "addr", Signatures: []core.Signature{
			// addr <Listener> — the bound {host port} (an ephemeral `tcp: 0`
			// bind reads its real port here).
			{Args: T(TListener), Impl: core.Go(addrHandler), Returns: T(core.TMap), BarrierPos: -1},
		}},
	}
}
