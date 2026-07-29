// Package password provides bounded Argon2id password hashing and verification.
package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

const (
	DefaultMemory         uint32 = 64 * 1024 // KiB
	DefaultIterations     uint32 = 3
	DefaultParallelism    uint8  = 1
	DefaultSaltLength     uint32 = 16
	DefaultKeyLength      uint32 = 32
	DefaultMaxConcurrency        = 1

	MaxPasswordLength = 1024

	MinimumMemory      uint32 = 8 // Argon2 requires at least 8 KiB per lane.
	MaximumMemory      uint32 = 256 * 1024
	MaximumIterations  uint32 = 10
	MaximumParallelism uint8  = 16
	MinimumSaltLength  uint32 = 8
	MaximumSaltLength  uint32 = 64
	MinimumKeyLength   uint32 = 16
	MaximumKeyLength   uint32 = 64

	MinimumBcryptCost = 12
	MaximumBcryptCost = 16

	maxEncodedHashLength = 512
)

var (
	ErrEmptyPassword    = errors.New("password: empty password")
	ErrPasswordTooLong  = errors.New("password: password exceeds 1024 bytes")
	ErrInvalidHash      = errors.New("password: invalid encoded hash")
	ErrBcryptCostTooLow = errors.New("password: bcrypt cost is below 12")
	ErrInvalidOptions   = errors.New("password: invalid options")
	ErrNilContext       = errors.New("password: nil context")
)

// Options configures randomness and concurrency. The Argon2id fields may be
// zero or their Default values; any other value is rejected so callers cannot
// weaken or change the frozen hashing policy. Memory is measured in KiB. Rand
// must be a CSPRNG and defaults to crypto/rand.Reader.
type Options struct {
	Memory         uint32
	Iterations     uint32
	Parallelism    uint8
	SaltLength     uint32
	KeyLength      uint32
	MaxConcurrency int
	Rand           io.Reader
}

// Result describes a successful or unsuccessful password comparison.
// NeedsRehash and LegacyBcrypt are set only when Valid is true.
type Result struct {
	Valid        bool
	NeedsRehash  bool
	LegacyBcrypt bool
}

// Hasher hashes and verifies passwords using one current Argon2id policy.
// A Hasher is safe for concurrent use when its configured Rand is safe for
// concurrent use.
type Hasher struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
	saltLength  uint32
	keyLength   uint32
	random      io.Reader
	semaphore   chan struct{}
}

type parameters struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
	salt        []byte
	key         []byte
}

// New creates a password hasher using the frozen Argon2id policy defined by
// the Default constants.
func New(options Options) (*Hasher, error) {
	if options.Memory != 0 && options.Memory != DefaultMemory {
		return nil, fmt.Errorf("%w: memory policy is fixed at %d KiB", ErrInvalidOptions, DefaultMemory)
	}
	if options.Iterations != 0 && options.Iterations != DefaultIterations {
		return nil, fmt.Errorf("%w: iteration policy is fixed at %d", ErrInvalidOptions, DefaultIterations)
	}
	if options.Parallelism != 0 && options.Parallelism != DefaultParallelism {
		return nil, fmt.Errorf("%w: parallelism policy is fixed at %d", ErrInvalidOptions, DefaultParallelism)
	}
	if options.SaltLength != 0 && options.SaltLength != DefaultSaltLength {
		return nil, fmt.Errorf("%w: salt length policy is fixed at %d bytes", ErrInvalidOptions, DefaultSaltLength)
	}
	if options.KeyLength != 0 && options.KeyLength != DefaultKeyLength {
		return nil, fmt.Errorf("%w: key length policy is fixed at %d bytes", ErrInvalidOptions, DefaultKeyLength)
	}
	if options.MaxConcurrency == 0 {
		options.MaxConcurrency = DefaultMaxConcurrency
	}
	if options.Rand == nil {
		options.Rand = rand.Reader
	}

	if options.MaxConcurrency < 1 {
		return nil, fmt.Errorf("%w: max concurrency must be positive", ErrInvalidOptions)
	}

	return &Hasher{
		memory:      DefaultMemory,
		iterations:  DefaultIterations,
		parallelism: DefaultParallelism,
		saltLength:  DefaultSaltLength,
		keyLength:   DefaultKeyLength,
		random:      options.Rand,
		semaphore:   make(chan struct{}, options.MaxConcurrency),
	}, nil
}

// Hash creates a canonical Argon2id v19 PHC string using the current policy.
func (h *Hasher) Hash(ctx context.Context, password []byte) (string, error) {
	if err := validatePassword(password); err != nil {
		return "", err
	}
	if err := h.acquire(ctx); err != nil {
		return "", err
	}
	defer h.release()

	salt := make([]byte, h.saltLength)
	if _, err := io.ReadFull(h.random, salt); err != nil {
		return "", fmt.Errorf("password: read salt: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	key := argon2.IDKey(password, salt, h.iterations, h.memory, h.parallelism, h.keyLength)
	if err := ctx.Err(); err != nil {
		return "", err
	}

	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		h.memory,
		h.iterations,
		h.parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// Verify compares password with an Argon2id PHC string or a legacy bcrypt
// hash. A valid bcrypt hash is always marked for an immediate Argon2id rehash.
func (h *Hasher) Verify(ctx context.Context, encoded string, password []byte) (Result, error) {
	if err := validatePassword(password); err != nil {
		return Result{}, err
	}

	if isBcrypt(encoded) {
		return h.verifyBcrypt(ctx, encoded, password)
	}

	params, err := parseArgon2id(encoded)
	if err != nil {
		return Result{}, err
	}
	if err := h.acquire(ctx); err != nil {
		return Result{}, err
	}
	defer h.release()

	actual := argon2.IDKey(password, params.salt, params.iterations, params.memory, params.parallelism, uint32(len(params.key)))
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if subtle.ConstantTimeCompare(actual, params.key) != 1 {
		return Result{}, nil
	}

	return Result{
		Valid:       true,
		NeedsRehash: h.needsRehash(params),
	}, nil
}

// NeedsRehash reports whether a recognized encoded hash is weaker than the
// current policy. Safe stronger Argon2id hashes are not downgraded. Legacy
// bcrypt hashes that meet the migration policy always return true.
func (h *Hasher) NeedsRehash(encoded string) (bool, error) {
	if isBcrypt(encoded) {
		if err := validateBcrypt(encoded); err != nil {
			return false, err
		}
		return true, nil
	}

	params, err := parseArgon2id(encoded)
	if err != nil {
		return false, err
	}
	return h.needsRehash(params), nil
}

func (h *Hasher) verifyBcrypt(ctx context.Context, encoded string, password []byte) (Result, error) {
	if err := validateBcrypt(encoded); err != nil {
		return Result{}, err
	}
	if err := h.acquire(ctx); err != nil {
		return Result{}, err
	}
	defer h.release()

	err := bcrypt.CompareHashAndPassword([]byte(encoded), password)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return Result{}, ctxErr
	}
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return Result{}, nil
	}
	if err != nil {
		return Result{}, fmt.Errorf("%w: %v", ErrInvalidHash, err)
	}

	return Result{Valid: true, NeedsRehash: true, LegacyBcrypt: true}, nil
}

func validateBcrypt(encoded string) error {
	if len(encoded) != 60 || encoded[0] != '$' || encoded[1] != '2' ||
		(encoded[2] != 'a' && encoded[2] != 'b' && encoded[2] != 'y') ||
		encoded[3] != '$' || encoded[6] != '$' {
		return fmt.Errorf("%w: malformed bcrypt hash", ErrInvalidHash)
	}
	for i := 4; i < 6; i++ {
		if encoded[i] < '0' || encoded[i] > '9' {
			return fmt.Errorf("%w: malformed bcrypt hash", ErrInvalidHash)
		}
	}
	for i := 7; i < len(encoded); i++ {
		c := encoded[i]
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' || c == '/') {
			return fmt.Errorf("%w: malformed bcrypt hash", ErrInvalidHash)
		}
	}
	cost, err := bcrypt.Cost([]byte(encoded))
	if err != nil {
		return fmt.Errorf("%w: malformed bcrypt hash", ErrInvalidHash)
	}
	if cost < MinimumBcryptCost {
		return ErrBcryptCostTooLow
	}
	if cost > MaximumBcryptCost {
		return fmt.Errorf("%w: bcrypt cost exceeds %d", ErrInvalidHash, MaximumBcryptCost)
	}
	return nil
}

func isBcrypt(encoded string) bool {
	return strings.HasPrefix(encoded, "$2a$") ||
		strings.HasPrefix(encoded, "$2b$") ||
		strings.HasPrefix(encoded, "$2y$")
}

func (h *Hasher) needsRehash(params parameters) bool {
	return params.memory < h.memory ||
		params.iterations < h.iterations ||
		uint32(len(params.salt)) < h.saltLength ||
		uint32(len(params.key)) < h.keyLength
}

func validatePassword(password []byte) error {
	if len(password) == 0 {
		return ErrEmptyPassword
	}
	if len(password) > MaxPasswordLength {
		return ErrPasswordTooLong
	}
	return nil
}

func (h *Hasher) acquire(ctx context.Context) error {
	if ctx == nil {
		return ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	select {
	case h.semaphore <- struct{}{}:
		if err := ctx.Err(); err != nil {
			h.release()
			return err
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *Hasher) release() {
	<-h.semaphore
}

func parseArgon2id(encoded string) (parameters, error) {
	if len(encoded) == 0 || len(encoded) > maxEncodedHashLength {
		return parameters{}, fmt.Errorf("%w: invalid PHC length", ErrInvalidHash)
	}

	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return parameters{}, fmt.Errorf("%w: expected Argon2id v%d PHC format", ErrInvalidHash, argon2.Version)
	}

	paramParts := strings.Split(parts[3], ",")
	if len(paramParts) != 3 || !strings.HasPrefix(paramParts[0], "m=") || !strings.HasPrefix(paramParts[1], "t=") || !strings.HasPrefix(paramParts[2], "p=") {
		return parameters{}, fmt.Errorf("%w: invalid Argon2id parameters", ErrInvalidHash)
	}

	memory, err := parseDecimal(paramParts[0][2:], uint64(MinimumMemory), uint64(MaximumMemory))
	if err != nil {
		return parameters{}, fmt.Errorf("%w: invalid memory parameter", ErrInvalidHash)
	}
	iterations, err := parseDecimal(paramParts[1][2:], 1, uint64(MaximumIterations))
	if err != nil {
		return parameters{}, fmt.Errorf("%w: invalid iteration parameter", ErrInvalidHash)
	}
	parallelism, err := parseDecimal(paramParts[2][2:], 1, uint64(MaximumParallelism))
	if err != nil {
		return parameters{}, fmt.Errorf("%w: invalid parallelism parameter", ErrInvalidHash)
	}
	if parallelism != uint64(DefaultParallelism) {
		return parameters{}, fmt.Errorf("%w: unsupported parallelism parameter", ErrInvalidHash)
	}
	if uint32(memory) < 8*uint32(parallelism) {
		return parameters{}, fmt.Errorf("%w: insufficient memory for parallelism", ErrInvalidHash)
	}

	salt, err := decodeBoundedBase64(parts[4], MinimumSaltLength, MaximumSaltLength)
	if err != nil {
		return parameters{}, fmt.Errorf("%w: invalid salt", ErrInvalidHash)
	}
	key, err := decodeBoundedBase64(parts[5], MinimumKeyLength, MaximumKeyLength)
	if err != nil {
		return parameters{}, fmt.Errorf("%w: invalid key", ErrInvalidHash)
	}

	return parameters{
		memory:      uint32(memory),
		iterations:  uint32(iterations),
		parallelism: uint8(parallelism),
		salt:        salt,
		key:         key,
	}, nil
}

func parseDecimal(value string, minimum, maximum uint64) (uint64, error) {
	if value == "" || (len(value) > 1 && value[0] == '0') {
		return 0, ErrInvalidHash
	}

	var result uint64
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return 0, ErrInvalidHash
		}
		digit := uint64(value[i] - '0')
		if result > maximum/10 || (result == maximum/10 && digit > maximum%10) {
			return 0, ErrInvalidHash
		}
		result = result*10 + digit
	}
	if result < minimum || result > maximum {
		return 0, ErrInvalidHash
	}
	return result, nil
}

func decodeBoundedBase64(value string, minimum, maximum uint32) ([]byte, error) {
	minimumEncoded := base64.RawStdEncoding.EncodedLen(int(minimum))
	maximumEncoded := base64.RawStdEncoding.EncodedLen(int(maximum))
	if len(value) < minimumEncoded || len(value) > maximumEncoded || len(value)%4 == 1 {
		return nil, ErrInvalidHash
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '+' || c == '/') {
			return nil, ErrInvalidHash
		}
	}

	decoded := make([]byte, base64.RawStdEncoding.DecodedLen(len(value)))
	n, err := base64.RawStdEncoding.Strict().Decode(decoded, []byte(value))
	if err != nil || uint32(n) < minimum || uint32(n) > maximum {
		return nil, ErrInvalidHash
	}
	decoded = decoded[:n]
	if base64.RawStdEncoding.EncodeToString(decoded) != value {
		return nil, ErrInvalidHash
	}
	return decoded, nil
}
