package capabilities

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// testHost is the name the minted certificate is valid for, so a
// verifying client can check it against the profile's ServerName.
const testHost = "praxis.test"

// mintPair issues a self-signed certificate and its key in PEM form. The
// certificate is its own CA and serves either side of a handshake, so one
// pair is the server's identity, the client's identity and both trust
// anchors. It is minted here, with no network and no fixture files.
func mintPair(t *testing.T) (certPEM, keyPEM []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: testHost},
		DNSNames:     []string{testHost},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage: []x509.ExtKeyUsage{
			x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth,
		},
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
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
}

// The zero profile with no identity is served http.DefaultTransport
// itself, which is what an *http.Client with a nil Transport would use.
func TestDefaultHTTPOpsZeroProfileIsTheDefaultTransport(t *testing.T) {
	rt, err := DefaultHTTPOps{}.Transport(TLSProfile{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rt != http.DefaultTransport {
		t.Fatalf("got %#v, want http.DefaultTransport", rt)
	}
}

// A configured profile gets a transport of its own: a clone of the
// default carrying the profile's TLS settings, with HTTP/2 still on.
func TestDefaultHTTPOpsConfiguredProfileBuildsATransport(t *testing.T) {
	p := TLSProfile{ServerName: testHost, MinVersion: tls.VersionTLS12}
	rt, err := DefaultHTTPOps{}.Transport(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	tr, ok := rt.(*http.Transport)
	if !ok {
		t.Fatalf("got %T, want *http.Transport", rt)
	}
	if rt == http.DefaultTransport {
		t.Fatal("a configured profile must not be served the shared default transport")
	}
	cfg := tr.TLSClientConfig
	if cfg == nil || cfg.ServerName != testHost || cfg.MinVersion != tls.VersionTLS12 {
		t.Fatalf("TLSClientConfig = %+v, want the profile's server name and minimum", cfg)
	}
	if !tr.ForceAttemptHTTP2 {
		t.Error("configuring TLS must not turn HTTP/2 off")
	}
	if cfg.InsecureSkipVerify {
		t.Error("the zero Insecure field must leave verification on")
	}
}

// An identity alone, with an otherwise zero profile, also builds a
// transport: the shared default would present no certificate.
func TestDefaultHTTPOpsIdentityAloneBuildsATransport(t *testing.T) {
	id := IdentityFunc(func(CertRequest) (*tls.Certificate, error) { return nil, nil })
	rt, err := DefaultHTTPOps{}.Transport(TLSProfile{}, id)
	if err != nil {
		t.Fatal(err)
	}
	tr, ok := rt.(*http.Transport)
	if !ok || rt == http.DefaultTransport {
		t.Fatalf("got %T (default: %v), want a transport of its own", rt, rt == http.DefaultTransport)
	}
	if tr.TLSClientConfig.GetClientCertificate == nil {
		t.Error("the identity must be wired into the handshake callback")
	}
}

// Roots that hold no certificate are refused rather than becoming an
// empty pool that would reject every server.
func TestDefaultHTTPOpsRefusesUnusableRoots(t *testing.T) {
	rt, err := DefaultHTTPOps{}.Transport(TLSProfile{RootsPEM: "not a certificate"}, nil)
	if !errors.Is(err, ErrBadRootsPEM) || rt != nil {
		t.Fatalf("got (%v, %v), want ErrBadRootsPEM", rt, err)
	}
}

// TLSConfigFor carries every profile field, and roots replace the
// system pool.
func TestTLSConfigForCarriesTheProfile(t *testing.T) {
	certPEM, _ := mintPair(t)
	cfg, err := TLSConfigFor(TLSProfile{
		Insecure:   true,
		RootsPEM:   string(certPEM),
		ServerName: testHost,
		MinVersion: tls.VersionTLS13,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.InsecureSkipVerify || cfg.ServerName != testHost || cfg.MinVersion != tls.VersionTLS13 {
		t.Errorf("cfg = %+v, want the profile's fields", cfg)
	}
	if cfg.RootCAs == nil {
		t.Error("RootsPEM must become the root pool")
	}
	if cfg.GetClientCertificate != nil {
		t.Error("no identity must mean no client-certificate callback")
	}
}

// The client-side callback hands the identity what the server asked
// for, and maps the identity's three answers: a failure, a refusal to
// present (an empty certificate, Go's "send none"), and a certificate.
func TestClientCertificateCallback(t *testing.T) {
	certPEM, keyPEM := mintPair(t)
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	var seen CertRequest
	var answer *tls.Certificate
	var fail error
	id := IdentityFunc(func(req CertRequest) (*tls.Certificate, error) {
		seen = req
		return answer, fail
	})
	cfg, err := TLSConfigFor(TLSProfile{ServerName: testHost}, id)
	if err != nil {
		t.Fatal(err)
	}
	cri := &tls.CertificateRequestInfo{
		AcceptableCAs:    [][]byte{[]byte("ca-one")},
		SignatureSchemes: []tls.SignatureScheme{tls.ECDSAWithP256AndSHA256, tls.PSSWithSHA256},
	}

	fail = errors.New("the vault is sealed")
	if _, err := cfg.GetClientCertificate(cri); err == nil || !strings.Contains(err.Error(), "sealed") {
		t.Fatalf("an identity's failure must reach the handshake, got %v", err)
	}
	if seen.Host != testHost || len(seen.AcceptableCAs) != 1 || string(seen.AcceptableCAs[0]) != "ca-one" {
		t.Errorf("request = %+v, want the server name and the acceptable CAs", seen)
	}
	if len(seen.SigSchemes) != 2 || seen.SigSchemes[0] != uint16(tls.ECDSAWithP256AndSHA256) ||
		seen.SigSchemes[1] != uint16(tls.PSSWithSHA256) {
		t.Errorf("signature schemes = %v, want the server's two in order", seen.SigSchemes)
	}

	fail = nil
	got, err := cfg.GetClientCertificate(cri)
	if err != nil || got == nil || len(got.Certificate) != 0 {
		t.Fatalf("a declining identity must answer an empty certificate, got (%v, %v)", got, err)
	}

	answer = &pair
	got, err = cfg.GetClientCertificate(cri)
	if err != nil || got != &pair {
		t.Fatalf("got (%v, %v), want the identity's certificate", got, err)
	}
}

// StaticIdentity parses the pair once, so a bad pair fails at
// registration, not at the first handshake.
func TestStaticIdentity(t *testing.T) {
	certPEM, keyPEM := mintPair(t)
	id, err := StaticIdentity(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := id.Certificate(CertRequest{Host: testHost})
	if err != nil || cert == nil || len(cert.Certificate) != 1 {
		t.Fatalf("got (%v, %v), want the one-certificate chain", cert, err)
	}

	_, otherKey := mintPair(t)
	if _, err := StaticIdentity(certPEM, otherKey); err == nil {
		t.Error("a certificate with another pair's key must be refused")
	}
	if _, err := StaticIdentity([]byte("no"), []byte("pem")); err == nil {
		t.Error("text that is not PEM must be refused")
	}
}

// FileIdentity reads the host's files once, at registration.
func TestFileIdentity(t *testing.T) {
	certPEM, keyPEM := mintPair(t)
	dir := t.TempDir()
	certPath := filepath.Join(dir, "cert.pem")
	keyPath := filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	id, err := FileIdentity(certPath, keyPath)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := id.Certificate(CertRequest{})
	if err != nil || cert == nil || len(cert.Certificate) != 1 {
		t.Fatalf("got (%v, %v), want the one-certificate chain", cert, err)
	}

	if _, err := FileIdentity(filepath.Join(dir, "missing.pem"), keyPath); err == nil {
		t.Error("a missing certificate file must be refused")
	}
}

// A server profile with no identity is refused, never served as
// plaintext; client roots that hold no certificate are refused too.
func TestTLSServerConfigForRefusals(t *testing.T) {
	if _, err := TLSServerConfigFor(ServerTLSProfile{}, nil); !errors.Is(err, ErrNoServerIdentity) {
		t.Errorf("no identity: got %v, want ErrNoServerIdentity", err)
	}
	id := IdentityFunc(func(CertRequest) (*tls.Certificate, error) { return nil, nil })
	_, err := TLSServerConfigFor(ServerTLSProfile{ClientCAsPEM: "not a certificate"}, id)
	if !errors.Is(err, ErrBadClientCAsPEM) {
		t.Errorf("unusable client roots: got %v, want ErrBadClientCAsPEM", err)
	}
}

// Without client roots no client certificate is asked for; with them
// one is required and verified.
func TestTLSServerConfigForClientAuth(t *testing.T) {
	certPEM, keyPEM := mintPair(t)
	id, err := StaticIdentity(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	open, err := TLSServerConfigFor(ServerTLSProfile{MinVersion: tls.VersionTLS12}, id)
	if err != nil {
		t.Fatal(err)
	}
	if open.ClientAuth != tls.NoClientCert || open.ClientCAs != nil ||
		open.MinVersion != tls.VersionTLS12 || open.GetCertificate == nil {
		t.Errorf("cfg = %+v, want no client certificate, the minimum, and the callback", open)
	}
	strict, err := TLSServerConfigFor(ServerTLSProfile{ClientCAsPEM: string(certPEM)}, id)
	if err != nil {
		t.Fatal(err)
	}
	if strict.ClientAuth != tls.RequireAndVerifyClientCert || strict.ClientCAs == nil {
		t.Errorf("cfg = %+v, want a required, verified client certificate", strict)
	}
}

// The server-side callback hands the identity the name the client asked
// for, and maps its three answers: a failure, a refusal (an error naming
// the server name, since a server cannot decline to present), and a
// certificate.
func TestServerCertificateCallback(t *testing.T) {
	certPEM, keyPEM := mintPair(t)
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	var seen CertRequest
	var answer *tls.Certificate
	var fail error
	id := IdentityFunc(func(req CertRequest) (*tls.Certificate, error) {
		seen = req
		return answer, fail
	})
	cfg, err := TLSServerConfigFor(ServerTLSProfile{}, id)
	if err != nil {
		t.Fatal(err)
	}
	hello := &tls.ClientHelloInfo{
		ServerName:       testHost,
		SignatureSchemes: []tls.SignatureScheme{tls.Ed25519},
	}

	fail = errors.New("the vault is sealed")
	if _, err := cfg.GetCertificate(hello); err == nil || !strings.Contains(err.Error(), "sealed") {
		t.Fatalf("an identity's failure must reach the handshake, got %v", err)
	}
	if seen.Host != testHost || len(seen.SigSchemes) != 1 || seen.SigSchemes[0] != uint16(tls.Ed25519) {
		t.Errorf("request = %+v, want the client's server name and scheme", seen)
	}

	fail = nil
	if _, err := cfg.GetCertificate(hello); err == nil || !strings.Contains(err.Error(), testHost) {
		t.Fatalf("a declining server identity must fail naming %q, got %v", testHost, err)
	}

	answer = &pair
	got, err := cfg.GetCertificate(hello)
	if err != nil || got != &pair {
		t.Fatalf("got (%v, %v), want the identity's certificate", got, err)
	}
}

// The two halves agree: a client configured by TLSConfigFor and a server
// configured by TLSServerConfigFor complete a mutual-TLS handshake, each
// verifying the other against the roots its profile names.
func TestMutualHandshake(t *testing.T) {
	certPEM, keyPEM := mintPair(t)
	id, err := StaticIdentity(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	clientCfg, err := TLSConfigFor(TLSProfile{RootsPEM: string(certPEM), ServerName: testHost}, id)
	if err != nil {
		t.Fatal(err)
	}
	serverCfg, err := TLSServerConfigFor(ServerTLSProfile{ClientCAsPEM: string(certPEM)}, id)
	if err != nil {
		t.Fatal(err)
	}

	clientEnd, serverEnd := net.Pipe()
	defer clientEnd.Close()
	defer serverEnd.Close()
	deadline := time.Now().Add(30 * time.Second)
	_ = clientEnd.SetDeadline(deadline)
	_ = serverEnd.SetDeadline(deadline)

	server := tls.Server(serverEnd, serverCfg)
	done := make(chan error, 1)
	go func() { done <- server.Handshake() }()
	client := tls.Client(clientEnd, clientCfg)
	if err := client.Handshake(); err != nil {
		t.Fatalf("client handshake: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("server handshake: %v", err)
	}
	peers := server.ConnectionState().PeerCertificates
	if len(peers) != 1 || peers[0].Subject.CommonName != testHost {
		t.Errorf("the server saw %d client certificates, want the identity's one", len(peers))
	}
}
