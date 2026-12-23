package sdk

import (
	"errors"
	"strings"
	"testing"

	core "github.com/boru-lang/boru/core/go"
	udk "github.com/voxgig/udk/go"
)

// Seam-7 coverage for remove.go and update.go (design/TEST-SEAMS.10.md).
// A scripted sdkClient (seam shape 3) is planted in r.SDKCache so the
// Entity / opts-merging / API entry points and their error arms are
// drivable without a network or spec file.

type fakeRUEntity struct {
	updRes, remRes any
	updErr, remErr error
}

func (e *fakeRUEntity) GetName() string  { return "fake" }
func (e *fakeRUEntity) Make() udk.Entity { return e }
func (e *fakeRUEntity) Data(...any) any  { return nil }
func (e *fakeRUEntity) Match(...any) any { return nil }
func (e *fakeRUEntity) Load(map[string]any, map[string]any) (any, error) {
	return nil, errors.New("unused")
}
func (e *fakeRUEntity) List(map[string]any, map[string]any) (any, error) {
	return nil, errors.New("unused")
}
func (e *fakeRUEntity) Create(map[string]any, map[string]any) (any, error) {
	return nil, errors.New("unused")
}
func (e *fakeRUEntity) Update(map[string]any, map[string]any) (any, error) {
	return e.updRes, e.updErr
}
func (e *fakeRUEntity) Remove(map[string]any, map[string]any) (any, error) {
	return e.remRes, e.remErr
}

type fakeRUSDK struct{ ent *fakeRUEntity }

func (s *fakeRUSDK) Entity(string, map[string]any) udk.UniversalEntity { return s.ent }
func (s *fakeRUSDK) Prepare(map[string]any) (map[string]any, error)    { return nil, nil }
func (s *fakeRUSDK) Direct(map[string]any) (map[string]any, error)     { return nil, nil }

func plantRUSDK(t *testing.T, r *core.Registry) *fakeRUSDK {
	t.Helper()
	sdk := &fakeRUSDK{ent: &fakeRUEntity{}}
	r.SDKCache["fakespec"] = sdk
	return sdk
}

func TestSeam7RemoveAPIHandlers(t *testing.T) {
	r := seam5Reg(t)
	sdk := plantRUSDK(t, r)
	sdk.ent.remRes = map[string]any{"id": "p1"}

	// Entity entry point.
	if _, err := removeEntityHandler([]core.Value{entityInst6()}, nil, nil, r); err != nil {
		t.Fatalf("removeEntityHandler: %v", err)
	}

	// Entity + opts entry point.
	opts := core.NewOrderedMap()
	opts.Set("id", core.NewString("p1"))
	if _, err := removeEntityOptsHandler([]core.Value{core.NewMap(opts), entityInst6()}, nil, nil, r); err != nil {
		t.Fatalf("removeEntityOptsHandler: %v", err)
	}

	// API + opts entry point.
	if _, err := removeAPIOptsHandler([]core.Value{core.NewMap(opts), apiMap6()}, nil, nil, r); err != nil {
		t.Fatalf("removeAPIOptsHandler: %v", err)
	}

	// getSDK failure: missing spec.
	if _, err := removeAPIHandler([]core.Value{noSpecMap6()}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "spec") {
		t.Fatalf("expected missing-spec error, got %v", err)
	}

	// SDK Remove failure.
	sdk.ent.remErr = errors.New("remove boom")
	if _, err := removeAPIHandler([]core.Value{apiMap6()}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "remove boom") {
		t.Fatalf("expected remove error, got %v", err)
	}

	// Result-conversion failure.
	sdk.ent.remErr = nil
	sdk.ent.remRes = struct{}{}
	if _, err := removeAPIHandler([]core.Value{apiMap6()}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "converting result") {
		t.Fatalf("expected conversion error, got %v", err)
	}
}

func TestSeam7RemoveRecordAndTableHandlers(t *testing.T) {
	r := seam5Reg(t)

	// Record handler returns an empty table.
	out, err := removeRecordHandler(nil, nil, nil, r)
	if err != nil {
		t.Fatalf("removeRecordHandler: %v", err)
	}
	if lst, _ := core.AsList(out[0]); lst.Len() != 0 {
		t.Fatalf("expected empty table, got %d", lst.Len())
	}

	// Table handler: filter missing "id".
	empty := core.NewList(nil)
	fm := core.NewOrderedMap()
	if _, err := removeHandler([]core.Value{core.NewMap(fm), empty}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "id") {
		t.Fatalf("expected missing-id error, got %v", err)
	}

	// Table handler: id present but not a string.
	fm2 := core.NewOrderedMap()
	fm2.Set("id", core.NewMap(core.NewOrderedMap()))
	if _, err := removeHandler([]core.Value{core.NewMap(fm2), empty}, nil, nil, r); err == nil {
		t.Fatal("expected non-string id error")
	}

	// Table handler: no matching record.
	fm3 := core.NewOrderedMap()
	fm3.Set("id", core.NewString("zzz"))
	rec := core.NewOrderedMap()
	rec.Set("id", core.NewString("a"))
	rows := core.NewList([]core.Value{core.NewMap(rec)})
	if _, err := removeHandler([]core.Value{core.NewMap(fm3), rows}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "no record") {
		t.Fatalf("expected no-record error, got %v", err)
	}

	// Positive: remove the only record, plus a non-map row that is kept.
	fm4 := core.NewOrderedMap()
	fm4.Set("id", core.NewString("a"))
	rec2 := core.NewOrderedMap()
	rec2.Set("id", core.NewString("a"))
	// A non-map row exercises the ConformsTo(TMap) skip; it is retained.
	mixed := core.NewList([]core.Value{core.NewInteger(99), core.NewMap(rec2)})
	out, err = removeHandler([]core.Value{core.NewMap(fm4), mixed}, nil, nil, r)
	if err != nil {
		t.Fatalf("removeHandler positive: %v", err)
	}
	if lst, _ := core.AsList(out[0]); lst.Len() != 1 {
		t.Fatalf("expected 1 remaining row, got %d", lst.Len())
	}

	// Positive: remove the single row so the result-nil arm sets an
	// empty slice.
	fm5 := core.NewOrderedMap()
	fm5.Set("id", core.NewString("only"))
	solo := core.NewOrderedMap()
	solo.Set("id", core.NewString("only"))
	out, err = removeHandler([]core.Value{core.NewMap(fm5), core.NewList([]core.Value{core.NewMap(solo)})}, nil, nil, r)
	if err != nil {
		t.Fatalf("removeHandler solo: %v", err)
	}
	if lst, _ := core.AsList(out[0]); lst.Len() != 0 {
		t.Fatalf("expected empty table after removing only row, got %d", lst.Len())
	}
}

func TestSeam7UpdateAPIHandlers(t *testing.T) {
	r := seam5Reg(t)
	sdk := plantRUSDK(t, r)
	sdk.ent.updRes = map[string]any{"id": "p1"}

	if _, err := updateEntityHandler([]core.Value{entityInst6()}, nil, nil, r); err != nil {
		t.Fatalf("updateEntityHandler: %v", err)
	}

	data := core.NewOrderedMap()
	data.Set("name", core.NewString("Mars"))
	if _, err := updateEntityOptsHandler([]core.Value{core.NewMap(data), entityInst6()}, nil, nil, r); err != nil {
		t.Fatalf("updateEntityOptsHandler: %v", err)
	}
	if _, err := updateAPIOptsHandler([]core.Value{core.NewMap(data), apiMap6()}, nil, nil, r); err != nil {
		t.Fatalf("updateAPIOptsHandler: %v", err)
	}

	// getSDK failure: missing spec.
	if _, err := updateAPIHandler([]core.Value{noSpecMap6()}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "spec") {
		t.Fatalf("expected missing-spec error, got %v", err)
	}

	// SDK Update failure.
	sdk.ent.updErr = errors.New("update boom")
	if _, err := updateAPIHandler([]core.Value{apiMap6()}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "update boom") {
		t.Fatalf("expected update error, got %v", err)
	}

	// Result-conversion failure.
	sdk.ent.updErr = nil
	sdk.ent.updRes = struct{}{}
	if _, err := updateAPIHandler([]core.Value{apiMap6()}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "converting result") {
		t.Fatalf("expected conversion error, got %v", err)
	}
}

func TestSeam7UpdateRecordAndTableHandlers(t *testing.T) {
	r := seam5Reg(t)

	out, err := updateRecordHandler(nil, nil, nil, r)
	if err != nil {
		t.Fatalf("updateRecordHandler: %v", err)
	}
	if lst, _ := core.AsList(out[0]); lst.Len() != 0 {
		t.Fatalf("expected empty table, got %d", lst.Len())
	}

	empty := core.NewList(nil)

	// Patch missing "id".
	if _, err := updateHandler([]core.Value{core.NewMap(core.NewOrderedMap()), empty}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "id") {
		t.Fatalf("expected missing-id error, got %v", err)
	}

	// id present but not a string.
	pm := core.NewOrderedMap()
	pm.Set("id", core.NewMap(core.NewOrderedMap()))
	if _, err := updateHandler([]core.Value{core.NewMap(pm), empty}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "id") {
		t.Fatalf("expected non-string id error, got %v", err)
	}

	// No matching record.
	pm2 := core.NewOrderedMap()
	pm2.Set("id", core.NewString("zzz"))
	rec := core.NewOrderedMap()
	rec.Set("id", core.NewString("a"))
	if _, err := updateHandler([]core.Value{core.NewMap(pm2), core.NewList([]core.Value{core.NewMap(rec)})}, nil, nil, r); err == nil ||
		!strings.Contains(err.Error(), "no record") {
		t.Fatalf("expected no-record error, got %v", err)
	}

	// Positive: patch merges into the matching row; a non-map row and a
	// map row without an "id" field are both retained untouched.
	patch := core.NewOrderedMap()
	patch.Set("id", core.NewString("a"))
	patch.Set("name", core.NewString("new"))
	match := core.NewOrderedMap()
	match.Set("id", core.NewString("a"))
	match.Set("name", core.NewString("old"))
	noID := core.NewOrderedMap()
	noID.Set("k", core.NewString("v"))
	rows := core.NewList([]core.Value{core.NewInteger(7), core.NewMap(noID), core.NewMap(match)})
	out, err = updateHandler([]core.Value{core.NewMap(patch), rows}, nil, nil, r)
	if err != nil {
		t.Fatalf("updateHandler positive: %v", err)
	}
	lst, _ := core.AsList(out[0])
	if lst.Len() != 3 {
		t.Fatalf("expected 3 rows, got %d", lst.Len())
	}
	merged, _ := core.AsMap(lst.Slice()[2])
	nameVal, _ := merged.Get("name")
	if s, _ := core.AsString(nameVal); s != "new" {
		t.Fatalf("expected merged name=new, got %q", s)
	}
}
