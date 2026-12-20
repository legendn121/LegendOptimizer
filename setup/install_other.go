//go:build !windows

package main

import (
	"errors"
	"fmt"
	"time"
)

// Stand-ins so the setup page can be tried on other systems with --demo.
func showMessage(title, text string)                        { fmt.Println(title + ": " + text) }
func openWindow(title, url string) (<-chan struct{}, error) { return nil, errors.New("no window here") }
func installedDir() string                                  { return "" }
func launchApp(dir string)                                  { fmt.Println("launch", dir) }
func quickInstall()                                         { fmt.Println("quick install") }
func runUninstall()                                         { fmt.Println("uninstall") }

func install(o Options, demo bool) error {
	for _, s := range []string{"Closing " + cfg.Name + " if it's open", "Copying files", "Adding shortcuts", "Adding it to Apps in Windows Settings", "Done"} {
		prog.set(s)
		time.Sleep(600 * time.Millisecond)
	}
	fmt.Printf("installed with %+v\n", o)
	return nil
}
