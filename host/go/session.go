package host

import (
	"context"
	"slices"
	"sort"
	"strings"
	"sync/atomic"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/parser/go"
)

// SessionOptions say how a session treats the values a line leaves.
type SessionOptions struct {
	// KeepStack keeps the values a line leaves as the stack the next line
	// starts with, as a calculator does: after `1 2`, the line `add` gives
	// 3. Without it every line starts with an empty stack, and what a line
	// leaves is returned, kept for Stack until the next line, and dropped.
	KeepStack bool
}

// Session is a conversation with an engine, a line at a time: what a REPL,
// a notebook or a service that takes a program in pieces is built on. A
// line is any source a host evaluates in one piece, of one line of text or
// of many.
//
// What a line defines stays defined for the lines after it, as with
// Engine.Eval. A line is a transaction: one that does not run to its end —
// refused by the parser or by the static check, failed or cancelled as it
// ran, ended by a host word's panic or by its own request to exit — leaves
// no definition behind. The names, the types and the modules are as they
// were before it, for the program and for the static check alike, and the
// stack is as it was.
//
// What a line did beyond the engine is done. What it printed is printed
// and a file it wrote is written; a process it started, a message it sent
// and a value it put in a store are not taken back, and nor is a change it
// made in place to a value that can be changed in place.
//
// A host word's handler may evaluate on the session whose line is running
// it: a line within the line. It is a transaction of its own — one that
// fails leaves nothing, and the line it is in goes on if the handler does
// — and part of the line it is in: when that line does not run to its
// end, what the line within defined is taken back with it, and the stack
// is what it was before the outer line. A line within a line starts on
// the stack the session has, which is the one the last line that ran to
// its end left, not the one the line in progress is working on.
//
// A session is its engine's. Its definitions are the engine's own, so two
// sessions on one engine share them, and the engine's rule holds: one
// goroutine at a time. Cancel alone may be called from any goroutine.
type Session struct {
	e    *Engine
	keep bool
	// stack is what the last line that ran to its end left.
	stack []core.Value
	// stop ends the evaluation in progress, and is nil between two.
	stop atomic.Pointer[context.CancelFunc]
}

// Session starts a session on the engine. An engine may have several:
// they share its definitions, and each has a stack of its own.
func (e *Engine) Session(o SessionOptions) *Session {
	return &Session{e: e, keep: o.KeepStack}
}

// Engine is the engine the session is on: where a host binds a value,
// declares a word, and reads what the static check found (Diagnostics).
func (s *Session) Engine() *Engine { return s.e }

// Eval evaluates one line and returns the stack it leaves, the first
// pushed first: the line's own values and, under KeepStack, those of the
// lines before it that it left in place. The context and the errors are
// Engine.Eval's.
//
// A line that does not run to its end returns no values and changes
// nothing: see Session.
func (s *Session) Eval(ctx context.Context, src string) ([]core.Value, error) {
	ctx, cancel := context.WithCancel(ctx)
	// A line asked for from inside a line — by a host word of the line in
	// progress — is in progress with it, and Cancel ends them both.
	outer := s.stop.Load()
	stop := cancel
	if outer != nil {
		stop = func() {
			cancel()
			(*outer)()
		}
	}
	s.stop.Store(&stop)
	defer func() {
		s.stop.Store(outer)
		cancel()
	}()
	before := s.stack
	var under []core.Value
	if s.keep {
		under = before
	}
	out, err := s.e.evaluate(ctx, under, src, true)
	if err != nil {
		// The stack is as it was, whatever a line within this one left.
		s.stack = before
		return nil, err
	}
	s.stack = slices.Clone(out)
	return out, nil
}

// Cancel ends the evaluation in progress, and reports whether there was
// one. That evaluation's Eval returns the `cancelled` error
// (errors.Is(err, context.Canceled)), and what its line had defined is
// taken back, as for any line that does not run to its end. With a line
// within a line in progress, it ends them both.
//
// Cancel may be called from any goroutine at any time — from the one that
// handles a signal, while another is in Eval. Between two evaluations it
// does nothing, and the next one runs.
func (s *Session) Cancel() bool {
	stop := s.stop.Load()
	if stop == nil {
		return false
	}
	(*stop)()
	return true
}

// Stack is what the last line that ran to its end left, the first pushed
// first: under KeepStack, the stack the next line starts with.
func (s *Session) Stack() []core.Value { return slices.Clone(s.stack) }

// Clear empties the stack.
func (s *Session) Clear() { s.stack = nil }

// Unfinished reports whether src ends inside a structure it opens — a
// list, a map, a group, a template string, a comment — which a further
// line could close. A front end that reads a line at a time reads another
// and asks again, with the two joined by a line break. Source that is
// wrong in another way is not unfinished, and neither is a string in
// quotes left open, which no further line can close: Eval says what is
// wrong with each.
func (s *Session) Unfinished(src string) bool {
	if _, err := s.e.parse(src); !parser.IsUnfinished(err) {
		return false
	}
	// A string in quotes cannot hold a line break, so a line that ends
	// inside one is not unfinished with the break the next line brings.
	_, err := s.e.parse(src + "\n")
	return parser.IsUnfinished(err)
}

// Complete lists what a program could go on with after prefix, the start
// of a name: the words, the types, the bound names and the words for a
// constant (true, false, none) that begin with it, in order. After a dot
// it lists the members of what the name before the dot holds — an
// imported module, a map — each with the path that led to it, so that
// every candidate stands in place of prefix. A member is one a program
// can write after a dot: a map's key of any other text is not listed. It
// is empty when nothing begins so.
func (s *Session) Complete(prefix string) []string {
	var names []string
	path := ""
	last := prefix
	if dot := strings.LastIndex(prefix, "."); dot < 0 {
		// Every name a bare word could be, as the kernel lists them for
		// the hint an undefined word is answered with: a type's name
		// and a constant's are not definitions, and a program writes
		// them as it writes a word.
		names = s.e.reg.SuggestionCandidates()
	} else if holder, ok := s.e.Lookup(prefix[:dot]); ok {
		path, last = prefix[:dot+1], prefix[dot+1:]
		names = members(holder)
	}
	var found []string
	for _, name := range names {
		if strings.HasPrefix(name, last) {
			found = append(found, path+name)
		}
	}
	sort.Strings(found)
	return slices.Compact(found)
}

// Lookup is the value name holds, and whether it holds one: a word, a
// type, what a program defined, what the host bound. A dotted name reaches
// into the map a name holds, as a program's own `Math.pi` does — an
// imported module's namespace is such a map.
//
// It runs nothing: a function comes back as the function, not called.
func (e *Engine) Lookup(name string) (core.Value, bool) {
	parts := strings.Split(name, ".")
	v, ok := e.reg.Defs.Top(parts[0])
	for _, part := range parts[1:] {
		if !ok {
			break
		}
		m, err := core.AsMap(v)
		if err != nil {
			return core.Value{}, false
		}
		v, ok = m.Get(part)
	}
	if !ok {
		return core.Value{}, false
	}
	return v, true
}

// members are the keys of the map v holds that a program writes after a
// dot — those made of a name's letters, digits, `-`, `_` and `$` — and
// none for any other value. A key of any other text is one a program
// reaches with `get`, and it is not offered: what Complete returns is
// typed for the user, and shown on a terminal.
func members(v core.Value) []string {
	m, err := core.AsMap(v)
	if err != nil {
		return nil
	}
	var names []string
	for _, key := range m.Keys() {
		if key != "" && strings.Trim(key, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_$") == "" {
			names = append(names, key)
		}
	}
	return names
}
