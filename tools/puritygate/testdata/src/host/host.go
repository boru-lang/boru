// Package host reaches the host, the process's streams and the clock in
// every way the analyser refuses, beside the near misses it lets pass.
package host

import (
	"context"
	"fmt"
	"io"
	"strings"

	core "github.com/boru-lang/boru/core/go"
)

func registry(r *core.Registry, w io.Writer) {
	fmt.Fprintln(r.Output, "x")  // want `core.Registry's Output is the program's output stream: a pure word reaches neither`
	_ = r.ErrOutput              // want `core.Registry's ErrOutput is the program's error stream`
	_ = r.Input                  // want `core.Registry's Input is the program's input stream`
	r.Warn(r, "x")               // want `core.Registry's Warn is the host's warning hook`
	r.OnRegisterHook("x")        // want `core.Registry's OnRegisterHook is the host's registration hook`
	_ = r.Manager                // want `core.Registry's Manager is the host's SDK manager`
	_ = r.SDKCache               // want `core.Registry's SDKCache is the host's SDK instances`
	_ = core.Registry{Output: w} // want `core.Registry's Output is the program's output stream`

	r.Capabilities.Get("x")               // want `core.Registry's Capabilities is the host's capability store` `core.CapabilityRegistry.Get reaches the host's capability store`
	_ = core.NewCapabilityRegistry()      // want `core.NewCapabilityRegistry makes a capability store`
	var _ *core.CapabilityRegistry        // want `core.CapabilityRegistry is the host's capability store`
	_, _, _ = core.Cap[int](r, "x")       // want `core.Cap reads a capability the host installed`
	_, _ = core.CapOrStore(r, "x", mkInt) // want `core.CapOrStore reads a capability the host installed, or installs one`
	_ = core.CapPolicy                    // want `core.CapPolicy names the host's policy capability`
	core.PrintHandler(r)                  // want `core.PrintHandler writes to the program's output stream`
	r.InheritObserveHooks(r)              // want `core.Registry.InheritObserveHooks shares the host's hooks into another registry`
	get := (*core.CapabilityRegistry).Get // want `core.CapabilityRegistry is the host's capability store` `core.CapabilityRegistry.Get reaches the host's capability store`
	_ = get

	// The near misses: the engine's own state and ordinary API, and a
	// field of another type that is named as a refused one is.
	_ = r.BaseDir
	r.MarkReady()
	_ = core.Canon(core.Value{})
	_ = core.Other{Output: w}
	fmt.Fprintln(w, "the caller's writer")
}

func process(s string) {
	fmt.Print("x")   // want `fmt.Print writes to the process's standard output: a pure word reads no stream and no clock`
	fmt.Printf("x")  // want `fmt.Printf writes to the process's standard output`
	fmt.Println("x") // want `fmt.Println writes to the process's standard output`
	var n int
	fmt.Scan(&n)        // want `fmt.Scan reads the process's standard input`
	fmt.Scanf("%d", &n) // want `fmt.Scanf reads the process's standard input`
	fmt.Scanln(&n)      // want `fmt.Scanln reads the process's standard input`
	print("x")          // want `the built-in print writes to the process's standard error`
	println("x")        // want `the built-in println writes to the process's standard error`
	say := fmt.Println  // want `fmt.Println writes to the process's standard output`
	_ = say

	// The near misses: the forms that read and write what the caller holds.
	_ = fmt.Sprintf("%d", n)
	_, _ = fmt.Sscan(s, &n)
	var b strings.Builder
	fmt.Fprint(&b, n)
}

func clock(ctx context.Context) {
	d, _ := ctx.Deadline()
	_, c1 := context.WithTimeout(ctx, 5)            // want `context.WithTimeout reads the clock`
	_, c2 := context.WithTimeoutCause(ctx, 5, nil)  // want `context.WithTimeoutCause reads the clock`
	_, c3 := context.WithDeadline(ctx, d)           // want `context.WithDeadline reads the clock`
	_, c4 := context.WithDeadlineCause(ctx, d, nil) // want `context.WithDeadlineCause reads the clock`
	defer c1()
	defer c2()
	defer c3()
	defer c4()

	// The near misses: the run's own cancellation.
	inner, cancel := context.WithCancel(ctx)
	defer cancel()
	<-inner.Done()
}

func mkInt() int { return 0 }
