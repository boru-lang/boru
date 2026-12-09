//go:build !race

package test

// raceDetector is whether the race detector instruments this build, which
// runs the interpreter several times slower: a test that bounds a run's
// time scales its bound by it.
const raceDetector = false
