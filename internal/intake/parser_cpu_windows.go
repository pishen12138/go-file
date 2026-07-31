//go:build windows

package intake

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getThreadTimes = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetThreadTimes")

func parserCPUTime() (time.Duration, error) {
	var creation, exit, kernel, user windows.Filetime
	result, _, callErr := getThreadTimes.Call(
		uintptr(windows.CurrentThread()),
		uintptr(unsafe.Pointer(&creation)),
		uintptr(unsafe.Pointer(&exit)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if result == 0 {
		return 0, callErr
	}
	return filetimeDuration(kernel) + filetimeDuration(user), nil
}

func filetimeDuration(value windows.Filetime) time.Duration {
	ticks := uint64(value.HighDateTime)<<32 | uint64(value.LowDateTime)
	return time.Duration(ticks * 100)
}
