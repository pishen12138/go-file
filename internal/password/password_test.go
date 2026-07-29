package password

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

var testPassword = []byte("correct horse battery staple")

func TestHashUsesDefaultParametersAndUniqueSalts(t *testing.T) {
	hasher := newTestHasher(t, Options{})

	first, err := hasher.Hash(context.Background(), testPassword)
	if err != nil {
		t.Fatalf("Hash() error = %v", err)
	}
	second, err := hasher.Hash(context.Background(), testPassword)
	if err != nil {
		t.Fatalf("second Hash() error = %v", err)
	}
	if first == second {
		t.Fatal("two hashes are equal; salts were not unique")
	}

	params, err := parseArgon2id(first)
	if err != nil {
		t.Fatalf("parse generated hash: %v", err)
	}
	if params.memory != 64*1024 || params.iterations != 3 || params.parallelism != 1 {
		t.Fatalf("parameters = m=%d,t=%d,p=%d; want m=65536,t=3,p=1", params.memory, params.iterations, params.parallelism)
	}
	if len(params.salt) != 16 {
		t.Fatalf("salt length = %d; want 16", len(params.salt))
	}
	if len(params.key) != 32 {
		t.Fatalf("key length = %d; want 32", len(params.key))
	}

	firstParts := strings.Split(first, "$")
	secondParts := strings.Split(second, "$")
	if firstParts[4] == secondParts[4] {
		t.Fatal("salt encodings are equal")
	}
}

func TestVerifyArgon2idAndNeedsRehash(t *testing.T) {
	hasher := newTestHasher(t, Options{})
	weak := validPHC(testPassword, MinimumMemory, 1, DefaultParallelism, MinimumSaltLength, MinimumKeyLength)

	result, err := hasher.Verify(context.Background(), weak, testPassword)
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if !result.Valid || !result.NeedsRehash || result.LegacyBcrypt {
		t.Fatalf("Verify() result = %+v; want Valid and NeedsRehash", result)
	}
	needsRehash, err := hasher.NeedsRehash(weak)
	if err != nil {
		t.Fatalf("NeedsRehash(weak) error = %v", err)
	}
	if !needsRehash {
		t.Fatal("NeedsRehash(weak) = false; want true")
	}

	result, err = hasher.Verify(context.Background(), weak, []byte("wrong password"))
	if err != nil {
		t.Fatalf("Verify(wrong) error = %v", err)
	}
	if result != (Result{}) {
		t.Fatalf("Verify(wrong) result = %+v; want zero result", result)
	}
}

func TestNeedsRehashDoesNotDowngradeStrongerHashes(t *testing.T) {
	hasher := newTestHasher(t, Options{})
	tests := []struct {
		name       string
		memory     uint32
		iterations uint32
		saltLength uint32
		keyLength  uint32
		want       bool
	}{
		{name: "exact", memory: DefaultMemory, iterations: DefaultIterations, saltLength: DefaultSaltLength, keyLength: DefaultKeyLength},
		{name: "stronger memory", memory: DefaultMemory + 1024, iterations: DefaultIterations, saltLength: DefaultSaltLength, keyLength: DefaultKeyLength},
		{name: "stronger iterations", memory: DefaultMemory, iterations: DefaultIterations + 1, saltLength: DefaultSaltLength, keyLength: DefaultKeyLength},
		{name: "longer salt", memory: DefaultMemory, iterations: DefaultIterations, saltLength: DefaultSaltLength + 1, keyLength: DefaultKeyLength},
		{name: "longer key", memory: DefaultMemory, iterations: DefaultIterations, saltLength: DefaultSaltLength, keyLength: DefaultKeyLength + 1},
		{name: "all stronger", memory: DefaultMemory + 1024, iterations: DefaultIterations + 1, saltLength: DefaultSaltLength + 1, keyLength: DefaultKeyLength + 1},
		{name: "weaker memory", memory: DefaultMemory - 1, iterations: DefaultIterations, saltLength: DefaultSaltLength, keyLength: DefaultKeyLength, want: true},
		{name: "weaker iterations", memory: DefaultMemory, iterations: DefaultIterations - 1, saltLength: DefaultSaltLength, keyLength: DefaultKeyLength, want: true},
		{name: "shorter salt", memory: DefaultMemory, iterations: DefaultIterations, saltLength: DefaultSaltLength - 1, keyLength: DefaultKeyLength, want: true},
		{name: "shorter key", memory: DefaultMemory, iterations: DefaultIterations, saltLength: DefaultSaltLength, keyLength: DefaultKeyLength - 1, want: true},
		{name: "mixed stronger and weaker", memory: DefaultMemory + 1024, iterations: DefaultIterations - 1, saltLength: DefaultSaltLength, keyLength: DefaultKeyLength, want: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			encoded := phcShape(test.memory, test.iterations, DefaultParallelism, test.saltLength, test.keyLength)
			got, err := hasher.NeedsRehash(encoded)
			if err != nil {
				t.Fatalf("NeedsRehash() error = %v", err)
			}
			if got != test.want {
				t.Fatalf("NeedsRehash() = %t; want %t", got, test.want)
			}
		})
	}
}

func TestVerifyStrongerHashDoesNotRecommendDowngrade(t *testing.T) {
	hasher := newTestHasher(t, Options{})
	stronger := validPHC(testPassword, DefaultMemory, DefaultIterations, DefaultParallelism, DefaultSaltLength+1, DefaultKeyLength)

	result, err := hasher.Verify(context.Background(), stronger, testPassword)
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if !result.Valid || result.NeedsRehash || result.LegacyBcrypt {
		t.Fatalf("Verify() result = %+v; want only Valid", result)
	}
}

func TestParallelismDeviationIsRejected(t *testing.T) {
	hasher := newTestHasher(t, Options{})
	encoded := phcShape(DefaultMemory, DefaultIterations, DefaultParallelism+1, DefaultSaltLength, DefaultKeyLength)

	if _, err := hasher.NeedsRehash(encoded); !errors.Is(err, ErrInvalidHash) {
		t.Fatalf("NeedsRehash() error = %v; want ErrInvalidHash", err)
	}
	result, err := hasher.Verify(context.Background(), encoded, testPassword)
	if !errors.Is(err, ErrInvalidHash) {
		t.Fatalf("Verify() error = %v; want ErrInvalidHash", err)
	}
	if result.Valid {
		t.Fatalf("Verify() result = %+v; parallelism deviation authenticated", result)
	}
}

func TestMalformedAndUnknownHashesDoNotAuthenticate(t *testing.T) {
	hasher := newTestHasher(t, Options{})
	salt := base64.RawStdEncoding.EncodeToString(make([]byte, MinimumSaltLength))
	key := base64.RawStdEncoding.EncodeToString(make([]byte, MinimumKeyLength))
	validShape := fmt.Sprintf("$argon2id$v=19$m=8,t=1,p=1$%s$%s", salt, key)

	tests := map[string]string{
		"empty":             "",
		"plaintext":         "hunter2",
		"unknown algorithm": strings.Replace(validShape, "argon2id", "argon2i", 1),
		"old version":       strings.Replace(validShape, "v=19", "v=16", 1),
		"missing field":     strings.TrimSuffix(validShape, "$"+key),
		"extra field":       validShape + "$extra",
		"parameter order":   strings.Replace(validShape, "m=8,t=1,p=1", "t=1,m=8,p=1", 1),
		"leading zero":      strings.Replace(validShape, "m=8", "m=08", 1),
		"zero iterations":   strings.Replace(validShape, "t=1", "t=0", 1),
		"bad base64":        strings.Replace(validShape, salt, strings.Repeat("!", len(salt)), 1),
		"padded base64":     strings.Replace(validShape, salt, salt+"=", 1),
		"short salt":        strings.Replace(validShape, salt, base64.RawStdEncoding.EncodeToString(make([]byte, MinimumSaltLength-1)), 1),
		"short key":         strings.Replace(validShape, key, base64.RawStdEncoding.EncodeToString(make([]byte, MinimumKeyLength-1)), 1),
		"too long":          strings.Repeat("x", maxEncodedHashLength+1),
		"malformed bcrypt":  "$2b$12$not-a-complete-bcrypt-hash",
		"unknown bcrypt":    "$2x$12$abcdefghijklmnopqrstuuuuuuuuuuuuuuuuuuuuuuuuuuuuu",
	}

	for name, encoded := range tests {
		t.Run(name, func(t *testing.T) {
			result, err := hasher.Verify(context.Background(), encoded, testPassword)
			if !errors.Is(err, ErrInvalidHash) {
				t.Fatalf("Verify() error = %v; want ErrInvalidHash", err)
			}
			if result.Valid {
				t.Fatalf("Verify() result = %+v; malformed hash authenticated", result)
			}
		})
	}
}

func TestExcessiveArgon2ParametersAreRejected(t *testing.T) {
	hasher := newTestHasher(t, Options{})
	salt := base64.RawStdEncoding.EncodeToString(make([]byte, MinimumSaltLength))
	key := base64.RawStdEncoding.EncodeToString(make([]byte, MinimumKeyLength))

	tests := []string{
		fmt.Sprintf("$argon2id$v=19$m=%d,t=1,p=1$%s$%s", MaximumMemory+1, salt, key),
		fmt.Sprintf("$argon2id$v=19$m=8,t=%d,p=1$%s$%s", MaximumIterations+1, salt, key),
		fmt.Sprintf("$argon2id$v=19$m=128,t=1,p=%d$%s$%s", MaximumParallelism+1, salt, key),
		fmt.Sprintf("$argon2id$v=19$m=8,t=1,p=1$%s$%s", base64.RawStdEncoding.EncodeToString(make([]byte, MaximumSaltLength+1)), key),
		fmt.Sprintf("$argon2id$v=19$m=8,t=1,p=1$%s$%s", salt, base64.RawStdEncoding.EncodeToString(make([]byte, MaximumKeyLength+1))),
	}

	for _, encoded := range tests {
		result, err := hasher.Verify(context.Background(), encoded, testPassword)
		if !errors.Is(err, ErrInvalidHash) {
			t.Errorf("Verify(%q) error = %v; want ErrInvalidHash", encoded, err)
		}
		if result.Valid {
			t.Errorf("Verify(%q) authenticated", encoded)
		}
	}
}

func TestBcryptMigrationPolicy(t *testing.T) {
	lowCost, err := bcrypt.GenerateFromPassword(testPassword, MinimumBcryptCost-1)
	if err != nil {
		t.Fatalf("generate low-cost bcrypt hash: %v", err)
	}
	accepted, err := bcrypt.GenerateFromPassword(testPassword, MinimumBcryptCost)
	if err != nil {
		t.Fatalf("generate accepted bcrypt hash: %v", err)
	}
	hasher := newTestHasher(t, Options{})

	result, err := hasher.Verify(context.Background(), string(lowCost), testPassword)
	if !errors.Is(err, ErrBcryptCostTooLow) {
		t.Fatalf("Verify(low cost) error = %v; want ErrBcryptCostTooLow", err)
	}
	if result.Valid {
		t.Fatalf("Verify(low cost) result = %+v; weak bcrypt authenticated", result)
	}

	result, err = hasher.Verify(context.Background(), string(accepted), testPassword)
	if err != nil {
		t.Fatalf("Verify(cost 12) error = %v", err)
	}
	if !result.Valid || !result.NeedsRehash || !result.LegacyBcrypt {
		t.Fatalf("Verify(cost 12) result = %+v; want all migration flags", result)
	}
	needsRehash, err := hasher.NeedsRehash(string(accepted))
	if err != nil {
		t.Fatalf("NeedsRehash(cost 12) error = %v", err)
	}
	if !needsRehash {
		t.Fatal("NeedsRehash(cost 12) = false; want true")
	}

	result, err = hasher.Verify(context.Background(), string(accepted), []byte("wrong password"))
	if err != nil {
		t.Fatalf("Verify(cost 12, wrong password) error = %v", err)
	}
	if result != (Result{}) {
		t.Fatalf("Verify(cost 12, wrong password) result = %+v; want zero result", result)
	}
}

func TestEmptyAndOversizedPasswordsAreRejected(t *testing.T) {
	hasher := newTestHasher(t, Options{})
	tooLong := make([]byte, MaxPasswordLength+1)

	for _, test := range []struct {
		name     string
		password []byte
		want     error
	}{
		{name: "empty", password: nil, want: ErrEmptyPassword},
		{name: "oversized", password: tooLong, want: ErrPasswordTooLong},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := hasher.Hash(context.Background(), test.password); !errors.Is(err, test.want) {
				t.Errorf("Hash() error = %v; want %v", err, test.want)
			}
			result, err := hasher.Verify(context.Background(), "plaintext", test.password)
			if !errors.Is(err, test.want) {
				t.Errorf("Verify() error = %v; want %v", err, test.want)
			}
			if result.Valid {
				t.Errorf("Verify() result = %+v; invalid password input authenticated", result)
			}
		})
	}
}

func TestCanceledContext(t *testing.T) {
	hasher := newTestHasher(t, Options{Rand: panicReader{}})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := hasher.Hash(ctx, testPassword); !errors.Is(err, context.Canceled) {
		t.Fatalf("Hash() error = %v; want context.Canceled", err)
	}

	encoded := phcShape(DefaultMemory, DefaultIterations, DefaultParallelism, DefaultSaltLength, DefaultKeyLength)
	result, err := hasher.Verify(ctx, encoded, testPassword)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Verify() error = %v; want context.Canceled", err)
	}
	if result.Valid {
		t.Fatalf("Verify() result = %+v; canceled verification authenticated", result)
	}
}

func TestContextCancellationWhileWaitingForPermit(t *testing.T) {
	hasher := newTestHasher(t, Options{Rand: panicReader{}})
	hasher.semaphore <- struct{}{}
	defer hasher.release()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := hasher.Hash(ctx, testPassword); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Hash() error = %v; want context.DeadlineExceeded", err)
	}
}

func TestConcurrencyIsBounded(t *testing.T) {
	random := &blockingReader{
		entered: make(chan struct{}, 2),
		release: make(chan struct{}, 2),
	}
	hasher := newTestHasher(t, Options{Rand: random, MaxConcurrency: 1})
	results := make(chan error, 2)
	firstCtx, cancelFirst := context.WithCancel(context.Background())
	defer cancelFirst()
	secondCtx, cancelSecond := context.WithCancel(context.Background())
	defer cancelSecond()

	go func() {
		_, err := hasher.Hash(firstCtx, testPassword)
		results <- err
	}()
	waitForSignal(t, random.entered, "first hash did not reach random reader")

	secondStarted := make(chan struct{})
	go func() {
		close(secondStarted)
		_, err := hasher.Hash(secondCtx, testPassword)
		results <- err
	}()
	<-secondStarted

	select {
	case <-random.entered:
		t.Fatal("second hash entered the bounded section while the first was blocked")
	case <-time.After(100 * time.Millisecond):
	}

	cancelFirst()
	random.release <- struct{}{}
	waitForSignal(t, random.entered, "second hash did not enter after permit release")
	cancelSecond()
	random.release <- struct{}{}

	for i := 0; i < 2; i++ {
		if err := <-results; !errors.Is(err, context.Canceled) {
			t.Fatalf("Hash() error = %v; want context.Canceled", err)
		}
	}
}

func TestInvalidOptions(t *testing.T) {
	tests := []Options{
		{Memory: DefaultMemory - 1},
		{Memory: DefaultMemory + 1},
		{Iterations: DefaultIterations - 1},
		{Iterations: DefaultIterations + 1},
		{Parallelism: DefaultParallelism + 1},
		{SaltLength: DefaultSaltLength - 1},
		{SaltLength: DefaultSaltLength + 1},
		{KeyLength: DefaultKeyLength - 1},
		{KeyLength: DefaultKeyLength + 1},
		{MaxConcurrency: -1},
	}
	for _, options := range tests {
		if _, err := New(options); !errors.Is(err, ErrInvalidOptions) {
			t.Errorf("New(%+v) error = %v; want ErrInvalidOptions", options, err)
		}
	}
}

func TestExactPolicyOptionsAreAccepted(t *testing.T) {
	hasher := newTestHasher(t, Options{
		Memory:         DefaultMemory,
		Iterations:     DefaultIterations,
		Parallelism:    DefaultParallelism,
		SaltLength:     DefaultSaltLength,
		KeyLength:      DefaultKeyLength,
		MaxConcurrency: 2,
		Rand:           panicReader{},
	})
	if cap(hasher.semaphore) != 2 {
		t.Fatalf("semaphore capacity = %d; want 2", cap(hasher.semaphore))
	}
}

func newTestHasher(t *testing.T, options Options) *Hasher {
	t.Helper()
	hasher, err := New(options)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return hasher
}

func validPHC(password []byte, memory, iterations uint32, parallelism uint8, saltLength, keyLength uint32) string {
	salt := make([]byte, saltLength)
	for i := range salt {
		salt[i] = byte(i + 1)
	}
	key := argon2.IDKey(password, salt, iterations, memory, parallelism, keyLength)
	return encodePHC(memory, iterations, parallelism, salt, key)
}

func phcShape(memory, iterations uint32, parallelism uint8, saltLength, keyLength uint32) string {
	return encodePHC(memory, iterations, parallelism, make([]byte, saltLength), make([]byte, keyLength))
}

func encodePHC(memory, iterations uint32, parallelism uint8, salt, key []byte) string {
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d$%s$%s",
		memory,
		iterations,
		parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	)
}

func waitForSignal(t *testing.T, channel <-chan struct{}, failure string) {
	t.Helper()
	select {
	case <-channel:
	case <-time.After(2 * time.Second):
		t.Fatal(failure)
	}
}

type panicReader struct{}

func (panicReader) Read([]byte) (int, error) {
	panic("random reader called for canceled context")
}

type blockingReader struct {
	entered chan struct{}
	release chan struct{}
}

func (r *blockingReader) Read(buffer []byte) (int, error) {
	r.entered <- struct{}{}
	<-r.release
	for i := range buffer {
		buffer[i] = byte(i + 1)
	}
	return len(buffer), nil
}

var _ io.Reader = (*blockingReader)(nil)
