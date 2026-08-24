package backupartifact

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"sort"
)

func randomID() (string, error) {
	value := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

func contextError(ctx context.Context) error {
	if ctx == nil {
		return ErrInvalidRecord
	}
	return ctx.Err()
}

func policyHasRecipient(policy Policy, keyID string) bool {
	index := sort.Search(len(policy.Recipients), func(index int) bool { return policy.Recipients[index].KeyID >= keyID })
	return index < len(policy.Recipients) && policy.Recipients[index].KeyID == keyID
}
