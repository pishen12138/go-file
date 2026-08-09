package intake

import (
	"fmt"
	"mime"
	"strings"
)

const maxDeclaredMIMELength = 1024

func normalizeDeclaredMIME(value string) (string, error) {
	if value == "" {
		return "application/octet-stream", nil
	}
	if strings.TrimSpace(value) == "" || len(value) > maxDeclaredMIMELength {
		return "", fmt.Errorf("%w: declared MIME is invalid", ErrInvalidRequest)
	}
	mediaType, _, err := mime.ParseMediaType(value)
	if err != nil || mediaType == "" {
		return "", fmt.Errorf("%w: malformed declared MIME", ErrInvalidRequest)
	}
	return strings.ToLower(mediaType), nil
}

type streamValidator interface {
	Write([]byte) (int, error)
	Finalize() error
}

type byteValidator struct{}

func (byteValidator) Write(data []byte) (int, error) { return len(data), nil }
func (byteValidator) Finalize() error                { return nil }
