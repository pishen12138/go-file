package authn

import "errors"

var (
	ErrNilContext             = errors.New("authn: nil context")
	ErrInvalidOptions         = errors.New("authn: invalid options")
	ErrInvalidInput           = errors.New("authn: invalid input")
	ErrInvalidKey             = errors.New("authn: invalid HMAC key")
	ErrNotInstalled           = errors.New("authn: installation is not complete")
	ErrAlreadyInstalled       = errors.New("authn: installation is already complete")
	ErrBootstrapDenied        = errors.New("authn: bootstrap is not authorized")
	ErrInvalidCredentials     = errors.New("authn: invalid credentials")
	ErrPasswordResetRequired  = errors.New("authn: password reset is required")
	ErrPreAuthCapacity        = errors.New("authn: pre-authentication capacity reached")
	ErrAuthenticationCapacity = errors.New("authn: password verification capacity reached")
	ErrUnauthenticated        = errors.New("authn: authentication failed")
	ErrInsufficientScope      = errors.New("authn: required token scope is missing")
	ErrNotFound               = errors.New("authn: record not found")
	ErrRevoked                = errors.New("authn: credential is revoked")
	ErrNoChange               = errors.New("authn: requested state is already set")
	ErrRandom                 = errors.New("authn: random generation failed")
	ErrAudit                  = errors.New("authn: audit append failed")
	ErrAuditIntegrity         = errors.New("authn: audit chain verification failed")
	ErrInvalidAuditEvent      = errors.New("authn: invalid audit event")
	ErrCSRF                   = errors.New("authn: CSRF verification failed")
	ErrPermissionDenied       = errors.New("authn: permission denied")
	ErrInternal               = errors.New("authn: operation failed")
)
