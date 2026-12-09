package core

import "strings"

// maxFaultPath is the most levels a fault's attribution keeps: the
// outermost, from where the program entered them, and then an elision for
// the rest, as a unification's failure path does (maxUnifyPath). A fault
// raised deep in a recursion leaves every loop, callback and word it is
// under, and each names itself in it; an attribution written as an error
// wrapping an error with its text copied the text of every level inside it
// at each, so a fault cost memory the square of its depth. An error raised
// under 16,000 nested `each` loops took 3.9 GB, and under 32,000 the
// process was killed for want of memory.
const maxFaultPath = 64

// faultPathElided stands for the levels of an attribution past
// maxFaultPath.
const faultPathElided = "…"

// attributedFault is a fault with the levels it left on its way out,
// outermost first: `each: element 2: filter: element 0: <the fault>`.
// It holds the levels apart from the fault and writes its text only when
// asked, and a level added to it builds a new one (Attribute): an error is
// shared by whoever holds it, so none is written in place.
type attributedFault struct {
	path []string // outermost first; at most maxFaultPath, the last faultPathElided once it is full
	err  error    // the fault the levels attribute
}

// Error is the levels, outermost first, then the fault — the text the
// errors wrapping errors gave.
func (a *attributedFault) Error() string {
	var b strings.Builder
	for _, seg := range a.path {
		b.WriteString(seg)
		b.WriteString(": ")
	}
	b.WriteString(a.err.Error())
	return b.String()
}

// Unwrap is the fault the levels attribute, for errors.Is and errors.As.
func (a *attributedFault) Unwrap() error { return a.err }

// Attribute names the level a fault leaves — `each: element 2`, `fold:
// step 0`, a word's name — outermost in its attribution, and leaves err
// itself unchanged. Its text is fmt.Errorf("%s: %w", seg, err)'s, but a
// fault attributed through levels nested deep keeps its outermost
// maxFaultPath-1 of them and an elision (maxFaultPath), and costs the same
// at each: a loop's attribution of its body's fault (LoopDriver.WrapError)
// and every other level a recursion can nest deep go through it. A nil
// err stays nil.
func Attribute(err error, seg string) error {
	if err == nil {
		return nil
	}
	var kept []string
	if a, ok := err.(*attributedFault); ok {
		kept, err = a.path, a.err
	}
	elided := len(kept)+1 > maxFaultPath
	if elided {
		kept = kept[:maxFaultPath-2]
	}
	path := make([]string, 0, len(kept)+2)
	path = append(path, seg)
	path = append(path, kept...)
	if elided {
		path = append(path, faultPathElided)
	}
	return &attributedFault{path: path, err: err}
}
