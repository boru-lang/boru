package native

// The "istype" word is registered via the consolidated Natives slice in
// natives.go. It reports whether the input is a type literal/Options/Node
// containing a type leaf.
func istypeHandler(args []Value, _ map[string]Value, _ []Value, _ *Registry) ([]Value, error) {
	isType, err := IsTypeValueStrict(args[0])
	if err != nil {
		return nil, err
	}
	return []Value{NewBoolean(isType)}, nil
}
