package sqlite

import (
	"errors"
	"strings"

	core "github.com/boru-lang/boru/core/go"
)

// ErrClosed is the error a store answers once its host has closed it.
var ErrClosed = errors.New("sqlite: the store is closed")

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

// quoteIdent quotes a SQL identifier with backticks. Backticks rather
// than the SQL-standard double quotes because of SQLite's legacy
// double-quoted-string fallback: a double-quoted name that matches no
// column is silently reinterpreted as a string literal, so a typo'd
// column in a where clause matches every row instead of erroring.
// Backtick-quoted names are always identifiers — an unknown column is
// a hard "no such column" error.
func quoteIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// joinQuoted joins identifiers with commas, each quoted.
func joinQuoted(names []string) string {
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = quoteIdent(n)
	}
	return strings.Join(parts, ", ")
}

// placeholders answers n parameter placeholders, joined with commas.
func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}
