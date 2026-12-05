package core

import "strings"

// render is one rendering of a value — by Value.String, by canon, by the
// print formatter — and the count of how deep in the value it is
// (depthWalk, value_depth.go). The three renderers are one walk because
// they fall into each other: canon renders what it has no spelling for as
// String does, and so does the print formatter; a count each would start
// again at every fall.
//
// The rule every renderer here keeps: a value INSIDE the one being rendered
// is rendered through a counted step — str, canon, json — and the value the
// walk is AT through the body the step runs (strBody, canonBody, jsonBody).
// A renderer that calls v.String() on a value inside v starts a count of
// its own, and a value that holds itself through that call is walked for
// ever: it is how the Go stack ended before there was a count.
type render struct{ depthWalk }

// end is the walk's result where there is no error to return: s, or the
// marker for a walk that stopped — what it built is not the value, and is
// dropped.
func (w *render) end(s string) string {
	if w.over {
		return w.marker()
	}
	return s
}

// endStrict is the walk's result where there is: a walk that stopped is the
// error — its own, or the refusal it carried (depthWalk.refused).
func (w *render) endStrict(s string) (string, error) {
	if w.over {
		return "", w.refused("")
	}
	return s, nil
}

// str renders a value one level down, as Value.String does. It is "" for a
// value past the limit and from then on: the walk is over, and what is
// built on the way out is dropped by end.
func (w *render) str(v Value) string {
	if !w.enter() {
		return ""
	}
	s := w.strBody(v)
	w.leave()
	return w.kept(s)
}

// kept is what a counted step hands up: s, or nothing once the walk is
// over. A level's text holds the text of every level inside it, so handing
// it up from a walk that has stopped would copy it again at each of the ten
// thousand levels on the way out — for a result end drops.
func (w *render) kept(s string) string {
	if w.over {
		return ""
	}
	return s
}

// strSeq renders a sequence of values as fmt's %v renders a slice of them:
// `[a b c]`.
func (w *render) strSeq(vals []Value) string {
	parts := make([]string, len(vals))
	for i := range vals {
		parts[i] = w.str(vals[i])
	}
	return "[" + strings.Join(parts, " ") + "]"
}

// formatKind names the kernel renderer a Behavior's Format is, so that a
// walk can run that renderer on its own count instead of calling Format,
// which starts one.
type formatKind uint8

const (
	// formatLeaf: Format renders the value by itself. It is what a Behavior
	// that says nothing is taken to be — every Behavior outside the kernel:
	// a time, a handle, a tensor — and it is called as it is.
	formatLeaf formatKind = iota
	// formatDefault: the kernel's switch (strDefault).
	formatDefault
	// formatList, formatMap, formatXml: the container renderers.
	formatList
	formatMap
	formatXml
	// formatReach: a reach, as canon spells it.
	formatReach
)

// formatRouteOf is the kernel renderer b's Format is for v, and the
// Behavior whose Format is called where there is none. It names the
// kernel's Behaviors by their exact type, and nothing else: a Behavior that
// EMBEDS one of them may have a Format of its own, which a rule read from
// the embedded type would pass over. So whatever is not named here is a
// leaf and its Format is called — every Behavior outside the kernel, and a
// kernel Behavior this does not know. Calling Format is never wrong; for a
// kernel Behavior whose Format is the default's it starts a count of its
// own (see render), which is why each one is named
// (TestKernelBehaviorsAreRouted holds the list to the package).
//
// A wrapper renders as the Behavior it wraps, but for the three with a
// spelling of their own: where their Format has one for v it holds no value
// of v's, and is called as it is. A Behavior from outside the kernel that
// says its Format is another's (FormatDelegating) is followed the same way,
// so the leaf found under a wrapper is the Behavior that renders v, not the
// wrapper — whose Format would call it with a count of its own.
//
// The wrappers are a chain — each wraps the Behavior its type had when it was
// installed, and a delegating Behavior names another — and a chain is a
// sequence, not a nesting: it is read by a loop, to its end.
func formatRouteOf(b TypeBehavior, v Value) (formatKind, TypeBehavior) {
	for {
		switch bt := b.(type) {
		case defaultBehavior, idealRootBehavior, typeMembershipBehavior, MemberUnifier,
			objectConvertBehavior, storeConvertBehavior, errorConvertBehavior, tableConvertBehavior,
			numberCompareBehavior, stringCompareBehavior, booleanCompareBehavior,
			atomCompareBehavior, wordCompareBehavior, scalarCompareBehavior:
			return formatDefault, b
		case listFormatBehavior:
			return formatList, b
		case mapFormatBehavior:
			return formatMap, b
		case xmlBehavior:
			return formatXml, b
		case reachConvertBehavior:
			return formatReach, b
		case *genParamUnifier:
			if IsBareTypeNode(&v) {
				return formatLeaf, b
			}
			b = baseBehavior(bt.prev)
			continue
		case *schemaUnifier:
			if IsTypeSchema(v) {
				return formatLeaf, b
			}
			b = baseBehavior(bt.prev)
			continue
		case *surfaceUnifier:
			if _, err := AsSurfaceType(v); err == nil {
				return formatLeaf, b
			}
			b = baseBehavior(bt.prev)
			continue
		case *BindingBodyUnifier, *DepScalarUnifier, *DisjunctUnifier,
			*FnUndefUnifier, *NegationUnifier, *PredicateUnifier, *bareRefineUnifier:
			prev, _ := PrevBehavior(b)
			b = baseBehavior(prev)
			continue
		case FormatDelegating:
			if to := bt.DelegatesFormatTo(); to != nil {
				b = to
				continue
			}
		}
		return formatLeaf, b
	}
}

// strBy renders v as the Behavior b formats it, on the walk's count where b
// is one of the kernel's renderers.
func (w *render) strBy(b TypeBehavior, v Value) string {
	kind, leaf := formatRouteOf(b, v)
	switch kind {
	case formatDefault:
		return w.strDefault(v)
	case formatList:
		return w.strList(v)
	case formatMap:
		return w.strMap(v)
	case formatXml:
		return w.strXml(v)
	case formatReach:
		return w.canonReach(v)
	}
	return w.leafText(leaf, v)
}

// leafText is v's text from a Behavior no route reads: its own Format,
// called as it is. One whose Format renders values v holds says so
// (WalkFormatter), and renders them on the walk's count. One whose Format
// runs code that can be refused at a limit says so (StrictFormatter), and
// the refusal stops the walk — the text Format would give in its place is
// not the value's. The nesting count's refusal is carried, and the walk is
// refused with it (depthWalk.stopOn).
func (w *render) leafText(b TypeBehavior, v Value) string {
	if wf, ok := b.(WalkFormatter); ok {
		return w.walkText(func(vw *ValueWalk) string { return wf.FormatWalk(vw, v) })
	}
	if sf, ok := b.(StrictFormatter); ok {
		s, err := sf.FormatStrict(v)
		if err != nil {
			w.stopOn(err)
			return ""
		}
		return s
	}
	return b.Format(v)
}

// walkText is text a Behavior from outside the kernel renders on this
// walk's count (WalkFormatter, the Micron render bridge): f is handed a
// ValueWalk at the depth the walk has reached, the value's own, and where
// f's rendering stopped the walk stops with it — the text is not the
// value's.
func (w *render) walkText(f func(*ValueWalk) string) string {
	vw := w.valueWalk()
	s := f(&vw)
	if w.carry(&vw) {
		return ""
	}
	return s
}

// renderWithin is a render that continues the count of the walk w: a walk
// of another family that reads a value it is at by its text — an equality
// that compares two payloads by their print, an order that falls to canon,
// a conversion that falls to a value's print — renders it from the depth it
// has reached, not from nothing, so that the two together are held to one
// bound.
func renderWithin(w *depthWalk) render { return render{depthWalk{depth: w.depth}} }
