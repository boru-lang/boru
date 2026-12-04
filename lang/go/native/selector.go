package native

import (
	"fmt"

	voxgigstruct "github.com/voxgig/struct/go"
)

// The "selector" word is registered via the consolidated Natives slice in
// natives.go.
//
// selectorHandler calls voxgig struct Select, converting between
// Value and Go any types.
func selectorHandler(args []Value, ctx map[string]Value, stack []Value, r *Registry) ([]Value, error) {
	query, err := valueToAnyStrict(args[0], "selector")
	if err != nil {
		return nil, err
	}
	children, err := valueToAnyStrict(args[1], "selector")
	if err != nil {
		return nil, err
	}

	result := voxgigstruct.Select(children, query)

	// Route convert-back through the shared structConvert seam
	// (design/TEST-SEAMS.10.md) so the failure arm is drivable.
	val, err := structConvert(result)
	if err != nil {
		return nil, fmt.Errorf("selector: %w", err)
	}
	return []Value{val}, nil
}
