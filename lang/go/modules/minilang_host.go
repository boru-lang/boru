package modules

import (
	"sync"

	"github.com/boru-lang/boru/basic/go/content"
	querymods "github.com/boru-lang/boru/pure/query/go/modules"
	"github.com/itchyny/gojq"
)

// miniLangHost is what the whole language gives boru:minilang (the query
// family's, pure/query/go/modules), which a pure module cannot know: the
// grammar of the Micron literals, which links net/mail, and jq's
// functions that read the machine — now, localtime, strflocaltime, and a
// strptime that reads a time zone — each gojq's own, on this machine's
// clock and zone. So the language's MiniLang answers as it always has.
func miniLangHost() querymods.MiniLangHost {
	return querymods.MiniLangHost{
		Micron: content.MicronFromString,
		Jq: querymods.JqHost{
			Now:           func() any { return jqBuiltin(jqNow, nil) },
			Localtime:     func(input any) any { return jqBuiltin(jqLocaltime, input) },
			Strflocaltime: func(input, format any) any { return jqBuiltin(jqStrflocaltime, input, format) },
			Strptime:      func(input, format any) any { return jqBuiltin(jqStrptime, input, format) },
		},
	}
}

// The queries that call gojq's own builtins for miniLangHost, each
// compiled on its first call, so a process that runs no jq filter
// compiles none.
var (
	jqNow           = jqBuiltinCode("now")
	jqLocaltime     = jqBuiltinCode("localtime")
	jqStrflocaltime = jqBuiltinCode("strflocaltime($f)", "$f")
	jqStrptime      = jqBuiltinCode("strptime($f)", "$f")
)

// jqBuiltinCode answers src compiled, once: a query that calls one of
// gojq's builtins over its input, its argument bound to the variables
// vars name.
func jqBuiltinCode(src string, vars ...string) func() (*gojq.Code, error) {
	return sync.OnceValues(func() (*gojq.Code, error) {
		q, err := gojq.Parse(src)
		if err != nil {
			return nil, err
		}
		return gojq.Compile(q, gojq.WithVariables(vars))
	})
}

// jqBuiltin runs code over input with args bound to its variables and
// answers its one value: what gojq's builtin answers, an error among them,
// which the filter that called it raises. A code gojq could not compile
// answers that error, which the filter raises the same way.
func jqBuiltin(code func() (*gojq.Code, error), input any, args ...any) any {
	c, err := code()
	if err != nil {
		return err
	}
	v, _ := c.Run(input, args...).Next()
	return v
}
