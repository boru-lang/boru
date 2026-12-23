package native

import "strings"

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
