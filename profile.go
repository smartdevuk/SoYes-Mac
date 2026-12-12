package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// Protect the same catalogue even when launched in both Terminal and Finder.
func acquire(dir string) (func(), error) {
	f, e := os.OpenFile(filepath.Join(dir, "soyes.lock"), os.O_RDWR|os.O_CREATE, 0600)
	if e != nil {
		return nil, e
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errors.New("This SoYes profile is already open")
		}
		return nil, err
	}
	return func() { f.Close() }, nil
}
