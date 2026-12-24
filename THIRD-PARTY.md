# Third-party code and services

Last checked: December 24, 2026

## Code

Legend Optimizer is written in Go and uses only Go's standard library. There are no third-party code packages, no ad or analytics SDKs, and nothing that phones home.

## Parts of Windows it uses

- **Microsoft Edge WebView2** draws the app's window. It comes with Windows 11.
- **Windows Package Manager (winget)** installs and updates apps on the Apps page, only when you press Install or Update all.
- **PowerShell** and the **Windows registry, service and task APIs**, which come with Windows, read and change the settings each tweak lists.

## Services you can choose

- **DNS providers**: Cloudflare (1.1.1.1), Google (8.8.8.8), Quad9 (9.9.9.9) and AdGuard (94.140.14.14). Only used if you pick one.
- **App publishers** on the Apps page, through winget.

## Pictures and fonts

The app icon was made for this app. The interface uses Segoe UI, which comes with Windows. No stock images are used.
