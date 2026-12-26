package host

import (
	"errors"
	"fmt"
	"io"
	"strings"

	core "github.com/boru-lang/boru/core/go"
)

// owner is the layer the package's error codes are registered under.
const owner = "host"

// The package's two codes of its own, registered when the package is
// linked (core/go/errorcodes.go): `host_error`, for what the host's side
// got wrong or reported without a code — a set that failed, a declaration
// that cannot be made, a handler's plain error or its panic, a stream
// that failed — and `json_error`, for text given as JSON that is not
// (FromJSON).
var _ = registerErrorCodes()

func registerErrorCodes() struct{} {
	core.RegisterErrorCodes(owner, "host_error", "json_error")
	return struct{}{}
}

// ErrRefused marks the error of a source the static check refused, which
// was therefore not run: errors.Is(err, host.ErrRefused) tells it from an
// error raised while running.
var ErrRefused = errors.New("refused by the static check")

// hostError is a `host_error` with the given detail, wrapping cause when
// there is one.
func hostError(detail string, cause error) *core.BoruError {
	return &core.BoruError{Code: "host_error", Detail: detail, Cause: cause}
}

// boruError is err as the one type every error of the package is: err
// itself when it is a boru error, and a `host_error` that wraps it
// otherwise.
func boruError(err error) *core.BoruError {
	if be, ok := err.(*core.BoruError); ok {
		return be
	}
	return hostError(err.Error(), err)
}

// setupError is the error of an engine that could not be put together:
// err itself when it is a boru error, a `host_error` that wraps it
// otherwise, and nil for nil.
func setupError(err error) error {
	if err == nil {
		return nil
	}
	return boruError(err)
}

// runError is the error of an evaluation of src: err itself when it is a
// boru error, and nil for nil. Any other error is one a word's Go code
// returned with no code, and becomes a boru error here. Where it wraps a
// boru error — `import module` wraps its body's error to say where it came
// from, a list word its callback's — that error is the one returned, with
// the wrapper's words kept (lift). Otherwise it is a `runtime_error` with
// err behind it. Either way an error with no position is placed at the
// position given, which is where the run had reached (reached), so that
// its report draws the source line as any boru error's does.
func runError(err error, at core.SrcPos, src string) error {
	if err == nil {
		return nil
	}
	if be, ok := err.(*core.BoruError); ok {
		return be
	}
	out := &core.BoruError{Code: "runtime_error", Detail: err.Error(), Cause: err}
	var inner *core.BoruError
	if errors.As(err, &inner) {
		out = lift(err, inner)
	}
	if out.Row == 0 && at.Row != 0 {
		out.Row, out.Col, out.Src, out.FullSource = at.Row, at.Col, at.Src, src
	}
	return out
}

// lift is the boru error inner as a host is to see it, when a word wrapped
// it in err, an error with no code: a copy that keeps inner's code, its
// position and its notes, with the wrapper's words in front of its detail
// and err as its cause, so that errors.As finds the code that says what
// went wrong. A wrapper whose text does not end with inner's own has no
// words the copy can carry in front, and the detail stays inner's.
func lift(err error, inner *core.BoruError) *core.BoruError {
	out := *inner
	if words, ok := strings.CutSuffix(err.Error(), inner.Error()); ok {
		out.Detail = words + inner.Detail
	}
	out.Cause = err
	return &out
}

// reached is the position of the word run had reached when it stopped. For
// a run a word's error ended, that is the word that failed or, when it
// failed inside a module's function, the call in the program that led
// there: the kernel places a boru error the same way, and leaves an error
// with no code unplaced. For a run that never started — its context was
// done before its first step, so it has no tape — and for one past its
// last word, it is no position.
func reached(run *core.Engine) core.SrcPos {
	if run.Tape == nil || run.Pointer < 0 || run.Pointer >= run.Tape.Len() {
		return core.SrcPos{}
	}
	return run.Tape.Ref(run.Pointer).Pos()
}

// refused is the error for a source whose static check found diags: nil
// when none of them is an error, and otherwise the first error, as a boru
// error at its place in src, marked ErrRefused.
func refused(diags []core.CheckDiagnostic, src string) error {
	var first *core.CheckDiagnostic
	n := 0
	for i := range diags {
		if diags[i].Severity != core.SeverityError {
			continue
		}
		if first == nil {
			first = &diags[i]
		}
		n++
	}
	if first == nil {
		return nil
	}
	note := "the static check refused the program; nothing was run"
	if n > 1 {
		note = fmt.Sprintf("the static check found %d errors, of which this is the first; nothing was run", n)
	}
	at := first.Src
	if at == "" {
		at = first.Word
	}
	return &core.BoruError{
		Code:        first.Code,
		Detail:      first.Detail,
		Row:         first.Row,
		Col:         first.Col,
		Src:         at,
		Notes:       append(append([]string{}, first.Notes...), note),
		Suggestions: first.Suggestions,
		FullSource:  src,
		Cause:       ErrRefused,
	}
}

// ExitCode is the process status for the error an evaluation returned:
// 0 for none, the status a program asked for when it asked to exit, and 1
// for any other error.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	if status, exit := core.ExitCode(err); exit {
		return status
	}
	return 1
}

// ErrorText is the text of err as a host prints it: the error's own
// report, with every character a terminal would act on escaped. It is
// empty for a nil error.
func ErrorText(err error) string {
	if err == nil {
		return ""
	}
	return core.DiagText(err.Error())
}

// Report ends an evaluation as a command-line program does: it writes
// err's report to w, on a line that starts "error:", and returns the
// process status (ExitCode). It writes nothing for a nil error, and
// nothing for a program's request to exit, which is not a failure.
//
//	os.Exit(host.Report(os.Stderr, err))
func Report(w io.Writer, err error) int {
	if _, exit := core.ExitCode(err); err != nil && !exit {
		fmt.Fprintln(w, "error:", ErrorText(err))
	}
	return ExitCode(err)
}
