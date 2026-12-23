package vault_test

import (
	"fmt"

	basic "github.com/boru-lang/boru/basic/go"
	"github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/modules/vault"
	pure "github.com/boru-lang/boru/pure/go"
)

// newHost is a registry a host has given boru:vault: the language's base
// words and a resolver that offers the module.
func newHost() (*core.Registry, error) {
	r, err := core.NewRegistry()
	for _, install := range []func(*core.Registry) error{basic.Register, content.Install, pure.Register} {
		if err == nil {
			err = install(r)
		}
	}
	if err != nil {
		return nil, err
	}
	r.SetParseFunc(parser.Parse)
	r.Modules.Resolver = pure.NativeResolver(vault.Module())
	r.InitRootContext()
	r.MarkReady()
	return r, nil
}

// run runs src on r and prints its result, or its error.
func run(r *core.Registry, src string) {
	program, err := parser.Parse(src)
	if err != nil {
		fmt.Println(err)
		return
	}
	out, err := core.NewTop(r).Run(program)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(core.Canon(out))
}

// A host offers boru:vault with a resolver. A call the module can see is
// malformed is refused before any vault is asked; every other call asks
// the host's vault, and refuses until the host gives the registry one
// (RegisterHost).
func ExampleModule() {
	r, err := newHost()
	if err != nil {
		fmt.Println(err)
		return
	}
	run(r, `import "boru:vault" Vault.add {alias: "db"}`)
	run(r, `import "boru:vault" Vault.secrets`)
	// Output:
	// [boru/vault_usage]: add: value: required
	//   --> 1:21
	// [boru/no_backend]: secrets: no vault backend registered
	//   --> 1:21
}

// RegisterHost gives a registry its vault: the module asks it for each
// operation by name, with the call's parameters, and turns its answer,
// Go data, into a value. This one holds one secret and does nothing
// else.
func ExampleRegisterHost() {
	r, err := newHost()
	if err != nil {
		fmt.Println(err)
		return
	}
	held := map[string]string{"db": "example-value"}
	err = vault.RegisterHost(r, vault.Spec{Name: "stub", Do: func(op string, params map[string]any) (any, error) {
		switch op {
		case "secrets":
			return []any{map[string]any{"alias": "db", "kind": "password"}}, nil
		case "reveal":
			if v, ok := held[fmt.Sprint(params["alias"])]; ok {
				return v, nil
			}
			return nil, fmt.Errorf("no secret %v", params["alias"])
		}
		return nil, fmt.Errorf("the stub vault cannot %s", op)
	}})
	if err != nil {
		fmt.Println(err)
		return
	}
	run(r, `import "boru:vault" Vault.secrets`)
	run(r, `import "boru:vault" Vault.reveal "db"`)
	run(r, `import "boru:vault" Vault.lock`)
	// Output:
	// [{alias:'db' kind:'password'}]
	// 'example-value'
	// [boru/vault]: lock: the stub vault cannot lock
	//   --> 1:21
}
