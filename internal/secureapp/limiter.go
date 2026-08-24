package secureapp

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"io"
	"math"
	"net"
	"sync"
	"time"
)

const (
	defaultRateLimitEntries = 4096
	rateLimitPeriod         = time.Minute
	requestRateLimit        = 120
	maxConcurrentDownloads  = 64
	maxDownloadsPerIP       = 4
	maxDownloadsPerShare    = 4
	maxConcurrentBlobHashes = 4
	downloadBytesPerSecond  = 128 << 20
	downloadBandwidthBurst  = 128 << 10
	downloadCopyBufferSize  = 32 << 10
	requestEntryReserve     = 64
)

// RateLimitOperation identifies an unauthenticated operation class.
type RateLimitOperation string

const (
	RateLimitBeginLogin               RateLimitOperation = "begin-login"
	RateLimitPasswordLogin            RateLimitOperation = "password-login"
	RateLimitTokenAuthentication      RateLimitOperation = "token-authentication"
	RateLimitSessionAuthentication    RateLimitOperation = "session-authentication"
	RateLimitBootstrap                RateLimitOperation = "bootstrap"
	RateLimitPasswordReauthentication RateLimitOperation = "password-reauthentication"
)

// RateLimiter gates expensive authentication operations.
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
	case RateLimitPasswordReauthentication:
		return ratePolicy{clientTokens: 5, globalTokens: 100}, true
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
		globals:    make(map[RateLimitOperation]tokenBucket, 6),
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

// requestRateLimiter owns fixed, process-local abuse controls. Separate maps
// prevent Share capability churn from consuming the site-wide client map.
type requestRateLimiter struct {
	mu           sync.Mutex
	clock        func() time.Time
	maxEntries   int
	lastNow      time.Time
	site         map[[16]byte]tokenBucket
	shareClients map[[16]byte]tokenBucket
	capabilities map[[32]byte]tokenBucket
	siteSweep    time.Time
	shareSweep   time.Time
	capSweep     time.Time
}

func newRequestRateLimiter(clock func() time.Time, maxEntries int) (*requestRateLimiter, error) {
	if clock == nil || maxEntries < 1 {
		return nil, errInvalidOptions
	}
	now := clock()
	if now.IsZero() {
		return nil, errInvalidOptions
	}
	return &requestRateLimiter{
		clock: clock, maxEntries: maxEntries, lastNow: now,
		site: make(map[[16]byte]tokenBucket), shareClients: make(map[[16]byte]tokenBucket),
		capabilities: make(map[[32]byte]tokenBucket),
	}, nil
}

func (l *requestRateLimiter) Allow(clientIP net.IP, capability *[32]byte) (bool, time.Duration) {
	ip, valid := canonicalIPKey(clientIP)
	if !valid {
		return false, rateLimitPeriod
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.clock()
	if now.IsZero() || now.Before(l.lastNow) {
		return false, rateLimitPeriod
	}
	l.lastNow = now

	siteEntries := l.maxEntries
	if capability != nil {
		reserve := min(requestEntryReserve, max(1, l.maxEntries/4))
		siteEntries -= reserve
	}
	site, found, retry := requestBucket(l.site, ip, now, siteEntries, &l.siteSweep)
	if !found {
		return false, retry
	}
	if site.tokens < 1 {
		l.site[ip] = site
		return false, retryDuration(site.tokens, requestRateLimit)
	}

	var shareClient tokenBucket
	var capabilityBucket tokenBucket
	if capability != nil {
		shareClient, found, retry = requestBucket(l.shareClients, ip, now, l.maxEntries, &l.shareSweep)
		if !found {
			return false, retry
		}
		capabilityBucket, found, retry = requestBucket(l.capabilities, *capability, now, l.maxEntries, &l.capSweep)
		if !found {
			return false, retry
		}
		if shareClient.tokens < 1 || capabilityBucket.tokens < 1 {
			l.shareClients[ip] = shareClient
			l.capabilities[*capability] = capabilityBucket
			retry = retryDuration(shareClient.tokens, requestRateLimit)
			if candidate := retryDuration(capabilityBucket.tokens, requestRateLimit); candidate > retry {
				retry = candidate
			}
			return false, retry
		}
	}

	site.tokens--
	l.site[ip] = site
	if capability != nil {
		shareClient.tokens--
		capabilityBucket.tokens--
		l.shareClients[ip] = shareClient
		l.capabilities[*capability] = capabilityBucket
	}
	return true, 0
}

func requestBucket[K comparable](buckets map[K]tokenBucket, key K, now time.Time, maxEntries int, lastSweep *time.Time) (tokenBucket, bool, time.Duration) {
	bucket, found := buckets[key]
	if found {
		return refillBucket(bucket, requestRateLimit, now), true, 0
	}
	if len(buckets) >= maxEntries && (lastSweep.IsZero() || now.Sub(*lastSweep) >= time.Second) {
		*lastSweep = now
		for candidate, existing := range buckets {
			if refillBucket(existing, requestRateLimit, now).tokens >= requestRateLimit {
				delete(buckets, candidate)
			}
		}
	}
	if len(buckets) >= maxEntries {
		return tokenBucket{}, false, rateLimitPeriod
	}
	return tokenBucket{tokens: requestRateLimit, last: now}, true, 0
}

func capabilityPseudonym(key []byte, token string) [32]byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte("gfp-secureapp-share-capability-v1\x00"))
	_, _ = mac.Write([]byte(token))
	var pseudonym [32]byte
	copy(pseudonym[:], mac.Sum(nil))
	return pseudonym
}

type downloadAdmission struct {
	mu           sync.Mutex
	global       int
	clients      map[[16]byte]int
	capabilities map[[32]byte]int
}

func newDownloadAdmission() *downloadAdmission {
	return &downloadAdmission{clients: make(map[[16]byte]int), capabilities: make(map[[32]byte]int)}
}

func (a *downloadAdmission) TryAcquire(clientIP net.IP, capability *[32]byte) (func(), bool) {
	ip, valid := canonicalIPKey(clientIP)
	if !valid {
		return nil, false
	}
	a.mu.Lock()
	if a.global >= maxConcurrentDownloads || a.clients[ip] >= maxDownloadsPerIP || capability != nil && a.capabilities[*capability] >= maxDownloadsPerShare {
		a.mu.Unlock()
		return nil, false
	}
	a.global++
	a.clients[ip]++
	if capability != nil {
		a.capabilities[*capability]++
	}
	a.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			a.mu.Lock()
			a.global--
			a.clients[ip]--
			if a.clients[ip] == 0 {
				delete(a.clients, ip)
			}
			if capability != nil {
				a.capabilities[*capability]--
				if a.capabilities[*capability] == 0 {
					delete(a.capabilities, *capability)
				}
			}
			a.mu.Unlock()
		})
	}, true
}

type aggregateBandwidthLimiter struct {
	mu     sync.Mutex
	tokens float64
	last   time.Time
}

func newAggregateBandwidthLimiter() *aggregateBandwidthLimiter {
	return &aggregateBandwidthLimiter{tokens: downloadBandwidthBurst, last: time.Now()}
}

func (l *aggregateBandwidthLimiter) Wait(ctx context.Context, size int) error {
	if ctx == nil {
		return context.Canceled
	}
	if size < 1 || size > downloadCopyBufferSize {
		return errInvalidOptions
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		l.mu.Lock()
		now := time.Now()
		if now.After(l.last) {
			l.tokens = math.Min(downloadBandwidthBurst, l.tokens+now.Sub(l.last).Seconds()*downloadBytesPerSecond)
			l.last = now
		}
		if l.tokens >= float64(size) {
			l.tokens -= float64(size)
			l.mu.Unlock()
			return nil
		}
		missing := float64(size) - l.tokens
		wait := time.Duration(math.Ceil(missing / downloadBytesPerSecond * float64(time.Second)))
		if wait < time.Microsecond {
			wait = time.Microsecond
		}
		l.mu.Unlock()

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			return ctx.Err()
		case <-timer.C:
		}
	}
}

type bandwidthWriter struct {
	ctx     context.Context
	writer  io.Writer
	limiter *aggregateBandwidthLimiter
}

func (w *bandwidthWriter) Write(value []byte) (int, error) {
	if len(value) == 0 {
		return w.writer.Write(value)
	}
	if err := w.limiter.Wait(w.ctx, len(value)); err != nil {
		return 0, err
	}
	return w.writer.Write(value)
}

type rateLimitError struct{ retryAfter time.Duration }

func (e rateLimitError) Error() string { return "secureapp: rate limit exceeded" }
