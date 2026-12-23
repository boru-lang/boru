// Command covergate merges Go cover profiles produced with
// -coverpkg=github.com/boru-lang/boru/... across every module's test run
// and enforces the repo's coverage floor (ADR-008: 100% at all times).
//
// Each input profile may cover an overlapping statement set (lang's
// tests instrument eng, cmd's instrument both, …); covergate dedupes
// by source block, taking the maximum hit count, so a statement counts
// as covered when ANY suite reaches it. It prints a per-module table
// and fails (exit 1) when total coverage is below the threshold, naming
// the uncovered blocks — the first maxListed of them, in source order — so
// a CI log says what is missing without the profiles it merged.
//
// Provably-unreachable defensive guards are excluded from the floor by an
// inline `//covergate:allow <reason>` comment on the guard's OPENING line —
// the exclusion travels WITH the code, so inserting or deleting lines above
// a guard never invalidates it (the historical line-keyed allowlist.tsv went
// stale on every refactor above a guard). A reason is mandatory: it is the
// proof the block is unreachable. See design/COVERAGE-ALLOWLIST.10.md.
//
// What the comment excludes is read from the SOURCE, not from where the
// cover tool happens to start a block: the body that opens on the comment's
// line — an `if`, `else`, `for`, function or plain block by its brace, a
// `case` or `default` clause by its colon — provided nothing ever entered
// it, and any block that starts on the line itself (a marked statement).
// The cover tool's own ranges moved in Go 1.27: a block used to start at
// its opening brace, on the guard's line, and now starts at its first
// statement, a line or more below, and is split wherever a comment or a
// blank line interrupts it. Both layouts read the same here.
//
// Usage (normally via `make cover-gate`):
//
//	covergate -threshold 100 -root . coverage/*.xout
package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// osExit is a test seam (design/TEST-SEAMS.10.md); tests swap it to
// observe exit codes without killing the process.
var osExit = os.Exit

const modulePrefix = "github.com/boru-lang/boru/"

// maxListed caps how many uncovered blocks a failing gate names; past it the
// gate says how many more there are.
const maxListed = 50

// pragmaMarker is the inline comment that excludes the never-entered body
// opening on its line, and any uncovered block starting on it, from the
// floor. The text after it is the REQUIRED reason — the proof the guard is
// unreachable; covergate rejects a bare marker.
const pragmaMarker = "//covergate:allow"

// block is one profile entry's statement weight and best-seen hit count.
type block struct {
	stmts int
	count int
}

// mergeProfiles reads cover profiles and dedupes blocks by their
// file:range key, keeping the maximum count. Malformed lines are
// reported as errors — a truncated profile must fail the gate loudly,
// not shrink the denominator.
func mergeProfiles(paths []string) (map[string]block, error) {
	blocks := map[string]block{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("covergate: %w", err)
		}
		if err := mergeReader(bytes.NewReader(data), blocks); err != nil {
			return nil, fmt.Errorf("covergate: %s: %w", path, err)
		}
	}
	return blocks, nil
}

// mergeReader merges one profile stream into blocks.
func mergeReader(r io.Reader, blocks map[string]block) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		// file.go:sl.sc,el.ec numStmts count
		lastSp := strings.LastIndexByte(line, ' ')
		prevSp := -1
		if lastSp > 0 {
			prevSp = strings.LastIndexByte(line[:lastSp], ' ')
		}
		if lastSp < 0 || prevSp < 0 {
			return fmt.Errorf("malformed profile line %q", line)
		}
		stmts, err := strconv.Atoi(line[prevSp+1 : lastSp])
		if err != nil {
			return fmt.Errorf("malformed statement count in %q", line)
		}
		count, err := strconv.Atoi(line[lastSp+1:])
		if err != nil {
			return fmt.Errorf("malformed hit count in %q", line)
		}
		key := line[:prevSp]
		b := blocks[key]
		b.stmts = stmts
		if count > b.count {
			b.count = count
		}
		blocks[key] = b
	}
	return sc.Err()
}

// moduleOf maps an instrumented file path to its reporting bucket
// (the repo module, e.g. "eng/go").
func moduleOf(file string) string {
	rest, ok := strings.CutPrefix(file, modulePrefix)
	if !ok {
		return "other"
	}
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) >= 2 {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

// pragmaKey identifies a source line by instrumented file path and 1-based
// line number — the granularity at which a `//covergate:allow` comment is
// written.
type pragmaKey struct {
	file string
	line int
}

// srcPos is a position in a source file as the cover tool writes one:
// 1-based line and 1-based byte column.
type srcPos struct{ line, col int }

func (a srcPos) before(b srcPos) bool {
	return a.line < b.line || (a.line == b.line && a.col < b.col)
}

// body is one syntactic block, the half-open source region [open, end): a
// brace-delimited statement block from its `{` to its `}`, or a case or
// default clause from its colon to the end of its last statement. What
// makes it a body is that its first statement runs whenever anything in it
// does — so the braces of a `switch` or a `select` are not one: they hold
// clauses, and the first clause says nothing about the others.
type body struct{ open, end srcPos }

// pragma is one `//covergate:allow` comment: the reason it gives, and the
// bodies that open on its line (none, for a comment on a plain statement).
type pragma struct {
	reason string
	bodies []body
}

// blockStart maps a profile block key (file:sl.sc,el.ec) to its file and
// the position its range starts at.
func blockStart(key string) (string, srcPos) {
	i := strings.LastIndexByte(key, ':')
	rng := key[i+1:] // sl.sc,el.ec
	dot := strings.IndexByte(rng, '.')
	line, _ := strconv.Atoi(rng[:dot])
	col, _ := strconv.Atoi(rng[dot+1 : strings.IndexByte(rng, ',')])
	return key[:i], srcPos{line, col}
}

// scanPragmas parses every source file referenced by the merged blocks and
// records the lines whose trailing comment IS a `//covergate:allow` marker,
// with the reason that follows and the bodies that open on that line.
// Detection is comment-token exact (via go/parser), not a substring scan — so
// covergate's own documentation of the marker, and the marker's appearance
// inside string literals, are correctly ignored. A marker with no reason is
// a hard error: an exclusion must carry its proof. Out-of-repo files
// (bucketed "other") hold no pragmas and are skipped.
func scanPragmas(root string, blocks map[string]block) (map[pragmaKey]*pragma, error) {
	files := map[string]struct{}{}
	for key := range blocks {
		files[key[:strings.LastIndexByte(key, ':')]] = struct{}{}
	}
	out := map[pragmaKey]*pragma{}
	for f := range files {
		rel, ok := strings.CutPrefix(f, modulePrefix)
		if !ok {
			continue
		}
		fset := token.NewFileSet()
		af, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(rel)), nil, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("covergate: pragma scan: %w", err)
		}
		// Physical positions, as the cover tool records them: a //line
		// directive moves neither.
		at := func(p token.Pos) srcPos {
			pp := fset.PositionFor(p, false)
			return srcPos{pp.Line, pp.Column}
		}
		marked := false
		for _, cg := range af.Comments {
			for _, c := range cg.List {
				if !strings.HasPrefix(c.Text, pragmaMarker) {
					continue
				}
				line := at(c.Slash).line
				reason := strings.TrimSpace(c.Text[len(pragmaMarker):])
				if reason == "" {
					return nil, fmt.Errorf("covergate: %s:%d: %s needs a reason", f, line, pragmaMarker)
				}
				out[pragmaKey{f, line}] = &pragma{reason: reason}
				marked = true
			}
		}
		if !marked {
			continue
		}
		// The bodies that open on a marked line. A parent is visited before
		// its children, so a switch or select has named its braces by the
		// time they come up.
		clauseHolder := map[*ast.BlockStmt]bool{}
		ast.Inspect(af, func(n ast.Node) bool {
			var open, end token.Pos
			switch n := n.(type) {
			case *ast.SwitchStmt:
				clauseHolder[n.Body] = true
				return true
			case *ast.TypeSwitchStmt:
				clauseHolder[n.Body] = true
				return true
			case *ast.SelectStmt:
				clauseHolder[n.Body] = true
				return true
			case *ast.BlockStmt:
				if clauseHolder[n] {
					return true
				}
				open, end = n.Lbrace, n.Rbrace
			case *ast.CaseClause:
				open, end = n.Colon, n.End()
			case *ast.CommClause:
				open, end = n.Colon, n.End()
			default:
				return true
			}
			if p, ok := out[pragmaKey{f, at(open).line}]; ok {
				p.bodies = append(p.bodies, body{at(open), at(end)})
			}
			return true
		})
	}
	return out, nil
}

// tally aggregates merged blocks into per-module and total counters.
type tally struct{ covered, total int }

// exclusions reports how the pragmas interacted with the merged blocks: how
// many statements (across how many blocks) they removed from the denominator,
// and the pragma LINES that excluded nothing — because what they mark is
// covered (the guard became reachable, so remove the pragma), or because
// they mark no profiled block at all (stale). Both are surfaced so the
// exclusions cannot silently rot. With them come the blocks the floor still
// counts that no profile reached, for a failing gate to name.
type exclusions struct {
	stmts      int      // statements excluded from the denominator
	blocks     int      // number of profiled blocks excluded
	nowCovered []string // pragma lines whose marked code is covered
	stale      []string // pragma lines that mark no profiled block
	missed     []string // keys of the counted blocks nothing reached, in source order
}

// placed is a merged block with its key and the position its range starts at.
type placed struct {
	key   string
	start srcPos
	block
}

// tallyModules aggregates merged blocks into per-module and total counters,
// leaving out what the pragmas exclude. A `//covergate:allow` on a line
// excludes two things, and only blocks that are UNCOVERED:
//
//   - every block inside a body that opens on the line, when nothing entered
//     that body — its first block, in source order, has no hit. A body that
//     WAS entered is left whole in the count: the guard is reachable, and
//     the pragma must not hide whatever it left uncovered deeper in.
//   - every block that starts on the line: the marked statement of a pragma
//     that sits on a plain statement, and, in the cover tool's layout before
//     Go 1.27, the body block itself, which started at its brace.
//
// A covered block that shares the line (the block that REACHES an
// `if guard {`) is counted normally, so line granularity never over-excludes
// real coverage. A pragma that excluded nothing is reported: now covered
// (graduate it) if it marks some profiled block, stale if it marks none.
func tallyModules(blocks map[string]block, pragmas map[pragmaKey]*pragma) (map[string]tally, tally, exclusions) {
	byFile := map[string][]placed{}
	for key, b := range blocks {
		file, start := blockStart(key)
		byFile[file] = append(byFile[file], placed{key, start, b})
	}
	for _, bs := range byFile {
		sort.Slice(bs, func(i, j int) bool { return bs[i].start.before(bs[j].start) })
	}

	var ex exclusions
	excluded := map[string]bool{} // block keys a pragma removed
	exclude := func(b placed) bool {
		if b.count != 0 {
			return false
		}
		excluded[b.key] = true
		return true
	}
	for pk, p := range pragmas {
		bs := byFile[pk.file]
		guarded, marks := false, false
		for _, b := range bs {
			if b.start.line == pk.line {
				marks = true
				guarded = exclude(b) || guarded
			}
		}
		for _, bd := range p.bodies {
			// The blocks inside the body: bs is in source order, so they
			// are one run, and the body's entry is whatever starts where
			// the run does.
			lo := sort.Search(len(bs), func(i int) bool { return !bs[i].start.before(bd.open) })
			hi := sort.Search(len(bs), func(i int) bool { return !bs[i].start.before(bd.end) })
			if lo >= hi {
				continue
			}
			marks = true
			entered := false
			for _, b := range bs[lo:hi] {
				entered = entered || (b.start == bs[lo].start && b.count != 0)
			}
			if entered {
				continue // nothing in it is excluded on this pragma's word
			}
			for _, b := range bs[lo:hi] {
				guarded = exclude(b) || guarded
			}
		}
		if guarded {
			continue
		}
		loc := fmt.Sprintf("%s:%d", pk.file, pk.line)
		if marks {
			ex.nowCovered = append(ex.nowCovered, loc)
		} else {
			ex.stale = append(ex.stale, loc)
		}
	}
	sort.Strings(ex.nowCovered)
	sort.Strings(ex.stale)

	perModule := map[string]tally{}
	var all tally
	for key, b := range blocks {
		if excluded[key] {
			ex.stmts += b.stmts
			ex.blocks++
			continue
		}
		m := moduleOf(key[:strings.LastIndexByte(key, ':')])
		t := perModule[m]
		t.total += b.stmts
		all.total += b.stmts
		if b.count > 0 {
			t.covered += b.stmts
			all.covered += b.stmts
		} else if b.stmts > 0 {
			ex.missed = append(ex.missed, key)
		}
		perModule[m] = t
	}
	sort.Slice(ex.missed, func(i, j int) bool {
		fi, si := blockStart(ex.missed[i])
		fj, sj := blockStart(ex.missed[j])
		if fi != fj {
			return fi < fj
		}
		return si.before(sj)
	})
	return perModule, all, ex
}

func pct(t tally) float64 {
	if t.total == 0 {
		return 100
	}
	return 100 * float64(t.covered) / float64(t.total)
}

// run executes the gate and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("covergate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	threshold := fs.Float64("threshold", 100, "minimum total coverage percentage")
	root := fs.String("root", ".", "repository root for resolving //covergate:allow pragmas in source")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() == 0 {
		fmt.Fprintln(stderr, "covergate: no profiles given (usage: covergate [-threshold N] [-root DIR] profile...)")
		return 2
	}
	blocks, err := mergeProfiles(fs.Args())
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	pragmas, err := scanPragmas(*root, blocks)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	perModule, all, ex := tallyModules(blocks, pragmas)

	names := make([]string, 0, len(perModule))
	for m := range perModule {
		names = append(names, m)
	}
	sort.Strings(names)
	for _, m := range names {
		t := perModule[m]
		fmt.Fprintf(stdout, "%-20s %6.1f%%  (%d/%d stmts)\n", m, pct(t), t.covered, t.total)
	}
	fmt.Fprintf(stdout, "%-20s %6.1f%%  (%d/%d stmts)\n", "TOTAL", pct(all), all.covered, all.total)
	if len(pragmas) > 0 {
		fmt.Fprintf(stdout, "allowlisted (excluded): %d statements across %d blocks\n", ex.stmts, ex.blocks)
	}

	// A stale or now-covered pragma is a soft failure: it must be removed
	// (the guard is gone or moved off the line) or graduated (the guard is
	// now reachable, so cover it and drop the pragma). Keeping the
	// exclusions honest is the whole point of the mechanism.
	for _, k := range ex.nowCovered {
		fmt.Fprintf(stderr, "covergate: guard marked %s is now covered — remove the pragma: %s\n", pragmaMarker, k)
	}
	for _, k := range ex.stale {
		fmt.Fprintf(stderr, "covergate: %s on a line that marks no profiled block (stale) — remove it: %s\n", pragmaMarker, k)
	}
	if len(ex.nowCovered) > 0 || len(ex.stale) > 0 {
		return 1
	}

	if pct(all) < *threshold {
		fmt.Fprintf(stderr, "covergate: FAIL — total %.1f%% is below the %.1f%% floor (%d statements uncovered)\n",
			pct(all), *threshold, all.total-all.covered)
		for i, key := range ex.missed {
			if i == maxListed {
				fmt.Fprintf(stderr, "covergate: … and %d more uncovered blocks\n", len(ex.missed)-maxListed)
				break
			}
			fmt.Fprintf(stderr, "covergate: uncovered %s (%d stmts)\n", strings.TrimPrefix(key, modulePrefix), blocks[key].stmts)
		}
		return 1
	}
	fmt.Fprintf(stdout, "covergate: PASS (floor %.1f%%, %d statements allowlisted)\n", *threshold, ex.stmts)
	return 0
}

func main() {
	osExit(run(os.Args[1:], os.Stdout, os.Stderr))
}
