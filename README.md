# Legend Optimizer

A free tune-up tool for Windows 11 that looks and feels like part of Windows. It shows what is using your memory, lets you switch off background stuff you don't need, and installs your apps in one click.

Made by Legend. Questions or bugs: LegendN121121@gmail.com, or open an issue here.

## Download

Grab **Legend Optimizer Setup.exe** from the [Releases](../../releases) page and run it. It installs just for you (no admin needed), adds shortcuts, and shows up in Windows Settings under Apps so you can remove it any time.

If you'd rather not install anything, download **Legend Optimizer.exe** from the same page and just double-click it.

## What it does

- **Overview**: what your RAM is being used by right now, and a plan to get your idle memory down.
- **Tweaks**: 125 Windows settings you can turn off or on, each one explained in plain words. How much any of them helps depends on your PC.
- **Startup, Services, Processes**: see what starts with Windows and what runs in the background.
- **Health and Updates**: quick checks on your PC and Windows Update.
- **Apps**: tick the apps you want (Steam, Prism Launcher, CurseForge, Modrinth, Discord, OBS, Brave, LibreOffice, Bitwarden and more) and install them all at once with winget, straight from their official sources. "Update all" updates the ones you already have.
- **Undo and log**: every change is written down first, so you can put everything back.

## What it never does

- It never deletes or uninstalls anything.
- It never turns off Windows Defender, the Microsoft Store, audio or Xbox services, and never touches NVIDIA or other driver settings.
- It never stops Windows Update from installing updates. A few optional tweaks change when it restarts or skip driver updates, and each one says so.
- It never changes RAM speed and never overclocks anything.
- Nothing changes until you press Optimize, and it shows you every change first. A restore point is made before applying, if you leave that box ticked.

## Privacy and terms

The app collects nothing about you and sends nothing to me. See [PRIVACY.md](PRIVACY.md), [TERMS.md](TERMS.md) and [THIRD-PARTY.md](THIRD-PARTY.md). The same summary is in the app under About.

## Get told about updates

On this page, click **Watch**, then **Custom**, tick **Releases** and press **Apply**. GitHub emails you when a new version comes out. To stop, do the same and pick **Participating and @mentions**.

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

MIT. Free, with no ads and nothing to pay.
