# Run on a fresh Windows runner with the local release fixture.
param([string]$Fixture)
$ErrorActionPreference = "Stop"
$env:LOCALAPPDATA = Join-Path $env:TEMP ([guid]::NewGuid().ToString())
$target = Join-Path $HOME ".local\bin\repos.exe"
$history = Join-Path $HOME ".local\bin\.repos-self-update"
$receipt = Join-Path $env:LOCALAPPDATA "repos\install-dir.txt"
$hash = (Get-FileHash -LiteralPath $Fixture -Algorithm SHA256).Hash
$selectorExpected = 'latest'
function Invoke-RestMethod([string]$Uri) {
    if ($Uri -ne "https://api.github.com/repos/MiguelRodo/repos/releases/$selectorExpected") {
        throw "Unexpected URL $Uri"
    }
    return @{tag_name="v2.11.0"; draft=$false; prerelease=$false; assets=@(
        @{name="repos_windows_amd64.exe"; state="uploaded"; digest="sha256:$hash"}
    )}
}
function Invoke-WebRequest([string]$Uri, [string]$OutFile) {
    if ($Uri -ne "https://github.com/MiguelRodo/repos/releases/download/v2.11.0/repos_windows_amd64.exe") {
        throw "Unexpected URL $Uri"
    }
    Copy-Item -LiteralPath $Fixture -Destination $OutFile
}
function Confirm-Rejection {
    $rejected = $false
    try { & .\install.ps1 } catch { $rejected = $true }
    if (-not $rejected -or (Test-Path -LiteralPath $target)) { throw "Expected a clean failure." }
}
Remove-Item Env:REPOS_DOWNLOAD_BASE_URL, Env:REPOS_VERSION -ErrorAction SilentlyContinue
$env:REPOS_VERSION = ''
if (Test-Path Env:REPOS_VERSION) { Confirm-Rejection }
Remove-Item Env:REPOS_VERSION -ErrorAction SilentlyContinue
& .\install.ps1
if (-not (Test-Path -LiteralPath $target)) { throw "Missing release binary." }
New-Item -ItemType Directory -Path $history | Out-Null
Copy-Item -LiteralPath $Fixture -Destination (Join-Path $history "2.11.0-$hash")
& .\install.ps1 -Uninstall
$env:REPOS_VERSION = '2.11.0'
$selectorExpected = 'tags/v2.11.0'
Confirm-Rejection
Move-Item -LiteralPath $history -Destination (Join-Path $env:LOCALAPPDATA "backup")
New-Item -ItemType Directory -Path $receipt | Out-Null
Confirm-Rejection
Remove-Item -LiteralPath $receipt
& .\install.ps1
& .\install.ps1 -Uninstall
$env:REPOS_VERSION = 'latest'
$selectorExpected = 'latest'
& .\install.ps1
if ((Get-FileHash -LiteralPath $target).Hash -ne $hash) { throw "Unexpected binary." }
& .\install.ps1 -Uninstall
