package modules

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	"github.com/itchyny/gojq"
)

// jqRun runs a jq filter over [0] on a registry whose boru:minilang is
// mods' (All()'s when none is named), answering the canonical render of
// its output list, or the error.
func jqRun(t *testing.T, filter string, mods ...MiniLangHost) (string, error) {
	t.Helper()
	if len(mods) == 0 {
		return runMini(t, `[0] mini jq '`+filter+`'`)
	}
	return runMini(t, `[0] mini jq '`+filter+`'`, MiniLangWith(mods[0]))
}

// jqCode is the code an error the kind answers carries: what a run's
// error is when it is a BoruError, or "" when it is none.
func jqCode(err error) string {
	var be *core.BoruError
	if errors.As(err, &be) {
		return be.Code
	}
	return ""
}

// jqInitSource parses: miniBuild's guard on its parse error rests on it.
func TestJqInitSourceParses(t *testing.T) {
	if _, err := gojq.Parse(jqInitSource); err != nil {
		t.Fatal(err)
	}
}

// A host that gives jq nothing has each function that reads the machine
// refused: the filter raises an error the kind answers as
// capability_not_installed, naming what the function reads and the
// JqHost field that answers it.
func TestJqWithheldWithoutAHost(t *testing.T) {
	for _, c := range []struct{ filter, name, reads, field string }{
		{`now`, "now", "clock", "Now"},
		{`0 | localtime`, "localtime", "time zone", "Localtime"},
		{`0 | strflocaltime("%H")`, "strflocaltime", "time zone", "Strflocaltime"},
		{`"10:00 UTC" | strptime("%H:%M %Z")`, "strptime", "time zone", "Strptime"},
		{`"Thu Mar  5 23:51:47 UTC 2015" | strptime("%+")`, "strptime", "time zone", "Strptime"},
	} {
		_, err := jqRun(t, c.filter)
		var be *core.BoruError
		if !errors.As(err, &be) || be.Code != "capability_not_installed" ||
			be.Detail != "jq: "+c.name+": this host gives boru:minilang no "+c.reads ||
			!strings.Contains(be.Hint, "MiniLangHost.Jq."+c.field) {
			t.Errorf("%s: %v, want capability_not_installed: %s reads the %s", c.filter, err, c.name, c.reads)
		}
	}
}

// A host's JqHost answers them: what its function answers is the
// filter's value, and an error it answers is one the filter raises —
// mini_eval_error, unless the filter catches it.
func TestJqHostAnswers(t *testing.T) {
	host := MiniLangHost{Jq: JqHost{
		Now:           func() any { return 1.5 },
		Localtime:     func(input any) any { return []any{"local", input} },
		Strflocaltime: func(input, format any) any { return []any{"strf", input, format} },
		Strptime:      func(input, format any) any { return []any{"strp", input, format} },
	}}
	for _, c := range []struct{ filter, want string }{
		{`now`, "[1.5]"},
		{`7 | localtime`, "[['local' 7]]"},
		{`7 | strflocaltime("%H")`, "[['strf' 7 '%H']]"},
		{`"x" | strptime("%Z")`, "[['strp' 'x' '%Z']]"},
		{`"x" | strptime("%+")`, "[['strp' 'x' '%+']]"},
		// A format that names no zone is gojq's own, whatever the host gives.
		{`"10:00" | strptime("%H:%M") | .[3]`, "[10]"},
	} {
		if got, err := jqRun(t, c.filter, host); err != nil || got != c.want {
			t.Errorf("%s = %s (%v), want %s", c.filter, got, err, c.want)
		}
	}
	failing := MiniLangHost{Jq: JqHost{Now: func() any { return errors.New("the clock stopped") }}}
	if _, err := jqRun(t, `now`, failing); jqCode(err) != "mini_eval_error" ||
		!strings.Contains(err.Error(), "jq: the clock stopped") {
		t.Errorf("now that the host refuses: %v, want mini_eval_error with its reason", err)
	}
	if got, err := jqRun(t, `try now catch .`, failing); err != nil || got != "['the clock stopped']" {
		t.Errorf("a host's refusal caught = %s (%v), want its message", got, err)
	}
}

// A filter can call any function the init module or the build defines
// by its name, not only through the shadows. So each one, called with
// what would read the machine, is refused on a host that gives nothing,
// but for _boru_strptime_reads_zone, which answers from its arguments
// alone. On a host that gives a Strptime, the strptime the shadow calls
// answers the host's for a format that names the zone, and gojq's own
// for one that does not.
func TestJqNoNameReadsTheMachine(t *testing.T) {
	initModule, err := gojq.Parse(jqInitSource)
	if err != nil {
		t.Fatal(err)
	}
	type fn struct {
		name  string
		arity int
	}
	var fns []fn
	for _, d := range initModule.FuncDefs {
		fns = append(fns, fn{d.Name, len(d.Args)})
	}
	given := newJqCompiler(JqHost{}, initModule).functions()
	for _, f := range given {
		fns = append(fns, fn{f.name, f.arity})
	}
	if len(initModule.FuncDefs) == 0 || len(given) == 0 {
		t.Fatalf("the init module defines %d functions and the build gives %d: nothing to call", len(initModule.FuncDefs), len(given))
	}
	for _, f := range fns {
		filter := `"10:00 UTC" | ` + f.name
		if f.arity == 1 {
			filter += `("%H:%M %Z")`
		}
		got, err := jqRun(t, filter)
		if f.name == "_boru_strptime_reads_zone" {
			if err != nil || got != "[true]" {
				t.Errorf("%s = %s (%v), want [true]", filter, got, err)
			}
		} else if jqCode(err) != "capability_not_installed" {
			t.Errorf("%s = %s (%v), want capability_not_installed", filter, got, err)
		}
	}
	host := MiniLangHost{Jq: JqHost{Strptime: func(input, format any) any { return []any{"strp", input, format} }}}
	for _, c := range []struct{ filter, want string }{
		{`"x" | _boru_strptime_checked("%Z")`, "[['strp' 'x' '%Z']]"},
		{`"10:00" | _boru_strptime_checked("%H:%M") | .[3]`, "[10]"},
	} {
		if got, err := jqRun(t, c.filter, host); err != nil || got != c.want {
			t.Errorf("%s = %s (%v), want %s", c.filter, got, err, c.want)
		}
	}
}

// strptime with a format that names no time zone is gojq's own, so a
// host that gives jq nothing still parses with it; `%%Z` is a literal
// "%Z", no zone. The other time functions are pure, and answer as gojq's.
// gojq's refusal of a strptime it cannot apply is its own.
func TestJqZoneFreeTimeIsPure(t *testing.T) {
	for _, c := range []struct{ filter, want string }{
		{`"2015-03-05T23:51:47Z" | strptime("%Y-%m-%dT%H:%M:%SZ") | mktime`, "[1425599507]"},
		{`"10:00 %Z" | strptime("%H:%M %%Z")`, "[[1900 0 1 10 0 0 1 0]]"},
		{`"2015-03-05T23:51:47Z" | fromdate`, "[1425599507]"},
		{`0 | todate`, "['1970-01-01T00:00:00Z']"},
		{`0 | gmtime | mktime`, "[0]"},
		{`0 | strftime("%Y")`, "['1970']"},
	} {
		if got, err := jqRun(t, c.filter); err != nil || got != c.want {
			t.Errorf("%s = %s (%v), want %s", c.filter, got, err, c.want)
		}
	}
	for _, filter := range []string{`1 | strptime("%Z")`, `"x" | strptime(1)`} {
		if _, err := jqRun(t, filter); jqCode(err) != "mini_eval_error" ||
			!strings.Contains(err.Error(), "cannot be applied to") {
			t.Errorf("%s: %v, want gojq's own refusal (mini_eval_error)", filter, err)
		}
	}
}

// A filter's own definition of a function that reads the machine is its
// own, as in any jq: the build's shadow is not consulted. A withheld
// function's error is one a filter catches as it catches any; gojq's `//`
// passes an error on, so a default for a withheld function is written
// over a try.
func TestJqFilterOwnsItsDefinitionsAndCatches(t *testing.T) {
	for _, c := range []struct{ filter, want string }{
		{`def now: 5; now`, "[5]"},
		{`def localtime: "mine"; 0 | localtime`, "['mine']"},
		{`try now catch .`, "['now: this host gives boru:minilang no clock']"},
		{`(try now) // 1`, "[1]"},
	} {
		if got, err := jqRun(t, c.filter); err != nil || got != c.want {
			t.Errorf("%s = %s (%v), want %s", c.filter, got, err, c.want)
		}
	}
	if _, err := jqRun(t, `now // 1`); jqCode(err) != "capability_not_installed" {
		t.Errorf("now // 1: %v, want the withheld clock's error passed on", err)
	}
}

// A filter reaches no module: import, include, a JSON import and
// modulemeta are refused as gojq refuses them when it has no module
// loader, never reaching the build's init module, and never a panic.
func TestJqModulesRefused(t *testing.T) {
	for _, filter := range []string{
		`import "a" as a; .`,
		`include "a"; .`,
		`import "a" as $a; .`,
		`"a" | modulemeta`,
	} {
		_, err := jqRun(t, filter)
		var be *core.BoruError
		if !errors.As(err, &be) || be.Code != "mini_eval_error" || be.Detail != `jq: cannot load module: "a"` {
			t.Errorf("%s: %v, want the refusal of module a", filter, err)
		}
	}
}

// The build's own functions stay out of a filter's builtins, which are
// gojq's: as many as a filter compiled with no options lists. env and
// $ENV are empty, and input is refused.
func TestJqBuiltinsAndEnvironment(t *testing.T) {
	q, err := gojq.Parse(`builtins | length`)
	if err != nil {
		t.Fatal(err)
	}
	code, err := gojq.Compile(q)
	if err != nil {
		t.Fatal(err)
	}
	n, _ := code.Run(nil).Next()
	for _, c := range []struct{ filter, want string }{
		{`[builtins[] | select(startswith("_boru"))] | length`, "[0]"},
		{`builtins | length`, fmt.Sprintf("[%v]", n)},
		{`$ENV | length`, "[0]"},
		{`env | length`, "[0]"},
	} {
		if got, err := jqRun(t, c.filter); err != nil || got != c.want {
			t.Errorf("%s = %s (%v), want %s", c.filter, got, err, c.want)
		}
	}
	if _, err := jqRun(t, `input`); jqCode(err) != "mini_eval_error" || !strings.Contains(err.Error(), "is not allowed") {
		t.Errorf("input: %v, want gojq's refusal", err)
	}
}

// strptimeReadsZone reads a format as timefmt does, a byte at a time, the
// directive the byte after a `%`: %Z and %+ name the zone, and %% is a
// literal %.
func TestStrptimeReadsZone(t *testing.T) {
	for format, want := range map[string]bool{
		"%Z":                 true,
		"%+":                 true,
		"%H:%M %Z":           true,
		"%%%Z":               true,
		"%%Z":                false,
		"%z":                 false,
		"%c":                 false,
		"%Y-%m-%dT%H:%M:%SZ": false,
		"Z":                  false,
		"%":                  false,
		"":                   false,
	} {
		if got := strptimeReadsZone(format); got != want {
			t.Errorf("strptimeReadsZone(%q) = %v, want %v", format, got, want)
		}
	}
}

// A build's jq compiler is safe for the runs of one import to share: the
// options it compiles with hold nothing a compile changes, so filters
// compile and run on it at once.
func TestJqCompilerShared(t *testing.T) {
	ml := testMiniLang(t, MiniLangHost{Jq: JqHost{Now: func() any { return 2 }}})
	query, err := gojq.Parse(`now + .`)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 8)
	for i := 0; i < 8; i++ {
		go func() {
			v, _ := ml.jq.run(context.Background(), query, i).Next()
			if v != 2+i {
				done <- fmt.Errorf("now + %d = %v, want %d", i, v, 2+i)
				return
			}
			done <- nil
		}()
	}
	for i := 0; i < 8; i++ {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
}

// The docs of micron, m and jq say what the host withholds, and only
// that.
func TestDocsNameWhatTheHostWithholds(t *testing.T) {
	answer := func(any) any { return nil }
	answer2 := func(any, any) any { return nil }
	full := miniDocs(MiniLangHost{Micron: mcovMicron, Jq: JqHost{
		Now: func() any { return nil }, Localtime: answer, Strflocaltime: answer2, Strptime: answer2,
	}})
	bare := miniDocs(MiniLangHost{})
	for _, key := range []string{"lang_micron", "lang_m"} {
		if !strings.HasSuffix(bare[key], " This host gives no Micron reader: the kind is refused (capability_not_installed).") ||
			strings.Contains(full[key], "Micron reader") {
			t.Errorf("%s: bare %q, full %q", key, bare[key], full[key])
		}
	}
	if !strings.Contains(bare["lang_jq"], "This host withholds jq's now, localtime, strflocaltime, "+
		"strptime with a format that names a time zone (%Z or %+): a filter that calls one raises an error") ||
		strings.Contains(full["lang_jq"], "withholds") {
		t.Errorf("lang_jq: bare %q, full %q", bare["lang_jq"], full["lang_jq"])
	}
	partial := miniDocs(MiniLangHost{Jq: JqHost{Now: func() any { return nil }, Strptime: answer2}})
	if !strings.Contains(partial["lang_jq"], "This host withholds jq's localtime, strflocaltime: ") {
		t.Errorf("lang_jq with a clock and a strptime: %q", partial["lang_jq"])
	}
	for key, doc := range full {
		if bare[key] != doc && key != "lang_micron" && key != "lang_m" && key != "lang_jq" {
			t.Errorf("%s differs by host", key)
		}
	}
}
