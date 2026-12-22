package main

// Apps page: install well-known apps from their official sources with winget,
// the package manager built into Windows. Only IDs in this list can be used.

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

type appEntry struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Note  string `json:"note"`
	Group string `json:"group"`
	Site  string `json:"site,omitempty"` // no winget package: opens the official site
}

var appCatalog = []appEntry{
	{"Valve.Steam", "Steam", "Games store and launcher", "Gaming", ""},
	{"EpicGames.EpicGamesLauncher", "Epic Games", "Fortnite, Rocket League, free weekly games", "Gaming", ""},
	{"PrismLauncher.PrismLauncher", "Prism Launcher", "Minecraft with many instances and mods", "Gaming", ""},
	{"Mojang.MinecraftLauncher", "Minecraft Launcher", "The official launcher", "Gaming", ""},
	{"Overwolf.CurseForge", "CurseForge", "Mods and modpacks", "Gaming", ""},
	{"Modrinth.ModrinthApp", "Modrinth App", "Mods and modpacks from Modrinth", "Gaming", ""},
	{"Moonsworth.LunarClient", "Lunar Client", "PvP client for Minecraft", "Gaming", ""},
	{"site:dawn", "Dawn (Feather)", "Opens dawn.gg to download", "Gaming", "dawn.gg"},
	{"ElectronicArts.EADesktop", "EA app", "EA games", "Gaming", ""},
	{"Ubisoft.Connect", "Ubisoft Connect", "Ubisoft games", "Gaming", ""},

	{"Discord.Discord", "Discord", "Voice and chat", "Chat and music", ""},
	{"Spotify.Spotify", "Spotify", "Music", "Chat and music", ""},
	{"Telegram.TelegramDesktop", "Telegram", "Messaging", "Chat and music", ""},

	{"OBSProject.OBSStudio", "OBS Studio", "Streaming and recording", "Streaming and video", ""},
	{"VB-Audio.Voicemeeter", "Voicemeeter", "Audio mixer for streams", "Streaming and video", ""},
	{"ShareX.ShareX", "ShareX", "Screenshots and clips", "Streaming and video", ""},
	{"VideoLAN.VLC", "VLC", "Plays any video", "Streaming and video", ""},
	{"Audacity.Audacity", "Audacity", "Record and edit audio", "Streaming and video", ""},

	{"Brave.Brave", "Brave", "Browser with a built-in ad blocker", "Browsers", ""},
	{"Mozilla.Firefox", "Firefox", "Mozilla's browser", "Browsers", ""},
	{"Google.Chrome", "Chrome", "Google's browser", "Browsers", ""},
	{"Opera.OperaGX", "Opera GX", "Gaming browser", "Browsers", ""},
	{"LibreWolf.LibreWolf", "LibreWolf", "Private Firefox, no tracking", "Browsers", ""},

	{"TheDocumentFoundation.LibreOffice", "LibreOffice", "Free Word, Excel and PowerPoint", "Office", ""},
	{"Obsidian.Obsidian", "Obsidian", "Notes and writing, saved as plain files", "Office", ""},

	{"7zip.7zip", "7-Zip", "Opens zip, rar and 7z files", "Tools", ""},
	{"voidtools.Everything", "Everything", "Finds files by name as you type", "Tools", ""},
	{"Microsoft.PowerToys", "PowerToys", "Handy Windows extras", "Tools", ""},
	{"Notepad++.Notepad++", "Notepad++", "Better Notepad", "Tools", ""},
	{"Rainmeter.Rainmeter", "Rainmeter", "Desktop widgets", "Tools", ""},
	{"rocksdanister.LivelyWallpaper", "Lively Wallpaper", "Animated wallpapers", "Tools", ""},
	{"CharlesMilette.TranslucentTB", "TranslucentTB", "See-through taskbar", "Tools", ""},
	{"File-New-Project.EarTrumpet", "EarTrumpet", "Volume for each app from the tray", "Tools", ""},
	{"WinDirStat.WinDirStat", "WinDirStat", "Shows what fills your drive", "Tools", ""},
	{"Bitwarden.Bitwarden", "Bitwarden", "Free password manager", "Tools", ""},
	{"Malwarebytes.Malwarebytes", "Malwarebytes", "Second-opinion malware scan", "Tools", ""},

	{"REALiX.HWiNFO", "HWiNFO", "Temperatures and sensors", "PC info", ""},
	{"CPUID.CPU-Z", "CPU-Z", "CPU and RAM details", "PC info", ""},
	{"TechPowerUp.GPU-Z", "GPU-Z", "Graphics card details", "PC info", ""},
	{"CrystalDewWorld.CrystalDiskInfo", "CrystalDiskInfo", "Drive health", "PC info", ""},

	{"Microsoft.VisualStudioCode", "VS Code", "Code editor", "Coding", ""},
	{"Git.Git", "Git", "Version control", "Coding", ""},
}

type appJob struct {
	Running bool              `json:"running"`
	Current string            `json:"current"`
	Done    []string          `json:"done"`
	Failed  map[string]string `json:"failed"`
	Total   int               `json:"total"`
	Mode    string            `json:"mode"` // "install" or "update"
	Same    []string          `json:"same"` // update: already newest
}

type appState struct {
	mu        sync.Mutex
	installed map[string]bool
	checked   time.Time
	checking  bool
	job       appJob
}

var apps appState

func appKnown(id string) bool {
	for _, a := range appCatalog {
		if a.ID == id && a.Site == "" {
			return true
		}
	}
	return false
}

// refreshInstalled asks winget what is installed (slow, so cached).
func refreshInstalled() {
	apps.mu.Lock()
	if apps.checking {
		apps.mu.Unlock()
		return
	}
	apps.checking = true
	apps.mu.Unlock()
	out, _ := runWinget("list", "--accept-source-agreements", "--disable-interactivity")
	low := strings.ToLower(out)
	inst := map[string]bool{}
	for _, a := range appCatalog {
		if a.Site == "" && strings.Contains(low, strings.ToLower(a.ID)) {
			inst[a.ID] = true
		}
	}
	apps.mu.Lock()
	if out != "" {
		apps.installed, apps.checked = inst, time.Now()
	}
	apps.checking = false
	apps.mu.Unlock()
}

func (s *Server) hApps(w http.ResponseWriter, r *http.Request) {
	apps.mu.Lock()
	stale := time.Since(apps.checked) > 2*time.Minute && !apps.checking && !apps.job.Running
	inst := map[string]bool{}
	for k, v := range apps.installed {
		inst[k] = v
	}
	job := apps.job
	checking := apps.checking || stale
	apps.mu.Unlock()
	if stale {
		go refreshInstalled()
	}
	writeJSON(w, 200, map[string]any{"apps": appCatalog, "installed": inst, "checking": checking, "job": job, "winget": wingetAvailable()})
}

func (s *Server) hAppsInstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs    []string `json:"ids"`
		Update bool     `json:"update"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&req) != nil {
		http.Error(w, "bad request", 400)
		return
	}
	var ids []string
	for _, id := range req.IDs {
		if appKnown(id) {
			ids = append(ids, id)
		}
	}
	apps.mu.Lock()
	if apps.job.Running {
		apps.mu.Unlock()
		writeJSON(w, 409, map[string]any{"ok": false, "message": "Already busy, wait for it to finish."})
		return
	}
	mode := "install"
	if req.Update {
		// Update all: only apps from this list that are installed. Nothing else is touched.
		mode, ids = "update", nil
		for _, a := range appCatalog {
			if a.Site == "" && apps.installed[a.ID] {
				ids = append(ids, a.ID)
			}
		}
	}
	if len(ids) == 0 {
		apps.mu.Unlock()
		msg := "Pick at least one app."
		if req.Update {
			msg = "None of these apps are installed yet."
		}
		writeJSON(w, 400, map[string]any{"ok": false, "message": msg})
		return
	}
	apps.job = appJob{Running: true, Failed: map[string]string{}, Total: len(ids), Mode: mode}
	apps.mu.Unlock()

	go func() {
		for _, id := range ids {
			apps.mu.Lock()
			apps.job.Current = id
			apps.mu.Unlock()
			out, err := runWinget(mode_cmd(mode), "--id", id, "-e", "--silent",
				"--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity")
			apps.mu.Lock()
			low := strings.ToLower(out)
			if mode == "update" && (strings.Contains(low, "no available upgrade") || strings.Contains(low, "no applicable upgrade") || strings.Contains(low, "no newer package")) {
				apps.job.Same = append(apps.job.Same, id)
			} else if err == nil || strings.Contains(low, "already installed") || strings.Contains(low, "no newer package") {
				apps.job.Done = append(apps.job.Done, id)
				if apps.installed == nil {
					apps.installed = map[string]bool{}
				}
				apps.installed[id] = true
			} else {
				msg := "Install failed"
				if mode == "update" {
					msg = "Update failed"
				}
				if strings.Contains(low, "cancel") || strings.Contains(low, "0x800704c7") {
					msg = "Cancelled"
				}
				apps.job.Failed[id] = msg
			}
			apps.mu.Unlock()
		}
		apps.mu.Lock()
		apps.job.Running, apps.job.Current = false, ""
		apps.checked = time.Time{} // re-check on next look
		apps.mu.Unlock()
	}()
	writeJSON(w, 200, map[string]any{"ok": true})
}

func mode_cmd(mode string) string {
	if mode == "update" {
		return "upgrade"
	}
	return "install"
}
