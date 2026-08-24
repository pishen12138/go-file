//go:build mysql84integration && !linux

package liveproof

import "errors"

func readLiveProofDSN(string) (string, error) {
	return "", errors.New("the formal MySQL live proof requires Linux")
}
