package core

import "strings"

// UnifyError describes a unification failure. Threaded through the
// recursive unify helpers so a failure inside a deeply-nested field
// reports the path back to the root rather than just "~unify-fail".
//
// Path uses readable, dotted segments:
//
//	field:addr.field:zip      — record/options field
//	[3]                       — list element by index
//	key:foo                   — map value by key
//	disjunct                  — disjunct fold (no alternative matched)
//
// A path keeps its outermost maxUnifyPath segments and ends in `…` past
// them (withPath).
//
// The two values that failed to unify at the leaf are kept in A and B
// for diagnostic callers; the kernel itself uses only Reason and Path.
//
// Err is the error a rule raised on the way, which the failure wraps
// (Unwrap): a membership test's body that failed, or the refusal of a
// pair nested past MaxValueDepth. A unification that meets a refusal is
// refused whole, so IsValueTooDeep(err) tells the caller the pair was
// too deep to decide, not that it does not unify — and a Unifier from
// outside the kernel that fails because something it ran was refused
// says so by returning that refusal as Err.
type UnifyError struct {
	Reason string
	Path   []string
	A, B   Value
	Err    error
}

// Unwrap is the error the failure wraps, or nil.
func (e *UnifyError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// refused reports whether the failure is a refusal at the depth bound.
func (e *UnifyError) refused() bool {
	return e != nil && IsValueTooDeep(e.Err)
}

// unifyRefused is the refusal of a pair nested past MaxValueDepth, as the
// unifier's error. a and b are the pair refused: the step's, or, where the
// chain stopped (unifyChain.answer), the pair the unification started on.
func unifyRefused(a, b Value) *UnifyError {
	return &UnifyError{Reason: valueTooDeepDetail, A: a, B: b, Err: ValueTooDeep("")}
}

// Error renders the failure as `path: reason` (or just `reason` when
// the failure is at the root).
func (e *UnifyError) Error() string {
	if e == nil {
		return ""
	}
	if len(e.Path) == 0 {
		return e.Reason
	}
	return strings.Join(e.Path, ".") + ": " + e.Reason
}

// maxUnifyPath is the most segments a failure's path keeps: the outermost,
// from the root, and then an elision for the rest. A failure met deep in a
// pair unwinds through every level it is under — up to MaxValueDepth of
// them — and a path grown a segment at a time copies itself at each, so a
// path kept whole would cost the square of the depth, and read as a page of
// `[0].[0].…`.
const maxUnifyPath = 64

// unifyPathElided stands for the segments of a path past maxUnifyPath.
const unifyPathElided = "…"

// withPath prepends seg to the error's path, returning a fresh error
// so the original (which may be referenced elsewhere) is left intact.
// Nil-safe: returns nil unchanged so callers can write
// `return Value{}, err.withPath("key:" + k)` without a guard.
//
// A refusal is returned as it is: it is the refusal of the whole pair, not
// a failure at a path (unifyChain.answer).
func (e *UnifyError) withPath(seg string) *UnifyError {
	if e == nil || e.refused() {
		return e
	}
	kept := e.Path
	elided := len(kept)+1 > maxUnifyPath
	if elided {
		kept = kept[:maxUnifyPath-2]
	}
	path := make([]string, 0, len(kept)+2)
	path = append(path, seg)
	path = append(path, kept...)
	if elided {
		path = append(path, unifyPathElided)
	}
	return &UnifyError{
		Reason: e.Reason,
		Path:   path,
		A:      e.A,
		B:      e.B,
		Err:    e.Err,
	}
}

// unifyFail constructs a leaf-level error.
func unifyFail(reason string, a, b Value) *UnifyError {
	return &UnifyError{Reason: reason, A: a, B: b}
}
