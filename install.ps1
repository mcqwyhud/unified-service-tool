param(
    [string]$Version = "latest",
    [string]$InstallDir = "."
)

$ErrorActionPreference = "Stop"

# When invoked from the installation directory (the documented one-line command),
# install in the current directory. Otherwise default to a child directory named ust.
if ($InstallDir -eq ".") {
    $current = (Get-Location).ProviderPath
    if ((Split-Path -Leaf $current) -ieq "ust") {
        $InstallDir = $current
    } else {
        $InstallDir = Join-Path $current "ust"
    }
}
$InstallDir = [System.IO.Path]::GetFullPath($InstallDir)

# Avoid RuntimeInformation, which is not available on some Windows PowerShell/.NET combinations.
$machine = $env:PROCESSOR_ARCHITECTURE
if ($env:PROCESSOR_ARCHITEW6432) { $machine = $env:PROCESSOR_ARCHITEW6432 }
switch -Regex ($machine) {
    "^(AMD64|x86_64)$" { $arch = "x64"; break }
    "^(ARM64)$"        { $arch = "arm64"; break }
    default { throw "Unsupported Windows architecture: $machine" }
}

$repo = "mcqwyhud/unified-service-tool"
$headers = @{ "Accept" = "application/vnd.github+json"; "X-GitHub-Api-Version" = "2022-11-28" }
if ([string]::IsNullOrEmpty($Version) -or $Version -eq "latest") {
    $releaseUri = "https://api.github.com/repos/$repo/releases/latest"
} else {
    if ($Version.StartsWith("v")) { $tag = $Version } else { $tag = "v$Version" }
    $releaseUri = "https://api.github.com/repos/$repo/releases/tags/$tag"
}

$release = $null
for ($attempt = 1; $attempt -le 4; $attempt++) {
    try {
        $release = Invoke-RestMethod -UseBasicParsing -Headers $headers -Uri $releaseUri
        break
    } catch {
        if ($attempt -eq 4) { throw "Unable to query GitHub Release API: $($_.Exception.Message)" }
        Start-Sleep -Seconds ([Math]::Min(2 * $attempt, 6))
    }
}
if ($null -eq $release) { throw "GitHub Release API returned an empty response: $releaseUri" }
if ($null -eq $release.assets) { throw "Release metadata has no assets list." }

$assetName = "ust-$($release.tag_name)-windows-$arch.zip"
$package = $null
foreach ($item in $release.assets) {
    if ($item.name -eq $assetName) { $package = $item; break }
}
if ($null -eq $package -or [string]::IsNullOrEmpty($package.browser_download_url)) {
    throw "Release $($release.tag_name) is missing downloadable asset $assetName."
}

$temp = Join-Path $env:TEMP ([guid]::NewGuid().ToString())
New-Item -ItemType Directory -Path $temp -Force | Out-Null
try {
    $archive = Join-Path $temp $assetName
    Invoke-WebRequest -UseBasicParsing -Uri $package.browser_download_url -OutFile $archive

    if ($package.digest -and $package.digest -match "^sha256:([0-9a-fA-F]{64})$") {
        $expected = $Matches[1]
        $actual = (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash
        if ($actual -ne $expected) { throw "UST package SHA-256 mismatch." }
    }

    Expand-Archive -LiteralPath $archive -DestinationPath $temp -Force
    $binary = Join-Path $temp "ust.exe"
    $sourceConfig = Join-Path $temp "config"
    if (!(Test-Path -LiteralPath $binary -PathType Leaf)) { throw "Downloaded package is missing ust.exe." }
    if (!(Test-Path -LiteralPath $sourceConfig -PathType Container)) { throw "Downloaded package is missing config/." }

    # Stop only the UST process running from this exact installation path.
    $destinationBinary = Join-Path $InstallDir "ust.exe"
    $runningProcesses = @(Get-CimInstance Win32_Process -ErrorAction Stop | Where-Object { $_.ExecutablePath -eq $destinationBinary })
    foreach ($processInfo in $runningProcesses) {
        Write-Host "Stopping running UST process (PID $($processInfo.ProcessId))..."
        Stop-Process -Id $processInfo.ProcessId -Force -ErrorAction Stop
    }

    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    $destinationConfig = Join-Path $InstallDir "config"
    New-Item -ItemType Directory -Path $destinationConfig -Force | Out-Null
    Copy-Item -LiteralPath $binary -Destination (Join-Path $InstallDir "ust.exe") -Force

    Get-ChildItem -LiteralPath $sourceConfig -File -Recurse | ForEach-Object {
        $relativePath = $_.FullName.Substring($sourceConfig.Length).TrimStart([char]'\', [char]'/')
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

    Write-Host "Installed UST release $($release.tag_name) to $InstallDir"
    Write-Host "Configuration file: $runtimeConfig"
    Write-Host "SQLite database default: $(Join-Path $InstallDir 'data/state.db')"
    Write-Host "Run $(Join-Path $InstallDir 'ust.exe') <command>, or pass --config with an explicit path."
} finally {
    Remove-Item -LiteralPath $temp -Recurse -Force -ErrorAction SilentlyContinue
}
