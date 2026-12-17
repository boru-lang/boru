package test

import (
	"testing"

	"github.com/boru-lang/boru/lang/go/native"
)

// --- push/pop/shift/unshift ---

func TestPush(t *testing.T) {
	result, err := runNativeSteps(t, nil, []string{
		`push "c" ["a","b"]`,
	})
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := native.AsList(result[0])
	list := _lst.Slice()
	l2push, _ := native.AsString(list[2])
	if len(list) != 3 || l2push != "c" {
		t.Errorf("expected [a,b,c], got %v", result[0].String())
	}
}

func TestPushSingleElement(t *testing.T) {
	result, err := runNativeSteps(t, nil, []string{
		`push ["c","d"] ["a","b"]`,
	})
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := native.AsList(result[0])
	list := _lst.Slice()
	if len(list) != 3 {
		t.Errorf("expected 3 elements (list added as single element), got %d", len(list))
	}
}

func TestPop(t *testing.T) {
	result, err := runNativeSteps(t, nil, []string{
		`pop ["a","b","c"]`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 2 {
		t.Fatalf("expected 2 results (list + popped), got %d", len(result))
	}
	_lst, _ := native.AsList(result[0])
	list := _lst.Slice()
	if len(list) != 2 {
		t.Errorf("expected list of 2, got %d", len(list))
	}
	r1pop, _ := native.AsString(result[1])
	if r1pop != "c" {
		t.Errorf("expected popped 'c', got %s", r1pop)
	}
}

func TestUnshift(t *testing.T) {
	result, err := runNativeSteps(t, nil, []string{
		`unshift "c" ["a","b"]`,
	})
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := native.AsList(result[0])
	list := _lst.Slice()
	l0unshift, _ := native.AsString(list[0])
	if len(list) != 3 || l0unshift != "c" {
		t.Errorf("expected [c,a,b], got %v", result[0].String())
	}
}

func TestUnshiftSingleElement(t *testing.T) {
	result, err := runNativeSteps(t, nil, []string{
		`unshift ["c","d"] ["a","b"]`,
	})
	if err != nil {
		t.Fatal(err)
	}
	_lst, _ := native.AsList(result[0])
	list := _lst.Slice()
	if len(list) != 3 {
		t.Errorf("expected 3 elements (list added as single element), got %d", len(list))
	}
}

func TestShift(t *testing.T) {
	result, err := runNativeSteps(t, nil, []string{
		`shift ["a","b","c"]`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 2 {
		t.Fatalf("expected 2 results, got %d", len(result))
	}
	_lst, _ := native.AsList(result[0])
	list := _lst.Slice()
	if len(list) != 2 {
		t.Errorf("expected list of 2, got %d", len(list))
	}
	r1shift, _ := native.AsString(result[1])
	if r1shift != "a" {
		t.Errorf("expected shifted 'a', got %s", r1shift)
	}
}
