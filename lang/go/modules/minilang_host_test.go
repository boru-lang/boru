package modules

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	"github.com/itchyny/gojq"
)

// gojqAnswer is what gojq's own builtin answers: src run over input with
// args bound to $f.
func gojqAnswer(t *testing.T, src string, input any, args ...any) any {
	t.Helper()
	q, err := gojq.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	var vars []string
	if len(args) > 0 {
		vars = []string{"$f"}
	}
	code, err := gojq.Compile(q, gojq.WithVariables(vars))
	if err != nil {
		t.Fatal(err)
	}
	v, _ := code.Run(input, args...).Next()
	return v
}

// The whole language gives boru:minilang's jq what gojq's own builtins
// answer, on this machine's clock and time zone: localtime, strflocaltime
// and strptime answer as gojq's do, an error among them, and now answers
// the clock's time.
func TestMiniLangHostAnswersAsGojq(t *testing.T) {
	jq := miniLangHost().Jq
	before := float64(time.Now().UnixNano()) / 1e9
	now, ok := jq.Now().(float64)
	after := float64(time.Now().UnixNano()) / 1e9
	if !ok || now < before-1e-3 || now > after+1e-3 {
		t.Errorf("Now() = %v, want the clock's time, between %v and %v", now, before, after)
	}
	for _, c := range []struct {
		name      string
		got, want any
	}{
		{"localtime", jq.Localtime(float64(86400 * 365)), gojqAnswer(t, "localtime", float64(86400*365))},
		{"strflocaltime", jq.Strflocaltime(float64(0), "%Y-%m-%d %H:%M %Z"),
			gojqAnswer(t, "strflocaltime($f)", float64(0), "%Y-%m-%d %H:%M %Z")},
		{"strptime", jq.Strptime("10:00 UTC", "%H:%M %Z"), gojqAnswer(t, "strptime($f)", "10:00 UTC", "%H:%M %Z")},
		{"strptime's refusal", jq.Strptime(float64(1), "%Z"), gojqAnswer(t, "strptime($f)", float64(1), "%Z")},
	} {
		if got, want := c.got, c.want; !reflect.DeepEqual(got, want) {
			gotErr, isErr := got.(error)
			wantErr, wantIsErr := want.(error)
			if !isErr || !wantIsErr || gotErr.Error() != wantErr.Error() {
				t.Errorf("%s = %#v, want gojq's %#v", c.name, got, want)
			}
		}
	}
	if _, isErr := jq.Strptime(float64(1), "%Z").(error); !isErr {
		t.Error("strptime of a number answers no error")
	}
}

// jqBuiltinCode answers gojq's error for a source gojq cannot parse, or
// parses but cannot compile, and jqBuiltin answers that error as its
// value, which the filter that called it raises. A source gojq takes
// compiles once: every call answers the same code.
func TestJqBuiltinCodeAnswersGojqsError(t *testing.T) {
	var pe *gojq.ParseError
	if _, err := jqBuiltinCode("strptime(")(); !errors.As(err, &pe) {
		t.Errorf("a source gojq cannot parse: %v, want gojq's parse error", err)
	}
	const notDefined = "function not defined: nosuchfn/0"
	unknown := jqBuiltinCode("nosuchfn")
	if c, err := unknown(); c != nil || err == nil || err.Error() != notDefined {
		t.Errorf("a source gojq cannot compile: %v, %v; want no code and gojq's compile error", c, err)
	}
	v := jqBuiltin(unknown, nil)
	if err, isErr := v.(error); !isErr || err.Error() != notDefined {
		t.Errorf("jqBuiltin over a code gojq could not compile = %#v, want its error", v)
	}
	now := jqBuiltinCode("now")
	a, errA := now()
	b, errB := now()
	if errA != nil || errB != nil || a == nil || a != b {
		t.Errorf("now compiled: %p %v, then %p %v; want one code and no error", a, errA, b, errB)
	}
}

// Through the whole language, a jq filter reads the clock and the time
// zone: the language gives boru:minilang its host's.
func TestMiniLangHostJq(t *testing.T) {
	for src, want := range map[string]string{
		`[0] mini jq 'now | type'`:                                          "['number']",
		`[0] mini jq '0 | localtime | length'`:                              "[8]",
		`[0] mini jq '0 | strflocaltime("%Y") | length'`:                    "[4]",
		`[0] mini jq '"10:00 UTC" | strptime("%H:%M %Z") | .[3]'`:           "[10]",
		`[0] mini jq '"10:00 UTC" | strptime("%H:%M %Z") | length'`:         "[8]",
		`[0] mini jq '[builtins[] | select(startswith("_boru"))] | length'`: "[0]",
	} {
		out := mcovRun(t, mcovReg(t), `import "boru:minilang"  `+src)
		if got := core.Canon(out); got != want {
			t.Errorf("%s = %s, want %s", src, got, want)
		}
	}
}

// The whole language reads a Micron literal with the builtin Micron
// leaves' grammar: an email is an Emailon, a path a Pathon, and a source
// the grammar refuses is a mini_parse_error. A user Micron TYPE still
// works through make, and +m never claims its spans (the Pathon
// catch-all): only the literal sugar is builtin-only.
func TestMiniLangHostMicron(t *testing.T) {
	r := mcovReg(t)
	for _, c := range []struct{ src, want string }{
		{`import "boru:minilang"  mini m 'alice@example.com' typeof`, "Emailon"},
		{`mini micron 'a/b' typeof`, "Pathon"},
		{`def Ticketon refine Micron {id:String}  (make Ticketon {id:'T-1'}) typeof`, "Ticketon"},
		{`mini m 'T-123' typeof`, "Pathon"},
	} {
		if got := mcovRun(t, r, c.src)[0].String(); got != c.want {
			t.Errorf("%s = %s, want %s", c.src, got, c.want)
		}
	}
	err := mcovErr(t, mcovReg(t), `import "boru:minilang"  mini m 'a b'`)
	var be *core.BoruError
	if !errors.As(err, &be) || be.Code != "mini_parse_error" || !strings.HasPrefix(be.Detail, "micron: ") {
		t.Errorf("a source the grammar refuses: %v, want mini_parse_error", err)
	}
}
