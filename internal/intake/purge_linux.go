//go:build linux

package intake

import (
	"context"
	"errors"
	"fmt"
)

// PurgeVerifiedBlob removes an exact, fully verified staged artifact. A
// non-nil error with PurgeUnknown requires reconciliation before trusting the
// namespace; a non-nil error with PurgeNotRemoved precedes our mutation.
func (s *Service) PurgeVerifiedBlob(ctx context.Context, descriptor BlobDescriptor) (outcome PurgeOutcome, err error) {
	if s == nil {
		return PurgeNotRemoved, fmt.Errorf("%w: service is closed", ErrUnsafeStorage)
	}
	s.activityMu.Lock()
	defer s.activityMu.Unlock()
	s.transitionMu.Lock()
	defer s.transitionMu.Unlock()
	if ctx == nil {
		return PurgeNotRemoved, ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return PurgeNotRemoved, err
	}
	if s.lease == nil {
		return PurgeNotRemoved, fmt.Errorf("%w: service is closed", ErrUnsafeStorage)
	}
	if s.unavailable.Load() {
		return PurgeNotRemoved, s.unavailableError()
	}
	if err := validateBlobDescriptor(descriptor); err != nil {
		return PurgeNotRemoved, err
	}
	if err := s.validateStorage(); err != nil {
		return PurgeNotRemoved, err
	}
	directory := s.stagedStorage
	removing := privateRemovalName(descriptor.StorageKey)
	present, err := privateEntryPresent(directory, descriptor.StorageKey)
	if err != nil {
		return PurgeNotRemoved, fmt.Errorf("%w: inspect staged purge entry: %v", ErrUnsafeStorage, err)
	}
	quarantined, err := privateEntryPresent(directory, removing)
	if err != nil {
		return PurgeNotRemoved, fmt.Errorf("%w: inspect staged purge quarantine: %v", ErrUnsafeStorage, err)
	}
	if present && quarantined {
		return PurgeNotRemoved, fmt.Errorf("%w: canonical and quarantined purge entries coexist", ErrUnsafeStorage)
	}
	if !present && !quarantined {
		if err := ctx.Err(); err != nil {
			return PurgeNotRemoved, err
		}
		if durability, err := directory.Sync(); err != nil || durability != DurabilityFileAndDirectorySynced {
			s.unavailable.Store(true)
			return PurgeUnknown, fmt.Errorf("%w: sync absent purge entries: %v (durability %q)", ErrUnsafeStorage, err, durability)
		}
		for _, entry := range []string{descriptor.StorageKey, removing} {
			if exists, err := privateEntryPresent(directory, entry); err != nil || exists {
				return PurgeUnknown, fmt.Errorf("%w: cannot prove durable absent purge entry %q: %v", ErrUnsafeStorage, entry, err)
			}
		}
		return PurgeAlreadyAbsent, nil
	}
	name := descriptor.StorageKey
	if quarantined {
		name = removing
	}
	file, guard, err := openVerifiedPlacedFile(ctx, directory, name, descriptor.ArtifactID, descriptor.ArtifactIdentity, descriptor.Size, descriptor.SHA256)
	if err != nil {
		return PurgeNotRemoved, verifiedBlobMismatchError(err)
	}
	mutated := false
	defer func() {
		if closeErr := closeVerifiedPrivateFile(file, guard); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("%w: close purge file: %v", ErrVerification, closeErr))
		}
		if mutated && err != nil {
			outcome = PurgeUnknown
			s.unavailable.Store(true)
		}
	}()
	state, err := capturePrivateFileState(file)
	if err != nil {
		return PurgeNotRemoved, fmt.Errorf("%w: capture purge file state: %v", ErrVerification, err)
	}
	if err := removeVerifiedPrivateFileChecked(directory, name, file, func() error {
		if err := verifyPrivateFileState(file, state); err != nil {
			return err
		}
		if err := s.validateStorage(); err != nil {
			return err
		}
		if err := verifyRetainedPrivateArtifact(file, guard, descriptor.ArtifactID); err != nil {
			return err
		}
		if err := verifyPrivateEntryIdentity(directory, name, file); err != nil {
			return err
		}
		return ctx.Err()
	}, &mutated); err != nil {
		return PurgeNotRemoved, err
	}
	for _, entry := range []string{descriptor.StorageKey, removing} {
		if exists, err := privateEntryPresent(directory, entry); err != nil || exists {
			return PurgeUnknown, fmt.Errorf("%w: cannot prove purge entry %q absent: %v", ErrUnsafeStorage, entry, err)
		}
	}
	if durability, err := directory.Sync(); err != nil || durability != DurabilityFileAndDirectorySynced {
		return PurgeUnknown, fmt.Errorf("%w: sync purged staged directory: %v (durability %q)", ErrUnsafeStorage, err, durability)
	}
	for _, entry := range []string{descriptor.StorageKey, removing} {
		if exists, err := privateEntryPresent(directory, entry); err != nil || exists {
			return PurgeUnknown, fmt.Errorf("%w: cannot prove durable purge entry %q absent: %v", ErrUnsafeStorage, entry, err)
		}
	}
	return PurgeDurablyRemoved, nil
}
