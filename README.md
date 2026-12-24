# Legend Optimizer

Windows 11 tweaks, a memory overview and a bulk app installer in one small program. Everything it changes is written down first, so it can be put back.

[Download the latest release](../../releases/latest). `Legend Optimizer Setup.exe` installs it for your account, without admin rights. `Legend Optimizer.exe` is the same app without an installer.

To run it without downloading anything by hand, paste this into PowerShell:

```powershell
irm https://raw.githubusercontent.com/legendn121/legendoptimizer/main/run.ps1 | iex
```

[run.ps1](run.ps1) gets the newest release, checks its SHA-256 against the one GitHub lists, and starts it.

Windows may say "Windows protected your PC" the first time, because the program isn't signed. Click "More info", then "Run anyway".

## What's in it

- A health score for your PC that is saved each time, so you can see if it got better or worse
- What your RAM is used by, and a button to close what you don't need right now
- 125 Windows settings you can turn on or off. The simple view groups the recommended ones into four choices
- Game mode: closes the programs you pick and switches the power plan when a game starts, then puts both back
- Startup apps, background services, processes, temperatures and Windows Update
- Installing and updating apps through winget
- DNS, blocked websites and the usual repair commands
- English, العربية, Español, Français, Português, Deutsch and Türkçe

How much the tweaks help depends on your PC. Some do nothing you would notice.

## What it won't do

It doesn't delete or uninstall anything, overclock, or touch GPU drivers, Defender, the Store, audio or Xbox services. It doesn't block Windows updates, though a few optional tweaks change when Windows restarts for them or skip driver updates.

Before anything is applied you get a list of the exact changes. A restore point is made first unless you untick it.

## Building

Go 1.24 or newer:

```
GOOS=windows GOARCH=amd64 go build -ldflags "-s -w -H windowsgui" -o "Legend Optimizer.exe" .
```

`python3 setup/build.py` builds the app and its installer into `dist/`. It also needs LLVM for the icon and version info.

`go run . --no-window` works on any system and uses made-up data, which is handy for working on the interface.

Translations are in `ui/locales`, one file per language with the same ids as `en.js`. Fixes are welcome.

MIT License. See also the [privacy policy](PRIVACY.md), the [terms](TERMS.md) and the [third-party list](THIRD-PARTY.md).

Questions or bugs: open an issue, or LegendN121121@gmail.com.
