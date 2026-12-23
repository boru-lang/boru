package query

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
)

// Seam-6 coverage for the handlers' error arms (words.go;
// design/TEST-SEAMS.10.md).

func seam6c2Table() core.Value {
	fields := core.NewOrderedMap()
	fields.Set("a", core.NewTypeLiteral(core.TInteger))
	row := core.NewOrderedMap()
	row.Set("a", core.NewInteger(1))
	return core.NewValueRaw(core.TTable, core.TableData{
		Record: core.RecordTypeInfo{Fields: fields},
		Rows:   []core.Value{core.NewMap(row)},
	})
}

func TestSeam6C2FromNameHandlerArms(t *testing.T) {
	r := testRegistry(t)

	// Non-atom table name.
	_, err := fromNameHandler([]core.Value{core.NewInteger(1), core.NewInteger(2)}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "from:") {
		t.Fatalf("expected from name-coercion error, got %v", err)
	}

	// Valid table but a non-coercible upstream builder.
	r.ContextSet("tbl", seam6c2Table())
	_, err = fromNameHandler([]core.Value{core.NewAtom("tbl"), core.NewInteger(2)}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "not a table or query") {
		t.Fatalf("expected builder coercion error, got %v", err)
	}

	// Positive pair: a select builder upstream succeeds.
	sel := wrapQB(newSelectBuilder(r, nil))
	out, err := fromNameHandler([]core.Value{core.NewAtom("tbl"), sel}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("expected wrapped builder, got %v / %v", out, err)
	}
}

func TestSeam6C2FromValueHandlerArms(t *testing.T) {
	r := testRegistry(t)

	// Source not coercible at all.
	_, err := fromValueHandler([]core.Value{core.NewInteger(1), core.NewInteger(2)}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "not a table or query") {
		t.Fatalf("expected source coercion error, got %v", err)
	}

	// A builder with no FROM table is not a usable source.
	empty := wrapQB(QueryBuilder{})
	_, err = fromValueHandler([]core.Value{empty, core.NewInteger(2)}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "value is not a table") {
		t.Fatalf("expected no-source error, got %v", err)
	}

	// Valid source but a non-coercible upstream builder.
	_, err = fromValueHandler([]core.Value{seam6c2Table(), core.NewInteger(2)}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "not a table or query") {
		t.Fatalf("expected upstream coercion error, got %v", err)
	}

	// Positive pair: table source + select builder.
	sel := wrapQB(newSelectBuilder(r, nil))
	out, err := fromValueHandler([]core.Value{seam6c2Table(), sel}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("expected wrapped builder, got %v / %v", out, err)
	}
	qb, err2 := toQueryBuilder(r, out[0])
	if err2 != nil || !qb.HasSource {
		t.Fatalf("expected builder with source, got %v / %v", qb, err2)
	}
}

func TestSeam6C2QueryClauseSubExprErrors(t *testing.T) {
	r := testRegistry(t)
	unmatched := core.NewList([]core.Value{core.NewOpenParen()})
	sel := wrapQB(newSelectBuilder(r, nil))

	_, err := queryWhereHandler([]core.Value{unmatched, sel}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "where: unmatched parenthesis") {
		t.Fatalf("expected where paren error, got %v", err)
	}

	_, err = queryHavingHandler([]core.Value{unmatched, sel}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "having: unmatched parenthesis") {
		t.Fatalf("expected having paren error, got %v", err)
	}

	_, err = selectColsHandler([]core.Value{unmatched}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "select: unmatched parenthesis") {
		t.Fatalf("expected select paren error, got %v", err)
	}

	// A malformed column spec (nested list with fewer than 2 elements).
	badCols := core.NewList([]core.Value{core.NewList([]core.Value{core.NewAtom("a")})})
	_, err = selectColsHandler([]core.Value{badCols}, nil, nil, r)
	if err == nil || !strings.Contains(err.Error(), "at least 2 elements") {
		t.Fatalf("expected column spec error, got %v", err)
	}

	// Positive pair: plain columns parse.
	cols := core.NewList([]core.Value{core.NewAtom("a")})
	out, err := selectColsHandler([]core.Value{cols}, nil, nil, r)
	if err != nil || len(out) != 1 {
		t.Fatalf("expected select builder, got %v / %v", out, err)
	}
}

// The module is not built when its home cannot be made: Build answers the
// home's error.
func TestBuildFailsWithItsHome(t *testing.T) {
	saved := newHome
	t.Cleanup(func() { newHome = saved })
	errHome := errors.New("no home")
	newHome = func(string, ...core.NativeFunc) (*core.Registry, error) { return nil, errHome }
	if _, err := Module().Build(testRegistry(t)); !errors.Is(err, errHome) {
		t.Fatalf("Build with a home that fails = %v, want its error", err)
	}
}
