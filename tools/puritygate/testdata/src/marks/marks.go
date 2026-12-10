// Package marks holds the cache marks the analyser accepts and those it
// refuses.
package marks

import "sync"

// A mark on the line above the declaration, with its reason.
//
//puritygate:cache each key's entry is a function of the key alone
var memo sync.Map

var memo2 = map[string]int{} //puritygate:cache each key's entry is a function of the key alone

var memo3 int //puritygate:cache	a reason after a tab

// A mark at a line's end marks that line's variable, not the next one.
var memo5 = map[string]int{} //puritygate:cache each key's entry is a function of the key alone
var next int

var (
	//puritygate:cache a spec in a group is marked where it stands
	memo4    = map[string]int{}
	unmarked int
)

//puritygate:cache nothing writes this after initialisation, so the mark says something false
var stale = map[string]int{"a": 1} // want `stale is marked as a cache, but nothing writes it after initialisation: drop the mark`

/* want `a cache mark carries its reason` */ //puritygate:cache
var bare int

/* want `a cache mark carries its reason` */ //puritygate:cachex
var glued int

/* want `a cache mark stands on a package-level variable's declaration, or on the line above it` */ //puritygate:cache a group is marked on its specs
var (
	grouped int
)

func lookup(k string) int {
	/* want `a cache mark stands on a package-level variable's declaration` */ //puritygate:cache a local is no cache
	var local int
	if v, ok := memo.Load(k); ok {
		return v.(int)
	}
	memo.Store(k, len(k))
	memo2[k] = len(k)
	memo3++
	memo4[k] = len(k)
	memo5[k] = len(k)
	next++     // want `writes package-level variable next after initialisation`
	unmarked++ // want `writes package-level variable unmarked after initialisation`
	bare++     // want `writes package-level variable bare after initialisation`
	glued++    // want `writes package-level variable glued after initialisation`
	grouped++  // want `writes package-level variable grouped after initialisation`
	return local + stale[k]
}
