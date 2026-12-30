package expect

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Scrollout/scrollout-f2-shared/assert"
	"github.com/Scrollout/scrollout-f2-shared/wait"
)

// given has each port that FreePort gave to a test of this program.
//
//nolint:gochecknoglobals // The tests of one program share it, and each of them calls FreePort alone.
var given sync.Map

// FreePort gives the number of a port that no program uses. It gives each one only once.
func FreePort(t testing.TB) string {
	t.Helper()
	const firstPort = 20000
	// The system gives the ports from 32768 to each program that asks for any free one. So no other program gets one of these.
	const ports = 10000
	for range ports {
		port := strconv.FormatInt(firstPort+Must(rand.Int(rand.Reader, big.NewInt(ports))).Int64(), 10)
		if _, again := given.LoadOrStore(port, true); again {
			continue
		}
		// To listen here for a moment is no good test: a child program that starts now keeps the port open a little longer.
		connection, err := new(net.Dialer).DialContext(t.Context(), "tcp", "127.0.0.1:"+port)
		if err != nil {
			return port
		}
		NoError(t, connection.Close())
	}
	t.Fatal("there is no free port")
	return ""
}

// WriteCertificate writes tls.crt and tls.key with this number for the name part.f2.svc, and gives the certificate for the client.
func WriteCertificate(t testing.TB, folder string, number int64) *x509.Certificate {
	t.Helper()
	key := Must(ecdsa.GenerateKey(elliptic.P384(), rand.Reader))
	template := &x509.Certificate{
		SerialNumber: big.NewInt(number), DNSNames: []string{"part.f2.svc"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
	}
	content := Must(x509.CreateCertificate(rand.Reader, template, template, key.Public(), key))
	for name, block := range map[string]*pem.Block{
		"tls.crt": {Type: "CERTIFICATE", Bytes: content},
		"tls.key": {Type: "PRIVATE KEY", Bytes: Must(x509.MarshalPKCS8PrivateKey(key))},
	} {
		NoError(t, os.WriteFile(filepath.Join(folder, name), pem.EncodeToMemory(block), 0o600))
	}
	return Must(x509.ParseCertificate(content))
}

// Running starts a service in the program of the test, so the test also sees its code. It waits until the health port says
// that the service is ready, and then calls use. After that, the service must stop with the exit code 0.
func Running(t testing.TB, healthPort string, start func(ctx context.Context) int, use func()) {
	t.Helper()
	assert.Require(errors.Join(
		assert.ListenAddress("healthPort", "127.0.0.1:"+healthPort), assert.Present("start", start), assert.Present("use", use),
	))
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	// startTime is the limit for a service that a test starts.
	const startTime = 10 * time.Second
	starting, end := context.WithTimeout(ctx, startTime)
	defer end()
	ended := make(chan int, 1)
	go func() { ended <- start(ctx); end() }()
	backoff := wait.Backoff{First: 10 * time.Millisecond, Max: 200 * time.Millisecond}
	if err := wait.Until(starting, backoff, func(ctx context.Context) error { return askHealth(ctx, healthPort) }); err != nil {
		select {
		case code := <-ended:
			t.Fatalf("the service ended with the exit code %d before it was ready", code)
		default:
			t.Fatalf("the service is not ready: %v", err)
		}
	}
	use()
	stop()
	Equal(t, "exit code", <-ended, 0)
}

func askHealth(ctx context.Context, port string) error {
	request := Must(http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port+"/readyz", http.NoBody))
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	if response.StatusCode != http.StatusOK {
		err = errors.New(response.Status)
	}
	return errors.Join(err, response.Body.Close())
}
