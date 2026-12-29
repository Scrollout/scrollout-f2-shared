package platform

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Scrollout/scrollout-f2-shared/expect"
)

// writeCertificate writes a new certificate with this number for the name part.f2.svc, and gives it for the client.
func writeCertificate(t *testing.T, folder string, number int64) *x509.Certificate {
	t.Helper()
	key := expect.Must(ecdsa.GenerateKey(elliptic.P384(), rand.Reader))
	template := &x509.Certificate{
		SerialNumber: big.NewInt(number), DNSNames: []string{"part.f2.svc"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
	}
	content := expect.Must(x509.CreateCertificate(rand.Reader, template, template, key.Public(), key))
	for name, block := range map[string]*pem.Block{
		"tls.crt": {Type: "CERTIFICATE", Bytes: content},
		"tls.key": {Type: "PRIVATE KEY", Bytes: expect.Must(x509.MarshalPKCS8PrivateKey(key))},
	} {
		expect.NoError(t, os.WriteFile(filepath.Join(folder, name), pem.EncodeToMemory(block), 0o600))
	}
	return expect.Must(x509.ParseCertificate(content))
}

// serveWithCertificate runs a service, and gives the address of its HTTPS port and the folder of its certificate.
func serveWithCertificate(t *testing.T) (address, folder string, first *x509.Certificate) {
	t.Helper()
	folder = t.TempDir()
	first = writeCertificate(t, folder, 1)
	logger := slog.New(slog.DiscardHandler)
	certificate := expect.Must(LoadCertificate(logger, filepath.Join(folder, "tls.crt"), filepath.Join(folder, "tls.key")))
	health, address := freeAddress(t), freeAddress(t)
	service := expect.Must(NewService(logger, health))
	service.drain = 0
	expect.NoError(t, service.Serve(Port{Address: address, Certificate: certificate, Sender: ForwardedAddress, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	}), Fail: http.NotFound}))
	ended := make(chan error, 1)
	go func() { ended <- service.Run(t.Context()) }()
	// The context of the test ends before this function.
	t.Cleanup(func() { expect.NoError(t, <-ended) })
	waitForStatus(t, "http://"+health+"/readyz", http.StatusOK)
	return address, folder, first
}

func trust(certificate *x509.Certificate) *tls.Config {
	roots := x509.NewCertPool()
	roots.AddCert(certificate)
	return &tls.Config{RootCAs: roots, ServerName: "part.f2.svc", MinVersion: tls.VersionTLS12}
}

// number connects and gives the number of the certificate.
func number(t *testing.T, address string, config *tls.Config) (int64, error) {
	t.Helper()
	connection, err := (&tls.Dialer{Config: config}).DialContext(t.Context(), "tcp", address)
	if err != nil {
		return 0, err
	}
	defer func() { expect.NoError(t, connection.Close()) }()
	secure, isSecure := connection.(*tls.Conn)
	if !isSecure {
		t.Fatal("the connection has no TLS")
	}
	return secure.ConnectionState().PeerCertificates[0].SerialNumber.Int64(), nil
}

func TestAPortWithACertificateSpeaksOnlyHTTPS(t *testing.T) {
	t.Parallel()
	address, _, certificate := serveWithCertificate(t)
	client := http.Client{Transport: &http.Transport{TLSClientConfig: trust(certificate)}}
	defer client.CloseIdleConnections()
	request := expect.Must(http.NewRequestWithContext(t.Context(), http.MethodGet, "https://"+address, http.NoBody))
	response := expect.Must(client.Do(request))
	expect.NoError(t, response.Body.Close())
	if response.StatusCode != http.StatusAccepted {
		t.Errorf("HTTPS got %d", response.StatusCode)
	}

	plain := expect.Must((&net.Dialer{}).DialContext(t.Context(), "tcp", address))
	defer func() { expect.NoError(t, plain.Close()) }()
	_ = expect.Must(plain.Write([]byte("GET / HTTP/1.1\r\nHost: a\r\n\r\n")))
	line, err := bufio.NewReader(plain).ReadString('\n')
	if strings.Contains(line, "202") {
		t.Errorf("HTTP without TLS got %q, %v", line, err)
	}
}

// NSA advisory of December 2026: only the hybrid key exchange, and P-384 for a client without it.
func TestAPortWithACertificateRefusesOldTLSAndOtherCurves(t *testing.T) {
	t.Parallel()
	address, _, certificate := serveWithCertificate(t)
	for name, test := range map[string]struct {
		version uint16
		curve   tls.CurveID
		isValid bool
	}{
		"hybrid":  {tls.VersionTLS13, tls.X25519MLKEM768, true},
		"P-384":   {tls.VersionTLS12, tls.CurveP384, true},
		"X25519":  {tls.VersionTLS13, tls.X25519, false},
		"P-256":   {tls.VersionTLS12, tls.CurveP256, false},
		"TLS 1.1": {tls.VersionTLS11, tls.CurveP384, false},
	} {
		config := trust(certificate)
		config.MinVersion, config.MaxVersion, config.CurvePreferences = test.version, test.version, []tls.CurveID{test.curve}
		if _, err := number(t, address, config); (err == nil) != test.isValid {
			t.Errorf("%s: got %v, want success %v", name, err, test.isValid)
		}
	}
}

// cert-manager renews the files while the service runs.
func TestANewCertificateIsInUseWithoutARestart(t *testing.T) {
	t.Parallel()
	address, folder, _ := serveWithCertificate(t)
	second := writeCertificate(t, folder, 2)
	if got, err := number(t, address, trust(second)); err != nil || got != 2 {
		t.Errorf("got the certificate %d, %v, want 2", got, err)
	}
	expect.NoError(t, os.WriteFile(filepath.Join(folder, "tls.key"), []byte("not complete"), 0o600))
	if got, err := number(t, address, trust(second)); err != nil || got != 2 {
		t.Errorf("with a wrong file: got the certificate %d, %v, want the last good one", got, err)
	}
}

func TestAWrongCertificateStopsTheStart(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	logger := slog.New(slog.DiscardHandler)
	if _, err := LoadCertificate(logger, filepath.Join(folder, "tls.crt"), filepath.Join(folder, "tls.key")); err == nil {
		t.Error("absent files are accepted")
	}
	second := func(_ any, err error) error { return err }
	expect.RefuseAll(t, []expect.WrongCall{
		{Function: "LoadCertificate", Parameter: "logger", Call: func() error { return second(LoadCertificate(nil, "a", "b")) }},
		{Function: "LoadCertificate", Parameter: "certificateFile", Call: func() error { return second(LoadCertificate(logger, "", "b")) }},
		{Function: "LoadCertificate", Parameter: "keyFile", Call: func() error { return second(LoadCertificate(logger, "a", " ")) }},
	})
}
