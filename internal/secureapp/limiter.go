package secureapp

import (
	"math"
	"net"
	"sync"
	"time"
)

const (
	defaultRateLimitEntries = 4096
	rateLimitPeriod         = time.Minute
)

// RateLimitOperation identifies an unauthenticated operation class.
type RateLimitOperation string

const (
	RateLimitBeginLogin            RateLimitOperation = "begin-login"
	RateLimitPasswordLogin         RateLimitOperation = "password-login"
	RateLimitTokenAuthentication   RateLimitOperation = "token-authentication"
	RateLimitSessionAuthentication RateLimitOperation = "session-authentication"
	RateLimitBootstrap             RateLimitOperation = "bootstrap"
)

// RateLimiter gates expensive unauthenticated authentication operations.
type RateLimiter interface {
	Allow(clientIP net.IP, operation RateLimitOperation) (allowed bool, retryAfter time.Duration)
}

type ratePolicy struct {
	clientTokens float64
	globalTokens float64
}

func policyFor(operation RateLimitOperation) (ratePolicy, bool) {
	switch operation {
	case RateLimitBootstrap:
		return ratePolicy{clientTokens: 5, globalTokens: 30}, true
	case RateLimitBeginLogin:
		return ratePolicy{clientTokens: 5, globalTokens: 100}, true
	case RateLimitPasswordLogin:
		return ratePolicy{clientTokens: 5, globalTokens: 100}, true
	case RateLimitTokenAuthentication:
		return ratePolicy{clientTokens: 5, globalTokens: 500}, true
	case RateLimitSessionAuthentication:
		return ratePolicy{clientTokens: 20, globalTokens: 500}, true
	default:
		return ratePolicy{}, false
	}
}

type clientRateKey struct {
	ip        [16]byte
	operation RateLimitOperation
}

type tokenBucket struct {
	tokens float64
	last   time.Time
}

type localRateLimiter struct {
	mu         sync.Mutex
	clock      func() time.Time
	maxEntries int
	lastNow    time.Time
	clients    map[clientRateKey]tokenBucket
	globals    map[RateLimitOperation]tokenBucket
}

func newLocalRateLimiter(clock func() time.Time, maxEntries int) (*localRateLimiter, error) {
	if clock == nil || maxEntries < 1 {
		return nil, errInvalidOptions
	}
	now := clock()
	if now.IsZero() {
		return nil, errInvalidOptions
	}
	return &localRateLimiter{
		clock:      clock,
		maxEntries: maxEntries,
		lastNow:    now,
		clients:    make(map[clientRateKey]tokenBucket),
		globals:    make(map[RateLimitOperation]tokenBucket, 5),
	}, nil
}

func (l *localRateLimiter) Allow(clientIP net.IP, operation RateLimitOperation) (bool, time.Duration) {
	policy, validOperation := policyFor(operation)
	ip, validIP := canonicalIPKey(clientIP)
	if !validOperation || !validIP {
		return false, rateLimitPeriod
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.clock()
	if now.IsZero() || now.Before(l.lastNow) {
		return false, rateLimitPeriod
	}
	l.lastNow = now

	global := l.globals[operation]
	if global.last.IsZero() {
		global = tokenBucket{tokens: policy.globalTokens, last: now}
	} else {
		global = refillBucket(global, policy.globalTokens, now)
	}
	if global.tokens < 1 {
		l.globals[operation] = global
		return false, retryDuration(global.tokens, policy.globalTokens)
	}

	key := clientRateKey{ip: ip, operation: operation}
	client, found := l.clients[key]
	if !found {
		if len(l.clients) >= l.maxEntries {
			l.reclaimFullBuckets(now)
		}
		if len(l.clients) >= l.maxEntries {
			return false, l.capacityRetry(now)
		}
		client = tokenBucket{tokens: policy.clientTokens, last: now}
	} else {
		client = refillBucket(client, policy.clientTokens, now)
	}
	if client.tokens < 1 {
		l.clients[key] = client
		return false, retryDuration(client.tokens, policy.clientTokens)
	}

	global.tokens--
	client.tokens--
	l.globals[operation] = global
	l.clients[key] = client
	return true, 0
}

func canonicalIPKey(ip net.IP) ([16]byte, bool) {
	var key [16]byte
	canonical := ip.To16()
	if canonical == nil {
		return key, false
	}
	copy(key[:], canonical)
	if ip.To4() == nil {
		for i := 8; i < len(key); i++ {
			key[i] = 0
		}
	}
	return key, true
}

func refillBucket(bucket tokenBucket, capacity float64, now time.Time) tokenBucket {
	if !now.After(bucket.last) {
		return bucket
	}
	bucket.tokens = math.Min(capacity, bucket.tokens+now.Sub(bucket.last).Seconds()*capacity/rateLimitPeriod.Seconds())
	bucket.last = now
	return bucket
}

func retryDuration(tokens, capacity float64) time.Duration {
	seconds := math.Ceil((1 - tokens) * rateLimitPeriod.Seconds() / capacity)
	if seconds < 1 {
		seconds = 1
	}
	return time.Duration(seconds) * time.Second
}

func (l *localRateLimiter) reclaimFullBuckets(now time.Time) {
	for key, bucket := range l.clients {
		policy, ok := policyFor(key.operation)
		if ok && refillBucket(bucket, policy.clientTokens, now).tokens >= policy.clientTokens {
			delete(l.clients, key)
		}
	}
}

func (l *localRateLimiter) capacityRetry(now time.Time) time.Duration {
	retry := rateLimitPeriod
	for key, bucket := range l.clients {
		policy, ok := policyFor(key.operation)
		if !ok {
			continue
		}
		current := refillBucket(bucket, policy.clientTokens, now)
		missing := policy.clientTokens - current.tokens
		candidate := time.Duration(math.Ceil(missing*rateLimitPeriod.Seconds()/policy.clientTokens)) * time.Second
		if candidate < time.Second {
			candidate = time.Second
		}
		if candidate < retry {
			retry = candidate
		}
	}
	return retry
}

type rateLimitError struct{ retryAfter time.Duration }

func (e rateLimitError) Error() string { return "secureapp: rate limit exceeded" }
