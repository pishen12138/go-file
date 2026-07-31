//go:build linux

package intake

import (
	"time"

	"golang.org/x/sys/unix"
)

func parserCPUTime() (time.Duration, error) {
	var value unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_THREAD_CPUTIME_ID, &value); err != nil {
		return 0, err
	}
	return time.Duration(value.Sec)*time.Second + time.Duration(value.Nsec), nil
}
