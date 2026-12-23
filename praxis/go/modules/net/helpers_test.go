package net

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"testing"
	"time"

	basic "github.com/boru-lang/boru/basic/go"
	content "github.com/boru-lang/boru/basic/go/content"
	core "github.com/boru-lang/boru/core/go"
	parser "github.com/boru-lang/boru/parser/go"
	praxis "github.com/boru-lang/boru/praxis/go"
	"github.com/boru-lang/boru/praxis/go/output"
	"github.com/boru-lang/boru/praxis/go/policy"
	"github.com/boru-lang/boru/praxis/go/process"
	pure "github.com/boru-lang/boru/pure/go"
	puremods "github.com/boru-lang/boru/pure/go/modules"
)

// defaultRegistry is what this package's tests run on: a registry built
// the way the language builds its default one, as far as boru:net reads
// it. It reads and writes the process's streams; it has the kernel's
// words, basic's with content's kinds, pure's, praxis's print, and the
// process, service and patrun words a server's handlers and codecs run
// with (praxis/go/process); and its resolver offers boru:net and pure's
// boru:string-util, which a codec written in boru reads frames with; an
// inline module's body runs on another such registry. It has no parser: a
// test that parses sets one, as seam5Reg does.
func defaultRegistry() (*core.Registry, error) {
	return defaultRegistryWithPolicy(nil)
}

// defaultRegistryWithPolicy is defaultRegistry under the policy p,
// installed first, as the language installs it. A nil p installs none.
func defaultRegistryWithPolicy(p policy.Policy) (*core.Registry, error) {
	r, err := core.NewRegistry()
	if err != nil {
		return nil, err
	}
	r.Output, r.ErrOutput, r.Input = os.Stdout, os.Stderr, os.Stdin
	if p != nil {
		praxis.SetHostPolicy(r, p)
	}
	for _, install := range []func(*core.Registry) error{
		basic.Register, content.Install, pure.Register, output.InstallPrint,
		process.InstallPatrun, process.InstallProcess, process.InstallService,
	} {
		if err := install(r); err != nil {
			return nil, err
		}
	}
	// The surface sugars lower to the words the language binds them to
	// (lang/go/native/register.go's bindSugarWords); mini's word is
	// boru:minilang's, which this registry has not got.
	for kind, word := range map[core.SugarKind]string{
		core.SugarUsurp: "usurp", core.SugarStackArgs: "stack-args",
		core.SugarForwardArgs: "forward-args", core.SugarForceArity: "force-arity",
		core.SugarLambda: "afn", core.SugarGenHead: "gen",
		core.SugarGenApply: "of", core.SugarGenDefault: "default",
	} {
		r.BindSugarWord(kind, word)
	}
	r.Modules.Resolver = pure.NativeResolver(Module(), puremods.StringUtil())
	// An inline module's body runs on a registry of its own: another of
	// these, as the language makes one of the whole language.
	r.Modules.NewBody = func(*core.Registry) (*core.Registry, error) { return defaultRegistry() }
	r.MarkReady()
	if err := r.Err(); err != nil {
		return nil, err
	}
	r.InitRootContext()
	return r, nil
}

// testRegistry is defaultRegistry, a failure failing the test.
func testRegistry(t *testing.T) *core.Registry {
	t.Helper()
	r, err := defaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// seam5Reg is a default registry with the parser wired.
func seam5Reg(t *testing.T) *core.Registry {
	t.Helper()
	r := testRegistry(t)
	r.SetParseFunc(parser.Parse)
	return r
}

// loadPolicy loads the built-in policy profile name, a failure failing the
// test.
func loadPolicy(t *testing.T, name string) policy.Policy {
	t.Helper()
	p, err := policy.Load(name)
	if err != nil {
		t.Fatalf("policy.Load(%q): %s", name, err)
	}
	return p
}

// selfMap is a flex map that holds itself under "self".
func selfMap() core.Value {
	om := core.NewOrderedMap()
	self := core.NewFlexMap(om)
	om.Set("self", self)
	return self
}

// mintTLSClientCert issues a self-signed client certificate that doubles
// as the CA the server trusts, so a mutual handshake needs no fixtures
// and no network.
func mintTLSClientCert(t *testing.T) (certPEM, keyPEM []byte, pool *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(3),
		Subject:      pkix.Name{CommonName: "boru-vault-client"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		// SANs a server might authorize on, so `Net.peer-cert` has both
		// name lists to report rather than two empty ones.
		DNSNames:              []string{"client.internal"},
		EmailAddresses:        []string{"ops@example.invalid"},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool = x509.NewCertPool()
	pool.AddCert(leaf)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}),
		pool
}
