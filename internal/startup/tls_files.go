package startup

import (
	"errors"
)

const (
	maximumTLSCertificateBytes = int64(4 << 20)
	maximumTLSPrivateKeyBytes  = int64(1 << 20)
)

var errInvalidTLSFiles = errors.New("startup: TLS files rejected")
