package native

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
)

// tabnasConcurrentSrcs holds, for each format kind, a document the kind
// parses and one it refuses — "" where the kind refuses nothing (CSV and
// Markdown read any text). The INI document declares a section twice,
// which is what reaches the set of declared sections.
var tabnasConcurrentSrcs = map[string][2]string{
	"ini":      {"[a]\nx = 1\n[b.c]\ny = true\n[a]\nz = 2\n", "[a\nx = 1\n"},
	"json":     {`{"a": [1, 2, {"b": "c"}]}`, `{"a": [1, 2`},
	"jsonic":   {`a: [1, 2, {b: c}]`, `a: ]`},
	"json5":    {"{a: [1, 2, {b: 'c'}], // c\n}", `{a: [1, 2`},
	"jsonc":    {`{"a": [1, 2, {"b": "c"}] /* c */}`, `{"a": [1, 2`},
	"csv":      {"a,b\n1,2\n3,4\n", ""},
	"toml":     {"[a]\nx = 1\n[b.c]\ny = true\n", "[a\nx = 1\n"},
	"yaml":     {"a:\n  - 1\n  - b: c\nd: &x {e: f}\ng: *x\n", "a: [1, 2\n"},
	"xml":      {`<a x="1"><b>c</b><d/></a>`, `<a><b></a>`},
	"zon":      {`.{ .a = 1, .b = .{ .c = "d" } }`, `.{ .a = `},
	"markdown": {"# h\n\ntext *em* `code`\n\n- a\n- b\n", ""},
	"feed":     {`<rss version="2.0"><channel><title>t</title><item><title>i</title></item></channel></rss>`, `<rss><channel>`},
}

// concurrentKinds is each format kind with its two documents, less the
// kinds whose parser shares a parse's state today.
func concurrentKinds(t *testing.T) []TabnasKind {
	t.Helper()
	var kinds []TabnasKind
	for _, k := range TabnasKinds() {
		if _, ok := tabnasConcurrentSrcs[k.Name]; !ok {
			t.Errorf("%s: no documents to parse concurrently", k.Name)
			continue
		}
		if k.Name == "yaml" {
			// NUR556: tabnas/yaml keeps a parse's state where every parse
			// shares it. It joins once its fixed release is consumed.
			continue
		}
		kinds = append(kinds, k)
	}
	return kinds
}

// parseOnEight runs eight goroutines at once, each parsing the document
// its index picks twenty-five times and holding every parse to check.
func parseOnEight(k TabnasKind, pick func(g int) string, check func(src string, v any, err error) error) error {
	errs := make([]error, 8)
	var wg sync.WaitGroup
	for g := range errs {
		wg.Go(func() {
			src := pick(g)
			for range 25 {
				v, err := k.Parse(src, nil)
				if err := check(src, v, err); err != nil {
					errs[g] = fmt.Errorf("goroutine %d: %w", g, err)
					return
				}
			}
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// parseResult is one parse's answer, held whole so a check reads both.
type parseResult struct {
	v   any
	err error
}

// TestTabnasKindsParseConcurrently parses each format kind on eight
// goroutines at once, as two lang instances on two goroutines do, and
// holds every parse to the value one parse alone gives. Under the race
// detector (the daily race-modules lane) it also fails on state two
// parses share: tabnas/ini v0.5.2 kept the sections a parse had declared
// on the one parser every parse used, and two parses at once ended the
// process with a concurrent map write.
func TestTabnasKindsParseConcurrently(t *testing.T) {
	for _, k := range concurrentKinds(t) {
		src := tabnasConcurrentSrcs[k.Name][0]
		want, err := k.Parse(src, nil)
		if err != nil {
			t.Fatalf("%s: a parse alone refused %q: %v", k.Name, src, err)
		}
		err = parseOnEight(k, func(int) string { return src }, func(_ string, v any, err error) error {
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(v, want) {
				return fmt.Errorf("parsed %#v, alone %#v", v, want)
			}
			return nil
		})
		if err != nil {
			t.Errorf("%s: %v", k.Name, err)
		}
	}
}

// TestTabnasKindsRefuseConcurrently is its pair: a refused document
// parsed on four goroutines while the kind's good document is parsed on
// four more. Every refusal is the one a parse alone gives, and every good
// parse still gives its value: a parse that fails part-way leaves nothing
// behind for another.
func TestTabnasKindsRefuseConcurrently(t *testing.T) {
	for _, k := range concurrentKinds(t) {
		srcs := tabnasConcurrentSrcs[k.Name]
		if srcs[1] == "" {
			continue // the kind refuses no text
		}
		want := map[string]parseResult{}
		for _, src := range srcs {
			v, err := k.Parse(src, nil)
			want[src] = parseResult{v, err}
		}
		if want[srcs[0]].err != nil || want[srcs[1]].err == nil {
			t.Fatalf("%s: alone, %q gave %v and %q gave %v", k.Name, srcs[0], want[srcs[0]].err, srcs[1], want[srcs[1]].err)
		}
		err := parseOnEight(k, func(g int) string { return srcs[g%2] }, func(src string, v any, err error) error {
			w := want[src]
			if (err == nil) != (w.err == nil) || (err != nil && err.Error() != w.err.Error()) {
				return fmt.Errorf("%q: refused with %v, alone %v", src, err, w.err)
			}
			if err == nil && !reflect.DeepEqual(v, w.v) {
				return fmt.Errorf("%q: parsed %#v, alone %#v", src, v, w.v)
			}
			return nil
		})
		if err != nil {
			t.Errorf("%s: %v", k.Name, err)
		}
	}
}
