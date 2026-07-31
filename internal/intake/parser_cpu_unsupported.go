//go:build !linux && !windows

package intake

import (
	"errors"
	"time"
)

func parserCPUTime() (time.Duration, error) {
	return 0, errors.New("intake: parser CPU clock is unsupported")
}
