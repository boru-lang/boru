package modules

import (
	"context"
	"fmt"

	"github.com/itchyny/gojq"
)

// gojq's builtins are pure but for four, which read the machine: `now`
// reads the clock; `localtime` and `strflocaltime` the machine's time
// zone; and `strptime` reads that zone for a format that holds %Z, when
// it looks up the zone's name. A filter's env and $ENV are empty, and its
// input, inputs, import and include are refused, unless the compiler is
// given an environment, an input or a module loader that answers them:
// the compiler here is given none of those.
//
// The four are shadowed. The compiler's init module (jqInitSource) defines
// each over a function of this build's (jqCompiler), which answers with
// the host's JqHost, or raises a jqWithheld error when the host gives
// none. gojq looks a function up in the filter's own definitions, then in
// its init modules', then in its builtins: so a filter's own `def now: 5;`
// is its own, as it always was, while its `now` is the build's. gojq's
// builtins written in jq — fromdateiso8601's strptime, say — see only the
// builtins, never the shadows, and none of them reads the machine.
//
// A strptime whose format names no zone is gojq's own, so a host that
// gives no Strptime still parses `"2015-03-05T23:51:47Z" |
// strptime("%Y-%m-%dT%H:%M:%SZ")`. The shadow calls
// _boru_strptime_checked, which the init module defines before it, so
// the name inside it is still gojq's builtin. A filter can call any
// function the init module or the build defines by its name, so none
// reaches the machine unchecked: _boru_strptime_checked checks the
// format itself, and each of the build's functions answers with the
// host's or refuses (jqCompiler.functions).
const jqInitSource = `
def _boru_strptime_checked($f): if _boru_strptime_reads_zone($f) then _boru_strptime($f) else strptime($f) end;
def now: _boru_now;
def localtime: _boru_localtime;
def strflocaltime($f): _boru_strflocaltime($f);
def strptime($f): _boru_strptime_checked($f);
`

// jqCompiler compiles a build's jq filters: with the init module that
// shadows the functions that read the machine, the functions that answer
// them with the host's, and a module loader that refuses every module as
// gojq refuses one with no loader.
type jqCompiler struct {
	host    JqHost
	options []gojq.CompilerOption
}

// newJqCompiler returns the compiler of a build whose host gives jq what
// host does, over initModule, jqInitSource parsed.
func newJqCompiler(host JqHost, initModule *gojq.Query) *jqCompiler {
	c := &jqCompiler{host: host}
	c.options = []gojq.CompilerOption{gojq.WithModuleLoader(jqLoader{init: initModule})}
	for _, f := range c.functions() {
		c.options = append(c.options, gojq.WithFunction(f.name, f.arity, f.arity, f.fn))
	}
	return c
}

// jqFunction is a function the build gives its filters: its name, the
// number of arguments it takes, and what answers it.
type jqFunction struct {
	name  string
	arity int
	fn    func(any, []any) any
}

// functions lists the functions the build gives its filters. A filter can
// call each by its name, so each answers with the host's or refuses, but
// for _boru_strptime_reads_zone, which answers from its arguments alone.
func (c *jqCompiler) functions() []jqFunction {
	return []jqFunction{
		{"_boru_now", 0, c.now},
		{"_boru_localtime", 0, c.localtime},
		{"_boru_strflocaltime", 1, c.strflocaltime},
		{"_boru_strptime", 1, c.strptime},
		{"_boru_strptime_reads_zone", 1, jqStrptimeReadsZone},
	}
}

// run compiles query and runs it over doc under ctx: what gojq's
// Query.RunWithContext does, with the build's options. A filter that does
// not compile answers its error as its one value, as RunWithContext's
// does, so the kind answers it as it always has.
func (c *jqCompiler) run(ctx context.Context, query *gojq.Query, doc any) gojq.Iter {
	code, err := gojq.Compile(query, c.options...)
	if err != nil {
		return gojq.NewIter(err)
	}
	return code.RunWithContext(ctx, doc)
}

// now is `now`: the host's clock, or a jqWithheld error.
func (c *jqCompiler) now(any, []any) any {
	if c.host.Now == nil {
		return &jqWithheld{name: "now", reads: "clock", field: "Now"}
	}
	return c.host.Now()
}

// localtime is `localtime`: the host's, or a jqWithheld error.
func (c *jqCompiler) localtime(input any, _ []any) any {
	if c.host.Localtime == nil {
		return &jqWithheld{name: "localtime", reads: "time zone", field: "Localtime"}
	}
	return c.host.Localtime(input)
}

// strflocaltime is `strflocaltime(format)`: the host's, or a jqWithheld
// error.
func (c *jqCompiler) strflocaltime(input any, args []any) any {
	if c.host.Strflocaltime == nil {
		return &jqWithheld{name: "strflocaltime", reads: "time zone", field: "Strflocaltime"}
	}
	return c.host.Strflocaltime(input, args[0])
}

// strptime is `strptime(format)` for a format that reads the machine's
// time zone (jqStrptimeReadsZone): the host's, or a jqWithheld error.
func (c *jqCompiler) strptime(input any, args []any) any {
	if c.host.Strptime == nil {
		return &jqWithheld{name: "strptime", reads: "time zone", field: "Strptime"}
	}
	return c.host.Strptime(input, args[0])
}

// jqStrptimeReadsZone answers whether gojq's strptime, given input and
// args[0] as its format, would read the machine's time zone: whether both
// are strings — gojq refuses anything else before it reads one — and the
// format holds the %Z directive, or %+, which holds it
// (strptimeReadsZone).
func jqStrptimeReadsZone(input any, args []any) any {
	_, isString := input.(string)
	format, isFormat := args[0].(string)
	return isString && isFormat && strptimeReadsZone(format)
}

// strptimeReadsZone reports whether a strptime format holds the %Z
// directive, directly or within %+ (which stands for "%a %b %e %H:%M:%S
// %Z %Y"): the two whose zone name gojq's strptime (timefmt-go's Parse)
// looks up against the machine's time zone. It reads the format as
// timefmt does, a byte at a time, the directive being the byte after a
// `%`: so `%%` is a literal `%`, and `%%Z` holds no %Z. A format timefmt
// refuses before it reaches its %Z is still one that holds it, so the
// answer errs only towards the host.
func strptimeReadsZone(format string) bool {
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}
		i++
		if i < len(format) && (format[i] == 'Z' || format[i] == '+') {
			return true
		}
	}
	return false
}

// jqWithheld is the error a jq function raises when the host gives
// boru:minilang nothing to answer it with: the function reads the
// machine's clock or its time zone, which a pure module may not read
// (ADR-017). A filter catches it as it catches any error (`try now catch
// .` is its message); one it does not catch, the jq kind answers as
// capability_not_installed.
type jqWithheld struct {
	name  string // the jq function: now, localtime, strflocaltime, strptime
	reads string // what it reads: the clock, or the time zone
	field string // the JqHost field that answers it
}

func (e *jqWithheld) Error() string {
	return fmt.Sprintf("%s: this host gives boru:minilang no %s", e.name, e.reads)
}

// hint is the remedy the capability_not_installed refusal carries.
func (e *jqWithheld) hint() string {
	return fmt.Sprintf("a host gives it with MiniLangWith (MiniLangHost.Jq.%s); gmtime, mktime, strftime, todate and a strptime whose format names no zone (no %%Z or %%+) need nothing from the host", e.field)
}

// jqLoader is the module loader a build's filters compile with: it gives
// gojq the init module (jqInitSource), and refuses every module and JSON
// file a filter imports, includes or asks modulemeta for, with the error
// gojq answers when it has no loader at all.
type jqLoader struct {
	init *gojq.Query
}

// LoadInitModules answers the init module, parsed once per build.
func (l jqLoader) LoadInitModules() ([]*gojq.Query, error) {
	return []*gojq.Query{l.init}, nil
}

// LoadModule refuses the module a filter imports, includes or asks
// modulemeta for.
func (jqLoader) LoadModule(name string) (*gojq.Query, error) {
	return nil, fmt.Errorf("cannot load module: %q", name)
}

// LoadJSON refuses the JSON file a filter imports (`import "f" as $f;`).
func (jqLoader) LoadJSON(name string) (any, error) {
	return nil, fmt.Errorf("cannot load module: %q", name)
}
