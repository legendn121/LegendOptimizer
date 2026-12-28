# Privacy policy for Legend Optimizer

Last updated: December 28, 2026

Legend Optimizer is a free Windows app made by Legend, one person, not a company. This page explains what it does with your information. Short version: it collects nothing about you and sends nothing to me.

## What the app looks at

To show you what is using your memory and which settings are on, the app reads things on your own PC, such as running programs, services, startup apps, Windows settings and hardware details. All of this stays on your PC. It is never uploaded anywhere.

## What the app saves

- **Undo history and log**: every change it makes is written down first, so it can be undone. Saved in `C:\ProgramData\PC-Optimizer`.
- **Your PC health history**: the score, memory in use and free space from past checkups, so it can say if your PC got better or worse. Saved in `%LocalAppData%\PC-Optimizer`.
- **Your preferences**, like your theme, language, memory target and game mode choices. Saved in `%LocalAppData%\PC-Optimizer`.
- **Window data** used by the built-in Microsoft Edge WebView2 window. Saved in `%LocalAppData%\PC-Optimizer\webview`.

You can delete these folders whenever you want. If you delete the undo history, the app can no longer undo changes made before that.

## In the background

If you leave the tray option on, the app keeps running next to the clock after you close the window. While game mode is on, it looks at the names and window titles of running programs every few seconds, only to notice when a game starts or stops. None of it is sent. While a game runs, the game, the apps it closed and your old power plan are noted in `%LocalAppData%\PC-Optimizer`, so they can be put back if the app stops half way. The note is removed after. You can turn the tray, start with Windows and game mode off at any time.

## When the app goes online

The app has no accounts, no ads, no analytics and no tracking. It only uses the internet when you ask it to:

- **Apps page**: installing or updating apps runs Microsoft's Windows Package Manager (winget). winget downloads each app from Microsoft's package list and the app's own publisher. Their privacy policies apply to that.
- **DNS**: if you pick a DNS provider (Cloudflare, Google, Quad9 or AdGuard), your PC sends its DNS lookups to that provider from then on. Their privacy policies apply.
- **Running it from PowerShell** with `run.ps1`: the script asks GitHub for the newest release and downloads the app from there.
- **Links**: buttons like Privacy policy, Updates or a download site open in your own browser.

## Cookies

The app runs its window as a small page on your own PC. It uses one cookie, only to make sure that page can't be opened by other programs. There are no tracking or advertising cookies, so there is nothing to consent to.

## Children

The app does not collect personal information from anyone, including children.

## Email

If you email me, I only use your email to reply. I don't share it or add it to any list.

## Changes

If this policy changes, the new version will be on this page with a new date.

## Contact

Legend, LegendN121121@gmail.com
