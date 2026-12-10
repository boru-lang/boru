package native

import "fmt"

// filter's quotation form is a LoopDriver, as the collection words' are
// (pure/go/loop_drivers.go): filterBodyHandler builds the driver and exits
// through StartLoop, and the engine drives it on the tape (core loop.go) —
// or, under the VM, DriveLoop drives the same driver from Go. It stays
// here, beside filter, until the list words move to pure.

// filterDriver keeps the elements of a list (the entries of a map) whose
// body result is Boolean true; any other result is a loud error.
type filterDriver struct {
	reg    *Registry
	body   Value
	src    Value
	list   ReadList
	data   ReadMap
	keys   []string
	out    []Value
	outMap *OrderedMap
	in     [1]Value
	cur    int
}

func (d *filterDriver) isMap() bool { return d.outMap != nil }

func (d *filterDriver) size() int {
	if d.isMap() {
		return len(d.keys)
	}
	return d.list.Len()
}

func (d *filterDriver) label(it int) string {
	if d.isMap() {
		return fmt.Sprintf("key %q", d.keys[it])
	}
	return fmt.Sprintf("element %d", it)
}

func (d *filterDriver) elem(it int) Value {
	if d.isMap() {
		v, _ := d.data.Get(d.keys[it])
		return v
	}
	return d.list.Get(it)
}

func (d *filterDriver) Next(it int) ([]Value, Value, bool, error) {
	if it >= d.size() {
		return nil, Value{}, false, nil
	}
	d.cur = it
	d.in[0] = d.elem(it)
	return d.in[:], d.body, true, nil
}

func (d *filterDriver) Collect(it int, res []Value) error {
	label := d.label(it)
	if len(res) == 0 {
		return d.reg.BoruError("filter_error", fmt.Sprintf("filter: %s: body produced no result", label), "filter")
	}
	top := res[len(res)-1]
	if !top.Parent().ConformsTo(TBoolean) || !IsConcrete(&top) {
		return d.reg.BoruError("filter_error", fmt.Sprintf("filter: %s: body must produce a Boolean, got %s", label, top.Parent().Name()), "filter")
	}
	if b, _ := AsBoolean(top); b {
		if d.isMap() {
			d.outMap.Set(d.keys[it], d.elem(it))
		} else {
			d.out = append(d.out, d.elem(it))
		}
	}
	return nil
}

func (d *filterDriver) Finish() ([]Value, error) {
	// #4 (round 3): filter keeps a subset of unchanged elements — retain
	// the source's [:T] / {:T} tag.
	if d.isMap() {
		return []Value{d2RetainElem(NewMap(d.outMap), d.src)}, nil
	}
	return []Value{d2RetainElem(NewList(d.out), d.src)}, nil
}

func (d *filterDriver) Describe() string {
	return fmt.Sprintf("filter %d/%d", d.cur+1, d.size())
}

func (d *filterDriver) WrapError(it int, err error) error {
	return Attribute(err, "filter: "+d.label(it))
}
