package startup

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"

	"go-file/internal/authn"
	"go-file/internal/secureapp"
)

var (
	errHTTPListenerClosed     = errors.New("startup: HTTP listener control is closed")
	errHTTPListenerTransition = errors.New("startup: HTTP listener transition is not current")
	errHTTPListenerExited     = errors.New("startup: HTTP listener exited unexpectedly")
)

type dynamicHTTPGeneration struct {
	server   *http.Server
	listener *onceListener
	done     chan struct{}

	mu       sync.Mutex
	serveErr error
	started  bool
	stopping bool
}

func (generation *dynamicHTTPGeneration) start() bool {
	generation.mu.Lock()
	defer generation.mu.Unlock()
	if generation.started {
		return false
	}
	generation.started = true
	return true
}

func (generation *dynamicHTTPGeneration) wasStarted() bool {
	generation.mu.Lock()
	defer generation.mu.Unlock()
	return generation.started
}

func (generation *dynamicHTTPGeneration) requestStop() {
	generation.mu.Lock()
	generation.stopping = true
	generation.mu.Unlock()
}

func (generation *dynamicHTTPGeneration) complete(err error) bool {
	generation.mu.Lock()
	generation.serveErr = err
	controlled := generation.stopping
	generation.mu.Unlock()
	close(generation.done)
	return !controlled || err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed)
}

type dynamicHTTPListener struct {
	mu sync.Mutex

	network   string
	address   string
	listen    func(string, string) (net.Listener, error)
	serverFor func() *http.Server

	current *dynamicHTTPGeneration
	pending *dynamicHTTPTransition
	running bool
	closed  bool

	failures chan error
}

func newDynamicHTTPListener(network, address string, listen func(string, string) (net.Listener, error)) *dynamicHTTPListener {
	return &dynamicHTTPListener{
		network: network, address: address, listen: listen,
		failures: make(chan error, 1),
	}
}

func (listener *dynamicHTTPListener) setServerFactory(factory func() *http.Server) {
	listener.mu.Lock()
	defer listener.mu.Unlock()
	listener.serverFor = factory
}

func (listener *dynamicHTTPListener) EffectiveState() authn.HTTPListenerDesiredState {
	listener.mu.Lock()
	defer listener.mu.Unlock()
	if listener.current != nil {
		return authn.HTTPListenerEnabled
	}
	return authn.HTTPListenerDisabled
}

func (listener *dynamicHTTPListener) Prepare(ctx context.Context, desired authn.HTTPListenerDesiredState) (secureapp.HTTPListenerRuntimeTransition, error) {
	if ctx == nil {
		return nil, errors.New("startup: HTTP listener context is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if desired != authn.HTTPListenerEnabled && desired != authn.HTTPListenerDisabled {
		return nil, errors.New("startup: invalid HTTP listener state")
	}

	transition := &dynamicHTTPTransition{listener: listener, desired: desired}
	listener.mu.Lock()
	if listener.closed {
		listener.mu.Unlock()
		return nil, errHTTPListenerClosed
	}
	if listener.pending != nil {
		listener.mu.Unlock()
		return nil, errHTTPListenerTransition
	}
	if desired == authn.HTTPListenerDisabled || listener.current != nil {
		listener.pending = transition
		listener.mu.Unlock()
		return transition, nil
	}
	serverFor := listener.serverFor
	listener.pending = transition
	listener.mu.Unlock()

	if serverFor == nil {
		listener.abort(transition)
		return nil, errors.New("startup: HTTP server factory is required")
	}
	server := serverFor()
	if server == nil {
		listener.abort(transition)
		return nil, errors.New("startup: HTTP server is required")
	}
	bound, err := listener.listen(listener.network, listener.address)
	if err != nil {
		if bound != nil {
			_ = bound.Close()
		}
		listener.abort(transition)
		return nil, err
	}
	if nilInterface(bound) {
		listener.abort(transition)
		return nil, errors.New("startup: HTTP listener is required")
	}
	generation := &dynamicHTTPGeneration{server: server, listener: newOnceListener(bound), done: make(chan struct{})}
	if err := ctx.Err(); err != nil {
		_ = generation.listener.Close()
		listener.abort(transition)
		return nil, err
	}

	listener.mu.Lock()
	if listener.closed || listener.pending != transition {
		listener.mu.Unlock()
		_ = generation.listener.Close()
		return nil, errHTTPListenerClosed
	}
	transition.generation = generation
	listener.mu.Unlock()
	return transition, nil
}

func (listener *dynamicHTTPListener) commit(transition *dynamicHTTPTransition) error {
	listener.mu.Lock()
	if listener.closed || listener.pending != transition {
		listener.mu.Unlock()
		return errHTTPListenerTransition
	}
	if transition.desired == authn.HTTPListenerEnabled {
		if listener.current == nil {
			if transition.generation == nil {
				listener.mu.Unlock()
				return errHTTPListenerTransition
			}
			listener.current = transition.generation
		}
		generation := listener.current
		listener.pending = nil
		start := listener.running && generation.start()
		listener.mu.Unlock()
		if start {
			go listener.serve(generation)
		}
		return nil
	}

	generation := listener.current
	if generation != nil {
		generation.requestStop()
	}
	listener.mu.Unlock()

	var stopErr error
	if generation != nil {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		stopErr = stopDynamicHTTPGeneration(ctx, generation, true)
		cancel()
	}

	listener.mu.Lock()
	if listener.current == generation {
		listener.current = nil
	}
	if listener.pending == transition {
		listener.pending = nil
	}
	closed := listener.closed
	listener.mu.Unlock()
	if closed && stopErr == nil {
		return errHTTPListenerClosed
	}
	return stopErr
}

func (listener *dynamicHTTPListener) abort(transition *dynamicHTTPTransition) {
	listener.mu.Lock()
	if listener.pending != transition {
		listener.mu.Unlock()
		return
	}
	listener.pending = nil
	generation := transition.generation
	listener.mu.Unlock()
	if generation != nil {
		_ = generation.server.Close()
		_ = generation.listener.Close()
	}
}

func (listener *dynamicHTTPListener) Start() error {
	listener.mu.Lock()
	if listener.closed {
		listener.mu.Unlock()
		return errHTTPListenerClosed
	}
	if listener.running {
		listener.mu.Unlock()
		return nil
	}
	listener.running = true
	generation := listener.current
	start := generation != nil && generation.start()
	listener.mu.Unlock()
	if start {
		go listener.serve(generation)
	}
	return nil
}

func (listener *dynamicHTTPListener) serve(generation *dynamicHTTPGeneration) {
	err := generation.server.Serve(generation.listener)
	unexpected := generation.complete(err)
	_ = generation.listener.Close()
	if !unexpected {
		return
	}
	if err == nil || errors.Is(err, http.ErrServerClosed) || errors.Is(err, net.ErrClosed) {
		err = errHTTPListenerExited
	}
	select {
	case listener.failures <- err:
	default:
	}
}

func (listener *dynamicHTTPListener) Failures() <-chan error {
	if listener == nil {
		return nil
	}
	return listener.failures
}

func (listener *dynamicHTTPListener) Shutdown(ctx context.Context) error {
	if listener == nil {
		return nil
	}
	listener.mu.Lock()
	listener.closed = true
	listener.running = false
	pending := listener.pending
	listener.pending = nil
	current := listener.current
	if current != nil {
		current.requestStop()
	}
	listener.mu.Unlock()

	if pending != nil && pending.generation != nil && pending.generation != current {
		_ = pending.generation.server.Close()
		_ = pending.generation.listener.Close()
	}
	if current == nil {
		return nil
	}
	err := stopDynamicHTTPGeneration(ctx, current, true)
	listener.mu.Lock()
	if listener.current == current {
		listener.current = nil
	}
	listener.mu.Unlock()
	return err
}

func (listener *dynamicHTTPListener) Close() error {
	if listener == nil {
		return nil
	}
	listener.mu.Lock()
	listener.closed = true
	listener.running = false
	pending := listener.pending
	listener.pending = nil
	current := listener.current
	listener.current = nil
	if current != nil {
		current.requestStop()
	}
	listener.mu.Unlock()

	var first error
	generations := []*dynamicHTTPGeneration{pendingGeneration(pending)}
	if current != pendingGeneration(pending) {
		generations = append(generations, current)
	}
	for _, generation := range generations {
		if generation == nil {
			continue
		}
		if err := generation.server.Close(); err != nil && !errors.Is(err, http.ErrServerClosed) && first == nil {
			first = err
		}
		if err := generation.listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) && first == nil {
			first = err
		}
	}
	return first
}

func pendingGeneration(transition *dynamicHTTPTransition) *dynamicHTTPGeneration {
	if transition == nil {
		return nil
	}
	return transition.generation
}

func stopDynamicHTTPGeneration(ctx context.Context, generation *dynamicHTTPGeneration, force bool) error {
	err := generation.server.Shutdown(ctx)
	if errors.Is(err, http.ErrServerClosed) || errors.Is(err, net.ErrClosed) {
		err = nil
	}
	if closeErr := generation.listener.Close(); err == nil && closeErr != nil && !errors.Is(closeErr, net.ErrClosed) {
		err = closeErr
	}
	if err != nil && force {
		_ = generation.server.Close()
		_ = generation.listener.Close()
	}
	if generation.wasStarted() {
		<-generation.done
	}
	return err
}

type dynamicHTTPTransition struct {
	listener   *dynamicHTTPListener
	desired    authn.HTTPListenerDesiredState
	generation *dynamicHTTPGeneration

	mu         sync.Mutex
	committing bool
	complete   bool
	err        error
}

func (transition *dynamicHTTPTransition) Commit() error {
	transition.mu.Lock()
	if transition.complete {
		err := transition.err
		transition.mu.Unlock()
		return err
	}
	if transition.committing {
		transition.mu.Unlock()
		return errHTTPListenerTransition
	}
	transition.committing = true
	transition.mu.Unlock()

	committed := false
	defer func() {
		if !committed {
			transition.mu.Lock()
			transition.committing = false
			transition.mu.Unlock()
		}
	}()
	err := transition.listener.commit(transition)
	transition.mu.Lock()
	transition.committing = false
	transition.complete = true
	transition.err = err
	transition.mu.Unlock()
	committed = true
	return err
}

func (transition *dynamicHTTPTransition) Abort() {
	transition.mu.Lock()
	if transition.complete || transition.committing {
		transition.mu.Unlock()
		return
	}
	transition.complete = true
	transition.err = errHTTPListenerTransition
	transition.mu.Unlock()
	transition.listener.abort(transition)
}

var _ secureapp.HTTPListenerRuntimeControl = (*dynamicHTTPListener)(nil)
var _ secureapp.HTTPListenerRuntimeTransition = (*dynamicHTTPTransition)(nil)
