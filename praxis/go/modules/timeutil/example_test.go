package timeutil_test

import (
	"fmt"
	"time"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/modules/timeutil"
	pure "github.com/boru-lang/boru/pure/go"
)

// A host offers boru:time-util with a resolver and gives its words the
// clock. Here the clock is fixed, so the program answers the same on every
// run: the words that read the time — today-utc, elapsed — read the
// host's instant, not the machine's.
func ExampleModuleWith() {
	r, err := core.NewRegistry()
	if err == nil {
		err = basic.Register(r)
	}
	if err == nil {
		err = pure.Register(r)
	}
	if err != nil {
		fmt.Println(err)
		return
	}
	at := time.Date(2024, 2, 29, 12, 0, 0, 0, time.UTC)
	r.SetParseFunc(parser.Parse)
	r.Modules.Resolver = pure.NativeResolver(timeutil.ModuleWith(func(*core.Registry) time.Time { return at }))
	r.InitRootContext()
	r.MarkReady()

	program, err := parser.Parse(`
		import "boru:time-util"
		TimeUtil.today-utc
		TimeUtil.weekday-name TimeUtil.today-utc
		TimeUtil.elapsed (TimeUtil.unix 1709204400)`)
	if err != nil {
		fmt.Println(err)
		return
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(core.Canon(out))
	// Output: 2024-02-29 'Thursday' 1h0m0s
}
