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

const appVersion = "1.2.0"

func runUI(args []string) {
	port, token, noWindow, keep := 0, "", false, false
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
		}
	}
	if !acquireSingleInstance() {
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
	s := &Server{token: token, port: ln.Addr().(*net.TCPAddr).Port, keep: keep || noWindow, started: time.Now(), quit: make(chan struct{})}
	go func() { _ = http.Serve(ln, s.routes()) }()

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
				s.mu.Unlock()
			}()
		}
	}
	s.watch()
}
