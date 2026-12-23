package sqlite

import (
	"errors"
	"strings"

	core "github.com/boru-lang/boru/core/go"
)

// ErrClosed is the error a store answers once its host has closed it.
var ErrClosed = errors.New("sqlite: the store is closed")

// FieldType answers the type a record's field declares: the type the
// column a stored table gives the field is made for, and the type a
// query's answer reads the column back as. A field holds a type value,
// and a type literal is the type itself, so its type is the node it
// stands for (core.TypeNodeOf), not its Parent: Integer's Parent is
// Number, and reading that made an Integer field a REAL column that read
// back Floats. A carrier's type is the one it carries, which TypeNodeOf
// answers too. A field that holds a value declares that value's type.
//
// boru:query (praxis/sqlite/go/query) types an aggregate's answer from
// the type its column declares, read the same way.
func FieldType(v core.Value) *core.Type {
	if v.Data() == nil {
		return core.TypeNodeOf(v)
	}
	return v.Parent()
}

// columnType maps a field's type to the SQLite column type a stored
// table gives it.
func columnType(t *core.Type) string {
	switch {
	case t.ConformsTo(core.TInteger):
		return "INTEGER"
	case t.ConformsTo(core.TFloat):
		return "REAL"
	case t.ConformsTo(core.TNumber):
		return "REAL"
	case t.ConformsTo(core.TBoolean):
		return "INTEGER"
	default:
		return "TEXT"
	}
}

// QuoteIdent quotes name as an SQL identifier, as the store quotes the
// tables and columns it makes, and as boru:query quotes every name it
// writes into a query (praxis/sqlite/go/query). A backtick in the name is
// doubled. It quotes with backticks rather than the SQL-standard double
// quotes because of SQLite's legacy double-quoted-string fallback: a
// double-quoted name that matches no column is silently reinterpreted as a
// string literal, so a typo'd column in a where clause matches every row
// instead of erroring. Backtick-quoted names are always identifiers — an
// unknown column is a hard "no such column" error.
func QuoteIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// joinQuoted joins identifiers with commas, each quoted.
func joinQuoted(names []string) string {
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = QuoteIdent(n)
	}
	return strings.Join(parts, ", ")
}

// placeholders answers n parameter placeholders, joined with commas.
func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}
