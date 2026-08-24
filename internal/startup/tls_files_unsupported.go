//go:build !linux

package startup

import "crypto/tls"

func secureLoadKeyPair(string, string) (tls.Certificate, error) {
	return tls.Certificate{}, ErrUnsupportedPlatform
}
