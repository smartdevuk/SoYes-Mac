//go:build !windows

package main

import (
	"os/exec"
	"runtime"
)

func systemBrowser(address string) error {
	command := "/usr/bin/xdg-open"
	if runtime.GOOS == "darwin" {
		command = "/usr/bin/open"
	}
	cmd := exec.Command(command, address)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
