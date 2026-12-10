package core

import (
	"fmt"
	"io"
	"strings"
)

// ANSI color codes for trace output.
const (
	cReset   = "\033[0m"
	cBold    = "\033[1m"
	cDim     = "\033[2m"
	cRed     = "\033[31m"
	cGreen   = "\033[32m"
	cYellow  = "\033[33m"
	cBlue    = "\033[34m"
	cMagenta = "\033[35m"
	cCyan    = "\033[36m"
	cWhite   = "\033[37m"
	cGray    = "\033[90m"
)

// TraceColorize returns a colored string representation of a Value for trace
// output.
//
// A trace only shows a value, so this is a renderer with no error to return
// (value_depth.go): a value nested past MaxValueDepth — a flex list that holds
// itself among them — renders as the one marker for the whole of it
// (ValueTooDeepText), and the walk is counted (ValueDepthRefusals). It
// recursed with no count before, and `trace` over a step that left such a
// value on the stack ended the host's process (NUR535).
func TraceColorize(v Value) string {
	var w render
	return w.end(traceColor(&w, v))
}

// traceColorIn colours a value one level down: a list's element, a map's
// member. It is "" for a value past the limit and from then on, as render's
// str is.
func traceColorIn(w *render, v Value) string {
	if !w.enter() {
		return ""
	}
	s := traceColor(w, v)
	w.leave()
	return w.kept(s)
}

// traceColor colours v, which the walk is already at. What it renders as
// plain text — a value of no family it colours, a payload it cannot read — it
// renders on the walk's own count (strBody, payloadText), never through
// Value.String or fmt, which would start a count of their own.
func traceColor(w *render, v Value) string {
	switch {
	case IsWord(&v):
		wi, _ := AsWord(&v)
		if wi.ForceStack {
			return cYellow + wi.Name + "/s" + cReset
		}
		if wi.ForceForward {
			return cYellow + wi.Name + "/f" + cReset
		}
		return cYellow + wi.Name + cReset
	case IsForward(&v):
		f, _ := AsForward(&v)
		// A speculative forward (a slot the plan filled with a word
		// that will dispatch rather than arrive) is marked spec@k so
		// the plan-vs-arrival divergence is visible in traces. See
		// design/FORWARD-COLLECTION-PHASES.10.md.
		if f.Speculative {
			return cMagenta + fmt.Sprintf("→%s(%d/%d spec@%d)",
				f.FuncName, f.CollectedArgs, f.ExpectedArgs, f.SpeculativeAt) + cReset
		}
		return cMagenta + fmt.Sprintf("→%s(%d/%d)", f.FuncName, f.CollectedArgs, f.ExpectedArgs) + cReset
	case IsOpenParen(&v):
		return cDim + "(" + cReset
	case v.Data() == nil:
		// Type literal — render the value's OWN type name (it IS its
		// lattice node), not its parent (which is the supertype).
		return cCyan + w.strBody(*TypeNodeOf(v)) + cReset
	case v.Parent().ConformsTo(TString):
		// Unwrap via the accessor (v.Data is the sealed StrPayload) and
		// quote as canon does, so the trace writes no raw control
		// character (NUR531).
		s, err := AsString(v)
		if err != nil {
			return cGreen + w.strBody(v) + cReset
		}
		return cGreen + canonString(s) + cReset
	case v.Parent().ConformsTo(TInteger):
		n, err := AsInteger(v)
		if err != nil {
			return cBlue + w.strBody(v) + cReset
		}
		return cBlue + fmt.Sprintf("%d", n) + cReset
	case v.Parent().ConformsTo(TBoolean):
		_as0, _ := AsBoolean(v)
		if _as0 {
			return cCyan + "true" + cReset
		}
		return cCyan + "false" + cReset
	case v.Parent().ConformsTo(TAtom):
		s, err := AsAtom(v)
		if err != nil {
			return cRed + escapeControls(w.payloadText(v.Data())) + cReset
		}
		return cRed + escapeControls(s) + cReset
	case v.Parent().ConformsTo(TList):
		_lst, _ := AsList(v)
		elems := _lst.Elems()
		parts := make([]string, len(elems))
		for i, e := range elems {
			parts[i] = traceColorIn(w, e)
		}
		return cDim + "[" + cReset + strings.Join(parts, " ") + cDim + "]" + cReset
	case v.Parent().ConformsTo(TMap):
		m, _ := AsMap(v)
		if m == nil {
			return cWhite + w.strBody(v) + cReset
		}
		parts := make([]string, 0, m.Len())
		for _, k := range m.Keys() {
			val, _ := m.Get(k)
			parts = append(parts, cWhite+canonKey(k)+cReset+cDim+":"+cReset+traceColorIn(w, val))
		}
		return cDim + "{" + cReset + strings.Join(parts, " ") + cDim + "}" + cReset
	default:
		return cWhite + w.strBody(v) + cReset
	}
}

// traceStripANSI returns the visible length of a string, excluding ANSI escape codes.
func TraceVisibleLen(s string) int {
	n := 0
	inEsc := false
	for _, r := range s {
		if r == '\033' {
			inEsc = true
			continue
		}
		if inEsc {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEsc = false
			}
			continue
		}
		n++
	}
	return n
}

// The `trace` word registration lives in
// lang/go/engine/native_trace.go. TraceHandler and RunTrace are
// exported algorithm primitives that lang's registration calls into.

func TraceHandler(args []Value, _ map[string]Value, _ []Value, r *Registry) ([]Value, error) {
	if !IsConcrete(&args[0]) {
		return nil, fmt.Errorf("trace: argument must be a concrete list, got type literal")
	}
	_lst, _ := AsList(args[0])
	return RunTrace(r, _lst.Elems(), r.Output)
}

// RunTrace executes tokens in a sub-engine with tracing enabled,
// printing the stack evolution to w.
func RunTrace(r *Registry, tokens []Value, w io.Writer) ([]Value, error) {
	const termWidth = 120
	const stepWidth = 4 // "NNN "

	type traceStep struct {
		step    int
		pointer int
		stack   []Value
		note    string
	}

	var steps []traceStep

	sub := New(r)
	sub.trace = func(step int, pointer int, stack []Value, note string) {
		steps = append(steps, traceStep{step, pointer, stack, note})
	}

	result, err := sub.Run(tokens)

	// Print header.
	fmt.Fprintf(w, "\n%s%s─── trace ──────────────────────────────────────────────────%s\n", cBold, cCyan, cReset)

	for _, s := range steps {
		// Build left side: resolved stack with pointer marker.
		// Format: [ val val ^val val | pending pending ]
		var leftParts []string
		for i, v := range s.stack {
			tok := TraceColorize(v)
			if i == s.pointer {
				tok = cBold + cWhite + "^" + cReset + tok
			}
			leftParts = append(leftParts, tok)
		}

		// Split into resolved (before pointer) and pending (pointer onward).
		var resolved, pending []string
		for i, part := range leftParts {
			if i < s.pointer {
				resolved = append(resolved, part)
			} else {
				pending = append(pending, part)
			}
		}

		leftResolved := strings.Join(resolved, " ")
		leftPending := strings.Join(pending, " ")

		var leftStr string
		if len(resolved) > 0 && len(pending) > 0 {
			leftStr = leftResolved + " " + cDim + "│" + cReset + " " + leftPending
		} else if len(resolved) > 0 { //covergate:allow shared-assertion / gate-guaranteed kernel guard (§kernel)
			leftStr = leftResolved
		} else {
			leftStr = leftPending
		}

		leftDisplay := cDim + "[" + cReset + " " + leftStr + " " + cDim + "]" + cReset
		leftVisLen := TraceVisibleLen(leftDisplay)

		// Step number: right-aligned, 3 digits.
		stepStr := fmt.Sprintf("%s%3d%s", cGray, s.step, cReset)

		// Format the annotation (right-aligned).
		noteStr := ""
		noteVisLen := 0
		if s.note != "" {
			noteStr = cGray + s.note + cReset
			noteVisLen = TraceVisibleLen(noteStr)
		}

		// Determine if we need wrapping.
		usedLen := stepWidth + leftVisLen
		if usedLen <= termWidth {
			if noteVisLen > 0 && usedLen+2+noteVisLen <= termWidth {
				// Everything fits — right-align the note.
				gap := termWidth - usedLen - noteVisLen
				if gap < 2 { //covergate:allow shared-assertion / gate-guaranteed kernel guard (§kernel)
					gap = 2
				}
				fmt.Fprintf(w, "%s %s%s%s\n", stepStr, leftDisplay,
					strings.Repeat(" ", gap), noteStr)
			} else {
				// Stack fits, note on next line (right-aligned).
				fmt.Fprintf(w, "%s %s\n", stepStr, leftDisplay)
				if noteVisLen > 0 {
					gap := termWidth - noteVisLen
					if gap < stepWidth+1 {
						gap = stepWidth + 1
					}
					fmt.Fprintf(w, "%s%s\n", strings.Repeat(" ", gap), noteStr)
				}
			}
		} else {
			// Multi-line: wrap the stack display.
			lines := TraceWrap(leftParts, s.pointer, termWidth-stepWidth-4)
			for i, line := range lines {
				if i == 0 {
					fmt.Fprintf(w, "%s %s\n", stepStr, line)
				} else {
					fmt.Fprintf(w, "%s %s\n", cGray+"   "+cReset, line)
				}
			}
			if noteVisLen > 0 {
				gap := termWidth - noteVisLen
				if gap < stepWidth+1 {
					gap = stepWidth + 1
				}
				fmt.Fprintf(w, "%s%s\n", strings.Repeat(" ", gap), noteStr)
			}
		}
	}

	// Print final state.
	if result != nil {
		var resParts []string
		for _, v := range result {
			resParts = append(resParts, TraceColorize(v))
		}
		fmt.Fprintf(w, "%s%s─── result: %s%s[ %s %s]%s\n\n",
			cBold, cCyan, cReset,
			cDim, strings.Join(resParts, " "), cDim, cReset)
	}

	if err != nil {
		fmt.Fprintf(w, "%s%s─── error: %s%s\n\n", cBold, cRed, err.Error(), cReset)
		return nil, err
	}

	return result, nil
}

// TraceWrap wraps a list of colored tokens into multiple display lines,
// each fitting within maxWidth visible characters. Maintains the [ ] and | framing.
func TraceWrap(parts []string, pointer int, maxWidth int) []string {
	if maxWidth < 20 {
		maxWidth = 20
	}

	var lines []string
	var curLine []string
	curLen := 4 // account for "[ " prefix and " ]" suffix
	isFirst := true

	flush := func() {
		if len(curLine) == 0 { //covergate:allow shared-assertion / gate-guaranteed kernel guard (§kernel)
			return
		}
		content := strings.Join(curLine, " ")
		if isFirst {
			lines = append(lines, cDim+"["+cReset+" "+content)
			isFirst = false
		} else {
			lines = append(lines, "  "+content)
		}
		curLine = nil
		curLen = 2 // indent for continuation
	}

	addedSep := false
	for i, part := range parts {
		// Insert separator between resolved and pending.
		if i == pointer && !addedSep && i > 0 {
			sep := cDim + "│" + cReset
			curLine = append(curLine, sep)
			curLen += 2
			addedSep = true
		}

		partLen := TraceVisibleLen(part)
		if curLen+partLen+1 > maxWidth && len(curLine) > 0 {
			flush()
		}
		curLine = append(curLine, part)
		curLen += partLen + 1
	}

	// Close the last line with ]
	if len(curLine) > 0 {
		content := strings.Join(curLine, " ")
		if isFirst {
			lines = append(lines, cDim+"["+cReset+" "+content+" "+cDim+"]"+cReset)
		} else {
			lines = append(lines, "  "+content+" "+cDim+"]"+cReset)
		}
	} else if len(lines) > 0 { //covergate:allow shared-assertion / gate-guaranteed kernel guard (§kernel)
		lines[len(lines)-1] += " " + cDim + "]" + cReset
	} else {
		lines = append(lines, cDim+"[ ]"+cReset)
	}

	return lines
}
