//go:build unix

package main

import (
	"errors"
	"os"
	"syscall"
)

// try takes the file's lock if no one holds it.
func try(file *os.File) (bool, error) {
	err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return false, nil
	}
	return err == nil, err
}
