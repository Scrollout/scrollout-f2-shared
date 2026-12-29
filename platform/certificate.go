package platform

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/Scrollout/scrollout-f2-shared/assert"
)

// Certificate is the certificate of a port with HTTPS. It reads its files for each new connection, because cert-manager renews them.
type Certificate struct {
	logger                   *slog.Logger
	certificateFile, keyFile string

	mutex sync.Mutex
	last  *tls.Certificate
}

// LoadCertificate reads both files in PEM format, so a wrong one is a fault at the start.
func LoadCertificate(logger *slog.Logger, certificateFile, keyFile string) (*Certificate, error) {
	if err := errors.Join(assert.Present("logger", logger), assert.Text("certificateFile", certificateFile), assert.Text("keyFile", keyFile)); err != nil {
		return nil, err
	}
	loaded, err := tls.LoadX509KeyPair(certificateFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("load the certificate of the service: %w", err)
	}
	return &Certificate{logger: logger, certificateFile: certificateFile, keyFile: keyFile, last: &loaded}, nil
}

// current keeps the last good certificate if the files do not fit together, e.g. during a renewal.
func (c *Certificate) current(ctx context.Context) *tls.Certificate {
	loaded, err := tls.LoadX509KeyPair(c.certificateFile, c.keyFile)
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if err != nil {
		c.logger.WarnContext(ctx, "the certificate of the service is not readable, so the last one stays in use", slog.Any("error", err))
		return c.last
	}
	c.last = &loaded
	return c.last
}

// config permits only the hybrid key exchange, and P-384 for a client without it: the NSA asks to remove X25519 and P-256.
func (c *Certificate) config() *tls.Config {
	return &tls.Config{
		MinVersion:       tls.VersionTLS12,
		CurvePreferences: []tls.CurveID{tls.X25519MLKEM768, tls.CurveP384},
		GetCertificate:   func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) { return c.current(hello.Context()), nil },
	}
}
