// Package shared writes package-level variables in every way the analyser
// refuses after initialisation, beside the writes it lets pass.
package shared

import (
	"regexp"
	"slices"
	"sync"
	"sync/atomic"

	core "github.com/boru-lang/boru/core/go"
)

var (
	counter int
	table   = map[string]int{}
	list    = []int{0}
	point   struct{ X, Y int }
	ptr     = new(int)
	mu      sync.Mutex
	hits    atomic.Int64
	tbl     = registry{m: map[string]int{}}
	re      = regexp.MustCompile(`a+`)
	buf     = make([]int, 4, 8)
)

// holder holds a pointer behind an interface.
var holder any = &cell{}

type registry struct{ m map[string]int }

type cell struct{ X int }

func (t *registry) add(k string)    { t.m[k] = 1 }
func (t registry) get(k string) int { return t.m[k] }

// What initialisation does is allowed: a variable's initialiser and the
// body of an init function.
var seeded = func() map[string]int { return map[string]int{"a": 1} }()

func init() {
	counter = 1
	table["a"] = 1
	tbl.add("a")
	mu.Lock()
	mu.Unlock()
	go func() {
		counter = 2 // want `writes package-level variable counter after initialisation: a pure word shares no state across the process`
	}()
}

// A function literal in an initialiser may run later: the analyser holds
// it to the rule even when it runs at once.
var initial = func() int {
	counter = 3 // want `writes package-level variable counter after initialisation`
	return counter
}()

func writes(k string) {
	counter = 2             // want `writes package-level variable counter after initialisation`
	counter++               // want `writes package-level variable counter after initialisation`
	counter += 2            // want `writes package-level variable counter after initialisation`
	table[k] = 1            // want `writes package-level variable table after initialisation`
	list[0] = 1             // want `writes package-level variable list after initialisation`
	point.X = 1             // want `writes package-level variable point after initialisation`
	*ptr = 1                // want `writes package-level variable ptr after initialisation`
	(seeded)["b"] = 2       // want `writes package-level variable seeded after initialisation`
	core.Shared = 1         // want `writes package-level variable Shared after initialisation`
	_ = &counter            // want `takes the address of package-level variable counter after initialisation`
	delete(table, k)        // want `delete writes package-level variable table after initialisation`
	clear(list)             // want `clear writes package-level variable list after initialisation`
	copy(list, []int{1})    // want `copy writes package-level variable list after initialisation`
	copy(buf[1:], list)     // want `copy writes package-level variable buf after initialisation`
	_ = append(buf, 1)      // want `append can write the array of package-level variable buf after initialisation`
	_ = append(buf[:1], 2)  // want `append can write the array of package-level variable buf after initialisation`
	holder.(*cell).X = 1    // want `writes package-level variable holder after initialisation`
	for counter = range 3 { // want `writes package-level variable counter after initialisation`
	}
	for _, list[0] = range []int{1} { // want `writes package-level variable list after initialisation`
	}
	mu.Lock()         // want `calls Mutex.Lock on package-level variable mu after initialisation`
	defer mu.Unlock() // want `calls Mutex.Unlock on package-level variable mu after initialisation`
	hits.Add(1)       // want `calls Int64.Add on package-level variable hits after initialisation`
	_ = hits.Load()   // want `calls Int64.Load on package-level variable hits after initialisation`
	tbl.add(k)        // want `takes the address of, to call add on, package-level variable tbl after initialisation`
	add := tbl.add    // want `takes the address of, to call add on, package-level variable tbl after initialisation`
	add(k)
	counter, list[0] = 1, 2 // want `writes package-level variable counter` `writes package-level variable list`
}

// The near misses: reads, a local that shadows a package-level variable,
// a local map, a method with a value receiver, a method of a variable
// that holds a pointer, and appends onto a copy and onto a clipped slice,
// which cannot write the variable's array. The last write is through a
// pointer a function returns, which the analyser does not see (calls.go,
// Calls).
func reads(k string) int {
	n := counter + table[k] + list[0] + point.X + *ptr + core.Shared + tbl.get(k)
	_ = re.MatchString(k)
	for _, v := range table {
		n += v
	}
	counter := 1
	counter++
	local := map[string]int{}
	local[k] = n
	delete(local, k)
	p := &n
	*p = counter
	grown := append([]int(nil), buf...)
	grown = append(grown, 1)
	_ = append(slices.Clip(buf), grown...)
	pointTo().X = n
	return n
}

func pointTo() *struct{ X, Y int } { return &point } // want `takes the address of package-level variable point after initialisation`
