package platform

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/Scrollout/scrollout-f2-shared/assert"
)

// Service runs HTTP servers and work in the background until its context ends.
type Service struct {
	logger   *slog.Logger
	servers  []*http.Server
	tasks    []func(ctx context.Context) error
	stopping atomic.Bool
	drain    time.Duration
}

// NewService answers /healthz and /readyz on the given address. They are for the probes of Kubernetes, and only the node reaches them.
// A service is ready when it can answer, not when the parts that it needs are there.
func NewService(logger *slog.Logger, healthAddress string) (*Service, error) {
	if err := errors.Join(assert.Present("logger", logger), assert.ListenAddress("healthAddress", healthAddress)); err != nil {
		return nil, err
	}
	// A stopping service still answers this long, until each caller knows that it is not ready.
	const drainTime = 2 * time.Second
	s := &Service{logger: logger, drain: drainTime}
	health := http.NewServeMux()
	health.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	health.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if s.stopping.Load() {
			http.Error(w, "The service stops", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	_ = s.serve(healthAddress, health)
	return s, nil
}

// Port is an HTTP port of a service.
type Port struct {
	Address string
	// Without a certificate, the port has no TLS of its own: the mesh encrypts its connections.
	Certificate *Certificate
	// Sender finds the address of the sender: ForwardedAddress or ConnectionAddress.
	Sender  func(*http.Request) string
	Handler http.Handler
	// Fail answers after an unexpected fault.
	Fail http.HandlerFunc
}

// Serve adds a port with trace context and a log line for each answer.
func (s *Service) Serve(port Port) error {
	observed, err := Observe(s.logger, port.Sender, port.Handler, port.Fail)
	err = errors.Join(assert.ListenAddress("Address", port.Address), err)
	if err != nil {
		return err
	}
	server := s.serve(port.Address, observed)
	if port.Certificate != nil {
		server.TLSConfig = port.Certificate.config()
	}
	return nil
}

// Go adds work in the background. It ends when its context ends. If it returns an error, the service stops.
func (s *Service) Go(task func(ctx context.Context) error) error {
	if err := assert.Present("task", task); err != nil {
		return err
	}
	s.tasks = append(s.tasks, task)
	return nil
}

func (s *Service) serve(address string, handler http.Handler) *http.Server {
	server := &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		// The admin proxy rejects a request with headers of more than 16 KB in the format of the errors. Go would send plain text.
		MaxHeaderBytes: 32 << 10,
		ErrorLog:       slog.NewLogLogger(s.logger.Handler(), slog.LevelWarn),
	}
	s.servers = append(s.servers, server)
	return server
}

// Run starts all servers and tasks. It returns after an orderly stop, or with the first fault.
func (s *Service) Run(ctx context.Context) error {
	listeners, err := s.listen(ctx)
	if err != nil {
		return err
	}
	// Tasks and requests keep their context until the servers have stopped.
	work, stopWork := context.WithCancel(context.WithoutCancel(ctx))
	defer stopWork()

	results := make(chan error, len(s.servers)+len(s.tasks))
	for i, server := range s.servers {
		go func() { results <- ignoreClosed(server.Serve(listeners[i])) }()
	}
	for _, task := range s.tasks {
		go func() { results <- s.runSafely(work, task) }()
	}
	s.logger.InfoContext(ctx, "service started")

	open := cap(results)
	var fault error
	select {
	case <-ctx.Done():
		s.stopping.Store(true)
		s.logger.InfoContext(work, "service stops")
		time.Sleep(s.drain)
	case fault = <-results:
		open--
		if fault == nil {
			fault = errors.New("a part of the service ended too early")
		}
	}

	// Kubernetes ends the process 30 s after the first signal.
	const stopTime = 20 * time.Second
	limit, cancel := context.WithTimeout(work, stopTime)
	defer cancel()
	for _, server := range s.servers {
		fault = errors.Join(fault, server.Shutdown(limit))
	}
	stopWork()
	return errors.Join(fault, collect(results, open, stopTime))
}

// runSafely is the recovery after a failed assertion in a task: it gives an error, so the service stops in order, and the platform
// starts it again.
func (s *Service) runSafely(ctx context.Context, task func(ctx context.Context) error) (err error) {
	defer func() {
		if fault := recover(); fault != nil {
			s.logger.ErrorContext(ctx, "unexpected fault", slog.String("fault", fmt.Sprint(fault)), slog.String("stack", string(debug.Stack())))
			err = fmt.Errorf("unexpected fault in a task: %v", fault)
		}
	}()
	return task(ctx)
}

// listen opens all ports first, so a used port is a fault at the start.
func (s *Service) listen(ctx context.Context) ([]net.Listener, error) {
	listeners := make([]net.Listener, 0, len(s.servers))
	var config net.ListenConfig
	for _, server := range s.servers {
		listener, err := config.Listen(ctx, "tcp", server.Addr)
		if err != nil {
			for _, opened := range listeners {
				err = errors.Join(err, opened.Close())
			}
			return nil, fmt.Errorf("open port: %w", err)
		}
		if server.TLSConfig != nil {
			listener = tls.NewListener(listener, server.TLSConfig)
		}
		listeners = append(listeners, listener)
	}
	return listeners, nil
}

// collect waits for the servers and tasks that still run.
func collect(results <-chan error, open int, limit time.Duration) error {
	end := time.After(limit)
	var faults error
	for range open {
		select {
		case err := <-results:
			if !errors.Is(err, context.Canceled) {
				faults = errors.Join(faults, err)
			}
		case <-end:
			return errors.Join(faults, errors.New("a part of the service did not stop in time"))
		}
	}
	return faults
}

func ignoreClosed(err error) error {
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
