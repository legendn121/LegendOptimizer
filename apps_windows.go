//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

func wingetAvailable() bool {
	_, err := exec.LookPath("winget")
	return err == nil
}

func runWinget(args ...string) (string, error) {
	cmd := exec.Command("winget", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.CombinedOutput()
	return string(out), err
}
