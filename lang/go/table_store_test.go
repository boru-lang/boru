package lang_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/boru-lang/boru/lang/go"
)

// sqlOpeners answers the ids of the goroutines database/sql keeps for an
// open database, one per database from its opening to its close. Go gives
// no two goroutines one id, so a goroutine an opening starts has an id
// that no earlier goroutine had.
func sqlOpeners() map[string]bool {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			ids := map[string]bool{}
			for g := range strings.SplitSeq(string(buf[:n]), "\n\n") {
				if f := strings.Fields(g); len(f) > 1 && strings.Contains(g, "database/sql.(*DB).connectionOpener") {
					ids[f[1]] = true
				}
			}
			return ids
		}
		buf = make([]byte, 2*len(buf))
	}
}

// A language a host builds opens no database, and starts no goroutine,
// for its table store until a program stores a table or runs a query:
// the store (praxis/sqlite/go) opens its database on first use. Before
// it did, every New opened one, whose goroutine lived for the process.
// The test looks for a database goroutine that was not running before,
// not at how many there are: a database closed earlier ends its goroutine
// when the scheduler gets to it, which can be while the languages are
// built, and a count that went down then failed the test.
func TestNewStartsNoDatabaseGoroutine(t *testing.T) {
	before := sqlOpeners()
	for range 20 {
		b, err := lang.New()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := b.Run("1 add 2"); err != nil {
			t.Fatal(err)
		}
	}
	for id := range sqlOpeners() {
		if !before[id] {
			t.Fatalf("20 languages started a database goroutine (goroutine %s)", id)
		}
	}
}
