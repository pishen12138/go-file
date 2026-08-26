//go:build !linux

package main

import (
	"context"

	"go-file/internal/backupartifact"
)

func platformSupported() bool {
	return false
}

func readLimitedRegularWithPolicy(string, int64, bool) ([]byte, error) {
	return nil, backupartifact.ErrUnsupportedPlatform
}

func writeCreateOnly(string, []byte) error {
	return backupartifact.ErrUnsupportedPlatform
}

func openApplicationPayloadFIFOs(context.Context, string) (backupartifact.ApplicationPayloadSources, func(), error) {
	return backupartifact.ApplicationPayloadSources{}, func() {}, backupartifact.ErrUnsupportedPlatform
}
