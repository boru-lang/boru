package lang_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/boru-lang/boru/lang/go"
)

// sqlOpeners counts the goroutines database/sql keeps for an open
// database, one per database until it is closed.
func sqlOpeners() int {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			return strings.Count(string(buf[:n]), "database/sql.(*DB).connectionOpener")
		}
		buf = make([]byte, 2*len(buf))
	}
}

// A language a host builds opens no database, and starts no goroutine,
// for its table store until a program stores a table or runs a query:
// the store (praxis/sqlite/go) opens its database on first use. Before
// it did, every New opened one, whose goroutine lived for the process.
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
	if after := sqlOpeners(); after != before {
		t.Fatalf("20 languages: %d database goroutines, want %d", after, before)
	}
}
