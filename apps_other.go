//go:build !windows

package main

import "time"

func wingetAvailable() bool { return true }

// Demo: pretend a few are installed and installs take a moment.
func runWinget(args ...string) (string, error) {
	if len(args) > 0 && args[0] == "list" {
		return "Discord Discord.Discord 1.0\nBrave Brave.Brave 1.0\nPrism Launcher PrismLauncher.PrismLauncher 9\nSteam Valve.Steam 2\n7-Zip 7zip.7zip 24\nRainmeter Rainmeter.Rainmeter 4\nLively rocksdanister.LivelyWallpaper 2", nil
	}
	time.Sleep(1500 * time.Millisecond)
	if args[0] == "upgrade" && args[2] == "Valve.Steam" {
		return "No available upgrade found.", nil
	}
	return "Successfully installed", nil
}
