//go:build linux

package startup

import "crypto/tls"

func secureLoadKeyPair(certFile, keyFile string) (tls.Certificate, error) {
	certificatePEM, err := readStableLinuxFile(certFile, maximumTLSCertificateBytes, 0444, false)
	if err != nil {
		return tls.Certificate{}, errInvalidTLSFiles
	}
	defer eraseBytes(certificatePEM)
	privateKeyPEM, err := readStableLinuxFile(keyFile, maximumTLSPrivateKeyBytes, 0400, true)
	if err != nil {
		return tls.Certificate{}, errInvalidTLSFiles
	}
	defer eraseBytes(privateKeyPEM)
	certificate, err := tls.X509KeyPair(certificatePEM, privateKeyPEM)
	if err != nil {
		return tls.Certificate{}, errInvalidTLSFiles
	}
	return certificate, nil
}
