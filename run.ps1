# Legend Optimizer, run without installing.
#
#   irm https://raw.githubusercontent.com/legendn121/legendoptimizer/main/run.ps1 | iex
#
# Downloads the newest Legend Optimizer.exe from this repository's GitHub
# releases, checks it against the SHA-256 that GitHub lists for that file, and
# opens it. Nothing is installed. The download is kept in your Temp folder, so
# the next run of the same version starts straight away.

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue' # Windows PowerShell downloads much faster without the progress bar

function Stop-Run([string]$why) {
    throw "LO-STOP:$why"
}

try {
    if ([Environment]::OSVersion.Version.Major -lt 10) { Stop-Run 'it needs Windows 10 or 11.' }
    if (-not [Environment]::Is64BitOperatingSystem) { Stop-Run 'it needs 64-bit Windows.' }
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    Write-Host ''
    Write-Host 'Legend Optimizer' -ForegroundColor White
    Write-Host 'Looking for the newest version...'

    $headers = @{ 'User-Agent' = 'LegendOptimizer-run'; 'Accept' = 'application/vnd.github+json' }
    try {
        $release = Invoke-RestMethod -Uri 'https://api.github.com/repos/legendn121/legendoptimizer/releases/latest' -Headers $headers -UseBasicParsing
    } catch {
        Stop-Run "GitHub did not answer ($($_.Exception.Message)). Check your internet and try again in a few minutes."
    }

    $asset = $release.assets | Where-Object { $_.name -eq 'Legend.Optimizer.exe' } | Select-Object -First 1
    if (-not $asset) { Stop-Run "the newest release ($($release.tag_name)) has no Legend Optimizer.exe." }
    if (-not ("$($asset.digest)" -match '^sha256:([0-9a-fA-F]{64})$')) { Stop-Run 'GitHub did not list a SHA-256 for the file, so it cannot be checked.' }
    $want = $Matches[1].ToLowerInvariant()
    if (-not ("$($asset.browser_download_url)" -match '^https://github\.com/legendn121/legendoptimizer/releases/download/')) { Stop-Run 'the download link does not point to this repository.' }

    $version = ($release.tag_name -replace '[^0-9A-Za-z.\-]', '')
    $dir = Join-Path $env:TEMP 'Legend Optimizer'
    $exe = Join-Path $dir "Legend Optimizer $version.exe"
    New-Item -ItemType Directory -Force -Path $dir | Out-Null

    $have = $null
    if (Test-Path -LiteralPath $exe) { $have = (Get-FileHash -LiteralPath $exe -Algorithm SHA256).Hash.ToLowerInvariant() }
    if ($have -ne $want) {
        Write-Host "Downloading $version ($([math]::Round($asset.size / 1MB, 1)) MB)..."
        $part = "$exe.part"
        try {
            Invoke-WebRequest -Uri $asset.browser_download_url -OutFile $part -Headers @{ 'User-Agent' = 'LegendOptimizer-run' } -UseBasicParsing
        } catch {
            Stop-Run "the download stopped ($($_.Exception.Message)). Try again."
        }
        $got = (Get-FileHash -LiteralPath $part -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($got -ne $want) {
            Remove-Item -LiteralPath $part -Force -ErrorAction SilentlyContinue
            Stop-Run 'the download does not match the SHA-256 GitHub lists, so it was thrown away. Nothing was run.'
        }
        Move-Item -LiteralPath $part -Destination $exe -Force
        Write-Host 'Checked: the file matches the one on GitHub.' -ForegroundColor Green
    } else {
        Write-Host "Using the copy of $version that was already checked."
    }

    Write-Host 'Opening Legend Optimizer. You can close this window.'
    Start-Process -FilePath $exe -WorkingDirectory $dir
    Write-Host ''
} catch {
    $why = "$($_.Exception.Message)" -replace '^LO-STOP:', ''
    Write-Host ''
    Write-Host "Legend Optimizer did not start: $why" -ForegroundColor Red
    Write-Host 'You can also download it yourself from https://github.com/legendn121/legendoptimizer/releases'
    Write-Host ''
}
