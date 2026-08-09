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

// Runtime owns the listener, HTTP server, and database for one process.
// Serve or Close releases both owned resources exactly once.
type Runtime struct {
	Server        *http.Server
	listener      *onceListener
	db            *sql.DB
	databaseLease io.Closer
	intake        *intake.Service
	authority     io.Closer
	requests      *requestTracker
	direct        bool
	drainTimeout  time.Duration

	closeOnce sync.Once
	closeErr  error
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
	if runtime == nil || runtime.Server == nil || runtime.listener == nil || runtime.db == nil {
		return errors.New("startup: runtime is not initialized")
	}

	serveDone := make(chan struct{})
	shutdownDone := make(chan error, 1)
	go func() {
		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
			err := runtime.Server.Shutdown(shutdownCtx)
			cancel()
			if err != nil {
				_ = runtime.Server.Close()
			}
			shutdownDone <- err
		case <-serveDone:
			shutdownDone <- nil
		}
	}()

	var err error
	if runtime.direct {
		err = runtime.Server.ServeTLS(runtime.listener, "", "")
	} else {
		err = runtime.Server.Serve(runtime.listener)
	}
	close(serveDone)
	shutdownErr := <-shutdownDone
	closeErr := runtime.Close()

	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	if err != nil {
		return err
	}
	if shutdownErr != nil && !errors.Is(shutdownErr, context.Canceled) {
		return shutdownErr
	}
	return closeErr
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
		if runtime.Server != nil {
			if err := runtime.Server.Close(); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
				errs = append(errs, err)
			}
		}
		if runtime.listener != nil {
			if err := runtime.listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				errs = append(errs, err)
			}
		}
		drained := runtime.requests.BeginClose()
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
	if runtime.intake != nil {
		if err := runtime.intake.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if runtime.authority != nil {
		if err := runtime.authority.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if runtime.db != nil {
		if err := runtime.db.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if runtime.databaseLease != nil {
		if err := runtime.databaseLease.Close(); err != nil {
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
