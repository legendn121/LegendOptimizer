package main

import "strings"

// PowerShell is a fallback for reading the system and the way a restore point
// is made. Each script is plain ASCII on one line with no double quotes, so it
// reaches PowerShell through the command line exactly as written.

func psLine(parts ...string) string { return strings.Join(parts, "; ") }

var psSnapshotScript = psLine(
	`$ErrorActionPreference='SilentlyContinue'`,
	`$ProgressPreference='SilentlyContinue'`,
	`[Console]::OutputEncoding=New-Object System.Text.UTF8Encoding($false)`,
	`$p=@(Get-CimInstance -ClassName Win32_PerfRawData_PerfProc_Process | ForEach-Object { @{id=[int]$_.IDProcess;pp=[int]$_.CreatingProcessID;n=[string]$_.Name;ws=[uint64]$_.WorkingSetPrivate;wt=[uint64]$_.WorkingSet} })`,
	`if ($p.Count -eq 0) { $p=@(Get-Process | ForEach-Object { @{id=[int]$_.Id;pp=0;n=[string]$_.ProcessName;ws=[uint64]0;wt=[uint64]$_.WorkingSet64} }) }`,
	`$s=@(Get-CimInstance -ClassName Win32_Service | ForEach-Object { @{n=[string]$_.Name;d=[string]$_.DisplayName;st=[string]$_.State;pid=[int]$_.ProcessId} })`,
	`$d=@(Get-CimInstance -Namespace root/Microsoft/Windows/Storage -ClassName MSFT_PhysicalDisk | ForEach-Object { @{n=[string]$_.FriendlyName;m=[int]$_.MediaType;b=[int]$_.BusType;s=[uint64]$_.Size} })`,
	`ConvertTo-Json -Compress -Depth 4 -InputObject @{p=$p;s=$s;d=$d}`,
)

// restoreScript makes a system restore point. The once-a-day limit Windows puts
// on restore points is lifted for this one call and put back afterwards.
func restoreScript(enableProtection bool) string {
	body := `Checkpoint-Computer -Description 'Legend Optimizer (before changes)' -RestorePointType 'MODIFY_SETTINGS'`
	if enableProtection {
		body = `Enable-ComputerRestore -Drive 'C:\'; ` + body
	}
	return psLine(
		`$ErrorActionPreference='Stop'`,
		`$k='HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\SystemRestore'`,
		`$n='SystemRestorePointCreationFrequency'`,
		`$old=$null`,
		`try { $old=(Get-ItemProperty -Path $k -Name $n -ErrorAction Stop).$n } catch {}`,
		`Set-ItemProperty -Path $k -Name $n -Value 0 -Type DWord`,
		`try { `+body+` } finally { if ($null -eq $old) { Remove-ItemProperty -Path $k -Name $n -ErrorAction SilentlyContinue } else { Set-ItemProperty -Path $k -Name $n -Value $old -Type DWord } }`,
	)
}

// psUpdateHistory lists the last 30 entries of Windows Update history.
var psUpdateHistory = psLine(
	`$ErrorActionPreference='Stop'`,
	`$ProgressPreference='SilentlyContinue'`,
	`[Console]::OutputEncoding=New-Object System.Text.UTF8Encoding($false)`,
	`$s=New-Object -ComObject Microsoft.Update.Session`,
	`$q=$s.CreateUpdateSearcher()`,
	`$n=$q.GetTotalHistoryCount()`,
	`if ($n -gt 30) { $n=30 }`,
	`if ($n -lt 1) { '[]'; exit }`,
	`@($q.QueryHistory(0,$n) | Where-Object { $_.Title } | ForEach-Object { @{t=[string]$_.Title;d=$_.Date.ToUniversalTime().ToString('o');r=[int]$_.ResultCode} }) | ConvertTo-Json -Compress`,
)
