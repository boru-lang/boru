package test_test

import (
	"fmt"

	basic "github.com/boru-lang/boru/basic/go"
	"github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	"github.com/boru-lang/boru/praxis/go/bodymod"
	testmod "github.com/boru-lang/boru/praxis/go/modules/test"
	pure "github.com/boru-lang/boru/pure/go"
)

// newRegistry is the language a host lends: here the base words, pure's
// (export and import among them) and the parser. A program runs on one,
// and so do boru:test's body and the registry its shrinker replays a
// failing generator on.
func newRegistry() (*core.Registry, error) {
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
	r.InitRootContext()
	r.MarkReady()
	return r, nil
}

// A host makes boru:test on its language and offers it. A program defines
// tests, which run where they stand, and reads the tally. A property check
// draws its inputs from a seeded generator, and a failing one is reported
// with the smallest input the shrinker found that still fails: here 50,
// the least number that is not under 50.
func ExampleModule() {
	program, err := newRegistry()
	if err != nil {
		fmt.Println(err)
		return
	}
	// This host's programs hold no policy and reach nothing outside the
	// run, so a home is the language and no more; a host whose programs
	// hold either gives a home the importer's (praxis/go/loader's
	// Host.Body does).
	home := func(*core.Registry) (*core.Registry, error) { return newRegistry() }
	program.Modules.Resolver = pure.NativeResolver(testmod.Module(bodymod.Host{NewRegistry: home}))
	for _, src := range []string{
		`import "boru:test"
		 Test.test "adds" [(1 add 1) 2 Assert.equal]
		 Test.test "fails" [1 2 Assert.equal]
		 Test.summary`,
		`import "boru:test"
		 (Test.check-prop "under 50" [r.int 0 100] [50 lt] 20 7 200) get "shrunk-input"`,
	} {
		code, err := parser.Parse(src)
		if err != nil {
			fmt.Println(err)
			return
		}
		res, err := core.NewTop(program).Run(code)
		if err != nil {
			fmt.Println(err)
			return
		}
		fmt.Println(core.Canon(res))
	}
	// Output:
	// {total:2 passed:1 failed:1}
	// 50
}
