// puritygate — the purity gate (design/CLI-BASE-LAYER.0.md §3.3, ADR-017;
// `make purity-gate`). Its OWN module, absent from the root Makefile's
// MODULES list like tools/vetcopies: it is a developer tool, so its
// statements stay out of the repo-wide ADR-008 coverage universe, and
// `make purity-gate` runs its tests before it runs the gate.
module github.com/boru-lang/boru/tools/puritygate

go 1.27.0

require (
	golang.org/x/mod v0.44.0
	golang.org/x/tools v0.53.0
)

require golang.org/x/sync v0.25.0 // indirect
