package main

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

// kernel32.dll is a known DLL: Windows loads it from the system folder only.
var lockFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")

const (
	exclusive, now = 2, 1              // LOCKFILE_EXCLUSIVE_LOCK, LOCKFILE_FAIL_IMMEDIATELY
	violation      = syscall.Errno(33) // ERROR_LOCK_VIOLATION: someone holds it
)

// try takes the file's lock if no one holds it.
func try(file *os.File) (bool, error) {
	var overlapped syscall.Overlapped
	done, _, err := lockFileEx.Call(file.Fd(), exclusive|now, 0, 1, 0, uintptr(unsafe.Pointer(&overlapped)))
	if done != 0 {
		return true, nil
	}
	if errors.Is(err, violation) {
		return false, nil
	}
	return false, err
}
