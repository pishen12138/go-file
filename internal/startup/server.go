package startup

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"sync"
	"time"

	"go-file/internal/authn"
	"go-file/internal/intake"
)

const (
	shutdownTimeout     = 30 * time.Second
	requestDrainTimeout = 5 * time.Second
	maximumConnections  = 128
)

var errRequestDrainTimeout = errors.New("startup: active request drain timed out")

type onceListener struct {
	net.Listener
	once   sync.Once
	err    error
	slots  chan struct{}
	closed chan struct{}
}

func newOnceListener(listener net.Listener) *onceListener {
	return &onceListener{Listener: listener, slots: make(chan struct{}, maximumConnections), closed: make(chan struct{})}
}

func (listener *onceListener) Accept() (net.Conn, error) {
	select {
	case <-listener.closed:
		return nil, net.ErrClosed
	default:
	}
	select {
	case listener.slots <- struct{}{}:
	case <-listener.closed:
		return nil, net.ErrClosed
	}
	connection, err := listener.Listener.Accept()
	if err != nil {
		<-listener.slots
		return nil, err
	}
	return &limitedConnection{Conn: connection, release: func() { <-listener.slots }}, nil
}

type limitedConnection struct {
	net.Conn
	release func()
	once    sync.Once
}

func (connection *limitedConnection) Close() error {
	err := connection.Conn.Close()
	connection.once.Do(connection.release)
	return err
}

func (listener *onceListener) Close() error {
	listener.once.Do(func() {
		close(listener.closed)
		listener.err = listener.Listener.Close()
	})
	return listener.err
}

type runtimeServer struct {
	server   *http.Server
	listener *onceListener
	serveTLS bool
}

// Runtime owns all listeners, HTTP servers, and shared application resources
// for one process. Server remains the primary compatibility server.
type Runtime struct {
	Server      *http.Server
	HTTPServer  *http.Server
	HTTPSServer *http.Server
	endpoints   []runtimeServer
	// listener and serveTLS retain internal compatibility for single-listener
	// tests and callers. Dual-listener code uses endpoints.
	listener         *onceListener
	db               *sql.DB
	databaseLease    io.Closer
	intake           *intake.Service
	authority        io.Closer
	runtimeLease     io.Closer
	purgeWorker      *duePurgeWorker
	startPurgeWorker bool
	requests         *requestTracker
	httpListener     *dynamicHTTPListener
	serveTLS         bool
	drainTimeout     time.Duration

	closeOnce sync.Once
	closeErr  error
}

type runtimeLeaseHolder struct {
	mu      sync.Mutex
	lease   *authn.RuntimeLease
	closing bool
}

func (holder *runtimeLeaseHolder) Activate(ctx context.Context, manager *authn.Manager) error {
	if holder == nil || manager == nil {
		return authn.ErrInvalidOptions
	}
	holder.mu.Lock()
	defer holder.mu.Unlock()
	if holder.closing {
		return authn.ErrServiceUnavailable
	}
	if holder.lease != nil {
		return nil
	}
	status, err := manager.InstallationStatus(ctx)
	if err != nil {
		return err
	}
	if !status.Installed {
		return nil
	}
	lease, err := manager.RegisterRuntime(ctx)
	if err != nil {
		return err
	}
	holder.lease = lease
	return nil
}

func (holder *runtimeLeaseHolder) Set(lease *authn.RuntimeLease) error {
	if holder == nil || lease == nil {
		return authn.ErrInvalidOptions
	}
	holder.mu.Lock()
	defer holder.mu.Unlock()
	if holder.closing || holder.lease != nil {
		return authn.ErrConflict
	}
	holder.lease = lease
	return nil
}

func (holder *runtimeLeaseHolder) CheckReady() error {
	if holder == nil {
		return authn.ErrServiceUnavailable
	}
	holder.mu.Lock()
	defer holder.mu.Unlock()
	if holder.closing || holder.lease != nil && !holder.lease.Healthy() {
		return authn.ErrServiceUnavailable
	}
	return nil
}

func (holder *runtimeLeaseHolder) HealthyLease() bool {
	if holder == nil {
		return false
	}
	holder.mu.Lock()
	defer holder.mu.Unlock()
	return !holder.closing && holder.lease != nil && holder.lease.Healthy()
}

func (holder *runtimeLeaseHolder) HealthLost() <-chan struct{} {
	if holder == nil {
		return nil
	}
	holder.mu.Lock()
	defer holder.mu.Unlock()
	if holder.lease == nil {
		return nil
	}
	return holder.lease.HealthLost()
}

func (holder *runtimeLeaseHolder) Close() error {
	if holder == nil {
		return nil
	}
	holder.mu.Lock()
	holder.closing = true
	lease := holder.lease
	holder.lease = nil
	holder.mu.Unlock()
	if lease == nil {
		return nil
	}
	return lease.Close()
}

type requestTracker struct {
	handler http.Handler
	mu      sync.Mutex
	closing bool
	active  sync.WaitGroup
}

func newRequestTracker(handler http.Handler) *requestTracker {
	return &requestTracker{handler: handler}
}

func (tracker *requestTracker) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	tracker.mu.Lock()
	if tracker.closing {
		tracker.mu.Unlock()
		http.Error(response, "service unavailable", http.StatusServiceUnavailable)
		return
	}
	tracker.active.Add(1)
	tracker.mu.Unlock()
	defer tracker.active.Done()
	tracker.handler.ServeHTTP(response, request)
}

func (tracker *requestTracker) BeginClose() <-chan struct{} {
	done := make(chan struct{})
	if tracker == nil {
		close(done)
		return done
	}
	tracker.mu.Lock()
	tracker.closing = true
	tracker.mu.Unlock()
	go func() {
		tracker.active.Wait()
		close(done)
	}()
	return done
}

func newHTTPServer(address string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:                         address,
		Handler:                      handler,
		DisableGeneralOptionsHandler: true,
		ReadHeaderTimeout:            5 * time.Second,
		ReadTimeout:                  0,
		WriteTimeout:                 30 * time.Minute,
		IdleTimeout:                  60 * time.Second,
		MaxHeaderBytes:               32 << 10,
		ErrorLog:                     log.New(io.Discard, "", 0),
	}
}

// Serve runs until the server exits or ctx is canceled. Cancellation starts a
// bounded graceful shutdown and falls back to closing active connections.
func (runtime *Runtime) Serve(ctx context.Context) error {
	if ctx == nil {
		return errors.New("startup: serve context is required")
	}
	if runtime == nil || runtime.Server == nil || len(runtime.endpoints) == 0 || runtime.db == nil {
		return errors.New("startup: runtime is not initialized")
	}
	for _, endpoint := range runtime.endpoints {
		if endpoint.server == nil || endpoint.listener == nil {
			return errors.New("startup: runtime is not initialized")
		}
	}
	if runtime.startPurgeWorker && ctx.Err() == nil {
		if err := runtime.purgeWorker.Start(); err != nil {
			_ = runtime.Close()
			return err
		}
	}

	type serveResult struct{ err error }
	results := make(chan serveResult, len(runtime.endpoints))
	start := make(chan struct{})
	for _, endpoint := range runtime.endpoints {
		endpoint := endpoint
		go func() {
			<-start
			var err error
			if endpoint.serveTLS {
				err = endpoint.server.ServeTLS(endpoint.listener, "", "")
			} else {
				err = endpoint.server.Serve(endpoint.listener)
			}
			results <- serveResult{err: err}
		}()
	}
	close(start)
	if runtime.httpListener != nil {
		if err := runtime.httpListener.Start(); err != nil {
			_ = runtime.shutdownServers()
			for _, endpoint := range runtime.endpoints {
				_ = endpoint.listener.Close()
			}
			for range runtime.endpoints {
				<-results
			}
			_ = runtime.Close()
			return err
		}
	}

	completed := 0
	var serveErr error
	var httpFailures <-chan error
	if runtime.httpListener != nil {
		httpFailures = runtime.httpListener.Failures()
	}
	var purgeFailures <-chan error
	if runtime.purgeWorker != nil {
		purgeFailures = runtime.purgeWorker.failures
	}
	select {
	case <-ctx.Done():
	case result := <-results:
		completed++
		if result.err != nil && !errors.Is(result.err, http.ErrServerClosed) {
			serveErr = result.err
		}
	case serveErr = <-httpFailures:
	case serveErr = <-purgeFailures:
	}
	if runtime.purgeWorker != nil {
		runtime.purgeWorker.Stop()
	}
	shutdownErr := runtime.shutdownServers()
	// Shutdown can race a Serve goroutine before net/http registers its
	// listener. Closing the owned listeners guarantees every goroutine exits.
	for _, endpoint := range runtime.endpoints {
		_ = endpoint.listener.Close()
	}
	for completed < len(runtime.endpoints) {
		result := <-results
		completed++
		if serveErr == nil && result.err != nil && !errors.Is(result.err, http.ErrServerClosed) && !errors.Is(result.err, net.ErrClosed) {
			serveErr = result.err
		}
	}
	closeErr := runtime.Close()
	if runtime.purgeWorker != nil && runtime.purgeWorker.Err() != nil && serveErr == nil {
		serveErr = runtime.purgeWorker.Err()
	}

	if serveErr != nil {
		return serveErr
	}
	if shutdownErr != nil && !errors.Is(shutdownErr, context.Canceled) {
		return shutdownErr
	}
	return closeErr
}

func (runtime *Runtime) shutdownServers() error {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	serverCount := len(runtime.endpoints)
	if runtime.httpListener != nil {
		serverCount++
	}
	errorsByServer := make(chan error, serverCount)
	for _, endpoint := range runtime.endpoints {
		server := endpoint.server
		go func() { errorsByServer <- server.Shutdown(ctx) }()
	}
	if runtime.httpListener != nil {
		go func() { errorsByServer <- runtime.httpListener.Shutdown(ctx) }()
	}
	var first error
	for completed := 0; completed < serverCount; completed++ {
		if err := <-errorsByServer; err != nil && !errors.Is(err, http.ErrServerClosed) && first == nil {
			first = err
		}
	}
	if first != nil {
		for _, endpoint := range runtime.endpoints {
			_ = endpoint.server.Close()
		}
		if runtime.httpListener != nil {
			_ = runtime.httpListener.Close()
		}
	}
	return first
}

// Close immediately closes the HTTP server, then drains tracked handlers before
// releasing the intake and database. A timed-out drain finishes resource
// release in the background so active handlers never use closed dependencies.
func (runtime *Runtime) Close() error {
	if runtime == nil {
		return nil
	}
	runtime.closeOnce.Do(func() {
		var errs []error
		if runtime.httpListener != nil {
			if err := runtime.httpListener.Close(); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
				errs = append(errs, err)
			}
		}
		for _, endpoint := range runtime.endpoints {
			if err := endpoint.server.Close(); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
				errs = append(errs, err)
			}
			if err := endpoint.listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				errs = append(errs, err)
			}
		}
		drained := runtime.requests.BeginClose()
		if runtime.purgeWorker != nil {
			runtime.purgeWorker.Stop()
		}
		timeout := runtime.drainTimeout
		if timeout <= 0 {
			timeout = requestDrainTimeout
		}
		timer := time.NewTimer(timeout)
		select {
		case <-drained:
			timer.Stop()
			errs = append(errs, runtime.closeOwnedResources()...)
		case <-timer.C:
			errs = append(errs, errRequestDrainTimeout)
			go func() {
				<-drained
				_ = runtime.closeOwnedResources()
			}()
		}
		if len(errs) != 0 {
			runtime.closeErr = errs[0]
			for _, err := range errs[1:] {
				runtime.closeErr = &resourceCloseError{primary: runtime.closeErr, secondary: err}
			}
		}
	})
	return runtime.closeErr
}

func (runtime *Runtime) closeOwnedResources() []error {
	var errs []error
	if runtime.purgeWorker != nil {
		runtime.purgeWorker.Wait()
	}
	if runtime.intake != nil {
		if err := runtime.intake.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if runtime.runtimeLease != nil {
		if err := runtime.runtimeLease.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if runtime.authority != nil {
		if err := runtime.authority.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if runtime.databaseLease != nil {
		if err := runtime.databaseLease.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if runtime.db != nil {
		if err := runtime.db.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

type resourceCloseError struct {
	primary   error
	secondary error
}

func (err *resourceCloseError) Error() string { return "startup: close runtime resources failed" }

func (err *resourceCloseError) Unwrap() error { return err.primary }

func (err *resourceCloseError) Is(target error) bool {
	return errors.Is(err.primary, target) || errors.Is(err.secondary, target)
}
