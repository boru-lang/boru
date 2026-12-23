// Package repl is boru:repl, the Repl namespace: a socket REPL — a
// server that evaluates the lines it is sent and a client that sends
// them.
//
//	import "boru:repl"
//	def ln (Repl.serve {port: 4004})            # server: evaluate lines
//	def ep (Repl.connect "127.0.0.1:4004")      # client: an Endpoint
//	Repl.eval ep "def x 21 x mul 2"             # → "42"
//
// The module is written in boru: its body (replBoruPreamble) runs on the
// language a host lends (praxis/go/bodymod), and [Module] is the module.
// The server is a service over boru:net's `lines` codec whose handler
// evaluates each line it receives with Vm.run — a fresh sandbox per line
// (praxis/go/modules/vm) — and replies with the rendered result; it was
// the first program written on the networking stack
// (design/legacy/NETWORK-IMPLEMENTATION-PLAN.0.ignore §1.5). The session
// replays its accumulated history each line to give the illusion of
// persistent definitions — `def x 5` on line 1 is visible to `x` on line
// 2 — and `Repl.eval ep "/reset"` clears the history. It is a deliberately
// basic REPL: one shared session per server, and evaluation in a sandbox
// (no I/O or network inside evaluated code).
//
// Its body imports boru:net and boru:vm, which the language must offer.
package repl

import (
	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
	pure "github.com/boru-lang/boru/pure/go"
)

// body is the module's body, parsed at the first import.
var body = &bodymod.Module{Name: "repl", Body: replBoruPreamble}

// Module returns boru:repl, its body run on the language h lends.
func Module(h bodymod.Host) pure.NativeModule {
	return pure.NativeModule{
		Name:     body.Name,
		Build:    func(parent *core.Registry) (core.ModuleDesc, error) { return body.Build(h, parent) },
		Docs:     docs(),
		Examples: examples(),
	}
}

// replBoruPreamble is the module's implementation — plain boru over the
// boru:net codec tier and the core service words.
const replBoruPreamble = `

import "boru:net"
import "boru:vm"

# ============================================================
# boru:repl — a socket REPL, written in Boru.
#
# The server is a service over the lines codec: each received line is
# boru source, evaluated in a sandboxed sub-engine (Vm.run) against the
# session's accumulated history, and the rendered result (canon) is
# the reply line. Errors reply as "error: <message>" instead of
# killing the connection.
# ============================================================

# Render a caught evaluation error as the reply line.
def repl-format-err fn [[m:Any] [String] [ join "" ["error: " m] ]]

# Evaluate one line against the session history carried in the service
# state; on success the line joins the history (the replay model that
# makes defs persist across sandboxed one-shot evaluations).
def repl-eval-line fn [[st:Any line:String] [String] [
  if (line eq "/reset") [
    st set history "" drop
    "ok: session reset"
  ] [
    def src (if (st.history eq "") [ line ] [ join "\n" [st.history line] ])
    do [
      def out (canon (Vm.run src))
      st set history src drop
      out
    ] error [
      dot message
      repl-format-err
    ]
  ]
]]

# Start a REPL server: returns the Listener (close it to stop).
def repl-serve fn [[opts:Map] [Any] [
  def svc (service {history: ""})
  add {} ([req:Map state:Any] => [ def line req.line  repl-eval-line state line ]) svc
  Net.listen {tcp: opts.port codec: Net.lines} svc
]]

# Dial a REPL server: returns an Endpoint.
def repl-connect fn [[addr:String] [Any] [
  Net.connect {tcp: addr codec: Net.lines}
]]

# Evaluate one source line remotely; returns the reply text.
def repl-eval fn [[ep:Any src:String] [String] [
  def reply (call {line: src} ep {timeout: 10000})
  reply.line
]]

# Close a REPL server or endpoint (re-exported so callers need no
# separate boru:net import for teardown).
def repl-close fn [[h:Any] [] [ Net.close h ]]

export "Repl" {
  serve:   repl-serve/v
  connect: repl-connect/v
  eval:    repl-eval/v
  close:   repl-close/v
}
`
