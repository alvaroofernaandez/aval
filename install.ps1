<#
.SYNOPSIS
Installs aval on Windows from a published release, after checking its SHA256.

.DESCRIPTION
Download this file, read it, then run it. It never evaluates downloaded text as
code, needs no administrator rights and downloads only from a pinned release tag:

  1. resolves the tag (-Version, or the latest stable, shown before it continues);
  2. downloads the Windows zip for this CPU and SHA256SUMS from that same release;
  3. compares the zip's SHA256 with SHA256SUMS; on a mismatch it deletes the
     download and stops before extracting anything;
  4. extracts aval.exe into -Dir and checks that `aval version` prints the tag;
  5. adds -Dir to your user PATH only if you say yes (or pass -AddToPath).

Verify the script itself with: gh attestation verify install.ps1 --repo alvaroofernaandez/aval

.PARAMETER Version
Release tag, vX.Y.Z or vX.Y.Z-rc.N / -beta.N. Without it the latest stable is
resolved from the GitHub API, shown, and you are asked to confirm (or pass -Yes).

.PARAMETER Dir
Where aval.exe goes. Default: %LOCALAPPDATA%\aval\bin.

.PARAMETER Architecture
amd64 or arm64. Default: this machine's.

.PARAMETER AddToPath
Add -Dir to the user PATH without asking.

.PARAMETER Yes
Accept the resolved latest version without asking.

.PARAMETER BaseUrl
Where releases are downloaded from, as <BaseUrl>/<tag>/<file>. Test hook: it
must be https, or http on a loopback address.
#>
[CmdletBinding()]
param(
    [string]$Version,
    [string]$Dir = (Join-Path $env:LOCALAPPDATA 'aval\bin'),
    [ValidateSet('amd64', 'arm64')][string]$Architecture,
    [switch]$AddToPath,
    [switch]$Yes,
    [string]$BaseUrl = 'https://github.com/alvaroofernaandez/aval/releases/download'
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$TagPattern = '^v\d+\.\d+\.\d+(-(rc|beta)\.\d+)?$'
$Interactive = -not [Console]::IsInputRedirected

function Test-BaseUrl([string]$Url) {
    $Url -match '^https://' -or $Url -match '^http://(127\.0\.0\.1|localhost|\[::1\])(:\d+)?(/|$)'
}

function Get-LatestStable {
    $release = Invoke-RestMethod -UseBasicParsing -Uri 'https://api.github.com/repos/alvaroofernaandez/aval/releases/latest'
    $release.tag_name
}

function Get-Download([string]$Url, [string]$Path) {
    Invoke-WebRequest -UseBasicParsing -Uri $Url -OutFile $Path
}

function Add-UserPath([string]$Folder) {
    $user = [Environment]::GetEnvironmentVariable('Path', [System.EnvironmentVariableTarget]::User)
    $entries = @($user -split ';' | Where-Object { $_ })
    if ($entries | Where-Object { $_.TrimEnd('\') -ieq $Folder.TrimEnd('\') }) {
        Write-Host "$Folder is already on your user PATH."
        return
    }
    $wanted = $AddToPath.IsPresent
    if (-not $wanted -and $Interactive) {
        $wanted = (Read-Host "Add $Folder to your user PATH? [y/N]") -match '^(y|yes)$'
    }
    if (-not $wanted) {
        Write-Host "PATH was not changed. Add $Folder to it, or run again with -AddToPath."
        return
    }
    $new = (@($entries) + $Folder) -join ';'
    [Environment]::SetEnvironmentVariable('Path', $new, [System.EnvironmentVariableTarget]::User)
    Write-Host "Added $Folder to your user PATH. Open a new terminal to use it."
}

$work = $null
try {
    if (-not (Test-BaseUrl $BaseUrl)) { throw "-BaseUrl must be https (or http on a loopback address): $BaseUrl" }

    if (-not $Version) {
        if ($BaseUrl -notmatch '^https://github\.com/') { throw '-Version is required with a custom -BaseUrl.' }
        $Version = Get-LatestStable
        Write-Host "Latest stable release: $Version"
        if (-not $Yes) {
            if (-not $Interactive) { throw "Pass -Version $Version (or -Yes) to continue without a prompt." }
            if ((Read-Host "Install $Version? [y/N]") -notmatch '^(y|yes)$') { throw 'Cancelled.' }
        }
    }
    if ($Version -notmatch $TagPattern) { throw "-Version must be a release tag like v1.2.3 or v1.2.3-rc.1, got: $Version" }
    $Number = $Version.Substring(1)

    if ($Architecture) {
        $Arch = $Architecture
    } else {
        $cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
        $Arch = switch ($cpu) { 'AMD64' { 'amd64' } 'ARM64' { 'arm64' } default { throw "Unsupported CPU '$cpu': aval ships windows_amd64 and windows_arm64." } }
    }
    $asset = "aval_${Number}_windows_${Arch}.zip"

    $work = Join-Path ([IO.Path]::GetTempPath()) ("aval-install-" + [Guid]::NewGuid().ToString('N'))
    [void](New-Item -ItemType Directory -Path $work)
    $zip = Join-Path $work $asset
    $sums = Join-Path $work 'SHA256SUMS'

    Write-Host "Downloading $asset from $Version"
    Get-Download "$BaseUrl/$Version/$asset" $zip
    Get-Download "$BaseUrl/$Version/SHA256SUMS" $sums

    $expected = $null
    foreach ($line in Get-Content -LiteralPath $sums) {
        $parts = $line -split '\s+', 2
        if ($parts.Count -eq 2 -and $parts[1].TrimStart('*') -ceq $asset) { $expected = $parts[0]; break }
    }
    if (-not $expected) { throw "SHA256SUMS has no entry for $asset" }

    $clock = [Diagnostics.Stopwatch]::StartNew()
    $actual = (Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash
    $clock.Stop()
    if ($actual -ine $expected) {
        Remove-Item -LiteralPath $zip, $sums -Force
        throw "SHA256 mismatch for ${asset}: SHA256SUMS says $expected, the download is $actual. Nothing was extracted."
    }
    Write-Host "sha256 verified in $($clock.ElapsedMilliseconds) ms"

    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $stage = Join-Path $work 'extracted'
    [IO.Compression.ZipFile]::ExtractToDirectory($zip, $stage)
    $built = Join-Path $stage 'aval.exe'
    if (-not (Test-Path -LiteralPath $built)) { throw "$asset has no aval.exe" }
    [void](New-Item -ItemType Directory -Force -Path $Dir)
    $exe = Join-Path $Dir 'aval.exe'
    Copy-Item -LiteralPath $built -Destination $exe -Force

    $first = (& $exe version | Select-Object -First 1)
    if ("$first" -notlike "aval $Number *" -and "$first" -ne "aval $Number") {
        throw "aval version printed '$first', expected 'aval $Number'."
    }
    Write-Host $first
    Write-Host "Installed $Version to $exe"
    Add-UserPath $Dir
} catch {
    [Console]::Error.WriteLine("install.ps1: " + $_.Exception.Message)
    exit 1
} finally {
    if ($work -and (Test-Path -LiteralPath $work)) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue }
}
