param(
    [string]$Version = "latest",
    [string]$InstallDir = $(if ([System.IO.Path]::GetFileName((Get-Location).Path) -ieq "ust") { (Get-Location).Path } else { Join-Path (Get-Location).Path "ust" })
)

$ErrorActionPreference = "Stop"

# Normalize optional version input without calling instance methods on a possibly-null value.
if ([string]::IsNullOrWhiteSpace($Version)) { $Version = "latest" }
$Version = $Version.Trim()

$InstallDir = [System.IO.Path]::GetFullPath($InstallDir)
$architecture = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
switch ($architecture) {
    "Arm64" { $arch = "arm64" }
    "X64"   { $arch = "x64" }
    default { throw "Unsupported Windows architecture: $architecture" }
}

$repo = "mcqwyhud/unified-service-tool"
$headers = @{
    "Accept" = "application/vnd.github+json"
    "X-GitHub-Api-Version" = "2022-11-28"
}

if ($Version -ieq "latest") {
    $releaseUri = "https://api.github.com/repos/$repo/releases/latest"
} else {
    if ($Version -match "^[vV]") { $tag = $Version } else { $tag = "v$Version" }
    $releaseUri = "https://api.github.com/repos/$repo/releases/tags/$tag"
}

$release = $null
for ($attempt = 1; $attempt -le 4; $attempt++) {
    try {
        $release = Invoke-RestMethod -UseBasicParsing -Headers $headers -Uri $releaseUri
        break
    } catch {
        if ($attempt -eq 4) {
            throw "Unable to query GitHub Release API after $attempt attempts: $($_.Exception.Message)"
        }
        Start-Sleep -Seconds ([Math]::Min(2 * $attempt, 6))
    }
}

if ($null -eq $release -or [string]::IsNullOrWhiteSpace([string]$release.tag_name)) {
    throw "GitHub Release API returned an invalid release response: $releaseUri"
}
if ($null -eq $release.assets) {
    throw "GitHub Release $($release.tag_name) did not return an assets list."
}

$asset = "ust-$($release.tag_name)-windows-$arch.zip"
$package = $release.assets | Where-Object { $_.name -eq $asset } | Select-Object -First 1
if ($null -eq $package -or $null -eq $package.id) {
    throw "Release $($release.tag_name) is missing asset $asset."
}

$temp = Join-Path ([System.IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString())
New-Item -ItemType Directory -Path $temp -Force | Out-Null

try {
    $archive = Join-Path $temp $asset
    $assetUri = "https://api.github.com/repos/$repo/releases/assets/$($package.id)"
    $downloadHeaders = @{
        "Accept" = "application/octet-stream"
        "X-GitHub-Api-Version" = "2022-11-28"
    }

    $downloaded = $false
    for ($attempt = 1; $attempt -le 4; $attempt++) {
        try {
            Invoke-WebRequest -UseBasicParsing -Headers $downloadHeaders -Uri $assetUri -OutFile $archive
            $downloaded = $true
            break
        } catch {
            if ($attempt -eq 4) {
                throw "Unable to download UST release asset after $attempt attempts: $($_.Exception.Message)"
            }
            Start-Sleep -Seconds ([Math]::Min(2 * $attempt, 6))
        }
    }
    if (-not $downloaded -or -not (Test-Path -LiteralPath $archive -PathType Leaf)) {
        throw "UST release asset download did not produce an archive."
    }

    if ($package.digest -and $package.digest -match "^sha256:([0-9a-fA-F]{64})$") {
        $expected = $Matches[1]
        if ((Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash -ne $expected) {
            throw "UST package SHA-256 mismatch."
        }
    }

    Expand-Archive -Path $archive -DestinationPath $temp -Force
    $binary = Join-Path $temp "ust.exe"
    $sourceConfig = Join-Path $temp "config"
    if (!(Test-Path -LiteralPath $binary -PathType Leaf) -or !(Test-Path -LiteralPath $sourceConfig -PathType Container)) {
        throw "Downloaded package is missing ust.exe or config/."
    }

    $DestinationBinary = [System.IO.Path]::GetFullPath((Join-Path $InstallDir "ust.exe"))
    try {
        $RunningProcesses = Get-CimInstance Win32_Process -ErrorAction Stop | Where-Object {
            $_.ExecutablePath -and [string]::Equals($_.ExecutablePath, $DestinationBinary, [System.StringComparison]::OrdinalIgnoreCase)
        }
    } catch {
        throw "Unable to check whether UST is running; installation was stopped to avoid overwriting an active executable."
    }

    foreach ($ProcessInfo in $RunningProcesses) {
        Write-Host "Stopping running UST process (PID $($ProcessInfo.ProcessId))..."
        Stop-Process -Id $ProcessInfo.ProcessId -Force -ErrorAction Stop
        try { Wait-Process -Id $ProcessInfo.ProcessId -Timeout 15 -ErrorAction SilentlyContinue } catch {}
        if (Get-Process -Id $ProcessInfo.ProcessId -ErrorAction SilentlyContinue) {
            throw "UST process PID $($ProcessInfo.ProcessId) did not stop; installation aborted."
        }
    }

    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    $destinationConfig = Join-Path $InstallDir "config"
    New-Item -ItemType Directory -Path $destinationConfig -Force | Out-Null
    Copy-Item -LiteralPath $binary -Destination (Join-Path $InstallDir "ust.exe") -Force

    Get-ChildItem -LiteralPath $sourceConfig -File -Recurse | ForEach-Object {
        $relativePath = $_.FullName.Substring($sourceConfig.Length).TrimStart([char[]]"\\/")
        $destination = Join-Path $destinationConfig $relativePath
        $destinationDirectory = Split-Path -Parent $destination
        New-Item -ItemType Directory -Path $destinationDirectory -Force | Out-Null
        if (!(Test-Path -LiteralPath $destination)) {
            Copy-Item -LiteralPath $_.FullName -Destination $destination
        }
    }

    $runtimeConfig = Join-Path $InstallDir "ust.yaml"
    if (!(Test-Path -LiteralPath $runtimeConfig -PathType Leaf)) {
        Push-Location $InstallDir
        try {
            & (Join-Path $InstallDir "ust.exe") init
            if ($LASTEXITCODE -ne 0) { throw "UST configuration initialization failed." }
        } finally {
            Pop-Location
        }
    }

    Write-Host "Installed ust to $InstallDir"
    Write-Host "Configuration file: $runtimeConfig"
    Write-Host "SQLite database default: $(Join-Path $InstallDir 'data/state.db')"
    Write-Host "Run $InstallDir\\ust.exe <command>, or pass --config with an explicit path."
}
finally {
    Remove-Item $temp -Recurse -Force -ErrorAction SilentlyContinue
}
