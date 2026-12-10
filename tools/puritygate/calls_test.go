package main

import (
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

// The fixtures under testdata/src hold every form the analyser refuses,
// each with its `// want` expectation, beside the near misses it must let
// pass; testdata's core package stands in for core/go at its import path.

// TestCallsHost: what reaches the host, the process's streams and the
// clock (package host).
func TestCallsHost(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), Calls, "host")
}

// TestCallsShared: the writes to package-level variables after
// initialisation, and the writes initialisation may make (package
// shared).
func TestCallsShared(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), Calls, "shared")
}

// TestCallsMarks: the cache marks it accepts, and those it refuses — one
// with no reason, one on no package-level variable, and one on a variable
// nothing writes (package marks).
func TestCallsMarks(t *testing.T) {
	analysistest.Run(t, analysistest.TestData(), Calls, "marks")
}

// TestCallsSkipsTests: a pure package's test files print and write its
// variables, and the analyser lets them (package tests, whose only
// expectation is that nothing is reported).
func TestCallsSkipsTests(t *testing.T) {
	results := analysistest.Run(t, analysistest.TestData(), Calls, "tests")
	if len(results) < 3 {
		t.Fatalf("got %d results, want the package, its test variant and its external test package", len(results))
	}
}
