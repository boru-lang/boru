package pure

import (
	"fmt"

	core "github.com/boru-lang/boru/core/go"
)

// This file holds the record / object type-construction handlers.
// They are not registered as words of their own — the `class` word and
// the Ideals' constructors `refine` reaches (types.go) dispatch to them:
//
//	type Record [a:Integer b:String …]   RecordType from a list
//	                                          of single-pair maps.
//	type Object {a:String b:Integer …}    anonymous ObjectType
//	                                          (nominal, inheritance-aware).
//	type <objtype> {b:Integer …}          ObjectType extending the
//	                                          parent — child fields must
//	                                          unify with the parent's
//	                                          same-named fields.
//
// Algorithms (ResolveFieldType, Unify, MintType, NewRecordType,
// NewClassType, …) live in eng.

func recordHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	list := args[0]
	if !list.Parent().Equal(core.TList) {
		return nil, r.BoruError("record_error", "record: argument must be a list", "record")
	}
	if !core.IsConcrete(&list) {
		return nil, r.BoruError("record_error", "record: argument must be a concrete list, got type literal", "record")
	}
	elems, _ := core.AsList(list)
	if elems.Len() == 0 {
		return nil, r.BoruError("record_error", "record: list must have at least one field", "record")
	}
	fields := core.NewOrderedMap()
	for _, elem := range elems.Elems() {
		if !elem.Parent().Equal(core.TMap) {
			return nil, fmt.Errorf("record: each element must be a pair (map), got %s", elem.String())
		}
		m, err := core.AsMutableMap(elem)
		if err != nil {
			return nil, fmt.Errorf("record: each element must be a concrete pair, got %s", elem.String())
		}
		for _, key := range m.Keys() {
			val, _ := m.Get(key)
			val = core.ResolveFieldType(r, val)
			fields.Set(key, val)
		}
	}
	return []core.Value{core.NewRecordType(fields)}, nil
}

// parseObjectFields converts a map of field definitions into an
// OrderedMap of field name → type-constraint Value, resolving type
// references via r.
func parseObjectFields(fieldsMap *core.OrderedMap, r *core.Registry) *core.OrderedMap {
	fields := core.NewOrderedMap()
	for _, key := range fieldsMap.Keys() {
		val, _ := fieldsMap.Get(key)
		val = core.ResolveFieldType(r, val)
		fields.Set(key, val)
	}
	return fields
}

// classHandler implements `class {schema}` — a sealed nominal record
// type minted under Ideal/Class (NOT under Object: classes and the
// open mutable Object container are separate branches — see
// design/legacy/CLASS-OBJECT.10.ignore). The schema map follows the object rules:
// a type value declares a required field, a concrete value declares a
// default. Subclassing reuses `refine <ClassType> {…}`, which routes
// through objectWithParentHandler and propagates the Class flag.
func classHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	fieldsVal := args[0]
	if !fieldsVal.Parent().Equal(core.TMap) {
		if spec := r.TakePendingGen(); spec != nil {
			core.PopGenBindings(r, spec)
		}
		return nil, r.BoruError("class_error",
			fmt.Sprintf("class: argument must be a map of field definitions, got %s", fieldsVal.String()), "class")
	}
	m, err := core.AsMutableMap(fieldsVal)
	if err != nil {
		if spec := r.TakePendingGen(); spec != nil {
			core.PopGenBindings(r, spec)
		}
		return nil, r.BoruError("class_error",
			fmt.Sprintf("class: argument must be a concrete map, got %s", fieldsVal.String()), "class")
	}
	// A pending gen spec (`def Box gen [T] class {value:T}`) turns
	// this into a generic CLASS SCHEMA: the field map is parsed with
	// the placeholder bindings live (so {value:T} declares a required
	// T-typed field), no node is minted here — `of` mints one
	// instantiation node per (schema, args) so instances get nominal
	// identity (deq "same exact class", is-by-ancestry).
	if spec := r.TakePendingGen(); spec != nil {
		fields := parseObjectFields(m, r)
		body := core.NewValueRaw(core.TClass, core.ClassTypeInfo{
			Fields: fields,
			ID:     r.GenerateObjectTypeID(),
		})
		return core.GenWrapSchema(r, spec, body, core.SchemaClass)
	}
	fields := parseObjectFields(m, r)
	id := r.GenerateObjectTypeID()
	info := core.ClassTypeInfo{
		Fields: fields,
		ID:     id,
	}
	def := r.Types.MintType(id, core.TClass)
	return []core.Value{core.NewClassType(def, info)}, nil
}

func objectWithParentHandler(args []core.Value, _ map[string]core.Value, _ []core.Value, r *core.Registry) ([]core.Value, error) {
	fieldsVal := args[0]
	parentVal := args[1]

	if !fieldsVal.Parent().Equal(core.TMap) {
		return nil, fmt.Errorf("object: first argument must be a map of field definitions, got %s", fieldsVal.String())
	}
	m, err := core.AsMutableMap(fieldsVal)
	if err != nil {
		return nil, fmt.Errorf("object: first argument must be a concrete map, got %s", fieldsVal.String())
	}

	if !core.IsClassType(&parentVal) {
		return nil, fmt.Errorf("object: parent must be an object type, got %s", parentVal.String())
	}
	parentInfo, _ := core.AsClassType(parentVal)

	fields := parseObjectFields(m, r)

	parentAllFields := parentInfo.AllFields()
	for _, key := range fields.Keys() {
		childConstraint, _ := fields.Get(key)
		parentConstraint, exists := parentAllFields.Get(key)
		if !exists {
			continue
		}
		// A field nested past the depth bound has no answer: refused, not
		// a field that cannot expand its parent's (NUR535).
		if _, uerr := core.UnifyExplain(parentConstraint, childConstraint); uerr != nil {
			if core.IsValueTooDeep(uerr) {
				return nil, core.ValueTooDeep("refine")
			}
			return nil, fmt.Errorf("object: field %q in child type cannot expand parent type %s (child: %s, parent: %s)",
				key, parentInfo.Name, childConstraint.String(), parentConstraint.String())
		}
	}

	id := r.GenerateObjectTypeID()
	info := core.ClassTypeInfo{
		Fields: fields,
		Parent: &parentInfo,
		ID:     id,
		Name:   "",
		// Subclassing a class type (refine Foo {…}) yields a class
		// type: sealed, flat instances, minted under the parent's
		// Class-branch node.
	}
	parentDef := parentInfo.Type
	if parentDef == nil {
		parentDef = core.TClass
	}
	def := r.Types.MintType(id, parentDef)
	return []core.Value{core.NewClassType(def, info)}, nil
}
