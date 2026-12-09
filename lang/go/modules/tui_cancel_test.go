package modules

import (
	"context"
	"errors"
	"testing"
	"time"

	core "github.com/boru-lang/boru/core/go"
	"github.com/boru-lang/boru/lang/go/native"
	"github.com/boru-lang/boru/lang/go/tuikit"
	parser "github.com/boru-lang/boru/parser/go"
)

// A terminal's waits end with the run's context: a read of the next event,
// with a deadline and without, an app waiting for its next message, and an
// app served to the network waiting for its first viewer. None takes a step
// while it waits, and no event comes, and no viewer.
func TestTuiWaitsEndWithTheRun(t *testing.T) {
	app := `{update: ([s:Map e:Map] => [s])  view: ([s:Map] => [Tui.spacer])}`
	for name, src := range map[string]string{
		"read-event":        `Tui.read-event (Tui.open {})`,
		"read-event within": `Tui.read-event (Tui.open {}) {within: 60000}`,
		"run":               `Tui.run ` + app,
		"serve":             `Tui.serve {tcp: 0  token: "t"} ` + app,
	} {
		t.Run(name, func(t *testing.T) {
			reg := trcRegWithBackend(t, tuikit.NewVirtualBackend(4, 2))
			if _, err := runTuiStepsOn(t, reg, []string{`import "boru:tui"`}); err != nil {
				t.Fatal(err)
			}
			prog, err := parser.Parse(src)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			cancelled := make(chan time.Time, 1)
			go func() {
				time.Sleep(50 * time.Millisecond)
				cancelled <- time.Now()
				cancel()
			}()
			_, err = native.NewTop(reg).RunContext(ctx, prog)
			after := time.Since(<-cancelled)
			var be *core.BoruError
			if !errors.As(err, &be) || be.Code != "cancelled" || !errors.Is(err, context.Canceled) {
				t.Fatalf("err = %v, want cancelled", err)
			}
			if after > 500*time.Millisecond {
				t.Fatalf("the wait ended %v after the cancel", after)
			}
		})
	}
}
