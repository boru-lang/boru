package log_test

import (
	"fmt"
	"time"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/modules/log"
	pure "github.com/boru-lang/boru/pure/go"
)

// A host offers boru:log with a resolver, gives its records the clock, and
// decides where they go. Here a sink of the host's own, registered before
// the program imports the module, receives each record at or above its
// minimum level, stamped with the host's instant: the program's info
// record is below the sink's minimum and does not reach it.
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
	r.Modules.Resolver = pure.NativeResolver(log.ModuleWith(func(*core.Registry) time.Time { return at }))
	r.InitRootContext()
	r.MarkReady()

	err = log.RegisterHostSink(r, log.SinkSpec{
		Name:     "host",
		MinLevel: log.LevelWarn,
		OnRecord: func(rec log.Record) error {
			fmt.Println(rec.Timestamp.Format(time.RFC3339), rec.Severity.Text(), core.FormatForPrint(rec.Body), core.FormatForPrint(rec.Attributes))
			return nil
		},
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	program, err := parser.Parse(`
		import "boru:log"
		Log.remove-sink console/q
		Log.info "starting"
		Log.warn "disk low" {pct: 91}`)
	if err != nil {
		fmt.Println(err)
		return
	}
	if _, err := core.NewTop(r).Run(program); err != nil {
		fmt.Println(err)
	}
	// Output: 2024-02-29T12:00:00Z WARN disk low {"pct": 91}
}
