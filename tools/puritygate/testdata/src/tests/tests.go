// Package tests is clean; its test files print and write its variables,
// which the analyser lets pass: a pure package's tests are no word.
package tests

var count int

// Count is what the tests read.
func Count() int { return count }
