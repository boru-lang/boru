package sdk_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	basic "github.com/boru-lang/boru/basic/go"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/capabilities"
	netmod "github.com/boru-lang/boru/praxis/go/modules/net"
	sdk "github.com/boru-lang/boru/praxis/sdk/go"
	pure "github.com/boru-lang/boru/pure/go"
)

// shopModel is a service's model, which an SDK is made from: its entity
// order is listed at /orders, and the response's body holds the orders.
const shopModel = `{"main":{"kit":{"entity":{"order":{"op":{
	"list":{"targets":[{"parts":["orders"],"transform":{"res":"` + "`body`" + `"}}]}}}}}}}`

// shop stands for the service: it answers every request with two orders,
// and prints what it was asked.
type shop struct{}

func (shop) RoundTrip(req *http.Request) (*http.Response, error) {
	fmt.Println(req.Method, req.URL.Path)
	return &http.Response{
		StatusCode: http.StatusOK, Status: "200 OK",
		Header:  http.Header{"Content-Type": {"application/json"}},
		Body:    io.NopCloser(strings.NewReader(`[{"id":"o1","total":12},{"id":"o2","total":30}]`)),
		Request: req,
	}, nil
}

// shopHTTP is the host's HTTP: every request goes to shop.
type shopHTTP struct{}

func (shopHTTP) Transport(capabilities.TLSProfile, capabilities.ClientIdentity) (http.RoundTripper, error) {
	return shop{}, nil
}

// newRegistry is a registry with basic's and pure's words and the entity
// words, whose files are a memory file system holding the shop's model
// under models/local, whose HTTP goes to shop, and whose SDKs find their
// models under models.
func newRegistry() *core.Registry {
	r, err := core.NewRegistry()
	if err != nil {
		panic(err)
	}
	for _, install := range []func(*core.Registry) error{basic.Register, pure.Register, sdk.Install} {
		if err := install(r); err != nil {
			panic(err)
		}
	}
	files := capabilities.NewMem()
	if err := files.WriteFile("models/local/shop.json", []byte(shopModel), 0o644); err != nil {
		panic(err)
	}
	praxis.SetHostFileOps(r, files)
	praxis.SetHostHTTPOps(r, shopHTTP{})
	sdk.SetRegistry(r, "models")
	return r
}

// run runs src on r and prints what it leaves.
func run(r *core.Registry, src string) {
	if err := r.Err(); err != nil {
		panic(err)
	}
	r.InitRootContext()
	r.MarkReady()
	prog, err := parser.Parse(src)
	if err != nil {
		panic(err)
	}
	r.Source = src
	e := core.NewTop(r)
	e.SetSource(src)
	out, err := e.Run(prog)
	if err != nil {
		panic(err)
	}
	for _, v := range out {
		fmt.Println(v)
	}
}

// A program lists an entity of an API. The SDK the word makes reads the
// shop's model through the run's files, and sends its request through
// the host's HTTP, under the run's policy.
func Example() {
	run(newRegistry(), `list {kind:"api" spec:"shop" entity:"order"}`)
	// Output:
	// GET /orders
	// [{id:'o1' total:12} {id:'o2' total:30}]
}

// A host that offers boru:net with NetWords gives it prepare and direct:
// prepare builds the request an API descriptor names, and sends nothing.
func ExampleNetWords() {
	r := newRegistry()
	r.Modules.Resolver = pure.NativeResolver(netmod.ModuleWith(sdk.NetWords()))
	run(r, `import "boru:net"  def req (Net.prepare {kind:"api" spec:"shop" path:"/orders" method:"GET"})  req.method  req.url`)
	// Output:
	// 'GET'
	// 'http://localhost:8901/orders'
}
