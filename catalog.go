package main

import (
	"fmt"
	"strings"
)

const (
	gPriv  = "Privacy and telemetry"
	gAds   = "Ads and suggestions"
	gAI    = "Windows AI"
	gBg    = "Background and memory"
	gSvc   = "Services"
	gTask  = "Scheduled tasks"
	gMem   = "Advanced memory"
	gGame  = "Gaming and streaming"
	gNet   = "Network"
	gShell = "File Explorer and taskbar"
	gStab  = "Stability and updates"
	gSec   = "Security trade-offs"
	gLook  = "Appearance"
	gFix   = "Fixes"
)

// groupOrder is the order groups appear in the app.
var groupOrder = []string{gPriv, gAds, gAI, gBg, gSvc, gTask, gMem, gGame, gNet, gShell, gStab, gSec, gLook}

const (
	srcCTT   = "Chris Titus Tech WinUtil"
	srcW11D  = "Win11Debloat"
	srcMS    = "Microsoft policy"
	srcOwn   = "Legend Optimizer"
	srcBoth  = "WinUtil and Win11Debloat"
	polWin   = `SOFTWARE\Policies\Microsoft\Windows\`
	cv       = `Software\Microsoft\Windows\CurrentVersion\`
	adv      = cv + `Explorer\Advanced`
	cdm      = cv + `ContentDeliveryManager`
	memMgmt  = `SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management`
	smKey    = `SYSTEM\CurrentControlSet\Control\Session Manager`
	appExp   = `\Microsoft\Windows\Application Experience\`
	ceipPath = `\Microsoft\Windows\Customer Experience Improvement Program\`
)

// svchostThreshold is the grouping limit this tool uses: twice the installed
// RAM in KB, so services share processes and an upgrade later still groups.
func svchostThreshold(ramKB uint64) uint32 {
	thr := ramKB * 2
	if thr > 0xFFFFFFFF {
		thr = 0xFFFFFFFF
	}
	if thr < 4194304 {
		thr = 4194304
	}
	return uint32(thr)
}

// buildCatalog lists every tweak this tool knows. Each one is made of plain
// settings that are recorded before they change, so every one can be undone.
// Nothing is removed or uninstalled.
func buildCatalog(c *evalCtx) []*Tweak {
	f := c.facts
	if f == nil {
		f = &Facts{}
		c.facts = f
	}
	var out []*Tweak
	add := func(id, group, title, effect, helps, risk string, preset int, detail string) *Tweak {
		t := &Tweak{ID: id, Group: group, Title: title, Effect: effect, Helps: helps, Risk: risk, Preset: preset, Detail: detail}
		out = append(out, t)
		return t
	}

	// ---- Privacy and telemetry
	add("diag-policy", gPriv, "Limit diagnostic data sent to Microsoft",
		"Sets diagnostic data to the minimum and stops feedback pop-ups.",
		"Privacy", "low", 1,
		"Uses the same policy Group Policy sets. Windows Update, Defender and the Store keep working.").
		dword(HKLM, polWin+`DataCollection`, "AllowTelemetry", 0).
		dword(HKLM, polWin+`DataCollection`, "DoNotShowFeedbackNotifications", 1).
		dword(HKLM, `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\DataCollection`, "AllowTelemetry", 0).
		from(srcBoth)

	add("diag-service", gPriv, "Turn off the telemetry service",
		"Disables Connected User Experiences and Telemetry, and sets the WAP push service to Manual.",
		"Privacy, a little memory", "low", 1,
		"These are the background services that collect and send diagnostic data. Nothing is removed, and undo turns them back on.").
		svc("DiagTrack", 4, true).svc("dmwappushservice", 3, true).
		saves(10, 25).from(srcBoth)

	add("ad-id", gPriv, "Turn off the advertising ID",
		"Apps can no longer use a per-user ID to show targeted ads.",
		"Privacy", "low", 1, "").
		dword(HKCU, cv+`AdvertisingInfo`, "Enabled", 0).from(srcBoth)

	add("activity", gPriv, "Stop sending activity history",
		"Windows stops publishing and uploading what you do. Clipboard history keeps working.",
		"Privacy", "low", 1, "").
		dword(HKLM, polWin+`System`, "PublishUserActivities", 0).
		dword(HKLM, polWin+`System`, "UploadUserActivities", 0).from(srcCTT)

	add("tailored", gPriv, "Turn off tailored experiences",
		"Microsoft stops using your diagnostic data for tips and ads.",
		"Privacy", "low", 1, "").
		dword(HKCU, cv+`Privacy`, "TailoredExperiencesWithDiagnosticDataEnabled", 0).from(srcBoth)

	add("feedback", gPriv, "Never ask for feedback",
		"Stops the Windows feedback prompts.",
		"Fewer pop-ups", "low", 1, "").
		dword(HKCU, `Software\Microsoft\Siuf\Rules`, "NumberOfSIUFInPeriod", 0).from(srcBoth)

	add("inking", gPriv, "Stop collecting typing and inking data",
		"Windows stops learning from what you type and write to send to Microsoft.",
		"Privacy", "low", 2, "").
		dword(HKCU, `Software\Microsoft\InputPersonalization`, "RestrictImplicitInkCollection", 1).
		dword(HKCU, `Software\Microsoft\InputPersonalization`, "RestrictImplicitTextCollection", 1).
		dword(HKCU, `Software\Microsoft\InputPersonalization\TrainedDataStore`, "HarvestContacts", 0).
		dword(HKCU, `Software\Microsoft\Personalization\Settings`, "AcceptedPrivacyPolicy", 0).
		dword(HKCU, `Software\Microsoft\Input\TIPC`, "Enabled", 0).from(srcBoth)

	add("speech", gPriv, "Turn off online speech recognition",
		"Windows voice typing stops sending your voice to Microsoft. Voice chat in Discord or Claude is not affected.",
		"Privacy", "low", 2, "").
		dword(HKCU, `Software\Microsoft\Speech_OneCore\Settings\OnlineSpeechPrivacy`, "HasAccepted", 0).from(srcBoth)

	add("app-tracking", gPriv, "Stop tracking which apps you open",
		"Start no longer ranks apps by how often you launch them.",
		"Privacy", "low", 2, "").
		dword(HKCU, adv, "Start_TrackProgs", 0).from(srcBoth)

	add("lang-list", gPriv, "Hide your language list from websites",
		"Websites can no longer read your Windows language list.",
		"Privacy", "low", 2, "").
		dword(HKCU, `Control Panel\International\User Profile`, "HttpAcceptLanguageOptOut", 1).from(srcW11D)

	add("ceip", gPriv, "Leave the Customer Experience program",
		"Turns off the old Customer Experience Improvement Program.",
		"Privacy", "low", 2, "").
		dword(HKLM, `SOFTWARE\Policies\Microsoft\SQMClient\Windows`, "CEIPEnable", 0).from(srcMS)

	add("device-metadata", gPriv, "Stop device companion apps installing by themselves",
		"Plugging in a mouse, monitor or headset no longer pulls extra apps and ads from the internet. Drivers still install.",
		"Cleaner Windows", "low", 2, "").
		dword(HKLM, polWin+`Device Metadata`, "PreventDeviceMetadataFromNetwork", 1).from(srcBoth)

	add("ps7-telemetry", gPriv, "Opt out of PowerShell 7 telemetry",
		"Sets the official opt-out switch for PowerShell 7.",
		"Privacy", "low", 2, "").
		text(HKLM, smKey+`\Environment`, "POWERSHELL_TELEMETRY_OPTOUT", "1").from(srcCTT)

	add("app-telemetry", gPriv, "Turn off application telemetry and Steps Recorder",
		"Stops Windows watching how apps run to report compatibility data.",
		"Privacy, background work", "low", 3, "").
		dword(HKLM, polWin+`AppCompat`, "AITEnable", 0).
		dword(HKLM, polWin+`AppCompat`, "DisableUAR", 1).from(srcW11D)

	add("wer", gPriv, "Turn off Windows Error Reporting",
		"Crash reports are no longer collected and sent. Games keep their own crash logs.",
		"Privacy, background work", "low", 3, "").
		dword(HKLM, `SOFTWARE\Microsoft\Windows\Windows Error Reporting`, "Disabled", 1).
		dword(HKLM, polWin+`Windows Error Reporting`, "Disabled", 1).from(srcCTT)

	add("find-my-device", gPriv, "Turn off Find My Device",
		"Windows stops saving this PC's location for Find My Device.",
		"Privacy", "low", 3, "Useful on a laptop you carry around, not on a desktop.").
		dword(HKLM, `SOFTWARE\Policies\Microsoft\FindMyDevice`, "AllowFindMyDevice", 0).from(srcW11D)

	add("wpbt", gPriv, "Block firmware-installed vendor apps",
		"Stops your motherboard's firmware from installing vendor software by itself at boot.",
		"Cleaner Windows", "low", 3,
		"This is how tools like MSI Center can come back after you remove them. Drivers are not affected.").
		dword(HKLM, smKey, "DisableWpbtExecution", 1).from(srcBoth)

	add("clipboard-cloud", gPriv, "Keep the clipboard on this PC",
		"Clipboard history (Win+V) keeps working, but it no longer syncs to other devices.",
		"Privacy", "low", 3, "").
		dword(HKLM, polWin+`System`, "AllowCrossDeviceClipboard", 0).from(srcMS)

	add("location", gPriv, "Turn off location services",
		"Apps and Windows can no longer use this PC's location.",
		"Privacy", "medium", 4, "").
		dword(HKLM, polWin+`LocationAndSensors`, "DisableLocation", 1).
		warn("Weather, Maps and automatic time zone stop using your location.").from(srcW11D)

	// ---- Ads and suggestions
	sg := add("suggestions", gAds, "Turn off Start and Settings suggestions",
		"Stops tips, promoted apps and silent installs of suggested apps.",
		"Cleaner Windows", "low", 1,
		"Switches off the settings that feed suggestions, lock screen tips and automatic installs of promoted apps.")
	for _, n := range []string{
		"SubscribedContent-310093Enabled", "SubscribedContent-338387Enabled", "SubscribedContent-338388Enabled",
		"SubscribedContent-338389Enabled", "SubscribedContent-338393Enabled", "SubscribedContent-353694Enabled",
		"SubscribedContent-353696Enabled", "SubscribedContent-353698Enabled", "SystemPaneSuggestionsEnabled",
		"SilentInstalledAppsEnabled", "SoftLandingEnabled", "PreInstalledAppsEnabled",
		"OemPreInstalledAppsEnabled", "ContentDeliveryAllowed"} {
		sg.dword(HKCU, cdm, n, 0)
	}
	sg.dword(HKCU, adv, "ShowSyncProviderNotifications", 0).
		dword(HKCU, adv, "Start_IrisRecommendations", 0).
		dword(HKCU, adv, "Start_AccountNotifications", 0).from(srcBoth)

	add("web-search", gAds, "Keep Start search on your PC only",
		"Stops web results and search highlights in Start search.",
		"Cleaner search, a little memory", "low", 2,
		"Start search keeps working and still finds your apps and files.").
		dword(HKCU, `Software\Policies\Microsoft\Windows\Explorer`, "DisableSearchBoxSuggestions", 1).
		dword(HKCU, cv+`SearchSettings`, "IsDynamicSearchBoxEnabled", 0).
		dword(HKCU, cv+`Search`, "BingSearchEnabled", 0).
		needsSignOut().from(srcBoth)

	add("tips-notifications", gAds, "Stop tip and promo notifications",
		"No more suggested-app toasts, backup nags, account nags or Phone Link suggestions.",
		"Fewer pop-ups", "low", 2, "").
		dword(HKCU, cv+`Notifications\Settings\Windows.SystemToast.Suggested`, "Enabled", 0).
		dword(HKCU, cv+`SystemSettings\AccountNotifications`, "EnableAccountNotifications", 0).
		dword(HKCU, cv+`UserProfileEngagement`, "ScoobeSystemSettingEnabled", 0).
		dword(HKCU, cv+`Mobility`, "OptedIn", 0).
		dword(HKCU, cv+`Notifications\Settings\Windows.SystemToast.BackupReminder`, "Enabled", 0).
		dword(HKCU, cv+`CDP`, "EnablePromotionalAppsForShare", 0).from(srcW11D)

	add("lockscreen-tips", gAds, "Turn off lock screen fun facts",
		"Removes the tips and facts drawn over the lock screen picture.",
		"Cleaner Windows", "low", 2, "").
		dword(HKCU, cdm, "RotatingLockScreenOverlayEnabled", 0).from(srcW11D)

	add("consumer-features", gAds, "Turn off promoted content and Microsoft 365 ads",
		"Stops promoted app installs, the Get Started pages and Microsoft 365 offers in Settings.",
		"Cleaner Windows", "low", 2, "").
		dword(HKLM, polWin+`CloudContent`, "DisableWindowsConsumerFeatures", 1).
		dword(HKLM, polWin+`CloudContent`, "DisableCopilotPinScreen", 1).
		dword(HKLM, polWin+`CloudContent`, "DisableGetStarted", 1).
		dword(HKLM, polWin+`CloudContent`, "DisableConsumerAccountStateContent", 1).from(srcBoth)

	add("start-sites", gAds, "Hide recommended websites in Start",
		"Start stops suggesting websites.",
		"Cleaner Start", "low", 2, "").
		dword(HKLM, polWin+`Explorer`, "HideRecommendedPersonalizedSites", 1).from(srcW11D)

	add("phone-link-start", gAds, "Hide the phone panel in Start",
		"Removes the Phone Link side panel from Start.",
		"Cleaner Start", "low", 2, "").
		dword(HKCU, cv+`Start\Companions\Microsoft.YourPhone_8wekyb3d8bbwe`, "IsEnabled", 0).from(srcW11D)

	add("start-recommended", gAds, "Hide the Recommended section in Start",
		"Start shows only your pinned apps and All apps.",
		"Cleaner Start", "low", 4,
		"Some Windows editions ignore this setting. If yours does, nothing happens.").
		dword(HKCU, `Software\Policies\Microsoft\Windows\Explorer`, "HideRecommendedSection", 1).from(srcW11D)

	// ---- Windows AI
	add("ai-block", gAI, "Block Recall and Click to Do",
		"Stops Windows from analyzing screen content or switching these features on.",
		"Privacy", "low", 2,
		"These need an NPU, which this PC does not have, so they are not running now. This keeps them off after updates.").
		dword(HKLM, polWin+`WindowsAI`, "AllowRecallEnablement", 0).
		dword(HKLM, polWin+`WindowsAI`, "DisableAIDataAnalysis", 1).
		dword(HKLM, polWin+`WindowsAI`, "DisableClickToDo", 1).
		dword(HKCU, polWin+`WindowsAI`, "DisableAIDataAnalysis", 1).
		dword(HKCU, polWin+`WindowsAI`, "DisableClickToDo", 1).from(srcBoth)

	add("recall-snapshots", gAI, "Never save Recall snapshots",
		"Turns off saving snapshots and unpins Recall.",
		"Privacy", "low", 2, "").
		dword(HKLM, polWin+`WindowsAI`, "TurnOffSavingSnapshots", 1).
		dword(HKCU, adv, "RecallPin", 0).from(srcW11D)

	add("copilot", gAI, "Turn off Copilot",
		"Removes the Copilot button, pin, nudges and the Ask Copilot menu entry, and switches Windows Copilot off.",
		"Cleaner Windows, a little memory", "low", 2,
		"The Copilot app stays installed and you can still open it yourself.").
		dword(HKCU, adv, "ShowCopilotButton", 0).
		dword(HKCU, adv, "CopilotPWAPin", 0).
		dword(HKCU, adv, "TaskbarCompanion", 0).
		dword(HKCU, adv, "ShowCopilotNudges", 0).
		dword(HKCU, `Software\Policies\Microsoft\Windows\WindowsCopilot`, "TurnOffWindowsCopilot", 1).
		dword(HKLM, polWin+`WindowsCopilot`, "TurnOffWindowsCopilot", 1).
		text(HKLM, cv+`Shell Extensions\Blocked`, "{CB3B0003-8088-4EDE-8769-8B354AB2FF8C}", "").
		saves(0, 60).from(srcW11D)

	add("paint-ai", gAI, "Turn off AI in Paint",
		"Hides Cocreator, Image Creator, generative fill and erase, and background removal.",
		"Cleaner apps", "low", 2, "").
		dword(HKLM, cv+`Policies\Paint`, "DisableCocreator", 1).
		dword(HKLM, cv+`Policies\Paint`, "DisableGenerativeFill", 1).
		dword(HKLM, cv+`Policies\Paint`, "DisableImageCreator", 1).
		dword(HKLM, cv+`Policies\Paint`, "DisableGenerativeErase", 1).
		dword(HKLM, cv+`Policies\Paint`, "DisableRemoveBackground", 1).from(srcW11D)

	add("notepad-ai", gAI, "Turn off AI in Notepad",
		"Removes the Rewrite and other AI features from Notepad.",
		"Cleaner apps", "low", 2, "").
		dword(HKLM, `SOFTWARE\Policies\WindowsNotepad`, "DisableAIFeatures", 1).from(srcBoth)

	add("ai-fabric", gAI, "Stop the AI service starting by itself",
		"Sets the Windows AI Fabric service to Manual.",
		"Memory, small", "low", 3,
		"Only exists on some Windows 11 builds. If your PC does not have it, this shows as not available.").
		svc("WSAIFabricSvc", 3, true).saves(0, 30).from(srcW11D)

	add("brave-bloat", gAI, "Brave: turn off Rewards, Wallet, VPN, Leo AI, News and Talk",
		"Brave stops loading the extras you do not use. Your tabs, extensions and Tickfinity are not affected.",
		"Lighter browser", "low", 0, "").
		dword(HKLM, `SOFTWARE\Policies\BraveSoftware\Brave`, "BraveRewardsDisabled", 1).
		dword(HKLM, `SOFTWARE\Policies\BraveSoftware\Brave`, "BraveWalletDisabled", 1).
		dword(HKLM, `SOFTWARE\Policies\BraveSoftware\Brave`, "BraveVPNDisabled", 1).
		dword(HKLM, `SOFTWARE\Policies\BraveSoftware\Brave`, "BraveAIChatEnabled", 0).
		dword(HKLM, `SOFTWARE\Policies\BraveSoftware\Brave`, "BraveNewsDisabled", 1).
		dword(HKLM, `SOFTWARE\Policies\BraveSoftware\Brave`, "BraveTalkDisabled", 1).
		dword(HKLM, `SOFTWARE\Policies\BraveSoftware\Brave`, "BraveStatsPingEnabled", 0).
		dword(HKLM, `SOFTWARE\Policies\BraveSoftware\Brave`, "BraveP3AEnabled", 0).
		warn("Brave will say it is managed by your organization. That is how browsers show these settings.").
		from(srcBoth)

	// ---- Background and memory
	eb := add("edge-bg", gBg, "Stop Edge running in the background",
		"Edge no longer preloads at sign-in or stays alive after you close it.",
		"Memory", "low", 2,
		"Only affects Microsoft Edge. Your other browsers are not touched.").
		dword(HKLM, `SOFTWARE\Policies\Microsoft\Edge`, "StartupBoostEnabled", 0).
		dword(HKLM, `SOFTWARE\Policies\Microsoft\Edge`, "BackgroundModeEnabled", 0).
		warn("Edge will say it is managed by your organization.").from(srcOwn)
	if !f.EdgeInstalled {
		eb.detail("Microsoft Edge is not installed on this PC, so this does nothing here.")
	}

	add("delivery-opt", gBg, "Stop sharing Windows updates with other PCs",
		"Delivery Optimization only downloads from Microsoft and never uploads to other PCs.",
		"Network and memory", "low", 1,
		"Updates still download and install normally.").
		dword(HKLM, polWin+`DeliveryOptimization`, "DODownloadMode", 0).from(srcBoth)

	add("bg-apps-user", gBg, "Turn off background apps for your account",
		"Store apps only run while they are open. This is the switch Windows 11 hides per app.",
		"Memory", "low", 2, "").
		dword(HKCU, cv+`BackgroundAccessApplications`, "GlobalUserDisabled", 1).
		saves(20, 150).from(srcCTT)

	add("bg-apps", gBg, "Block Store apps from running in the background",
		"A Windows policy that keeps every Store app from running in the background.",
		"Memory", "medium", 3, "").
		dword(HKLM, polWin+`AppPrivacy`, "LetAppsRunInBackground", 2).
		warn("Can stop some notifications. After applying, check that Win+Alt+R recording still works. Undo is one click.").
		saves(20, 150).from(srcOwn)

	add("search-webview", gBg, "Lighter Start search",
		"Start search stops using a WebView2 browser engine, which lowers its memory.",
		"Memory", "low", 3,
		"Search still finds your apps, files and settings.").
		dword(HKLM, `SYSTEM\CurrentControlSet\Control\FeatureManagement\Overrides\8\1694661260`, "EnabledState", 1).prune(1).
		needsRestart().saves(40, 110).from(srcW11D)

	add("restart-apps-off", gBg, "Don't reopen apps after a restart",
		"Apps you had open stay closed after a restart or update, so nothing starts by itself.",
		"Memory, fewer surprises", "low", 2, "").
		dword(HKCU, `Software\Microsoft\Windows NT\CurrentVersion\Winlogon`, "RestartApps", 0).from(srcOwn)

	add("widgets", gBg, "Turn off the Widgets board",
		"Stops the Widgets background processes.",
		"Memory", "low", 0,
		"Widgets runs on WebView2 and can hold a couple of hundred MB.").
		dword(HKLM, `SOFTWARE\Policies\Microsoft\Dsh`, "AllowNewsAndInterests", 0).
		needsRestart().saves(0, 200).
		warn("Windows 11 26H2 can refuse this setting. It did on your PC last time. If so, switch Widgets off in Settings, Personalization, Taskbar.").
		from(srcOwn)

	add("startup-delay", gBg, "Start startup apps without waiting",
		"Removes the short delay Windows adds before startup apps run.",
		"Faster sign-in", "low", 0, "").
		dword(HKCU, cv+`Explorer\Serialize`, "Startupdelayinmsec", 0).
		dword(HKCU, cv+`Explorer\Serialize`, "WaitForIdleState", 0).
		warn("Startup apps all launch at once, so the first seconds after sign-in can feel busier.").
		from(srcW11D)

	// ---- Services
	add("svc-rare", gSvc, "Set three rarely used services to Manual",
		"The maps updater, link tracking and the compatibility assistant start only when needed.",
		"Memory, small", "low", 3,
		"Downloaded Maps Manager, Distributed Link Tracking Client and Program Compatibility Assistant.").
		svc("MapsBroker", 3, false).svc("TrkWks", 3, false).svc("PcaSvc", 3, false).
		saves(5, 20).from(srcCTT)

	add("svc-do", gSvc, "Set the Delivery Optimization service to Manual",
		"The background service only runs when an update download needs it.",
		"Memory, small", "low", 3, "").
		svc("DoSvc", 3, false).saves(5, 25).
		warn("Windows can refuse this change on some builds. If so, I will say so and carry on.").from(srcOwn)

	add("svc-dusm", gSvc, "Set the Data Usage service to Manual",
		"Windows stops counting how much data each app uses.",
		"Memory, small", "low", 3,
		"Settings, Network, Data usage will stop updating.").
		svc("DusmSvc", 3, false).saves(3, 10).from(srcOwn)

	add("svc-csc", gSvc, "Turn off Offline Files",
		"Disables the Offline Files service, which is only for company network folders.",
		"Background work", "low", 3, "").
		svc("CscService", 4, false).from(srcCTT)

	sm := add("svc-sysmain", gSvc, "Turn off SysMain (Superfetch)",
		"Stops Windows pre-loading apps into memory in the background.",
		"Memory, disk", "low", 0,
		"On an SSD, apps already open fast, so pre-loading adds little.").
		svc("SysMain", 4, true).saves(10, 60).from(srcBoth)
	if f.AnySSD && !f.AnyHDD {
		sm.Preset = 3
	} else {
		sm.warn("This PC has a hard drive or I could not read the drive type. On a hard drive, apps can open more slowly without SysMain.")
	}

	add("svc-wsearch", gSvc, "Turn off Windows Search indexing",
		"Disables the Windows Search service.",
		"Memory, disk", "medium", 0,
		"Start can still open apps by name, but finding files in Start and File Explorer gets much slower.").
		svc("WSearch", 4, true).saves(30, 90).
		warn("File search in Start, File Explorer and Settings becomes slow and less complete. Undo turns it back on.").
		from(srcCTT)

	printers := "No real printers found, only virtual ones."
	if len(f.Printers) > 0 {
		printers = "Printers found: " + strings.Join(f.Printers, ", ") + "."
	}
	add("svc-spooler", gSvc, "Turn off the Print Spooler",
		"Disables printing support.",
		"Memory, security", "medium", 0, printers).
		svc("Spooler", 4, true).saves(5, 15).
		warn("Nothing can print while this is off, including Microsoft Print to PDF.").from(srcOwn)

	// ---- Scheduled tasks
	add("tasks-appraiser", gTask, "Stop the Compatibility Appraiser",
		"Turns off the tasks that scan all your apps and report compatibility data.",
		"Less disk and CPU after updates", "low", 3,
		"The Appraiser is a known cause of heavy disk and CPU use right after a Windows update.").
		tasks(appExp+`Microsoft Compatibility Appraiser`, appExp+`ProgramDataUpdater`, appExp+`MareBackup`,
			appExp+`PcaPatchDbTask`, appExp+`SdbinstMergeDbTask`, `\Microsoft\Windows\Autochk\Proxy`).from(srcOwn)

	add("tasks-ceip", gTask, "Stop Customer Experience tasks",
		"Turns off the scheduled tasks that collect usage data.",
		"Privacy", "low", 2, "").
		tasks(ceipPath+`Consolidator`, ceipPath+`UsbCeip`, ceipPath+`KernelCeipTask`).from(srcOwn)

	add("tasks-feedback", gTask, "Stop feedback tasks",
		"Turns off the tasks that download and run feedback surveys.",
		"Fewer pop-ups", "low", 2, "").
		tasks(`\Microsoft\Windows\Feedback\Siuf\DmClient`, `\Microsoft\Windows\Feedback\Siuf\DmClientOnScenarioDownload`).from(srcOwn)

	add("tasks-diag", gTask, "Stop device and disk data collection tasks",
		"Turns off tasks that gather device, disk and power diagnostics for Microsoft.",
		"Privacy, background work", "low", 3, "").
		tasks(`\Microsoft\Windows\DiskDiagnostic\Microsoft-Windows-DiskDiagnosticDataCollector`,
			`\Microsoft\Windows\Device Information\Device`, `\Microsoft\Windows\Device Information\Device User`,
			`\Microsoft\Windows\Power Efficiency Diagnostics\AnalyzeSystem`).from(srcOwn)

	add("tasks-wer", gTask, "Stop the error report queue task",
		"Turns off the task that sends queued crash reports.",
		"Privacy", "low", 3, "").
		tasks(`\Microsoft\Windows\Windows Error Reporting\QueueReporting`).from(srcOwn)

	add("tasks-maps", gTask, "Stop Maps tasks",
		"Turns off offline map updates and map notifications.",
		"Background work", "low", 3, "").
		tasks(`\Microsoft\Windows\Maps\MapsToastTask`, `\Microsoft\Windows\Maps\MapsUpdateTask`).from(srcOwn)

	add("tasks-family", gTask, "Stop Family Safety tasks",
		"Turns off the Microsoft Family Safety monitor.",
		"Background work", "low", 4, "").
		tasks(`\Microsoft\Windows\Shell\FamilySafetyMonitor`, `\Microsoft\Windows\Shell\FamilySafetyRefreshTask`).
		warn("Skip this if your account uses Microsoft Family Safety.").from(srcOwn)

	// ---- Advanced memory
	thr := svchostThreshold(f.RAMKB)
	groupKB := uint32((f.RAMKB + 1048575) / 1048576 * 1048576) // installed RAM, rounded up to whole GB
	cur := "not set (Windows default, 3.5 GB)"
	if f.SvcHostKB > 0 {
		cur = fmt.Sprintf("%d KB", f.SvcHostKB)
	}
	add("svchost-merge", gMem, "Group Windows services into fewer processes",
		"SvcHostSplitThresholdInKB set above your RAM, so services share processes again.",
		"Memory", "medium", 3,
		fmt.Sprintf("Windows splits every service into its own svchost process when a PC has more than 3.5 GB of RAM. "+
			"Optimal value for your %.1f GB: %d KB, which is twice your RAM so a future upgrade still groups. Current value: %s.",
			float64(f.RAMKB)/1048576, thr, cur)).
		add(RegOp{Hive: HKLM, Path: `SYSTEM\CurrentControlSet\Control`, Name: "SvcHostSplitThresholdInKB", Kind: regDWord, Data: dwordBytes(thr), AtLeast: groupKB}).
		needsRestart().saves(100, 250).
		warn("A crash in one service can take others in the same group down with it, and Task Manager shows them combined.").
		from(srcCTT)

	add("mm-compression", gMem, "Turn off memory compression",
		"Runs Disable-MMAgent -MemoryCompression.",
		"Less CPU work, but more page file use", "medium", 0,
		"Memory compression packs rarely used memory instead of writing it to disk. A TweakTown test found turning it off freed no RAM and multiplied page file writes about 35 times. Leave it on unless you have a reason.").
		add(MMOp{Want: false}).needsRestart().
		warn("Usually makes things worse, not better. Offered because you asked for full control. Undo turns it back on.").
		from(srcOwn)

	add("paging-exec", gMem, "Keep Windows' core in RAM (DisablePagingExecutive)",
		"Windows never pages kernel and driver code out to disk.",
		"Responsiveness", "low", 0,
		"With 16 GB there is room for this. It slightly raises memory in use, it does not lower it.").
		dword(HKLM, memMgmt, "DisablePagingExecutive", 1).needsRestart().saves(-80, 0).from(srcOwn)

	add("clear-pagefile", gMem, "Clear the page file at shutdown",
		"Windows wipes the page file every time it shuts down.",
		"Privacy", "low", 0,
		"Removes leftover data from disk. It does not change memory use.").
		dword(HKLM, memMgmt, "ClearPageFileAtShutdown", 1).needsRestart().
		warn("Shut down takes longer, from a few seconds to over a minute depending on page file size.").from(srcOwn)

	add("ndu-off", gMem, "Turn off the network data usage driver",
		"Disables Ndu, the driver behind the Data usage page.",
		"Kernel memory", "medium", 0,
		"Ndu is a known source of kernel memory leaks with some network drivers. Use this if the Health page shows the non-paged pool growing over time.").
		svc("Ndu", 4, false).needsRestart().from(srcOwn)

	// ---- Gaming and streaming
	add("ultimate-plan", gGame, "Use the Ultimate Performance power plan",
		"Keeps the CPU ready at full speed with no power-saving delays.",
		"Can help frame times", "low", 3,
		"Adds Microsoft's hidden Ultimate Performance plan if needed and switches to it. Your old plan stays in the list.").
		add(PowerOp{}).
		warn("Uses a little more power at idle. Desktop PCs only.").from(srcCTT)

	add("game-mode", gGame, "Keep Game Mode on",
		"Makes sure Game Mode is on. Updates sometimes switch it off.",
		"Gaming", "low", 2, "").
		dword(HKCU, `Software\Microsoft\GameBar`, "AutoGameModeEnabled", 1).
		dword(HKCU, `Software\Microsoft\GameBar`, "AllowAutoGameMode", 1).from(srcCTT)

	add("sticky-keys", gGame, "No Sticky Keys pop-up when you spam Shift",
		"Pressing Shift five times in a game no longer pops up Sticky Keys, and the same for Filter and Toggle Keys.",
		"Gaming", "low", 2,
		"The accessibility features themselves stay available in Settings.").
		text(HKCU, `Control Panel\Accessibility\StickyKeys`, "Flags", "506").
		text(HKCU, `Control Panel\Accessibility\Keyboard Response`, "Flags", "122").
		text(HKCU, `Control Panel\Accessibility\ToggleKeys`, "Flags", "58").
		needsSignOut().from(srcBoth)

	add("end-task", gGame, "Add End task to the taskbar menu",
		"Right-click a frozen app on the taskbar and end it without Task Manager.",
		"Convenience", "low", 2, "").
		dword(HKCU, adv+`\TaskbarDeveloperSettings`, "TaskbarEndTask", 1).from(srcBoth)

	add("fast-startup-off", gGame, "Turn off Fast startup",
		"Shut down becomes a real shutdown, which clears memory and reloads drivers every time.",
		"Stability", "low", 3,
		"Fast startup keeps the kernel from the last session. Turning it off fixes odd driver states and makes the uptime honest. Boot takes a second or two longer.").
		dword(HKLM, smKey+`\Power`, "HiberbootEnabled", 0).from(srcW11D)

	add("hibernate-off", gGame, "Turn off hibernation",
		"Runs powercfg /hibernate off, which frees the hiberfil.sys space on drive C.",
		"Disk space", "low", 4,
		"Hibernation is for laptops. Turning it off also turns off Fast startup.").
		add(HiberOp{}).from(srcCTT)

	// ---- Network
	nl := add("net-latency", gNet, "Answer network traffic without waiting",
		"Your network card replies to every packet straight away instead of waiting to bundle replies.",
		"Online games", "low", 3,
		"Sets TcpAckFrequency and TCPNoDelay on your network card. This can shave a little delay off games that use TCP. "+
			"Minecraft already turns off part of this itself, so expect a small difference at most. VPN adapters like Windscribe are left alone.")
	for _, a := range netAdapters() {
		if p := tcpipIf + a.GUID; sysx.RegKeyExists(HKLM, p) {
			nl.dword(HKLM, p, "TcpAckFrequency", 1).dword(HKLM, p, "TCPNoDelay", 1)
		}
	}
	nl.needsRestart().from(srcOwn)

	const mmProfile = `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile`
	add("net-throttle", gNet, "Stop music and video from slowing network traffic",
		"Windows no longer limits network traffic while something plays sound or video.",
		"Online games with music on", "low", 3,
		"Turns off network throttling (NetworkThrottlingIndex) and keeps 10% of the CPU for background work instead of 20% (SystemResponsiveness). "+
			"Both settings are documented by Microsoft. The difference is small on most PCs.").
		dword(HKLM, mmProfile, "NetworkThrottlingIndex", 0xFFFFFFFF).
		dword(HKLM, mmProfile, "SystemResponsiveness", 10).
		needsRestart().from(srcOwn)

	add("mouse-accel", gGame, "Turn off mouse acceleration",
		"Turns off Enhance pointer precision, so the pointer moves the same distance for the same hand movement.",
		"Aim", "low", 0,
		"Most games use raw input already. This changes how the desktop pointer feels.").
		text(HKCU, `Control Panel\Mouse`, "MouseSpeed", "0").
		text(HKCU, `Control Panel\Mouse`, "MouseThreshold1", "0").
		text(HKCU, `Control Panel\Mouse`, "MouseThreshold2", "0").
		needsSignOut().from(srcBoth)

	add("notifications-off", gGame, "Hide pop-up notifications",
		"No toasts can pop up over your stream or game.",
		"Streaming", "low", 0, "").
		dword(HKCU, cv+`PushNotifications`, "ToastEnabled", 0).
		warn("This also hides Discord and WhatsApp pop-ups. Notifications still appear in the notification center.").
		needsSignOut().from(srcBoth)

	add("recent-hide", gGame, "Hide recent files (safer on stream)",
		"File Explorer and Start stop listing recent files and frequent folders.",
		"Privacy on stream", "low", 0, "").
		dword(HKCU, adv, "Start_TrackDocs", 0).
		dword(HKCU, cv+`Explorer`, "ShowRecent", 0).
		dword(HKCU, cv+`Explorer`, "ShowFrequent", 0).from(srcOwn)

	// ---- File Explorer and taskbar
	add("file-ext", gShell, "Show file extensions",
		"Shows .exe, .png and so on. Makes fake files like photo.jpg.exe easy to spot.",
		"Safety", "low", 2, "").
		dword(HKCU, adv, "HideFileExt", 0).from(srcBoth)

	add("hidden-files", gShell, "Show hidden files", "File Explorer shows hidden files and folders.",
		"Preference", "low", 0, "").
		dword(HKCU, adv, "Hidden", 1).from(srcBoth)

	add("classic-menu", gShell, "Full right-click menu without Show more options",
		"Brings back the full Windows 10 style right-click menu in File Explorer.",
		"Convenience", "low", 0, "").
		text(HKCU, `Software\Classes\CLSID\{86ca1aa0-34aa-4e8b-a509-50c905bae2a2}\InprocServer32`, "", "").prune(2).
		text(HKCU, `Software\Classes\CLSID\{51668040-5e31-4023-bbe3-149163bd80f1}\InprocServer32`, "", "").prune(2).
		needsSignOut().from(srcBoth)

	add("explorer-thispc", gShell, "Open File Explorer to This PC", "File Explorer opens on your drives instead of Home.",
		"Preference", "low", 0, "").
		dword(HKCU, adv, "LaunchTo", 1).from(srcBoth)

	add("home-gallery", gShell, "Hide Home and Gallery in File Explorer", "Removes them from the left side of File Explorer.",
		"Preference", "low", 0, "").
		dword(HKCU, `Software\Classes\CLSID\{f874310e-b6b7-47dc-bc84-b9e6b38f5903}`, "System.IsPinnedToNameSpaceTree", 0).prune(1).
		dword(HKCU, `Software\Classes\CLSID\{e88865ea-0e1c-4e20-9aa6-edcd0212c87c}`, "System.IsPinnedToNameSpaceTree", 0).prune(1).
		needsSignOut().from(srcBoth)

	add("taskbar-left", gShell, "Taskbar icons on the left", "Moves the Start button and icons to the left like Windows 10.",
		"Preference", "low", 0, "").
		dword(HKCU, adv, "TaskbarAl", 0).from(srcBoth)

	add("taskview-hide", gShell, "Hide the Task View button", "Removes the Task View button. Win+Tab still works.",
		"Cleaner taskbar", "low", 0, "").
		dword(HKCU, adv, "ShowTaskViewButton", 0).from(srcBoth)

	add("search-icon", gShell, "Search as an icon on the taskbar", "Shrinks the taskbar search box to an icon.",
		"Cleaner taskbar", "low", 0, "").
		dword(HKCU, cv+`Search`, "SearchboxTaskbarMode", 1).from(srcBoth)

	add("last-active", gShell, "Taskbar click opens the last window", "Clicking a grouped app opens the window you used last.",
		"Convenience", "low", 0, "").
		dword(HKCU, adv, "LastActiveClick", 1).from(srcW11D)

	add("clock-seconds", gShell, "Show seconds on the clock", "The taskbar clock shows seconds.",
		"Preference", "low", 0, "Uses a tiny bit more power.").
		dword(HKCU, adv, "ShowSecondsInSystemClock", 1).from(srcOwn)

	add("aero-shake", gShell, "Turn off shake to minimize", "Shaking a window no longer minimizes all the others.",
		"Fewer accidents", "low", 0, "").
		dword(HKCU, adv, "DisallowShaking", 1).from(srcOwn)

	add("full-path", gShell, "Show the full folder path in File Explorer", "The title shows the whole path, like C:\\Users\\User\\Desktop.",
		"Convenience", "low", 0, "").
		dword(HKCU, cv+`Explorer\CabinetState`, "FullPath", 1).from(srcOwn)

	add("snap-assist-off", gShell, "Turn off Snap Assist suggestions", "Snapping a window no longer shows the other windows to fill the gap.",
		"Fewer pop-ups", "low", 0, "").
		dword(HKCU, adv, "SnapAssist", 0).from(srcW11D)

	add("settings-home-off", gShell, "Hide the Settings home page", "Settings opens on System instead of the Home page with its offers.",
		"Cleaner Settings", "low", 0, "").
		text(HKCU, cv+`Policies\Explorer`, "SettingsPageVisibility", "hide:home").from(srcBoth)

	add("numlock-on", gShell, "Num Lock on when you sign in", "The number pad works straight away.",
		"Convenience", "low", 0, "").
		text(HKCU, `Control Panel\Keyboard`, "InitialKeyboardIndicators", "2").needsSignOut().from(srcCTT)

	add("scrollbars", gShell, "Always show scrollbars", "Scrollbars stay visible instead of hiding until you hover.",
		"Preference", "low", 0, "").
		dword(HKCU, `Control Panel\Accessibility`, "DynamicScrollbars", 0).from(srcCTT)

	add("menu-delay", gShell, "Snappier menus", "Menus open after 100 ms instead of 400 ms.",
		"Responsiveness", "low", 0, "").
		text(HKCU, `Control Panel\Desktop`, "MenuShowDelay", "100").needsSignOut().from(srcCTT)

	// ---- Stability and updates
	add("long-paths", gStab, "Allow long file paths",
		"Removes the old 260 character path limit. Helps with deep modpack folders.",
		"Compatibility", "low", 2, "").
		dword(HKLM, `SYSTEM\CurrentControlSet\Control\FileSystem`, "LongPathsEnabled", 1).from(srcCTT)

	add("bsod-detail", gStab, "Show details on blue screens",
		"A crash screen shows the technical codes, which helps when testing RAM speed or a new driver.",
		"Troubleshooting", "low", 2, "").
		dword(HKLM, `SYSTEM\CurrentControlSet\Control\CrashControl`, "DisplayParameters", 1).
		dword(HKLM, `SYSTEM\CurrentControlSet\Control\CrashControl`, "DisableEmoticon", 1).from(srcCTT)

	add("update-asap-off", gStab, "Don't get feature previews early",
		"Turns off Get the latest updates as soon as they're available. Security updates are not affected.",
		"Fewer surprise changes", "low", 3,
		"Your PC still gets every new feature, just once it is ready for everyone.").
		dword(HKLM, `SOFTWARE\Microsoft\WindowsUpdate\UX\Settings`, "IsContinuousInnovationOptedIn", 0).from(srcW11D)

	add("no-auto-reboot", gStab, "No automatic restarts while you're signed in",
		"Windows waits for you to restart after an update instead of restarting by itself.",
		"Streaming", "low", 0, "").
		dword(HKLM, polWin+`WindowsUpdate\AU`, "NoAutoRebootWithLoggedOnUsers", 1).
		warn("Windows Update settings will say some settings are managed by your organization. Updates still install.").from(srcW11D)

	add("no-driver-updates", gStab, "Stop Windows Update replacing drivers",
		"Windows Update stops installing drivers, so it can't swap your NVIDIA driver.",
		"Stability", "medium", 0,
		"Windows Update installed an NVIDIA driver on this PC in October. With this on, update GPU drivers from the NVIDIA app.").
		dword(HKLM, polWin+`WindowsUpdate`, "ExcludeWUDriversInQualityUpdate", 1).
		warn("You keep drivers up to date yourself. Windows Update settings will say some settings are managed.").from(srcW11D)

	add("storage-sense-off", gStab, "Stop Storage Sense deleting files by itself",
		"Windows no longer empties the Recycle Bin or cleans Downloads on its own.",
		"Your files stay put", "low", 2,
		"You can still clean up whenever you want from Settings, Storage.").
		dword(HKCU, cv+`StorageSense\Parameters\StoragePolicy`, "01", 0).from(srcCTT)

	add("verbose-status", gStab, "Show what Windows is doing at startup and shutdown",
		"The startup and shutdown screens say which step is running, which helps when they get slow.",
		"Troubleshooting", "low", 0, "").
		dword(HKLM, cv+`Policies\System`, "VerboseStatus", 1).from(srcCTT)

	// ---- Security trade-offs
	locked := ""
	if f.HVCILocked {
		locked = " Your PC has these locked in firmware, so this may not take effect."
	}
	add("hvci-off", gSec, "Turn off Memory integrity (HVCI)",
		"Turns off hypervisor-protected code integrity.",
		"Gaming performance", "high", 0,
		"Memory integrity blocks malicious and vulnerable drivers. Turning it off can raise frame rates a few percent in some games."+locked).
		dword(HKLM, `SYSTEM\CurrentControlSet\Control\DeviceGuard\Scenarios\HypervisorEnforcedCodeIntegrity`, "Enabled", 0).
		needsRestart().
		warn("Lowers protection against kernel malware and bad drivers. Keep Defender on and only install drivers from known sources.").
		from(srcMS)

	add("vbs-off", gSec, "Turn off Virtualization-based security (VBS)",
		"Stops the Secure System hypervisor layer from starting.",
		"Memory, gaming performance", "high", 0,
		fmt.Sprintf("VBS isolates parts of Windows in a hypervisor. On this PC its Secure System part uses about %.0f MB.%s", f.SecureSystemMB, locked)).
		dword(HKLM, `SYSTEM\CurrentControlSet\Control\DeviceGuard`, "EnableVirtualizationBasedSecurity", 0).
		needsRestart().saves(f.SecureSystemMB, f.SecureSystemMB+150).
		warn("Lowers protection against advanced attacks. WSL 2, Windows Sandbox and Hyper-V still work if you turn them on.").
		from(srcMS)

	// ---- Appearance
	add("visuals", gLook, "Reduce window effects", "Turns off transparency and window animations.",
		"Visual only", "low", 0, "").
		dword(HKCU, cv+`Themes\Personalize`, "EnableTransparency", 0).
		text(HKCU, `Control Panel\Desktop\WindowMetrics`, "MinAnimate", "0").
		dword(HKCU, adv, "TaskbarAnimations", 0).from(srcCTT)

	add("dark-mode", gLook, "Dark mode for Windows and apps", "Switches Windows and apps to dark mode.",
		"Preference", "low", 0, "").
		dword(HKCU, cv+`Themes\Personalize`, "AppsUseLightTheme", 0).
		dword(HKCU, cv+`Themes\Personalize`, "SystemUsesLightTheme", 0).from(srcCTT)

	add("spotlight-desktop-off", gLook, "Turn off Spotlight on the desktop",
		"Removes the Learn about this picture icon and the daily desktop picture.",
		"Cleaner desktop", "low", 0, "Your own wallpaper and Lively are not affected.").
		dword(HKCU, `Software\Policies\Microsoft\Windows\CloudContent`, "DisableSpotlightCollectionOnDesktop", 1).from(srcW11D)

	add("lockscreen-off", gLook, "Skip the lock screen",
		"Goes straight to the sign-in screen when the PC starts or wakes.",
		"Faster sign-in", "low", 0, "").
		dword(HKLM, polWin+`Personalization`, "NoLockScreen", 1).from(srcCTT)

	add("logon-blur-off", gLook, "No blur on the sign-in screen",
		"Shows the sign-in background sharp instead of blurred.",
		"Preference", "low", 0, "").
		dword(HKLM, polWin+`System`, "DisableAcrylicBackgroundOnLogon", 1).from(srcCTT)

	// ---- Added in 1.2. Each one is a plain setting, recorded first so Undo can put it back.
	add("messaging-sync", gPriv, "Stop text message backup to the cloud",
		"Windows stops syncing text messages from a linked phone to Microsoft's servers.",
		"Privacy", "low", 3, "Phone Link still works on this PC.").
		dword(HKLM, polWin+`Messaging`, "AllowMessageSync", 0).from(srcMS)

	add("handwriting-reports", gPriv, "Stop sharing handwriting samples",
		"Pen and handwriting recognition data is no longer sent to Microsoft, and neither are its error reports.",
		"Privacy", "low", 3, "").
		dword(HKLM, polWin+`HandwritingErrorReports`, "PreventHandwritingErrorReports", 1).
		dword(HKLM, polWin+`TabletPC`, "PreventHandwritingDataSharing", 1).from(srcMS)

	add("third-party-suggest", gAds, "No suggestions from other companies",
		"Windows stops showing app and content suggestions from third parties in Start and Settings.",
		"Fewer ads", "low", 2, "").
		dword(HKCU, `Software\Policies\Microsoft\Windows\CloudContent`, "DisableThirdPartySuggestions", 1).from(srcMS)

	add("online-tips", gAds, "No online tips in Settings",
		"Settings stops downloading tips and help videos to show you.",
		"Cleaner Settings", "low", 2, "").
		dword(HKLM, cv+`Policies\Explorer`, "AllowOnlineTips", 0).from(srcMS)

	ec := add("edge-copilot", gAI, "Hide the Copilot sidebar in Edge",
		"Removes the Copilot button and sidebar from Microsoft Edge.",
		"Less clutter", "low", 0, "Only affects Microsoft Edge.").
		dword(HKLM, `SOFTWARE\Policies\Microsoft\Edge`, "HubsSidebarEnabled", 0).
		warn("Edge will say it is managed by your organization.").from(srcMS)
	if !f.EdgeInstalled {
		ec.detail("Microsoft Edge is not installed on this PC, so this does nothing here.")
	}

	add("maps-autoupdate", gBg, "Stop automatic map downloads",
		"Offline maps are no longer updated in the background.",
		"Background work, data", "low", 3, "Pairs with Stop Maps tasks.").
		dword(HKLM, `SYSTEM\Maps`, "AutoUpdateEnabled", 0).from(srcCTT)

	add("games-priority", gGame, "Give games first pick of CPU and GPU time",
		"Raises the priority Windows gives to programs it knows are games.",
		"Gaming", "low", 0,
		"The difference is small and depends on the game. It does not overclock anything.").
		dword(HKLM, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile\Tasks\Games`, "GPU Priority", 8).
		dword(HKLM, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile\Tasks\Games`, "Priority", 6).
		text(HKLM, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile\Tasks\Games`, "Scheduling Category", "High").
		text(HKLM, `SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile\Tasks\Games`, "SFIO Priority", "High").from(srcCTT)

	add("power-throttling", gGame, "Turn off power throttling",
		"Windows stops slowing down programs it thinks are in the background.",
		"Background apps stay fast", "medium", 0,
		"Meant for desktop PCs. On a laptop it uses more battery.").
		dword(HKLM, `SYSTEM\CurrentControlSet\Control\Power\PowerThrottling`, "PowerThrottlingOff", 1).
		needsRestart().from(srcCTT)

	add("llmnr-off", gNet, "Turn off LLMNR name broadcasts",
		"Your PC stops asking the whole local network for names it can't find in DNS.",
		"Security on public Wi-Fi", "low", 0,
		"This old fallback is a common way attackers on the same network trick PCs into sending sign-in data.").
		dword(HKLM, `SOFTWARE\Policies\Microsoft\Windows NT\DNSClient`, "EnableMulticast", 0).
		warn("If you open other PCs at home by name and that stops working, undo this.").from(srcMS)

	add("compact-view", gShell, "Compact view in File Explorer",
		"Puts less space between items, so more files fit on screen.",
		"Preference", "low", 0, "").
		dword(HKCU, adv, "UseCompactMode", 1).from(srcCTT)

	add("drive-letters-first", gShell, "Show drive letters first",
		"Drives show as (C:) Local Disk instead of Local Disk (C:).",
		"Preference", "low", 0, "").
		dword(HKCU, cv+`Explorer`, "ShowDriveLettersFirst", 4).from(srcOwn)

	add("explorer-office", gShell, "Hide Office.com files in File Explorer",
		"File Explorer Home stops listing recent files from your Microsoft account online.",
		"Cleaner Home, privacy", "low", 0, "").
		dword(HKCU, cv+`Explorer`, "ShowCloudFilesInQuickAccess", 0).from(srcW11D)

	add("never-combine", gShell, "Never combine taskbar buttons",
		"Every open window gets its own taskbar button with its name.",
		"Preference", "low", 0, "").
		dword(HKCU, adv, "TaskbarGlomLevel", 2).
		dword(HKCU, adv, "MMTaskbarGlomLevel", 2).from(srcW11D)

	add("desktop-thispc", gShell, "Show This PC on the desktop",
		"Adds the This PC icon to your desktop.",
		"Convenience", "low", 0, "").
		dword(HKCU, cv+`Explorer\HideDesktopIcons\NewStartPanel`, "{20D04FE0-3AEA-1069-A2D8-08002B30309D}", 0).
		needsSignOut().from(srcCTT)

	add("start-more-pins", gShell, "More pins in Start",
		"Start shows an extra row of pinned apps and fewer recommendations.",
		"Preference", "low", 0, "").
		dword(HKCU, adv, "Start_Layout", 1).from(srcW11D)

	add("alttab-windows", gShell, "Alt+Tab shows windows only",
		"Alt+Tab stops listing Edge tabs as separate windows.",
		"Cleaner Alt+Tab", "low", 0, "").
		dword(HKCU, adv, "MultiTaskingAltTabFilter", 3).from(srcW11D)

	add("snap-flyout-off", gShell, "No snap layouts on the maximize button",
		"Hovering the maximize button no longer pops up the layout picker. Win+Z still opens it.",
		"Fewer pop-ups", "low", 0, "").
		dword(HKCU, adv, "EnableSnapAssistFlyout", 0).from(srcW11D)

	add("separate-process", gStab, "Open folder windows in their own process",
		"If a folder window crashes, the taskbar and your other folders stay up.",
		"Stability", "low", 0, "Uses a little more memory while folders are open.").
		dword(HKCU, adv, "SeparateProcess", 1).needsSignOut().from(srcOwn)

	add("arso-off", gStab, "Don't sign in by itself after an update",
		"After an update restart, Windows waits at the sign-in screen instead of signing you in to finish setting up.",
		"Privacy, control", "low", 0, "").
		dword(HKLM, cv+`Policies\System`, "DisableAutomaticRestartSignOn", 1).from(srcMS)

	add("restart-notify", gStab, "Tell me before an update restart",
		"Windows shows a notice when it needs to restart for an update.",
		"No surprise restarts", "low", 2, "").
		dword(HKLM, `SOFTWARE\Microsoft\WindowsUpdate\UX\Settings`, "RestartNotificationsAllowed2", 1).from(srcCTT)

	add("wallpaper-quality", gLook, "Full quality wallpaper",
		"Windows stops compressing JPG wallpapers, so they stay sharp.",
		"Visual only", "low", 0, "Lively Wallpaper and other live wallpapers are not affected.").
		dword(HKCU, `Control Panel\Desktop`, "JPEGImportQuality", 100).needsSignOut().from(srcOwn)

	add("accent-titlebars", gLook, "Accent colour on title bars",
		"Window title bars and borders use your Windows accent colour.",
		"Preference", "low", 0, "").
		dword(HKCU, `Software\Microsoft\Windows\DWM`, "ColorPrevalence", 1).from(srcOwn)

	// ---- Fixes, offered on the Updates page when something hurts performance
	add("fix-mm-on", gFix, "Turn memory compression back on",
		"Runs Enable-MMAgent -MemoryCompression.",
		"Less disk paging", "low", 0, "").
		add(MMOp{Want: true}).needsRestart().hide().from(srcOwn)

	add("fix-sysmain-on", gFix, "Turn SysMain back on",
		"Sets SysMain to Automatic so apps on your hard drive open faster.",
		"Faster app launch on hard drives", "low", 0, "").
		svc("SysMain", 2, false).hide().from(srcOwn)

	// Read every scheduled task once, a few at a time, then check every tweak.
	var tp []string
	for _, t := range out {
		for _, o := range t.Ops {
			if to, ok := o.(TaskOp); ok {
				tp = append(tp, to.Path)
			}
		}
	}
	c.prefetchTasks(tp)
	for _, t := range out {
		t.evaluate(c)
	}
	return out
}
