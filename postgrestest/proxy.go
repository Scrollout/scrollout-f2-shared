package postgrestest

import (
	"context"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Scrollout/scrollout-f2-shared/assert"
)

// Proxy passes connections on to PostgreSQL. It can let them go silent, as after the fault of a node: they stay open,
// but no answer comes any more.
type Proxy struct {
	Address string
	server  string

	mutex sync.Mutex
	open  []*link
	away  atomic.Bool
}

type link struct {
	client, server net.Conn
	silent         atomic.Bool
}

// NewProxy starts a proxy for the server of the database.
func NewProxy(t testing.TB, database *Database) *Proxy {
	t.Helper()
	if err := assert.Present("database", database); err != nil {
		t.Fatal(err)
	}
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	proxy := &Proxy{Address: listener.Addr().String(), server: database.server.Host}
	t.Cleanup(func() { _ = listener.Close(); proxy.close() })
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			proxy.connect(client)
		}
	}()
	return proxy
}

func (p *Proxy) connect(client net.Conn) {
	if p.away.Load() {
		_ = client.Close()
		return
	}
	server, err := new(net.Dialer).DialContext(context.Background(), "tcp", p.server)
	if err != nil {
		_ = client.Close()
		return
	}
	added := &link{client: client, server: server}
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.open = append(p.open, added)
	go added.pass(client, server)
	go added.pass(server, client)
}

func (l *link) pass(from io.Reader, to io.WriteCloser) {
	defer func() { _ = to.Close() }()
	buffer := make([]byte, 64<<10)
	for {
		size, err := from.Read(buffer)
		if err != nil {
			return
		}
		if !l.silent.Load() {
			_, _ = to.Write(buffer[:size])
		}
	}
}

// Silence lets each open connection go silent. A new connection works.
func (p *Proxy) Silence() {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	for _, link := range p.open {
		link.silent.Store(true)
	}
}

// Stop closes all connections, and each new one at once, as a PostgreSQL that does not run. Start ends this.
func (p *Proxy) Stop() {
	p.away.Store(true)
	p.close()
}

// Start passes new connections on again.
func (p *Proxy) Start() { p.away.Store(false) }

func (p *Proxy) close() {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	for _, link := range p.open {
		_ = link.client.Close()
		_ = link.server.Close()
	}
}

// SilentServer takes each connection and never answers, as a frozen PostgreSQL does. It gives its host and port.
func SilentServer(t testing.TB) string {
	t.Helper()
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var open sync.WaitGroup
	open.Go(func() {
		for {
			connection, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			t.Cleanup(func() { _ = connection.Close() })
		}
	})
	t.Cleanup(func() { _ = listener.Close(); open.Wait() })
	return listener.Addr().String()
}
