package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"
)

func main() {
	args := os.Args[1:]
	if len(args) >= 2 && args[0] == "--worker" {
		os.Exit(runWorker(args[1]))
	}
	if len(args) >= 2 && args[0] == "--undo" {
		os.Exit(runUndoWorker(args[1]))
	}
	if len(args) >= 2 && args[0] == "--undo-tweaks" {
		os.Exit(runUndoTweaks(args[1]))
	}
	if len(args) >= 1 && args[0] == "--catalog" {
		printCatalog()
		return
	}
	runUI(args)
}

const appVersion = "1.3.1"

func runUI(args []string) {
	port, token, noWindow, keep, trayMode := 0, "", false, false, false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--port":
			if i+1 < len(args) {
				i++
				port, _ = strconv.Atoi(args[i])
			}
		case "--token":
			if i+1 < len(args) {
				i++
				token = args[i]
			}
		case "--no-window":
			noWindow = true
		case "--keep":
			keep = true
		case "--tray":
			trayMode = true // started with Windows: just the tray icon, no window
		}
	}
	if !acquireSingleInstance() {
		// Already running, maybe in the tray: open a window onto it.
		if trayMode || openExisting() {
			return
		}
		showMessage("Legend Optimizer", "Legend Optimizer is already open.")
		return
	}
	for _, d := range []string{"runs", "plans"} {
		_ = os.MkdirAll(dataPath(d), 0o755)
	}
	if token == "" {
		token = randomHex(16)
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		showMessage("Legend Optimizer", "Could not start: "+err.Error())
		return
	}
	s := &Server{token: token, port: ln.Addr().(*net.TCPAddr).Port, keep: keep || noWindow, keepFlag: keep || noWindow, started: time.Now(), quit: make(chan struct{})}
	setLang(uiFS, prefString("lang"))
	s.gm = newGameMode(newGameSys(), readGameModeConfig())
	s.gm.notify = s.trayNotify
	s.gm.statePath = userPath("game-mode.json")
	go func() { _ = http.Serve(ln, s.routes()) }()
	writeInstance(s.port, token)
	defer os.Remove(instancePath())
	if trayMode || prefBool("tray", true) {
		s.startTray()
	}
	s.keep = s.keep || s.tray != nil
	go func() {
		s.gm.Recover()
		s.gm.Run(s.quit)
	}()
	defer func() {
		s.gm.Stop() // put back what game mode closed, and the power plan
		s.stopTray()
	}()
	if trayMode {
		// Started with Windows: let sign-in settle, then check the PC quietly.
		go func() { time.Sleep(45 * time.Second); s.backgroundCheck(false) }()
		s.watch()
		return
	}

	url := fmt.Sprintf("http://127.0.0.1:%d/?t=%s", s.port, token)
	if noWindow {
		fmt.Println(url)
	} else {
		pid, name, gone, err := openAppWindow(url)
		if err != nil {
			showMessage("Legend Optimizer", "Could not open a window ("+err.Error()+"). You can open this address in a browser while this message is open:\n\n"+url)
			return
		}
		s.browserPID, s.browser = pid, name
		if gone != nil {
			go func() {
				<-gone
				s.mu.Lock()
				s.windowClosed = time.Since(s.started) > 5*time.Second
				hint := s.tray != nil && !prefBool("trayHinted", false)
				s.mu.Unlock()
				if hint {
					savePref("trayHinted", true)
					s.trayNotify(tr("Legend Optimizer is still running"), tr("Game mode and the health check keep working. Right-click this icon to open it or quit."))
				}
			}()
		}
	}
	s.watch()
}
