# Legend Optimizer

A free tune-up tool for Windows 11 that looks and feels like part of Windows. It shows what is using your memory, lets you switch off background stuff you don't need, and installs your apps in one click.

Made by Legend (LegendN121121@gmail.com).

## Download

Grab **Legend Optimizer Setup.exe** from the [Releases](../../releases) page and run it. It installs just for you (no admin needed), adds shortcuts, and shows up in Windows Settings under Apps so you can remove it any time.

If you'd rather not install anything, download **Legend Optimizer.exe** from the same page and just double-click it.

## What it does

- **Overview**: what your RAM is being used by right now, and a plan to get your idle memory down.
- **Tweaks**: Windows settings you can turn off or on, each one explained in plain words.
- **Startup, Services, Processes**: see what starts with Windows and what runs in the background.
- **Health and Updates**: quick checks on your PC and Windows Update.
- **Apps**: tick the apps you want (Steam, Prism Launcher, CurseForge, Modrinth, Discord, OBS, Brave, LibreOffice and more) and install them all at once with winget, straight from their official sources. "Update all" updates the ones you already have.
- **Undo and log**: every change is written down first, so you can put everything back.

## What it never does

- It never deletes or uninstalls anything.
- It never touches Windows Defender, Windows Update, the Microsoft Store, Xbox and Game Bar, Windows Search, audio, NVIDIA or other drivers.
- It never changes RAM speed or CPU settings.
- Nothing changes until you press Optimize, and it shows you every change first. A restore point is made before applying, if you leave that box ticked.

## If Windows blocks it

Windows may show "Windows protected your PC" because the app is new and not signed. Click "More info", then "Run anyway". The full code is right here if you want to check it first.

## Themes

Six looks (Dark, Light, Black, Slate, Mocha and Forest) and eight accent colours. Click Theme at the bottom of the sidebar.

## Build it yourself

Needs Go 1.24 or newer.

```
GOOS=windows GOARCH=amd64 go build -ldflags "-s -w -H windowsgui" -o "Legend Optimizer.exe" .
```

The installer lives in `setup/`. It embeds the built app, so build the app first. `setup/build_all.py` shows the full steps used for the releases.

Run `go run . --no-window` on any system to try the interface with demo data.

## License

MIT.
