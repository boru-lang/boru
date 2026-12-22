package native

import (
	"os"
	"testing"

	"github.com/boru-lang/boru/praxis/go/capabilities"
)

// The stream probe (praxis's capabilities.OSStreamProbe) and its installer,
// SetHostStreamProbe: boru:io's is-tty asks the probe whether a stream is a
// terminal. The probe's true arm needs a real terminal, which the pty
// fixture (openTestTerminal) gives here.

// --- OSStreamProbe against real files ---

// The production probe's own arms.
//
// This test used to hand the probe /dev/null to reach its TRUE arm, on the
// reasoning that /dev/null is a character device on every platform. It is —
// and that was the bug. The probe tested os.ModeCharDevice, which is true for
// /dev/null, /dev/zero and /dev/urandom alike, so `prog > /dev/null` answered
// "yes, a terminal" and took the colour branch: the single most common
// redirection there is, and exactly the case --color=auto exists to avoid.
// The test passed because it asserted the defect.
//
// The probe now asks the kernel (term.IsTerminal). /dev/null is the NEGATIVE
// case, and the true arm is reached with a real pty via /dev/ptmx — skipped
// where the platform has none rather than quietly dropped.
func TestOSStreamProbeAgainstRealFiles(t *testing.T) {
	probe := capabilities.OSStreamProbe{}

	dev, err := os.Open(os.DevNull)
	if err != nil {
		t.Skipf("no %s on this platform: %v", os.DevNull, err)
	}
	defer func() { _ = dev.Close() }()
	if probe.IsTerminal("stdout", dev) {
		t.Errorf("%s is a character device but NOT a terminal — answering true "+
			"here is what made `prog > /dev/null` emit colour", os.DevNull)
	}

	// Exercise a real terminal on every supported desktop OS.
	terminal := openTestTerminal(t)
	if !probe.IsTerminal("stdout", terminal) {
		t.Error("an initialized terminal should read as a terminal")
	}

	reg, err := os.CreateTemp(t.TempDir(), "plain")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reg.Close() }()
	if probe.IsTerminal("stdout", reg) {
		t.Error("a regular file is not a terminal")
	}

	// Stat on a closed descriptor fails, and a probe that cannot tell must
	// answer false rather than guess.
	closed, err := os.CreateTemp(t.TempDir(), "closed")
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	if probe.IsTerminal("stdout", closed) {
		t.Error("a probe that cannot Stat its endpoint must answer false")
	}
}

// --- SetHostStreamProbe's arms ---

func TestSetHostStreamProbeArms(t *testing.T) {
	// A nil registry is a no-op, like every other installer (ADR-005).
	SetHostStreamProbe(nil, capabilities.OSStreamProbe{})

	r, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	SetHostStreamProbe(r, capabilities.OSStreamProbe{})
	if HostStreamProbe(r) == nil {
		t.Fatal("expected an installed probe")
	}
	// nil clears the slot: a host revoking the capability must be able to.
	SetHostStreamProbe(r, nil)
	if HostStreamProbe(r) != nil {
		t.Error("a nil probe should clear the slot")
	}
}
