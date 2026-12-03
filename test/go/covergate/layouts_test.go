package main

import (
	"bytes"
	"sort"
	"strings"
	"testing"
)

// layoutSrc is ONE source file read against both of the cover tool's block
// layouts. Its pragmas cover every shape the gate recognises: an `if` body
// that holds a comment line, a blank line and a nested block; a `case`
// clause and a `select` clause, which open at a colon; a loop body that IS
// entered and leaves a nested block uncovered; and a marked plain statement
// that is covered.
const layoutSrc = `package g

// classify is the fixture both cover layouts are read against.
func classify(x int, ch chan int) int {
	if x < 0 { //covergate:allow x is a length: never negative
		// a comment line the Go 1.27 cover tool leaves out of the block
		x = -x

		if x > 9 {
			x = 9
		}
		return x
	}
	switch x {
	case 1: //covergate:allow the caller filters 1
		return 10
	default:
		x++
	}
	select {
	case v := <-ch: //covergate:allow the channel is never written
		return v
	default:
	}
	for x > 100 { //covergate:allow entered: the test below reaches it
		x -= 100
		if x == 150 {
			x = 0
		}
	}
	return x //covergate:allow reached: a marked statement that is covered
}
`

// The two profiles below are what `go test -coverprofile` wrote for
// layoutSrc under a test calling classify(5, nil) and classify(250, nil) —
// copied, not composed. Up to Go 1.26 a block starts at its opening brace or
// colon, on the guard's own line.
const layoutGo124 = `mode: set
github.com/boru-lang/boru/fix/g/g.go:4.39,5.11 1 1
github.com/boru-lang/boru/fix/g/g.go:5.11,9.12 2 0
github.com/boru-lang/boru/fix/g/g.go:9.12,11.4 1 0
github.com/boru-lang/boru/fix/g/g.go:12.3,12.11 1 0
github.com/boru-lang/boru/fix/g/g.go:14.2,14.11 1 1
github.com/boru-lang/boru/fix/g/g.go:15.9,16.12 1 0
github.com/boru-lang/boru/fix/g/g.go:17.10,18.6 1 1
github.com/boru-lang/boru/fix/g/g.go:20.2,20.9 1 1
github.com/boru-lang/boru/fix/g/g.go:21.17,22.11 1 0
github.com/boru-lang/boru/fix/g/g.go:23.10,23.10 0 1
github.com/boru-lang/boru/fix/g/g.go:25.2,25.14 1 1
github.com/boru-lang/boru/fix/g/g.go:25.14,27.15 2 1
github.com/boru-lang/boru/fix/g/g.go:27.15,29.4 1 0
github.com/boru-lang/boru/fix/g/g.go:31.2,31.10 1 1
`

// From Go 1.27 a block starts at its first statement — below the guard's
// line — and a comment or blank line splits it into ranges that each carry
// the whole block's statement count (lines 7 and 9: one block, two ranges).
const layoutGo127 = `mode: set
github.com/boru-lang/boru/fix/g/g.go:5.2,5.11 1 1
github.com/boru-lang/boru/fix/g/g.go:7.3,8.1 2 0
github.com/boru-lang/boru/fix/g/g.go:9.3,9.12 2 0
github.com/boru-lang/boru/fix/g/g.go:10.4,11.1 1 0
github.com/boru-lang/boru/fix/g/g.go:12.3,12.11 1 0
github.com/boru-lang/boru/fix/g/g.go:14.2,14.11 1 1
github.com/boru-lang/boru/fix/g/g.go:16.3,16.12 1 0
github.com/boru-lang/boru/fix/g/g.go:18.3,18.6 1 1
github.com/boru-lang/boru/fix/g/g.go:20.2,20.9 1 1
github.com/boru-lang/boru/fix/g/g.go:22.3,22.11 1 0
github.com/boru-lang/boru/fix/g/g.go:23.10,23.10 0 1
github.com/boru-lang/boru/fix/g/g.go:25.2,25.14 1 1
github.com/boru-lang/boru/fix/g/g.go:26.3,27.15 2 1
github.com/boru-lang/boru/fix/g/g.go:28.4,29.1 1 0
github.com/boru-lang/boru/fix/g/g.go:31.2,31.10 1 1
`

const layoutFile = "github.com/boru-lang/boru/fix/g/g.go"

// TestPragmaBodiesBothLayouts is the gate's reading of one source under both
// layouts: the same code counted, the same pragmas honoured, the same two
// refused.
func TestPragmaBodiesBothLayouts(t *testing.T) {
	root := fixtureRoot(t, map[string]string{"fix/g/g.go": layoutSrc})
	layouts := []struct {
		name, profile          string
		exStmts, exBlocks      int
		excludedStart, counted []string
	}{
		{
			name: "to Go 1.26", profile: layoutGo124,
			// the `if` body's three blocks, the case clause, the select clause
			exStmts: 6, exBlocks: 5,
			excludedStart: []string{"5.11", "9.12", "12.3", "15.9", "21.17"},
		},
		{
			name: "from Go 1.27", profile: layoutGo127,
			// the same code; the `if` body's first block is two ranges here
			exStmts: 8, exBlocks: 6,
			excludedStart: []string{"7.3", "9.3", "10.4", "12.3", "16.3", "22.3"},
		},
	}
	for _, l := range layouts {
		blocks, err := mergeProfiles([]string{writeProfile(t, "l.out", l.profile)})
		if err != nil {
			t.Fatalf("%s: mergeProfiles: %v", l.name, err)
		}
		pragmas, err := scanPragmas(root, blocks)
		if err != nil {
			t.Fatalf("%s: scanPragmas: %v", l.name, err)
		}
		// Five pragmas; four open a body, the marked `return` opens none.
		opens := map[int]int{}
		for pk, p := range pragmas {
			opens[pk.line] = len(p.bodies)
		}
		if len(opens) != 5 || opens[5] != 1 || opens[15] != 1 || opens[21] != 1 || opens[25] != 1 || opens[31] != 0 {
			t.Errorf("%s: bodies opened per pragma line = %v, want one each on 5, 15, 21, 25 and none on 31", l.name, opens)
		}

		perModule, all, ex := tallyModules(blocks, pragmas)
		// What is left: nine statements, one of them — the nested block of
		// the ENTERED loop body, line 28 — uncovered. Entering a marked body
		// forfeits the exclusion for everything in it.
		if all.covered != 8 || all.total != 9 || perModule["fix/g"] != all {
			t.Errorf("%s: tally = %+v (module %+v), want 8/9", l.name, all, perModule["fix/g"])
		}
		if ex.stmts != l.exStmts || ex.blocks != l.exBlocks {
			t.Errorf("%s: excluded %d statements across %d blocks, want %d across %d",
				l.name, ex.stmts, ex.blocks, l.exStmts, l.exBlocks)
		}
		// The loop's pragma (entered) and the return's (covered) are refused;
		// none is stale.
		want := []string{layoutFile + ":25", layoutFile + ":31"}
		if strings.Join(ex.nowCovered, " ") != strings.Join(want, " ") || len(ex.stale) != 0 {
			t.Errorf("%s: nowCovered = %v, stale = %v; want %v and none", l.name, ex.nowCovered, ex.stale, want)
		}

		// Exactly the expected blocks are gone: dropping each of them from
		// the profile by hand, with no pragma at all, tallies the same.
		kept := map[string]block{}
		for key, b := range blocks {
			_, start := blockStart(key)
			gone := false
			for _, s := range l.excludedStart {
				gone = gone || s == strings.SplitN(key[len(layoutFile)+1:], ",", 2)[0]
			}
			if !gone {
				kept[key] = b
			} else if b.count != 0 {
				t.Errorf("%s: block at %+v is listed as excluded and is covered", l.name, start)
			}
		}
		if _, byHand, _ := tallyModules(kept, nil); byHand != all {
			t.Errorf("%s: tally with the excluded blocks removed by hand = %+v, with pragmas = %+v", l.name, byHand, all)
		}
	}
}

// TestRunBothLayouts runs the gate end to end on the fixture once its two
// refused pragmas are gone and the loop's nested block is covered: both
// layouts pass at 100%.
func TestRunBothLayouts(t *testing.T) {
	src := strings.NewReplacer(
		" //covergate:allow entered: the test below reaches it", "",
		" //covergate:allow reached: a marked statement that is covered", "",
	).Replace(layoutSrc)
	root := fixtureRoot(t, map[string]string{"fix/g/g.go": src})
	for name, profile := range map[string]string{
		"to Go 1.26":   strings.Replace(layoutGo124, "27.15,29.4 1 0", "27.15,29.4 1 1", 1),
		"from Go 1.27": strings.Replace(layoutGo127, "28.4,29.1 1 0", "28.4,29.1 1 1", 1),
	} {
		var out, errb bytes.Buffer
		if code := run([]string{"-root", root, writeProfile(t, "l.out", profile)}, &out, &errb); code != 0 {
			t.Errorf("%s: run = %d, want 0; stderr %s", name, code, errb.String())
		}
		if !strings.Contains(out.String(), "PASS") || !strings.Contains(out.String(), "100.0%") {
			t.Errorf("%s: output = %q, want a pass at 100%%", name, out.String())
		}
	}
}

// TestNestedPragmaCountsOnce: a pragma inside a body that an outer pragma
// already excludes names the same blocks again; each is excluded — and
// counted — once.
func TestNestedPragmaCountsOnce(t *testing.T) {
	src := strings.Replace(layoutSrc, "\t\tif x > 9 {\n", "\t\tif x > 9 { //covergate:allow below nine by the caller's contract\n", 1)
	root := fixtureRoot(t, map[string]string{"fix/g/g.go": src})
	for name, c := range map[string]struct {
		profile  string
		exBlocks int
	}{
		"to Go 1.26":   {layoutGo124, 5},
		"from Go 1.27": {layoutGo127, 6},
	} {
		blocks, err := mergeProfiles([]string{writeProfile(t, "l.out", c.profile)})
		if err != nil {
			t.Fatal(err)
		}
		pragmas, err := scanPragmas(root, blocks)
		if err != nil {
			t.Fatal(err)
		}
		_, all, ex := tallyModules(blocks, pragmas)
		if ex.blocks != c.exBlocks || all.total != 9 {
			t.Errorf("%s: excluded %d blocks, %d statements left; want %d and 9 — the nested pragma adds nothing",
				name, ex.blocks, all.total, c.exBlocks)
		}
		var lines []string
		for _, loc := range append(ex.nowCovered, ex.stale...) {
			lines = append(lines, loc[strings.LastIndexByte(loc, ':')+1:])
		}
		sort.Strings(lines)
		if strings.Join(lines, " ") != "25 31" {
			t.Errorf("%s: refused pragma lines = %v, want 25 and 31 only (the nested one is honoured)", name, lines)
		}
	}
}

// TestEntryIsEveryBlockAtTheStart: two ranges can start at one position (a
// zero-statement range and a real one); the body is entered when ANY of them
// has a hit, whatever order the merge handed them over in.
func TestEntryIsEveryBlockAtTheStart(t *testing.T) {
	pragmas := map[pragmaKey]*pragma{
		{"github.com/boru-lang/boru/eng/go/e.go", 3}: {reason: "guard", bodies: []body{{srcPos{3, 10}, srcPos{6, 2}}}},
	}
	blocks := map[string]block{
		"github.com/boru-lang/boru/eng/go/e.go:4.2,4.2": {stmts: 0, count: 0},
		"github.com/boru-lang/boru/eng/go/e.go:4.2,5.1": {stmts: 1, count: 2},
		"github.com/boru-lang/boru/eng/go/e.go:5.3,5.9": {stmts: 1, count: 0},
	}
	_, all, ex := tallyModules(blocks, pragmas)
	if ex.blocks != 0 || len(ex.nowCovered) != 1 || all.total != 2 || all.covered != 1 {
		t.Errorf("entered body: excluded %d blocks, nowCovered %v, tally %+v; want nothing excluded, the pragma refused, 1/2",
			ex.blocks, ex.nowCovered, all)
	}
}

// TestSwitchBracesAreNotABody: a pragma on a `switch`, type switch or
// `select` line opens no body. Its braces hold clauses, and a first clause
// that never ran says nothing about the rest — were the braces a body, one
// pragma would excuse every uncovered clause of a switch that IS reached.
func TestSwitchBracesAreNotABody(t *testing.T) {
	src := `package s

func pick(x any, ch chan int) int {
	switch x { //covergate:allow no: a switch is not a guard
	case 1:
		return 1
	default:
	}
	switch x.(type) { //covergate:allow no: nor is a type switch
	case string:
		return 2
	default:
	}
	select { //covergate:allow no: nor a select
	case v := <-ch:
		return v
	default:
	}
	return 0
}
`
	root := fixtureRoot(t, map[string]string{"fix/s/s.go": src})
	// Both layouts' real profiles of it under a test calling pick(5, nil):
	// every first clause unreached, every default taken.
	profiles := map[string]string{
		"to Go 1.26": `mode: set
github.com/boru-lang/boru/fix/s/s.go:3.35,4.11 1 1
github.com/boru-lang/boru/fix/s/s.go:5.9,6.11 1 0
github.com/boru-lang/boru/fix/s/s.go:7.10,7.10 0 1
github.com/boru-lang/boru/fix/s/s.go:9.2,9.18 1 1
github.com/boru-lang/boru/fix/s/s.go:10.14,11.11 1 0
github.com/boru-lang/boru/fix/s/s.go:12.10,12.10 0 1
github.com/boru-lang/boru/fix/s/s.go:14.2,14.9 1 1
github.com/boru-lang/boru/fix/s/s.go:15.17,16.11 1 0
github.com/boru-lang/boru/fix/s/s.go:17.10,17.10 0 1
github.com/boru-lang/boru/fix/s/s.go:19.2,19.10 1 1
`,
		"from Go 1.27": `mode: set
github.com/boru-lang/boru/fix/s/s.go:4.2,4.11 1 1
github.com/boru-lang/boru/fix/s/s.go:6.3,6.11 1 0
github.com/boru-lang/boru/fix/s/s.go:7.10,7.10 0 1
github.com/boru-lang/boru/fix/s/s.go:9.2,9.18 1 1
github.com/boru-lang/boru/fix/s/s.go:11.3,11.11 1 0
github.com/boru-lang/boru/fix/s/s.go:12.10,12.10 0 1
github.com/boru-lang/boru/fix/s/s.go:14.2,14.9 1 1
github.com/boru-lang/boru/fix/s/s.go:16.3,16.11 1 0
github.com/boru-lang/boru/fix/s/s.go:17.10,17.10 0 1
github.com/boru-lang/boru/fix/s/s.go:19.2,19.10 1 1
`,
	}
	for name, profile := range profiles {
		blocks, err := mergeProfiles([]string{writeProfile(t, "s.out", profile)})
		if err != nil {
			t.Fatal(err)
		}
		pragmas, err := scanPragmas(root, blocks)
		if err != nil {
			t.Fatal(err)
		}
		if len(pragmas) != 3 {
			t.Fatalf("%s: %d pragmas scanned, want 3", name, len(pragmas))
		}
		for pk, p := range pragmas {
			if len(p.bodies) != 0 {
				t.Errorf("%s: line %d: the pragma opens %d bodies, want none", name, pk.line, len(p.bodies))
			}
		}
		_, all, ex := tallyModules(blocks, pragmas)
		// Nothing is excluded: the three unreached clauses stay uncovered,
		// and every pragma is refused — covered where its line starts a
		// block, stale where it starts none.
		if ex.blocks != 0 || all.total != 7 || all.covered != 4 || len(ex.nowCovered)+len(ex.stale) != 3 {
			t.Errorf("%s: excluded %d blocks, tally %+v, nowCovered %v, stale %v; want nothing excluded, 4/7, all three refused",
				name, ex.blocks, all, ex.nowCovered, ex.stale)
		}
	}
}
