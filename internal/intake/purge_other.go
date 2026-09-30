//go:build !linux

package intake

import (
	"context"
	"fmt"
)

func (*Service) PurgeVerifiedBlob(context.Context, BlobDescriptor) (PurgeOutcome, error) {
	return PurgeNotRemoved, fmt.Errorf("%w: verified purge requires Linux", ErrUnsafeStorage)
}
