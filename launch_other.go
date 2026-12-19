//go:build !windows

package main

import (
	"fmt"
	"os"
	"time"
)

// Stand-ins for the Windows-only pieces, so the program can run on any OS
// for testing. The helper runs inside this process instead of being elevated.

func showMessage(title, text string) { fmt.Fprintln(os.Stderr, title+": "+text) }

func acquireSingleInstance() bool { return true }

func openAppWindow(url string) (int, string, <-chan struct{}, error) { return 0, "demo", nil, nil }

func launchWorker(args []string) (*workerHandle, error) {
	done := make(chan uint32, 1)
	go func() {
		time.Sleep(700 * time.Millisecond)
		switch args[0] {
		case "--worker":
			done <- uint32(runWorker(args[1]))
		case "--undo":
			done <- uint32(runUndoWorker(args[1]))
		case "--undo-tweaks":
			done <- uint32(runUndoTweaks(args[1]))
		default:
			done <- 2
		}
	}()
	return &workerHandle{done: done}, nil
}

func openTarget(id string) error {
	logf("demo: would open settings page %q", id)
	return nil
}

func restartPC(start bool) error {
	logf("demo: restart requested=%v", start)
	return nil
}
