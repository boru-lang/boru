package modules

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go/native"
	parser "github.com/boru-lang/boru/parser/go"
)

// The jq and bf kinds compute in one step of the run, so the run's own
// looks at its context never fall inside them. Each looks at the context
// itself — jq before every instruction gojq runs, bf every bfPollEvery of
// its steps — and a run whose context ends inside one ends `cancelled`.

// runMiniCancelled runs src, which imports boru:minilang, under a context
// cancelled 50 ms in, and fails unless the run ends `cancelled` within
// 500 ms of the cancel. A run that goes on 5 s past it fails the test
// without waiting for its end.
func runMiniCancelled(t *testing.T, src string) {
	t.Helper()
	reg, err := native.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	reg.ParseFunc = parser.Parse
	InstallResolver(reg)
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type result struct {
		err error
		at  time.Time
	}
	ended := make(chan result, 1)
	start := time.Now()
	go func() {
		_, err := native.NewTop(reg).RunContext(ctx, prog)
		ended <- result{err, time.Now()}
	}()
	time.Sleep(50 * time.Millisecond)
	cancelledAt := time.Now()
	cancel()
	select {
	case res := <-ended:
		if res.at.Sub(start) < 50*time.Millisecond {
			t.Fatalf("the run ended %v in, before its cancel: %v", res.at.Sub(start), res.err)
		}
		var be *core.BoruError
		if !errors.As(res.err, &be) || be.Code != "cancelled" {
			t.Fatalf("err = %v, want cancelled", res.err)
		}
		if !errors.Is(res.err, context.Canceled) {
			t.Fatalf("err = %v, want it to reach context.Canceled", res.err)
		}
		if after := res.at.Sub(cancelledAt); after > 500*time.Millisecond {
			t.Fatalf("the run ended %v after its cancel", after)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("the run went on 5 s past its cancel")
	}
}

// runMiniLive runs src, which imports boru:minilang, under a context that
// can end and does not, and answers the run's one value.
func runMiniLive(t *testing.T, src string) native.Value {
	t.Helper()
	reg, err := native.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	reg.ParseFunc = parser.Parse
	InstallResolver(reg)
	prog, err := parser.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out, err := native.NewTop(reg).RunContext(ctx, prog)
	if err != nil || len(out) != 1 {
		t.Fatalf("run = %v, %v; want one value", out, err)
	}
	return out[0]
}

// TestMiniJqAnswersUnderALiveContext: under a context that can end and
// does not, a filter answers, its whole output stream.
func TestMiniJqAnswersUnderALiveContext(t *testing.T) {
	got := runMiniLive(t, `import "boru:minilang"  {a:1} mini jq '.a, (reduce range(100000) as $i (0; .+1))' {}`)
	if got.String() != "[1 100000]" {
		t.Fatalf("jq = %s, want [1 100000]", got)
	}
}

// TestMiniBfAnswersUnderALiveContext: under a context that can end and
// does not, a program that takes 326,660 steps — four looks at the
// context — answers. It adds 255 to the third cell 255 times: 65,025, which
// is 1 modulo 256.
func TestMiniBfAnswersUnderALiveContext(t *testing.T) {
	got := runMiniLive(t, `import "boru:minilang"  mini bf '-[>-[>+<-]<-]>>.'`)
	if s, _ := got.AsConcreteString(); s != "\x01" {
		t.Fatalf("bf = %q, want \"\\x01\"", s)
	}
}

// TestMiniJqEndsWithTheRun: a jq filter that does not end of itself ends
// with the run's context. reduce over a range keeps no list, so the filter
// would run for hours in constant memory.
func TestMiniJqEndsWithTheRun(t *testing.T) {
	runMiniCancelled(t, `import "boru:minilang"  {a:1} mini jq 'reduce range(1e10) as $i (0; .+1)' {}`)
}

// TestMiniBfEndsWithTheRun: a brainfuck loop the program gave a budget of
// 10^15 steps ends with the run's context, not at its budget.
func TestMiniBfEndsWithTheRun(t *testing.T) {
	runMiniCancelled(t, `import "boru:minilang"  mini bf '+[]' {steps: 1000000000000000}`)
}

// TestMiniBfNoContext: the interpreter called with no context to look at
// (a nil channel) runs to its end or its budget, as before.
func TestMiniBfNoContext(t *testing.T) {
	out, bferr := runBrainfuck(nil, "++++++++[>++++++++<-]>+.", "", miniBfDefaultSteps)
	if bferr != nil || out != "A" {
		t.Fatalf("runBrainfuck = %q, %v; want \"A\", nil", out, bferr)
	}
	if _, bferr := runBrainfuck(nil, "+[]", "", 3*bfPollEvery); bferr == nil || bferr.cancelled || !strings.Contains(bferr.msg, "step budget") {
		t.Fatalf("runBrainfuck over budget = %v, want the step budget", bferr)
	}
}

// TestMiniBfClosedContext: a context already ended stops the loop at its
// first look, bfPollEvery steps in.
func TestMiniBfClosedContext(t *testing.T) {
	done := make(chan struct{})
	close(done)
	if _, bferr := runBrainfuck(done, "+[]", "", 3*bfPollEvery); bferr == nil || !bferr.cancelled {
		t.Fatalf("runBrainfuck under an ended context = %v, want cancelled", bferr)
	}
	// A program that ends before the first look answers.
	if out, bferr := runBrainfuck(done, "+.", "", miniBfDefaultSteps); bferr != nil || out != "\x01" {
		t.Fatalf("runBrainfuck = %q, %v; want \"\\x01\", nil", out, bferr)
	}
}

// TestMiniBfCancelledWithoutARun: the handler called with no run around it
// has no context that can end, and answers.
func TestMiniBfCancelledWithoutARun(t *testing.T) {
	r, err := native.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	out, err := miniBfHandler([]native.Value{
		native.NewString("+++."), native.NewMap(native.NewOrderedMap()),
	}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("bf = %v, %v", out, err)
	}
	if s, _ := out[0].AsConcreteString(); s != "\x03" {
		t.Fatalf("bf = %q, want \"\\x03\"", s)
	}
}

// TestGexRefusalNamesTheCode: a glob whose translation is past regexp's
// size limit (one class per `?`, 3.4 million of them) is refused with
// regexp's reason. The translated expression, which the error held whole
// (six times the size of the source), is not what the program wrote.
func TestGexRefusalNamesTheCode(t *testing.T) {
	r, err := native.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	_, herr := miniGexHandler([]native.Value{
		native.NewString(strings.Repeat("?", 3_400_000)),
		native.NewMap(native.NewOrderedMap()),
		native.NewString("subject"),
	}, nil, nil, r)
	var be *core.BoruError
	if !errors.As(herr, &be) || be.Code != "mini_parse_error" {
		t.Fatalf("gex = %v, want mini_parse_error", herr)
	}
	if len(be.Detail) > 256 || !strings.Contains(be.Detail, "expression too large") {
		t.Fatalf("gex's refusal holds %d bytes (%.200q…), want a short detail naming regexp's reason", len(be.Detail), be.Detail)
	}
}
