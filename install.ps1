#!/usr/bin/env pwsh
# install.ps1 - Install repos CLI binary into the user's .local/bin

param(
    [switch]$Uninstall
)

$ErrorActionPreference = "Stop"
$localAppData = if ($env:LOCALAPPDATA) {
    $env:LOCALAPPDATA
} elseif ($env:HOME) {
    Join-Path $env:HOME ".local/share"
} else {
    [System.IO.Path]::GetTempPath()
}
$stateDir = Join-Path $localAppData "repos"
$stateFile = Join-Path $stateDir "install-dir.txt"

function Get-ArchName {
    $arch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture
    switch ($arch.ToString()) {
        "X64" { return "amd64" }
        "Arm64" { return "arm64" }
        default { throw "Unsupported architecture: $arch" }
    }
}

if ($Uninstall) {
    $removed = $false
    $installDir = $null
    if (Test-Path -LiteralPath $stateFile -PathType Leaf) {
        $installDir = Get-Content -LiteralPath $stateFile -TotalCount 1
    }
    if ($installDir -and [System.IO.Path]::IsPathRooted($installDir)) {
        $candidate = Join-Path $installDir "repos.exe"
        if (Test-Path -LiteralPath $candidate -PathType Leaf) {
            try {
                Remove-Item -LiteralPath $candidate -Force
                Write-Host "Removed $candidate" -ForegroundColor Green
                $removed = $true
            } catch {
                Write-Warning "Could not remove ${candidate}: $($_.Exception.Message)"
            }
        }
    }

    if (-not $removed) {
        Write-Host "No repos.exe found at recorded install location." -ForegroundColor Yellow
    }
    if (Test-Path -LiteralPath $stateFile -PathType Leaf) {
        Remove-Item -LiteralPath $stateFile -Force -ErrorAction SilentlyContinue
    }
    exit 0
}

$releaseRepo = if ($env:REPOS_RELEASE_REPO) { $env:REPOS_RELEASE_REPO } else { "MiguelRodo/repos" }
$binaryName = if ($env:REPOS_BINARY_NAME) { $env:REPOS_BINARY_NAME } else { "repos" }
$osName = "windows"
$archName = Get-ArchName
if ($releaseRepo -notmatch '^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$' -or $binaryName -notmatch '^[A-Za-z0-9_-]+$') {
    throw "Invalid release repository or binary name."
}
$installDir = Join-Path $HOME ".local\bin"
$target = Join-Path $installDir "$binaryName.exe"
if ((Get-Command $binaryName -ErrorAction SilentlyContinue) -or (Test-Path -LiteralPath $target)) {
    throw "Existing $binaryName installation. Use $binaryName self-update or scoop update $binaryName."
}
$downloadBase = $env:REPOS_DOWNLOAD_BASE_URL
$assets = @(
    "${binaryName}_${osName}_${archName}.exe",
    "${binaryName}-${osName}-${archName}.exe"
)
function Invoke-DownloadAsset([string]$Url, [string]$OutFile) {
    if ($Url -match '^file:///(.+)$') {
        # Convert forward slashes to OS path separators and handle Windows drive
        # letters (e.g. file:///C:/path → C:\path).
        $localPath = $Matches[1] -replace '/', [System.IO.Path]::DirectorySeparatorChar
        Copy-Item -LiteralPath $localPath -Destination $OutFile -Force
        return
    }
    Invoke-WebRequest -Uri $Url -OutFile $OutFile
}

$tmpDir = Join-Path ([System.IO.Path]::GetTempPath()) "repos-$([guid]::NewGuid().ToString())"
New-Item -ItemType Directory -Path $tmpDir | Out-Null
$tmpFile = Join-Path $tmpDir "binary.exe"
try {
    $release = $null
    $downloadedAsset = $null
    $expectedSum = $null
    if (-not $downloadBase) {
        $selector = "latest"
        if ($env:REPOS_VERSION -and $env:REPOS_VERSION -ne "latest") {
            if ($env:REPOS_VERSION -notmatch '^[0-9]+\.[0-9]+\.[0-9]+$') { throw "Expected REPOS_VERSION=X.Y.Z." }
            $selector = "tags/v$env:REPOS_VERSION"
        }
        # Resolve the release once; bind the selected asset and hash to that tag.
        $release = Invoke-RestMethod -Uri "https://api.github.com/repos/$releaseRepo/releases/$selector"
        $tag = $release.tag_name
        if ($release.draft -or $release.prerelease -or ($selector -ne "latest" -and $selector -cne "tags/$tag")) {
            throw "Expected the requested stable release."
        }
        if ($tag -notmatch '^v[0-9]+\.[0-9]+\.[0-9]+$') { throw "Invalid release tag." }
        foreach ($asset in $assets) {
            $matching = @($release.assets | Where-Object { $_.name -ceq $asset })
            if ($matching.Count -eq 0) { continue }
            if ($matching.Count -ne 1 -or $matching[0].state -ne "uploaded" -or $matching[0].digest -notmatch '^sha256:([0-9a-fA-F]{64})$') {
                throw "Missing, duplicate or invalid SHA-256 release digest; refusing installation."
            }
            $expectedSum = $Matches[1]
            $downloadedAsset = $asset
            break
        }
        if (-not $downloadedAsset) { throw "Release binary not found." }
        $downloadBase = "https://github.com/$releaseRepo/releases/download/$tag"
        $tmpFile = Join-Path $tmpDir $downloadedAsset
        Invoke-DownloadAsset -Url "$downloadBase/$downloadedAsset" -OutFile $tmpFile
    } else {
        if ($env:REPOS_VERSION) { throw "Use REPOS_VERSION with GitHub Releases." }
        # An explicit mirror/fixture must supply exact-name checksums.txt.
        foreach ($asset in $assets) {
            try {
                Invoke-DownloadAsset -Url "$downloadBase/$asset" -OutFile $tmpFile
                $downloadedAsset = $asset
                break
            } catch {
                $statusCode = $null
                if ($_.Exception.Response -and $_.Exception.Response.StatusCode) {
                    $statusCode = [int]$_.Exception.Response.StatusCode
                }
                if ($statusCode -eq 404 -or $_.Exception.Message -match '404' -or
                    $_.Exception -is [System.Management.Automation.ItemNotFoundException]) { continue }
                throw
            }
        }
        if (-not $downloadedAsset) { throw "Release binary not found." }
        $manifest = Join-Path $tmpDir "checksums.txt"
        Invoke-DownloadAsset -Url "$downloadBase/checksums.txt" -OutFile $manifest
        $hashes = @(Get-Content -LiteralPath $manifest | ForEach-Object {
            $fields = $_.Trim() -split '\s+'
            if ($fields.Count -eq 2 -and $fields[1].TrimStart('*') -ceq $downloadedAsset) { $fields[0] }
        })
        if ($hashes.Count -ne 1) { throw "Expected exactly one checksum for $downloadedAsset." }
        $expectedSum = $hashes[0]
    }
    if ($expectedSum -notmatch '^[0-9a-fA-F]{64}$' -or
        (Get-FileHash -LiteralPath $tmpFile -Algorithm SHA256).Hash -ne $expectedSum) {
        throw "Checksum verification failed for $downloadedAsset; refusing installation."
    }
    if ($release -and $release.immutable) {
        if (Get-Command gh -ErrorAction SilentlyContinue) {
            gh release verify-asset $tag $tmpFile --repo "github.com/$releaseRepo"
            if ($LASTEXITCODE -ne 0) { throw "Release attestation verification failed." }
        } else {
            Write-Warning "GitHub CLI unavailable. Verified the release API digest only."
        }
    }
    Write-Host "Verified SHA-256 for $downloadedAsset."

    if ((Get-Item -LiteralPath $tmpFile).Length -eq 0) { throw "Empty release binary." }
    New-Item -ItemType Directory -Path $installDir -Force | Out-Null
    New-Item -ItemType Directory -Path $stateDir -Force | Out-Null
    [System.IO.File]::Move($tmpFile, $target)
    Set-Content -LiteralPath $stateFile -Value $installDir -Encoding utf8
    Write-Host "Installed $target. Add $installDir to PATH if needed."
} finally {
    Remove-Item -LiteralPath $tmpDir -Recurse -Force -ErrorAction SilentlyContinue
}
