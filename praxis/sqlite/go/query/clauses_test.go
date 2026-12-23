package query

import (
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// ========================
// Direct unit tests for query.go internal functions
// ========================

func TestBuildWhereClauseEmpty(t *testing.T) {
	cond := core.NewList([]core.Value{})
	clause, err := buildWhereClause(cond, "where")
	if err != nil {
		t.Fatal(err)
	}
	if clause != "1=1" {
		t.Errorf("expected '1=1', got %q", clause)
	}
}

func TestBuildWhereClauseSimpleEq(t *testing.T) {
	cond := core.NewList([]core.Value{core.NewAtom("name"), core.NewAtom("eq"), core.NewString("alice")})
	clause, err := buildWhereClause(cond, "where")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "=") || !strings.Contains(clause, "alice") {
		t.Errorf("expected SQL with = and alice, got %q", clause)
	}
}

func TestBuildWhereClauseLtGteLteNeq(t *testing.T) {
	tests := []struct {
		op    string
		sqlOp string
	}{
		{"lt", "<"},
		{"gte", ">="},
		{"lte", "<="},
		{"neq", "!="},
		{"gt", ">"},
		{"like", "LIKE"},
	}
	for _, tt := range tests {
		cond := core.NewList([]core.Value{core.NewAtom("age"), core.NewAtom(tt.op), core.NewInteger(25)})
		clause, err := buildWhereClause(cond, "where")
		if err != nil {
			t.Errorf("op %s: %v", tt.op, err)
			continue
		}
		if !strings.Contains(clause, tt.sqlOp) {
			t.Errorf("op %s: expected %q in clause %q", tt.op, tt.sqlOp, clause)
		}
	}
}

func TestBuildWhereClauseIsNull(t *testing.T) {
	cond := core.NewList([]core.Value{core.NewAtom("name"), core.NewAtom("is"), core.NewAtom("null")})
	clause, err := buildWhereClause(cond, "where")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "IS NULL") {
		t.Errorf("expected IS NULL, got %q", clause)
	}
}

func TestBuildWhereClauseIsNotNull(t *testing.T) {
	cond := core.NewList([]core.Value{core.NewAtom("name"), core.NewAtom("is"), core.NewAtom("not"), core.NewAtom("null")})
	clause, err := buildWhereClause(cond, "where")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "IS NOT NULL") {
		t.Errorf("expected IS NOT NULL, got %q", clause)
	}
}

func TestBuildWhereClauseBetween(t *testing.T) {
	cond := core.NewList([]core.Value{core.NewAtom("age"), core.NewAtom("between"), core.NewInteger(20), core.NewInteger(30)})
	clause, err := buildWhereClause(cond, "where")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "BETWEEN") {
		t.Errorf("expected BETWEEN, got %q", clause)
	}
}

func TestBuildWhereClauseIn(t *testing.T) {
	inList := core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2), core.NewInteger(3)})
	cond := core.NewList([]core.Value{core.NewAtom("id"), core.NewAtom("in"), inList})
	clause, err := buildWhereClause(cond, "where")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "IN") {
		t.Errorf("expected IN, got %q", clause)
	}
}

func TestBuildWhereClauseNotIn(t *testing.T) {
	inList := core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)})
	cond := core.NewList([]core.Value{core.NewAtom("id"), core.NewAtom("not"), core.NewAtom("in"), inList})
	clause, err := buildWhereClause(cond, "where")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "NOT IN") {
		t.Errorf("expected NOT IN, got %q", clause)
	}
}

func TestBuildWhereClauseNotBetween(t *testing.T) {
	cond := core.NewList([]core.Value{core.NewAtom("age"), core.NewAtom("not"), core.NewAtom("between"), core.NewInteger(20), core.NewInteger(30)})
	clause, err := buildWhereClause(cond, "where")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "NOT BETWEEN") {
		t.Errorf("expected NOT BETWEEN, got %q", clause)
	}
}

func TestBuildWhereClauseAndOr(t *testing.T) {
	cond := core.NewList([]core.Value{
		core.NewAtom("age"), core.NewAtom("gt"), core.NewInteger(20),
		core.NewAtom("and"),
		core.NewAtom("name"), core.NewAtom("eq"), core.NewString("alice"),
	})
	clause, err := buildWhereClause(cond, "where")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "AND") {
		t.Errorf("expected AND, got %q", clause)
	}
}

func TestBuildWhereClauseCollate(t *testing.T) {
	cond := core.NewList([]core.Value{
		core.NewAtom("name"), core.NewAtom("eq"), core.NewString("alice"), core.NewAtom("collate"), core.NewAtom("nocase"),
	})
	clause, err := buildWhereClause(cond, "where")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "COLLATE NOCASE") {
		t.Errorf("expected COLLATE NOCASE, got %q", clause)
	}
}

func TestBuildWhereClauseNotPrefix(t *testing.T) {
	// not [sub-condition]
	sub := core.NewList([]core.Value{core.NewAtom("age"), core.NewAtom("gt"), core.NewInteger(20)})
	cond := core.NewList([]core.Value{core.NewAtom("not"), sub})
	clause, err := buildWhereClause(cond, "where")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "NOT (") {
		t.Errorf("expected NOT (...), got %q", clause)
	}
}

func TestBuildWhereClauseSubgroup(t *testing.T) {
	// [[age gt 20] and name eq "alice"]
	sub := core.NewList([]core.Value{core.NewAtom("age"), core.NewAtom("gt"), core.NewInteger(20)})
	cond := core.NewList([]core.Value{sub, core.NewAtom("and"), core.NewAtom("name"), core.NewAtom("eq"), core.NewString("alice")})
	clause, err := buildWhereClause(cond, "where")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "(") {
		t.Errorf("expected parenthesized subgroup, got %q", clause)
	}
}

// A Boolean in a condition, and the words true and false a clause list
// holds unevaluated, are the 1 and 0 the store keeps a Boolean as.
func TestBuildWhereClauseValueBoolNone(t *testing.T) {
	for _, c := range []struct {
		val  core.Value
		want string
	}{
		{core.NewBoolean(true), "`active` = 1"},
		{core.NewBoolean(false), "`active` = 0"},
		{core.NewWord("true"), "`active` = 1"},
		{core.NewWord("false"), "`active` = 0"},
		{core.NewWord("yes"), "`active` = 'yes'"},
	} {
		cond := core.NewList([]core.Value{core.NewAtom("active"), core.NewAtom("eq"), c.val})
		clause, err := buildWhereClause(cond, "where")
		if err != nil {
			t.Fatal(err)
		}
		if clause != c.want {
			t.Errorf("%s: got %q, want %q", core.CanonValue(c.val), clause, c.want)
		}
	}
}

// ========================
// buildJoinCondition tests
// ========================

func TestBuildJoinConditionSimple(t *testing.T) {
	cond := core.NewList([]core.Value{core.NewAtom("id"), core.NewAtom("eq"), core.NewAtom("dept_id")})
	clause, err := buildJoinCondition(cond)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "=") {
		t.Errorf("expected = in join condition, got %q", clause)
	}
}

func TestBuildJoinConditionDotQualified(t *testing.T) {
	cond := core.NewList([]core.Value{core.NewString("a.id"), core.NewAtom("eq"), core.NewString("b.id")})
	clause, err := buildJoinCondition(cond)
	if err != nil {
		t.Fatal(err)
	}
	// quoteJoinCol should split on dot
	if !strings.Contains(clause, ".") {
		t.Errorf("expected dot-qualified columns in join condition, got %q", clause)
	}
}

func TestBuildJoinConditionMultipleWithAnd(t *testing.T) {
	cond := core.NewList([]core.Value{
		core.NewAtom("id"), core.NewAtom("eq"), core.NewAtom("fk"),
		core.NewAtom("and"),
		core.NewAtom("type"), core.NewAtom("eq"), core.NewAtom("kind"),
	})
	clause, err := buildJoinCondition(cond)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "AND") {
		t.Errorf("expected AND, got %q", clause)
	}
}

func TestBuildJoinConditionEmpty(t *testing.T) {
	cond := core.NewList([]core.Value{})
	clause, err := buildJoinCondition(cond)
	if err != nil {
		t.Fatal(err)
	}
	if clause != "1=1" {
		t.Errorf("expected '1=1', got %q", clause)
	}
}

func TestQuoteJoinCol(t *testing.T) {
	// Simple name
	if got := quoteJoinCol("name"); !strings.Contains(got, "name") {
		t.Errorf("expected 'name' in result, got %q", got)
	}
	// Dot-qualified
	got := quoteJoinCol("people.id")
	if !strings.Contains(got, ".") {
		t.Errorf("expected dot in result, got %q", got)
	}
}

// ========================
// buildOrderClause tests
// ========================

func TestBuildOrderClauseSimple(t *testing.T) {
	cols := core.NewList([]core.Value{core.NewAtom("name")})
	clause, err := buildOrderClause(cols)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "name") {
		t.Errorf("expected 'name', got %q", clause)
	}
}

func TestBuildOrderClauseDesc(t *testing.T) {
	cols := core.NewList([]core.Value{core.NewAtom("age"), core.NewAtom("desc")})
	clause, err := buildOrderClause(cols)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "DESC") {
		t.Errorf("expected DESC, got %q", clause)
	}
}

func TestBuildOrderClauseNullsFirst(t *testing.T) {
	cols := core.NewList([]core.Value{core.NewAtom("score"), core.NewAtom("asc"), core.NewAtom("nulls"), core.NewAtom("first")})
	clause, err := buildOrderClause(cols)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "NULLS FIRST") {
		t.Errorf("expected NULLS FIRST, got %q", clause)
	}
}

func TestBuildOrderClauseCollateNocase(t *testing.T) {
	cols := core.NewList([]core.Value{core.NewAtom("name"), core.NewAtom("collate"), core.NewAtom("nocase"), core.NewAtom("asc")})
	clause, err := buildOrderClause(cols)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "COLLATE NOCASE") {
		t.Errorf("expected COLLATE NOCASE, got %q", clause)
	}
}

func TestBuildOrderClausePositional(t *testing.T) {
	cols := core.NewList([]core.Value{core.NewInteger(1), core.NewInteger(2)})
	clause, err := buildOrderClause(cols)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, "1") || !strings.Contains(clause, "2") {
		t.Errorf("expected positional 1,2, got %q", clause)
	}
}

func TestBuildOrderClauseMultiple(t *testing.T) {
	cols := core.NewList([]core.Value{core.NewAtom("city"), core.NewAtom("asc"), core.NewAtom("name"), core.NewAtom("desc")})
	clause, err := buildOrderClause(cols)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(clause, ",") {
		t.Errorf("expected comma-separated, got %q", clause)
	}
}
