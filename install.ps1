param(
    [string]$Version = "latest",
    [string]$InstallDir = "."
)

trap {
    $installerError = $_
    Write-Host ""
    Write-Host "UST installer failed." -ForegroundColor Red
    if ($null -ne $installerError.InvocationInfo) {
        Write-Host ("File: " + $installerError.InvocationInfo.ScriptName)
        Write-Host ("Line: " + $installerError.InvocationInfo.ScriptLineNumber)
        Write-Host ("Code: " + $installerError.InvocationInfo.Line)
    }
    Write-Host ("Error: " + $installerError.Exception.Message)
    Write-Host ("Category: " + $installerError.CategoryInfo)
    break
}

$ErrorActionPreference = "Stop"

if ($InstallDir -eq ".") {
    # Always install into a child folder named "ust" under the command's current directory.
    $InstallDir = Join-Path (Get-Location).ProviderPath "ust"
}
$InstallDir = [System.IO.Path]::GetFullPath($InstallDir)

# PowerShell 5.1-compatible architecture detection.
$machine = $env:PROCESSOR_ARCHITECTURE
if ($env:PROCESSOR_ARCHITEW6432) { $machine = $env:PROCESSOR_ARCHITEW6432 }
switch -Regex ($machine) {
    "^(AMD64|x86_64)$" { $arch = "x64"; break }
    "^ARM64$"          { $arch = "arm64"; break }
    default { throw "Unsupported Windows architecture: $machine" }
}

$repo = "mcqwyhud/unified-service-tool"
$headers = @{ "Accept" = "application/vnd.github+json"; "X-GitHub-Api-Version" = "2022-11-28" }
if ([string]::IsNullOrEmpty($Version) -or $Version -eq "latest") {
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

$tempName = [string]([guid]::NewGuid())
$temp = Join-Path $env:TEMP $tempName
New-Item -ItemType Directory -Path $temp -Force | Out-Null
try {
    $archive = Join-Path $temp $assetName
    Invoke-WebRequest -UseBasicParsing -Uri $package.browser_download_url -OutFile $archive

    if ([string]::IsNullOrWhiteSpace($package.digest) -or $package.digest -notmatch "^sha256:([0-9a-fA-F]{64})$") {
        throw "Release asset $assetName has no valid SHA-256 digest; refusing to install an unverifiable package."
    }
    $expected = $Matches[1]
    $actual = (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash
    if ($actual -ne $expected) { throw "UST package SHA-256 mismatch." }

    Expand-Archive -LiteralPath $archive -DestinationPath $temp -Force
    $binary = Join-Path $temp "ust.exe"
    $sourceConfig = Join-Path $temp "config"
    if (!(Test-Path -LiteralPath $binary -PathType Leaf)) { throw "Downloaded package is missing ust.exe." }
    if (!(Test-Path -LiteralPath $sourceConfig -PathType Container)) { throw "Downloaded package is missing config/." }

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

    $sourceConfigRoot = [System.IO.Path]::GetFullPath($sourceConfig).TrimEnd([char[]]@('\', '/')) + [System.IO.Path]::DirectorySeparatorChar
    Get-ChildItem -LiteralPath $sourceConfig -File -Recurse | ForEach-Object {
        $sourceFile = [System.IO.Path]::GetFullPath($_.FullName)
        if (!$sourceFile.StartsWith($sourceConfigRoot, [System.StringComparison]::OrdinalIgnoreCase)) {
            throw "Configuration file is outside the package config directory: $sourceFile"
        }
        $relativePath = $sourceFile.Substring($sourceConfigRoot.Length)
        if ([string]::IsNullOrWhiteSpace($relativePath)) {
            throw "Unable to calculate relative configuration path for: $sourceFile"
        }
        $destination = Join-Path $destinationConfig $relativePath
        $destinationDirectory = Split-Path -Parent $destination
        if ([string]::IsNullOrWhiteSpace($destinationDirectory)) {
            throw "Unable to determine destination directory for: $destination"
        }
        New-Item -ItemType Directory -Path $destinationDirectory -Force | Out-Null
        if (!(Test-Path -LiteralPath $destination)) { Copy-Item -LiteralPath $_.FullName -Destination $destination }
    }
    # Synchronize only provider directories shipped by this release. Provider directories
    # not present in the package are user-defined and remain untouched; credentials.yaml
    # and other runtime configuration are never replaced.
    $sourceProviders = Join-Path $sourceConfig "providers"
    if (Test-Path -LiteralPath $sourceProviders -PathType Container) {
        $destinationProviders = Join-Path $destinationConfig "providers"
        New-Item -ItemType Directory -Path $destinationProviders -Force | Out-Null
        Get-ChildItem -LiteralPath $sourceProviders -Directory | ForEach-Object {
            $providerName = $_.Name
            $providerSource = $_.FullName
            $providerTarget = Join-Path $destinationProviders $providerName
            $providerStage = Join-Path $destinationProviders (".$providerName.update." + [guid]::NewGuid().ToString("N"))
            $providerBackup = Join-Path $destinationProviders (".$providerName.backup." + [guid]::NewGuid().ToString("N"))
            New-Item -ItemType Directory -Path $providerStage -Force | Out-Null
            try {
                Copy-Item -Path (Join-Path $providerSource "*") -Destination $providerStage -Recurse -Force
                $hadProvider = Test-Path -LiteralPath $providerTarget
                if ($hadProvider) { Move-Item -LiteralPath $providerTarget -Destination $providerBackup }
                try {
                    Move-Item -LiteralPath $providerStage -Destination $providerTarget
                    if (Test-Path -LiteralPath $providerBackup) {
                        Remove-Item -LiteralPath $providerBackup -Recurse -Force
                    }
                } catch {
                    if (Test-Path -LiteralPath $providerTarget) {
                        Remove-Item -LiteralPath $providerTarget -Recurse -Force
                    }
                    if (Test-Path -LiteralPath $providerBackup) {
                        Move-Item -LiteralPath $providerBackup -Destination $providerTarget
                    }
                    throw
                }
            } finally {
                if (Test-Path -LiteralPath $providerStage) {
                    Remove-Item -LiteralPath $providerStage -Recurse -Force -ErrorAction SilentlyContinue
                }
            }
        }
    }

    $runtimeConfig = Join-Path $InstallDir "ust.yaml"
    if (!(Test-Path -LiteralPath $runtimeConfig -PathType Leaf)) {
        Push-Location $InstallDir
        try {
            & (Join-Path $InstallDir "ust.exe") init
            if ($LASTEXITCODE -ne 0) { throw "UST configuration initialization failed." }
        } finally { Pop-Location }
    }

    & (Join-Path $InstallDir "ust.exe") --config $runtimeConfig config update
    if ($LASTEXITCODE -ne 0) {
        Write-Warning "Official provider configuration could not be synchronized; the bundled configuration remains available."
    }

    Write-Host "Installed UST release $($release.tag_name) to $InstallDir"
    Write-Host "Configuration file: $runtimeConfig"
    Write-Host "SQLite database default: $(Join-Path $InstallDir 'data/state.db')"
    Write-Host "Run $(Join-Path $InstallDir 'ust.exe') <command>, or pass --config with an explicit path."
} finally {
    Remove-Item -LiteralPath $temp -Recurse -Force -ErrorAction SilentlyContinue
}
