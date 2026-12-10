package core

import "testing"

// TestLookupResourceTypeByName pins the schema lookup the storage words
// read a Resource instance's fields by: a Resource or Entity schema is
// found by its type's name, through the hidden key the content set binds
// it under. No registry, no name, a name with nothing under its key, a key
// that holds something else, and a schema bound under the bare name all
// find none.
func TestLookupResourceTypeByName(t *testing.T) {
	r, err := NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	coreSpecResources(r)
	info, ok := LookupResourceTypeByName(r, "Entity")
	if !ok {
		t.Fatal("Entity's schema, bound under its hidden key, was not found")
	}
	if got := info.AllFields().Keys(); len(got) != 3 {
		t.Errorf("Entity's fields = %v; want its own two and the one it inherits", got)
	}

	InstallDef(r, ResourceDefKey("Bogus"), NewInteger(1))
	InstallDef(r, "Plain", NewResourceType(TResource, ResourceTypeInfo{Name: "Plain"}))
	for _, c := range []struct {
		reg  *Registry
		name string
	}{{nil, "Entity"}, {r, ""}, {r, "Unbound"}, {r, "Bogus"}, {r, "Plain"}} {
		if _, ok := LookupResourceTypeByName(c.reg, c.name); ok {
			t.Errorf("LookupResourceTypeByName(registry %v, %q) found a schema", c.reg != nil, c.name)
		}
	}
}
