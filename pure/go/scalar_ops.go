package pure

// Within-type core operations for scalars and Microns.
//
// Every scalar type and every Micron kind has WELL-DEFINED behaviour
// under the binary arithmetic words add / sub / mul / div / mod / pow —
// applied WITHIN a type, never across it (a cross-type pair stays a
// type error). The definitions here complete the coverage the numeric
// tower (arithmetic.go) and Bytes/String concat leave open:
//
//   - String / Atom: the OCCURRENCE PACKAGE — sub removes every
//     occurrence, div counts them, mod takes the tail after the last,
//     mul is the operand-major Cartesian character product, pow repeats
//     the left operand once per character of the right. add stays
//     concatenation (String rides the existing [String Scalar] sig;
//     Atom concatenates names here). Atom mirrors String on the name,
//     producing an Atom (div a count Integer).
//   - Bytes: the same occurrence package over byte subsequences.
//   - Boolean: arithmetic is a DEFINED ERROR — Boolean carries the
//     logical words (and / or / xor / not), not arithmetic; the erroring
//     signature pins a clear message (the setMicron precedent) where
//     sig-absence would give an opaque dispatch failure.
//   - Micron: a same-kind pair with no more-specific signature falls to
//     the FIELD-WISE DEFAULT — the op runs field by field over the two
//     primary field maps (each field pair dispatching the same op by its
//     own scalar type), a field present on one side only passes through,
//     and the result map is rebuilt through the kind's single `make`
//     validator, so the result is the same kind (a map the validator
//     declines is a loud make error). Qion (same-currency money add/sub)
//     and Pathon (add = join, sub = strip trailing segments) are
//     hand-written; the other builtin kinds and every user kind use the
//     default. The Micron default is installed UNLOCKED
//     (installMicronOpDefaults), so a user's own `def add fn [[a:Kindon
//     b:Kindon] …]` — a more specific signature — replaces it (the
//     open-words merge), which is how "for user microns, the user adds
//     new signatures" and "where none is defined, use the map default"
//     coexist.

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	core "github.com/boru-lang/boru/core/go"
)

// arithOps is the set of binary arithmetic words this file gives
// within-type definitions to.
var arithOps = []string{"add", "sub", "mul", "div", "mod", "pow"}

// ---- the recursion engine (used by the Micron field-wise default) ----

// valueWalk is one walk's count (core.ValueWalk): the walkers of a value —
// of a pair here, of a list's spine and leaves in array.go — are its
// methods, so each continues the count of the walk that reached it.
type valueWalk struct {
	core.ValueWalk
	// exact is set for AnyToValueExact's walk: fromDecoded records a Go
	// type it does not know in unknown (the first one it meets) instead of
	// giving its string form.
	exact   bool
	unknown error
}

// refused is the walk's refusal for word as an error: nil while it has not
// stopped (core.ValueWalk.Refused).
func (w *valueWalk) refused(word string) error { return w.Refused(word) }

// applyScalarBinaryOp computes `left OP right` in natural order for two
// same-type operands, dispatching on their (identical) family. It is the
// engine the Micron field-wise default drives per field; a cross-type
// pair is a type error ("within a type, not across"). Nested Map / List
// field values recurse element-wise (Maps and Lists are not exposed on
// the public op words — only reachable inside a Micron field).
//
// A Micron field typed Map holds any map — one nested as deep as a program
// built it, or a flex map that holds itself — so the recursion is a walk
// of the pair and counts its depth (core/go/value_depth.go): each field and
// each element is a level, and a pair nested past the bound is refused with
// op's evaluation_limit, as it is.
func applyScalarBinaryOp(r *core.Registry, op string, left, right core.Value) (core.Value, error) {
	var w valueWalk
	return w.scalarOp(r, op, left, right)
}

// scalarOpIn is scalarOp a level down — a field or an element of the pair
// — as the walk's next step: refused past the bound.
func (w *valueWalk) scalarOpIn(r *core.Registry, op string, left, right core.Value) (core.Value, error) {
	if !w.Enter() {
		return core.Value{}, w.refused(op)
	}
	v, err := w.scalarOp(r, op, left, right)
	w.Leave()
	return v, err
}

// scalarOp is applyScalarBinaryOp at one level of its walk.
func (w *valueWalk) scalarOp(r *core.Registry, op string, left, right core.Value) (core.Value, error) {
	if !core.IsConcrete(&left) || !core.IsConcrete(&right) {
		return core.Value{}, opCrossTypeError(r, op, left, right)
	}
	lp, rp := left.Parent(), right.Parent()
	switch {
	case lp.ConformsTo(core.TNumber) && rp.ConformsTo(core.TNumber):
		ops, _ := towerOpsFor(op)
		// towerApply computes args[1] OP args[0]; pass (right, left) so
		// the result is the natural left OP right.
		out, err := towerApply(ops, &right, &left, r)
		if err != nil {
			return core.Value{}, err
		}
		return out[0], nil
	case lp.ConformsTo(core.TString) && rp.ConformsTo(core.TString):
		// The recursion only ever reaches here with concrete leaf field
		// values, so the projections cannot fail; the top-level handlers
		// keep the error guard for their own (sig-matched) callers.
		a, _ := left.AsConcreteString()
		b, _ := right.AsConcreteString()
		return seqOp(r, op, a, b, core.NewString)
	case lp.ConformsTo(core.TAtom) && rp.ConformsTo(core.TAtom):
		a, _ := core.AsAtom(left)
		b, _ := core.AsAtom(right)
		return seqOp(r, op, a, b, core.NewAtom)
	case lp.ConformsTo(core.TBoolean) && rp.ConformsTo(core.TBoolean):
		return core.Value{}, booleanArithError(r, op)
	case lp.ConformsTo(TBytes) && rp.ConformsTo(TBytes):
		a, _ := AsBytes(left)
		b, _ := AsBytes(right)
		return bytesSeqOp(r, op, a, b)
	case lp.ConformsTo(core.TMicron) && rp.ConformsTo(core.TMicron):
		return w.micronOp(r, op, left, right)
	case lp.ConformsTo(core.TMap) && rp.ConformsTo(core.TMap):
		return w.mapFieldwiseOp(r, op, left, right)
	case lp.ConformsTo(core.TList) && rp.ConformsTo(core.TList):
		return w.listElementwiseOp(r, op, left, right)
	default:
		return core.Value{}, opCrossTypeError(r, op, left, right)
	}
}

func opCrossTypeError(r *core.Registry, op string, left, right core.Value) error {
	return r.BoruError("type_error",
		fmt.Sprintf("%s: no operation defined between %s and %s — core operations apply within a type, not across",
			op, typeLeaf(left), typeLeaf(right)), op)
}

func typeLeaf(v core.Value) string {
	if v.Parent() == nil {
		return "?"
	}
	return v.Parent().Leaf()
}

// ---- String / Atom occurrence package ----

// seqOp computes the occurrence-package op on two strings, natural
// a OP b, wrapping a string result with mk (NewString for String,
// NewAtom for Atom). div always yields an Integer count.
func seqOp(r *core.Registry, op, a, b string, mk func(string) core.Value) (core.Value, error) {
	switch op {
	case "add":
		return mk(a + b), nil
	case "sub":
		if b == "" {
			return mk(a), nil
		}
		return mk(strings.ReplaceAll(a, b, "")), nil
	case "mul":
		return seqMul(r, op, a, b, mk)
	case "div":
		if b == "" {
			return core.Value{}, seqEmptyError(r, op, "division")
		}
		return core.NewInteger(int64(strings.Count(a, b))), nil
	case "mod":
		if b == "" {
			return core.Value{}, seqEmptyError(r, op, "modulo")
		}
		if idx := strings.LastIndex(a, b); idx >= 0 {
			return mk(a[idx+len(b):]), nil
		}
		return mk(a), nil
	default: // pow
		return seqPow(r, op, a, b, mk)
	}
}

// seqMul builds the operand-major Cartesian character product: for each
// rune of a, for each rune of b, emit the a-rune then the b-rune
// ("ab" mul "xy" → "axaybxby").
func seqMul(r *core.Registry, op, a, b string, mk func(string) core.Value) (core.Value, error) {
	ra, rb := []rune(a), []rune(b)
	// The exact output size in BYTES: every byte of a is emitted once per
	// rune of b, and every byte of b once per rune of a. Counting runes as
	// one byte each would let two multi-byte-rune inputs pass the guard
	// yet build a result up to 4x the cap (PR #292 review).
	if err := seqSizeGuard(r, op, int64(len(a))*int64(len(rb))+int64(len(b))*int64(len(ra))); err != nil {
		return core.Value{}, err
	}
	var sb strings.Builder
	for _, ca := range ra {
		for _, cb := range rb {
			sb.WriteRune(ca)
			sb.WriteRune(cb)
		}
	}
	return mk(sb.String()), nil
}

// seqPow repeats a once per character of b (a "power" whose exponent is
// the right operand's length): "ab" pow "xyz" → "ababab".
func seqPow(r *core.Registry, op, a, b string, mk func(string) core.Value) (core.Value, error) {
	n := utf8.RuneCountInString(b)
	if err := seqSizeGuard(r, op, int64(len(a))*int64(n)); err != nil {
		return core.Value{}, err
	}
	return mk(strings.Repeat(a, n)), nil
}

func seqEmptyError(r *core.Registry, op, verb string) error {
	return r.BoruError("arith_error", op+": "+verb+" by an empty string", op)
}

// MaxStringResultBytes caps the size of a string a single word builds from
// what a program hands it: a count, a length or a product of two operands
// (mul, pow; lang's repeat and pad). Without it, strings.Repeat overflows
// (a panic) or the allocation exhausts the process's memory. 256 MiB is far
// beyond any legitimate use. See ADR-005.
const MaxStringResultBytes = 1 << 28

func seqSizeGuard(r *core.Registry, op string, estBytes int64) error {
	if estBytes > int64(MaxStringResultBytes) {
		return r.BoruError("value_error",
			fmt.Sprintf("%s: result would exceed %d bytes", op, MaxStringResultBytes), op)
	}
	return nil
}

// ---- Bytes occurrence package ----

// bytesSeqOp mirrors seqOp over byte subsequences.
func bytesSeqOp(r *core.Registry, op string, a, b []byte) (core.Value, error) {
	switch op {
	case "add":
		return NewBytes(concatBytes(a, b)), nil
	case "sub":
		if len(b) == 0 {
			return NewBytes(cloneBytes(a)), nil
		}
		return NewBytes(bytes.ReplaceAll(a, b, nil)), nil
	case "mul":
		return bytesMul(r, op, a, b)
	case "div":
		if len(b) == 0 {
			return core.Value{}, seqEmptyError(r, op, "division")
		}
		return core.NewInteger(int64(bytes.Count(a, b))), nil
	case "mod":
		if len(b) == 0 {
			return core.Value{}, seqEmptyError(r, op, "modulo")
		}
		if idx := bytes.LastIndex(a, b); idx >= 0 {
			return NewBytes(cloneBytes(a[idx+len(b):])), nil
		}
		return NewBytes(cloneBytes(a)), nil
	default: // pow
		if err := seqSizeGuard(r, op, int64(len(a))*int64(len(b))); err != nil {
			return core.Value{}, err
		}
		return NewBytes(bytes.Repeat(a, len(b))), nil
	}
}

func bytesMul(r *core.Registry, op string, a, b []byte) (core.Value, error) {
	if err := seqSizeGuard(r, op, int64(len(a))*int64(len(b))*2); err != nil {
		return core.Value{}, err
	}
	out := make([]byte, 0, len(a)*len(b)*2)
	for _, ca := range a {
		for _, cb := range b {
			out = append(out, ca, cb)
		}
	}
	return NewBytes(out), nil
}

func concatBytes(a, b []byte) []byte {
	out := make([]byte, 0, len(a)+len(b))
	out = append(out, a...)
	out = append(out, b...)
	return out
}

func cloneBytes(b []byte) []byte { return append([]byte(nil), b...) }

// ---- Boolean: arithmetic is a defined error ----

func booleanArithDetail(op string) string {
	return op + ": arithmetic is not defined on Boolean"
}

func booleanArithError(r *core.Registry, op string) error {
	return r.BoruErrorHint("type_error", booleanArithDetail(op), op,
		"Boolean carries the logical words (and / or / xor / not), not arithmetic")
}

func booleanArithHandler(op string) core.Handler {
	return func(_ []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		return nil, booleanArithError(r, op)
	}
}

// booleanArithReturns is the check-mode mirror: Boolean arithmetic over
// two CONCRETE Boolean operands on the top-level straight line is a
// GUARANTEED runtime error, flagged with the byte-identical detail (the
// setMicron immutability-error pattern). Both gates are load-bearing
// (PR #292 review): reachability (atUncaughtTopLevel — a mirror inside
// an uncalled fn body / branch is not unconditionally reached), and
// concreteness — a Boolean-typed CARRIER's runtime value can carry a
// strict-subtype tag (`refine Boolean`) that a more-specific user
// overload claims at run time (the refinement escape), so the
// CoreDefault match over a carrier proves nothing.
func booleanArithReturns(op string) core.ReturnsFunc {
	return func(args []core.Value, r *core.Registry) []core.Value {
		if atUncaughtTopLevel(r) && len(args) == 2 && core.IsConcrete(&args[0]) && core.IsConcrete(&args[1]) {
			core.CheckAddUniqueDiagnostic(r, "type_error", booleanArithDetail(op), op, args[0].Pos())
		}
		return []core.Value{}
	}
}

// ---- Micron: field-wise default + Qion / Pathon ----

// micronBinaryOp computes `left OP right` for two Microns. Requires the
// same kind (core operations apply within a kind, not across); Qion and
// Pathon are hand-written, every other kind uses the field-wise default.
func micronBinaryOp(r *core.Registry, op string, left, right core.Value) (core.Value, error) {
	var w valueWalk
	return w.micronOp(r, op, left, right)
}

// micronOp is micronBinaryOp as a step of the walk of a pair
// (applyScalarBinaryOp): a Micron field may hold a Micron.
func (w *valueWalk) micronOp(r *core.Registry, op string, left, right core.Value) (core.Value, error) {
	lk, rk := left.Parent(), right.Parent()
	if lk == nil || rk == nil || !lk.Equal(rk) {
		return core.Value{}, r.BoruError("type_error",
			fmt.Sprintf("%s: %s and %s are different Micron kinds — core operations apply within a kind, not across",
				op, typeLeaf(left), typeLeaf(right)), op)
	}
	switch {
	case lk.ConformsTo(core.TQion):
		return qionOp(r, op, left, right)
	case lk.ConformsTo(core.TPathon):
		return pathonOp(r, op, left, right)
	default:
		return w.micronFieldwiseOp(r, op, left, right)
	}
}

// micronFieldwiseOp applies op field by field over the two primary field
// maps and rebuilds the result through the kind's single make validator.
func (w *valueWalk) micronFieldwiseOp(r *core.Registry, op string, left, right core.Value) (core.Value, error) {
	lf, lerr := core.AsMicronFields(left)
	rf, rerr := core.AsMicronFields(right)
	if lerr != nil || rerr != nil { //covergate:allow only non-Pathon Microns reach here (Pathon is special-cased), and every one carries a MicronPayload, so the projection cannot fail
		return core.Value{}, opCrossTypeError(r, op, left, right)
	}
	result := core.NewOrderedMap()
	for _, k := range lf.Keys() {
		lv, _ := lf.Get(k)
		if rv, ok := rf.Get(k); ok {
			ov, oerr := w.scalarOpIn(r, op, lv, rv)
			if oerr != nil {
				return core.Value{}, micronFieldError(r, op, left.Parent(), k, oerr)
			}
			result.Set(k, ov)
		} else {
			result.Set(k, lv)
		}
	}
	for _, k := range rf.Keys() {
		if _, ok := lf.Get(k); !ok {
			rv, _ := rf.Get(k)
			result.Set(k, rv)
		}
	}
	return remakeMicron(r, left.Parent(), result)
}

// remakeMicron reconstructs a Micron of the given kind from a primary
// field map, routing through the kind's single `make` validator (so an
// invalid combination surfaces as a loud make error).
func remakeMicron(r *core.Registry, kind *core.Type, fields *core.OrderedMap) (core.Value, error) {
	out, err := core.MakeScalarHandler([]core.Value{core.NewTypeLiteral(kind), core.NewMap(fields)}, nil, nil, r)
	if err != nil {
		return core.Value{}, err
	}
	return out[0], nil
}

// micronFieldError names the field an op failed in. The refusal of a pair
// nested past the bound goes up as it is (value_depth.go).
func micronFieldError(r *core.Registry, op string, kind *core.Type, field string, inner error) error {
	if core.IsValueTooDeep(inner) {
		return inner
	}
	name := "Micron"
	if kind != nil {
		name = kind.Leaf()
	}
	return r.BoruError("type_error",
		fmt.Sprintf("%s: %s field %q: %s", op, name, field, boruErrorDetail(inner)), op)
}

// boruErrorDetail unwraps a BoruError's detail for nesting into a field
// message, falling back to the raw error text.
func boruErrorDetail(err error) string {
	if ae, ok := err.(*core.BoruError); ok {
		return ae.Detail
	}
	return err.Error()
}

// qionOp is Qion's within-kind arithmetic: add / sub combine two amounts
// of the SAME currency exactly (through the numeric tower); a different
// currency, or any of mul / div / mod / pow (money × money is
// dimensionless), is a defined error.
func qionOp(r *core.Registry, op string, left, right core.Value) (core.Value, error) {
	switch op {
	case "add", "sub":
		lf, _ := core.AsMicronFields(left)
		rf, _ := core.AsMicronFields(right)
		lc, _ := lf.Get("code")
		rc, _ := rf.Get("code")
		lcs, _ := lc.AsConcreteString()
		rcs, _ := rc.AsConcreteString()
		if lcs != rcs {
			return core.Value{}, r.BoruError("arith_error",
				fmt.Sprintf("%s: cannot combine Qion amounts in different currencies (%s and %s)", op, lcs, rcs), op)
		}
		la, _ := lf.Get("amount")
		ra, _ := rf.Get("amount")
		// Both amounts are Numbers (the kind's validator), so the sum is
		// the numeric tower's: towerApply computes args[1] OP args[0], so
		// (ra, la) is la OP ra.
		ops, _ := towerOpsFor(op)
		out, err := towerApply(ops, &ra, &la, r)
		if err != nil { //covergate:allow both amounts are concrete BigDecimals of the same currency, so the tower add/sub cannot fault
			return core.Value{}, err
		}
		sum := out[0]
		m := core.NewOrderedMap()
		m.Set("code", lc)
		m.Set("amount", sum)
		return remakeMicron(r, left.Parent(), m)
	default:
		return core.Value{}, r.BoruErrorHint("type_error",
			op+": is not defined between two Qion values — only add and sub (same currency) are", op,
			"scale money with a plain Number (e.g. `q mul 2`), not with another Qion")
	}
}

// pathonOp is Pathon's within-kind arithmetic: add joins (the right
// operand's segments appended; it must be relative), sub strips a
// matching trailing run of segments; div / mod / mul / pow are defined
// errors.
func pathonOp(r *core.Registry, op string, left, right core.Value) (core.Value, error) {
	li, lerr := core.AsPathon(left)
	ri, rerr := core.AsPathon(right)
	if lerr != nil || rerr != nil { //covergate:allow micronBinaryOp routes here only for Pathon-conforming operands, so both projections succeed
		return core.Value{}, opCrossTypeError(r, op, left, right)
	}
	switch op {
	case "add":
		if ri.Abs {
			return core.Value{}, r.BoruErrorHint("type_error",
				"add: cannot join an absolute path onto another — the right operand must be relative", "add",
				"drop the leading separator from the right operand")
		}
		parts := append(append([]string{}, li.Parts...), ri.Parts...)
		return core.NewPathonVol(li.Volume, parts, li.Abs), nil
	case "sub":
		if ri.Abs {
			return core.Value{}, r.BoruErrorHint("type_error",
				"sub: the right operand of a Pathon subtraction must be relative", "sub",
				"drop the leading separator from the right operand")
		}
		parts := stripSegSuffix(li.Parts, ri.Parts)
		return core.NewPathonVol(li.Volume, parts, li.Abs), nil
	default:
		return core.Value{}, r.BoruErrorHint("type_error",
			op+": is not defined between two Pathon values — only add (join) and sub (strip trailing segments) are", op,
			"")
	}
}

// stripSegSuffix returns a with a matching trailing run of segments b
// removed; a unchanged when b is empty or is not a suffix of a.
func stripSegSuffix(a, b []string) []string {
	if len(b) == 0 || len(b) > len(a) {
		return append([]string{}, a...)
	}
	off := len(a) - len(b)
	for i := range b {
		if a[off+i] != b[i] {
			return append([]string{}, a...)
		}
	}
	return append([]string{}, a[:off]...)
}

// ---- nested Map / List recursion (Micron fields only) ----

// mapFieldwiseOp applies op key by key over two maps: a shared key
// recurses, a key on one side only passes through.
func (w *valueWalk) mapFieldwiseOp(r *core.Registry, op string, left, right core.Value) (core.Value, error) {
	lm, lerr := core.RequireConcreteMap(left, op)
	rm, rerr := core.RequireConcreteMap(right, op)
	if lerr != nil || rerr != nil {
		return core.Value{}, opCrossTypeError(r, op, left, right)
	}
	result := core.NewOrderedMap()
	for _, k := range lm.Keys() {
		lv, _ := lm.Get(k)
		if rv, ok := rm.Get(k); ok {
			ov, oerr := w.scalarOpIn(r, op, lv, rv)
			if oerr != nil {
				return core.Value{}, oerr
			}
			result.Set(k, ov)
		} else {
			result.Set(k, lv)
		}
	}
	for _, k := range rm.Keys() {
		if _, ok := lm.Get(k); !ok {
			rv, _ := rm.Get(k)
			result.Set(k, rv)
		}
	}
	return core.NewMap(result), nil
}

// listElementwiseOp applies op position by position over two lists; the
// longer list's tail passes through unchanged.
func (w *valueWalk) listElementwiseOp(r *core.Registry, op string, left, right core.Value) (core.Value, error) {
	ll, lerr := core.RequireConcreteList(left, op)
	rl, rerr := core.RequireConcreteList(right, op)
	if lerr != nil || rerr != nil {
		return core.Value{}, opCrossTypeError(r, op, left, right)
	}
	n := ll.Len()
	if rl.Len() < n {
		n = rl.Len()
	}
	out := make([]core.Value, 0, ll.Len())
	for i := 0; i < n; i++ {
		ov, oerr := w.scalarOpIn(r, op, ll.Get(i), rl.Get(i))
		if oerr != nil {
			return core.Value{}, oerr
		}
		out = append(out, ov)
	}
	for i := n; i < ll.Len(); i++ {
		out = append(out, ll.Get(i))
	}
	for i := n; i < rl.Len(); i++ {
		out = append(out, rl.Get(i))
	}
	return core.NewList(out), nil
}

// ---- signature handlers ----

// binaryValueOp builds a sig handler that computes the natural
// `args[1] OP args[0]` (infix-form reading) from a Value-level op fn.
func binaryValueOp(fn func(r *core.Registry, left, right core.Value) (core.Value, error)) core.Handler {
	return func(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
		v, err := fn(r, args[1], args[0])
		if err != nil {
			return nil, err
		}
		return []core.Value{v}, nil
	}
}

func stringOpHandler(op string) core.Handler {
	return binaryValueOp(func(r *core.Registry, left, right core.Value) (core.Value, error) {
		a, aerr := left.AsConcreteString()
		b, berr := right.AsConcreteString()
		if aerr != nil || berr != nil {
			return core.Value{}, opCrossTypeError(r, op, left, right)
		}
		return seqOp(r, op, a, b, core.NewString)
	})
}

func atomOpHandler(op string) core.Handler {
	return binaryValueOp(func(r *core.Registry, left, right core.Value) (core.Value, error) {
		a, aerr := core.AsAtom(left)
		b, berr := core.AsAtom(right)
		if aerr != nil || berr != nil {
			return core.Value{}, opCrossTypeError(r, op, left, right)
		}
		return seqOp(r, op, a, b, core.NewAtom)
	})
}

func bytesOpHandler(op string) core.Handler {
	return binaryValueOp(func(r *core.Registry, left, right core.Value) (core.Value, error) {
		a, aok := AsBytes(left)
		b, bok := AsBytes(right)
		if !aok || !bok {
			return core.Value{}, opCrossTypeError(r, op, left, right)
		}
		return bytesSeqOp(r, op, a, b)
	})
}

func micronOpHandler(op string) core.Handler {
	return binaryValueOp(func(r *core.Registry, left, right core.Value) (core.Value, error) {
		return micronBinaryOp(r, op, left, right)
	})
}

// seqReturnType is the result type of an occurrence-package signature:
// div yields an Integer count, every other op yields the operand type.
func seqReturnType(op string, elem *core.Type) *core.Type {
	if op == "div" {
		return core.TInteger
	}
	return elem
}

// mirrorOpError emits err as a check-mode guaranteed-error diagnostic
// with the byte-identical runtime code and detail (the
// CheckAddUniqueDiagnostic discipline).
func mirrorOpError(r *core.Registry, op string, err error, pos core.SrcPos) {
	code, detail := "type_error", err.Error()
	var ae *core.BoruError
	if errors.As(err, &ae) {
		code, detail = ae.Code, ae.Detail
	}
	core.CheckAddUniqueDiagnostic(r, code, detail, op, pos)
}

// seqOpReturns is the check-mode ReturnsFn for the occurrence-package
// signatures. Two CONCRETE operands make the whole call statically
// decidable — the handlers are pure, so the real one runs at analysis
// time (the CheckMicronConstruction precedent) and a guaranteed error
// (an empty-string divisor) is flagged with the byte-identical runtime
// detail. The residual is the declared result type either way.
func seqOpReturns(op string, elem *core.Type, h core.Handler) core.ReturnsFunc {
	return func(args []core.Value, r *core.Registry) []core.Value {
		if atUncaughtTopLevel(r) && len(args) == 2 && core.IsConcrete(&args[0]) && core.IsConcrete(&args[1]) {
			if _, err := h(args, nil, nil, r); err != nil {
				mirrorOpError(r, op, err, args[0].Pos())
			}
		}
		return []core.Value{core.NewCarrier(seqReturnType(op, elem))}
	}
}

// micronOpReturns narrows a Micron op to the operand kind when both
// operands are statically the same kind (else the family root), and
// mirrors the guaranteed errors of a call whose operands are BOTH
// CONCRETE by running the real (pure) handler — full validation,
// byte-identical detail.
//
// Carrier operands are deliberately NOT mirrored, even for shapes that
// look statically decidable (a cross-kind pair, a same-kind Qion/Pathon
// mul): a CoreDefault is an unlocked overload, so a carrier's runtime
// value can arrive tagged with a strict SUBTYPE the static type admits
// (a fn declared to return the base kind reparenting to a newtype — the
// refinement escape), and a more-specific user overload over those tags
// pre-empts the default at run time. Only concrete operands' tags are
// final (PR #292 review — the same reasoning as booleanArithReturns and
// the compile-side coreDefaultCarrier poly routing). Value-dependent
// failures (currency mismatch, validator compile failures, an absolute
// right-hand path) stay with the runtime handler either way.
func micronOpReturns(op string) core.ReturnsFunc {
	return func(args []core.Value, r *core.Registry) []core.Value {
		if len(args) != 2 || args[0].Parent() == nil || args[1].Parent() == nil {
			return []core.Value{core.NewCarrier(core.TMicron)}
		}
		if atUncaughtTopLevel(r) && core.IsConcrete(&args[0]) && core.IsConcrete(&args[1]) {
			if _, err := micronBinaryOp(r, op, args[1], args[0]); err != nil {
				mirrorOpError(r, op, err, args[0].Pos())
			}
		}
		if args[0].Parent().Equal(args[1].Parent()) {
			return []core.Value{core.NewCarrier(args[0].Parent())}
		}
		return []core.Value{core.NewCarrier(core.TMicron)}
	}
}

// scalarOpsNatives are the within-type signatures for the scalar leaves,
// installed as CoreDefault overloads (finishScalarOpDefaults). String add
// and Bytes add already concatenate (the existing [String Scalar] /
// [Bytes Bytes] sigs), so add is omitted for those; every other (op, type)
// pair is defined here. CoreDefault (not a locked native sig) so a user's
// refine-type extension — e.g. a module extending `add` for a `refine
// Boolean` — wins by specificity instead of being pre-empted by the base
// [Boolean Boolean] sig (the locked-first ordering theorem).
var scalarOpsNatives = func() []core.NativeFunc {
	var out []core.NativeFunc
	add := func(name string, args []*core.Type, h core.Handler, rf core.ReturnsFunc) {
		out = append(out, core.NativeFunc{Name: name, Signatures: []core.Signature{
			{Args: args, Impl: core.Go(h), ReturnsFn: rf, BarrierPos: -1},
		}})
	}
	for _, op := range arithOps {
		op := op
		// String: sub/mul/div/mod/pow (add is concat via [String Scalar]).
		if op != "add" {
			h := stringOpHandler(op)
			add(op, []*core.Type{core.TString, core.TString}, h, seqOpReturns(op, core.TString, h))
		}
		// Atom: all six.
		ah := atomOpHandler(op)
		add(op, []*core.Type{core.TAtom, core.TAtom}, ah, seqOpReturns(op, core.TAtom, ah))
		// Boolean: defined error, all six.
		add(op, []*core.Type{core.TBoolean, core.TBoolean}, booleanArithHandler(op), booleanArithReturns(op))
		// Bytes: sub/mul/div/mod/pow (add is concat, the bytes set's:
		// bytesNatives).
		if op != "add" {
			bh := bytesOpHandler(op)
			add(op, []*core.Type{TBytes, TBytes}, bh, seqOpReturns(op, TBytes, bh))
		}
	}
	return out
}()

// finishScalarOpDefaults is the finishing step that installs the scalar
// defaults: every within-type scalar overload (String / Atom / Boolean /
// Bytes) plus the [Micron Micron] field-wise default as CoreDefault
// overloads on the arithmetic words. They must dispatch AFTER any
// more-specific overload — so a user's own `def add fn [[a:Kindon
// b:Kindon] …]` (or a module extending `add` for a refine type) wins —
// which rules out locked native sigs (locked sigs pre-empt every unlocked
// override — the locked-first ordering theorem). CoreDefault gives exactly
// that: unlocked overloads that still live on the native definition (so
// `undef add` declines) and are skipped by the export transplant (so they
// never ride a module's word extension into an importer, where their
// kernel-only tuple, anchored on nothing the module owns, would fail the
// transplant's requireOwnedAnchor admission).
//
// The step runs when the registry is marked ready, after every set, so the
// arithmetic words have their own overloads by then whatever order the sets
// came in. It gives a word its defaults the first time it finds the word
// registered, in one registration (a word appears in scalarOpsNatives once
// for each type family), and marks the word in done, its record on the
// registry, so a run after a later set does only what that set made
// possible.
func finishScalarOpDefaults(r *core.Registry, done map[string]bool) error {
	var words []string
	batch := map[string][]core.Signature{}
	take := func(word string, sigs ...core.Signature) {
		if b, open := batch[word]; open {
			batch[word] = append(b, sigs...)
			return
		}
		if done[word] || !r.IsBuiltinWord(word) {
			return
		}
		done[word] = true
		words = append(words, word)
		batch[word] = append([]core.Signature(nil), sigs...)
	}
	for _, nf := range scalarOpsNatives {
		take(nf.Name, nf.Signatures...)
	}
	for _, op := range arithOps {
		take(op, core.Signature{
			Args: []*core.Type{core.TMicron, core.TMicron}, Impl: core.Go(micronOpHandler(op)), ReturnsFn: micronOpReturns(op), BarrierPos: -1,
		})
	}
	for _, word := range words {
		r.RegisterCoreDefault(word, batch[word]...)
	}
	return nil
}
