//go:build windows

package main

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

func wingetAvailable() bool {
	_, err := exec.LookPath("winget")
	return err == nil
}

func runWinget(args ...string) (string, error) {
	// a stuck installer can't hang the queue forever
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "winget", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.CombinedOutput()
	return string(out), err
}
