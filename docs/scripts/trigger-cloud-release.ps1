param(
    [switch]$Bump,
    [switch]$Tag,
    [switch]$DryRun,
    [switch]$Draft,
    [switch]$Prerelease,
    [switch]$ForceUpdate,
    [switch]$AllowDirty,
    [switch]$NoPush,
    [string]$Notes = "",
    [string]$Ref = "main"
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"
$utf8NoBom = New-Object System.Text.UTF8Encoding($false)
[Console]::OutputEncoding = $utf8NoBom
$OutputEncoding = $utf8NoBom

$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..\..")).Path
Push-Location $repoRoot

function Resolve-GitHubToken {
    param([string]$Root)
    foreach ($key in @("GITHUB_TOKEN", "GH_TOKEN", "MOTE_GITHUB_TOKEN")) {
        $val = [Environment]::GetEnvironmentVariable($key)
        if ($val -and $val.Trim() -ne "") {
            return $val.Trim()
        }
    }
    $localProps = Join-Path $Root "local.properties"
    if (Test-Path $localProps) {
        foreach ($line in (Get-Content -Path $localProps -Encoding UTF8)) {
            $trimmed = $line.Trim()
            if ($trimmed -eq "" -or $trimmed.StartsWith("#")) { continue }
            $idx = $trimmed.IndexOf("=")
            if ($idx -le 0) { continue }
            $k = $trimmed.Substring(0, $idx).Trim()
            $v = $trimmed.Substring($idx + 1).Trim()
            if ($k -in @("github.token", "GITHUB_TOKEN", "gh.token", "mote.github.token") -and $v -ne "") {
                return $v
            }
        }
    }
    $ghCmd = Get-Command gh -ErrorAction SilentlyContinue
    if ($ghCmd) {
        $ghTok = (& gh auth token --hostname github.com 2>$null)
        if ($LASTEXITCODE -eq 0 -and $ghTok) {
            return ($ghTok | Out-String).Trim()
        }
    }
    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = "git"
    $psi.Arguments = "credential fill"
    $psi.WorkingDirectory = $Root
    $psi.UseShellExecute = $false
    $psi.RedirectStandardInput = $true
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.EnvironmentVariables["GIT_TERMINAL_PROMPT"] = "0"
    $psi.EnvironmentVariables["GCM_INTERACTIVE"] = "Never"
    $proc = [System.Diagnostics.Process]::Start($psi)
    try {
        $inBytes = [System.Text.Encoding]::ASCII.GetBytes("protocol=https`nhost=github.com`n`n")
        $proc.StandardInput.BaseStream.Write($inBytes, 0, $inBytes.Length)
        $proc.StandardInput.BaseStream.Flush()
        $proc.StandardInput.Close()
        $credText = $proc.StandardOutput.ReadToEnd()
        $proc.WaitForExit()
        if ($proc.ExitCode -eq 0 -and $credText) {
            foreach ($line in ($credText -split "`r?`n")) {
                if ($line -like "password=*") {
                    $tok = $line.Substring("password=".Length).Trim()
                    if ($tok -ne "") { return $tok }
                }
            }
        }
    }
    finally {
        $proc.Dispose()
    }
    return ""
}

function Read-VersionFromProperties {
    param([string]$Root)
    $path = Join-Path $Root "version.properties"
    foreach ($line in (Get-Content -Path $path -Encoding UTF8)) {
        if ($line -match '^\s*version\s*=\s*(.+?)\s*$') {
            return $Matches[1].Trim()
        }
    }
    throw "version.properties missing version="
}

try {
    $branch = (& git rev-parse --abbrev-ref HEAD).Trim()
    if ($branch -ne $Ref) {
        Write-Warning "[cloud-release] Current branch is '$branch'; triggering release on '$branch'."
        $Ref = $branch
    }

    if (-not $AllowDirty) {
        $dirty = (& git status --porcelain)
        if ($dirty) {
            throw "Working tree has uncommitted changes. Commit/stash first or pass -AllowDirty."
        }
    }

    if ($Bump) {
        Write-Host "[cloud-release] Bumping release version..." -ForegroundColor Cyan
        $bumpArgs = @("-C", "backend", "run", "./cmd/mote-cli", "changelog", "bump")
        if ($Notes -and $Notes.Trim() -ne "") {
            $bumpArgs += @("--notes", $Notes.Trim())
        }
        & go @bumpArgs
        if ($LASTEXITCODE -ne 0) { throw "changelog bump failed" }

        $ver = Read-VersionFromProperties -Root $repoRoot
        Write-Host "[cloud-release] Committing bumped version v$ver ..." -ForegroundColor Cyan
        & git add version.properties mygo.config.ts web/package.json CHANGELOG.md docs/changelog
        & git commit -m "chore(release): bump version to v$ver"
        if ($LASTEXITCODE -ne 0) { throw "git commit failed" }
    }

    Write-Host "[cloud-release] Checking CHANGELOG consistency..." -ForegroundColor Cyan
    & go -C backend run ./cmd/mote-cli changelog check
    if ($LASTEXITCODE -ne 0) { throw "changelog check failed" }

    $version = Read-VersionFromProperties -Root $repoRoot
    $tagName = "v$version"
    Write-Host "[cloud-release] Target version: $tagName (branch: $Ref)" -ForegroundColor Green

    if (-not $NoPush) {
        Write-Host "[cloud-release] Pushing branch $Ref to origin..." -ForegroundColor Cyan
        & git push origin $Ref
        if ($LASTEXITCODE -ne 0) { throw "git push origin $Ref failed" }
    }

    if ($Tag -and -not $DryRun -and -not $Draft -and -not $Prerelease -and -not $ForceUpdate) {
        Write-Host "[cloud-release] Pushing tag $tagName to trigger 3-platform Release workflow..." -ForegroundColor Cyan
        & git tag -f $tagName
        if ($LASTEXITCODE -ne 0) { throw "git tag failed" }
        & git push -f origin "refs/tags/$tagName"
        if ($LASTEXITCODE -ne 0) { throw "git push tag failed" }
        Write-Host "[cloud-release] Pushed $tagName. Monitor: https://github.com/xdd666t/mote/actions/workflows/release.yml" -ForegroundColor Green
        exit 0
    }

    $token = Resolve-GitHubToken -Root $repoRoot
    if (-not $token) {
        throw "No GitHub token found (set GITHUB_TOKEN/GH_TOKEN, local.properties, or sign in via git credential)."
    }

    $payload = @{
        ref    = $Ref
        inputs = @{
            draft        = ($Draft.IsPresent).ToString().ToLowerInvariant()
            prerelease   = ($Prerelease.IsPresent).ToString().ToLowerInvariant()
            force_update = ($ForceUpdate.IsPresent).ToString().ToLowerInvariant()
            dry_run      = ($DryRun.IsPresent).ToString().ToLowerInvariant()
        }
    } | ConvertTo-Json -Depth 4

    $headers = @{
        Authorization          = "Bearer $token"
        Accept                 = "application/vnd.github+json"
        "X-GitHub-Api-Version" = "2022-11-28"
        "User-Agent"           = "mote-cloud-release"
    }

    Write-Host "[cloud-release] Dispatching GitHub Actions 3-platform Release workflow..." -ForegroundColor Cyan
    $null = Invoke-RestMethod `
        -Method Post `
        -Uri "https://api.github.com/repos/xdd666t/mote/actions/workflows/release.yml/dispatches" `
        -Headers $headers `
        -Body $payload `
        -ContentType "application/json"

    Write-Host "[cloud-release] Workflow dispatched!" -ForegroundColor Green
    Write-Host "  Actions: https://github.com/xdd666t/mote/actions/workflows/release.yml" -ForegroundColor Yellow
    Write-Host "  Release: https://github.com/xdd666t/mote/releases/tag/$tagName" -ForegroundColor Yellow
}
finally {
    Pop-Location
}
