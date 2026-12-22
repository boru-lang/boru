package modules

import (
	"strings"
	"testing"
	"time"

	"github.com/boru-lang/boru/lang/go/native"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	logmod "github.com/boru-lang/boru/praxis/go/modules/log"
)

// boru:log is praxis's (praxis/go/modules/log); the language offers it
// with its records stamped from the run's clock (logModule). On a fixed
// clock a record carries the clock's instant, where the wall clock would
// stamp the moment the test ran.
func TestLogModuleReadsTheRunClock(t *testing.T) {
	at := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	reg, err := native.DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	reg.SetParseFunc(parser.Parse)
	InstallResolver(reg)
	native.SetHostClock(reg, capabilities.FixedClock{T: at})
	vals, err := parser.Parse(`import "boru:log" ; Log.add-sink memory/q ; Log.remove-sink console/q ; Log.info "then"`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := native.NewTop(reg).Run(vals); err != nil {
		t.Fatal(err)
	}
	recs := logmod.HostSinks(reg).Captured()
	if len(recs) != 1 || !recs[0].Timestamp.Equal(at) {
		t.Fatalf("captured %v, want one record stamped %v", recs, at)
	}
}

// TestLogCheckModeWalksSpanBody verifies boru check analyses a with-span
// body — an undefined word inside it is flagged statically, not only at
// runtime.
func TestLogCheckModeWalksSpanBody(t *testing.T) {
	reg, err := native.DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	reg.SetParseFunc(parser.Parse)
	InstallResolver(reg)
	vals, err := parser.Parse(`import "boru:log" ; Log.with-span "op" [definitely-not-a-word]`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	done := reg.Check.Begin()
	_, _ = native.NewTop(reg).Run(vals)
	diags := reg.Check.Diagnostics
	done()
	found := false
	for _, d := range diags {
		if strings.Contains(d.Detail, "definitely-not-a-word") || d.Code == "undefined_word" || d.Word == "definitely-not-a-word" {
			found = true
		}
	}
	if !found {
		t.Errorf("check mode should flag the undefined word inside the with-span body; diags=%v", diags)
	}
}

// TestLogInstallExports checks the test-setup convenience helper binds
// the Log namespace as a def.
func TestLogInstallExports(t *testing.T) {
	reg, err := native.DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	if err := InstallLogExports(reg); err != nil {
		t.Fatalf("InstallLogExports: %v", err)
	}
	if _, ok := reg.Defs.Top("Log"); !ok {
		t.Error("InstallLogExports did not bind the Log namespace")
	}
}
