#Requires -Version 5.1
<#
.SYNOPSIS
  LeGaJ verify gate. A change is complete only when this script exits 0.

.DESCRIPTION
  Order matters: Go bindings and the frontend are built first, so the
  //go:embed of frontend/dist and the generated TypeScript bindings exist
  before any Go or TypeScript check runs. CI runs this same script on
  windows-latest from a clean checkout.

.PARAMETER SkipAppBuild
  Skip the final `wails build` (for fast local loops only; CI never skips it).
#>
[CmdletBinding()]
param(
    [switch]$SkipAppBuild
)

# Native tools report failure through exit codes, which every step checks.
# 'Continue' stops PowerShell 5.1 from treating harmless stderr output from
# npm or go as a terminating error.
$ErrorActionPreference = 'Continue'
Set-StrictMode -Version Latest

$root = Split-Path -Parent $PSScriptRoot
$frontend = Join-Path $root 'frontend'
Set-Location $root

function Resolve-Tool {
    param([string]$Name, [string[]]$Fallbacks)
    $cmd = Get-Command $Name -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($cmd) { return $cmd.Source }
    foreach ($candidate in $Fallbacks) {
        if ($candidate -and (Test-Path $candidate)) { return $candidate }
    }
    Write-Host "verify: $Name not found. Install it or add it to PATH." -ForegroundColor Red
    exit 1
}

function Invoke-Step {
    param([string]$Name, [scriptblock]$Body)
    Write-Host "==> $Name" -ForegroundColor Cyan
    $sw = [Diagnostics.Stopwatch]::StartNew()
    $global:LASTEXITCODE = 0
    & $Body
    if ($LASTEXITCODE -ne 0) {
        Write-Host ("FAIL {0} (exit {1})" -f $Name, $LASTEXITCODE) -ForegroundColor Red
        exit 1
    }
    Write-Host ("ok   {0} ({1:N1}s)" -f $Name, $sw.Elapsed.TotalSeconds) -ForegroundColor Green
}

function Invoke-InFrontend {
    param([scriptblock]$Body)
    Push-Location $frontend
    try { & $Body } finally { Pop-Location }
}

# --- Toolchain -------------------------------------------------------------
$go = Resolve-Tool 'go' @('C:\Program Files\Go\bin\go.exe')
$npm = Resolve-Tool 'npm.cmd' @('C:\Program Files\nodejs\npm.cmd')
$gopath = (& $go env GOPATH).Trim()
$wails = Resolve-Tool 'wails' @((Join-Path $gopath 'bin\wails.exe'))
# Wails shells out to go and npm itself, so both must be on PATH.
$env:PATH = "$(Split-Path $go);$(Split-Path $npm);$env:PATH"
# -race needs cgo (and therefore gcc).
$env:CGO_ENABLED = '1'
$goroot = (& $go env GOROOT).Trim()
$gofmt = Join-Path $goroot 'bin\gofmt.exe'

# --- Generate + build inputs -----------------------------------------------
Invoke-Step 'wails bindings' { & $wails generate module }
Invoke-Step 'frontend install' { Invoke-InFrontend { & $npm ci --no-audit --no-fund } }
Invoke-Step 'frontend build' { Invoke-InFrontend { & $npm run build } }

# --- Go --------------------------------------------------------------------
Invoke-Step 'go mod tidy' { & $go mod tidy -diff }
Invoke-Step 'gofmt' {
    $dirs = & $go list -f '{{.Dir}}' ./...
    if ($LASTEXITCODE -ne 0) { return }
    $files = foreach ($d in $dirs) { Get-ChildItem -LiteralPath $d -Filter *.go -File | ForEach-Object FullName }
    $unformatted = & $gofmt -l @files
    if ($unformatted) {
        Write-Host 'Not gofmt-formatted:' -ForegroundColor Red
        $unformatted | ForEach-Object { Write-Host "  $_" }
        $global:LASTEXITCODE = 1
    }
}
Invoke-Step 'go vet' { & $go vet ./... }
# The live suite (R69) never runs here (it needs a real key), but it must
# always compile, or it rots between releases.
Invoke-Step 'go vet (live suite)' { & $go vet -tags live ./internal/live/... }
Invoke-Step 'gcc (for -race)' {
    if (-not (Get-Command gcc -ErrorAction SilentlyContinue)) {
        Write-Host 'gcc not on PATH: go test -race needs cgo. Install MinGW-w64.' -ForegroundColor Red
        $global:LASTEXITCODE = 1
    }
}
# Tests refuse to run without an isolated data folder (R36, internal/testenv).
$testHome = Join-Path ([IO.Path]::GetTempPath()) ('legaj-verify-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $testHome | Out-Null
$env:LEGAJ_HOME = $testHome
try {
    # 20 minutes per package, not go test's default 10: on a busy PC the
    # slowest packages under -race pass 10 minutes while being fine (D73).
    Invoke-Step 'go test -race' { & $go test -race -count=1 -timeout 20m ./... }
    # Timing bars are checked without the race detector, which slows code
    # several times over; the app users run is never built with it. The test
    # is in a `!race` file, so -race above leaves it out. -v and the PASS check
    # make sure it really ran here, since a -run that matches nothing still
    # prints ok (D73; TestR58_TimingCheckRunsWithoutRace guards this step).
    Invoke-Step 'go test (timing, no -race)' {
        $out = & $go test -count=1 -v -run '^TestR58_AThousandFilesListQuickly$' ./internal/files/ 2>&1
        $code = $LASTEXITCODE
        $out | ForEach-Object { Write-Host $_ }
        if ($code -eq 0 -and -not ($out | Select-String -SimpleMatch -Quiet '--- PASS: TestR58_AThousandFilesListQuickly')) {
            Write-Host 'The timing check did not run.' -ForegroundColor Red
            $code = 1
        }
        $global:LASTEXITCODE = $code
    }
} finally {
    Remove-Item Env:\LEGAJ_HOME
    Remove-Item -LiteralPath $testHome -Recurse -Force -ErrorAction SilentlyContinue
}

# --- Frontend --------------------------------------------------------------
Invoke-Step 'svelte-check' { Invoke-InFrontend { & $npm run check } }
Invoke-Step 'eslint' { Invoke-InFrontend { & $npm run lint } }
Invoke-Step 'vitest' { Invoke-InFrontend { & $npm run test } }
# Layout in a real browser (R70): the build from above, served on loopback,
# in Microsoft Edge (WebView2's engine) against a fake backend. The preview
# server gets a free loopback port for this run, so two verifies (two
# worktrees) can run at once (gate V3-1 F7).
$probe = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback, 0)
$probe.Start()
$env:LEGAJ_E2E_PORT = [string]$probe.LocalEndpoint.Port
$probe.Stop()
try {
    Invoke-Step 'layout suite (Edge)' { Invoke-InFrontend { & $npm run e2e } }
} finally {
    Remove-Item Env:\LEGAJ_E2E_PORT -ErrorAction SilentlyContinue
}

# --- App -------------------------------------------------------------------
if ($SkipAppBuild) {
    Write-Host 'skip wails build (-SkipAppBuild)' -ForegroundColor Yellow
} else {
    # Frontend and bindings were built above: -s skips the frontend build,
    # -skipbindings the regeneration, -m the mod tidy (checked above).
    Invoke-Step 'wails build' { & $wails build -s -m -skipbindings -trimpath }

    # The installer must compile (R38). Locally it's skipped with a notice
    # if Inno Setup isn't installed; in CI it's required.
    $iscc = Get-Command 'ISCC.exe' -ErrorAction SilentlyContinue | Select-Object -First 1 -ExpandProperty Source
    if (-not $iscc) {
        $iscc = @("${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe", "$env:ProgramFiles\Inno Setup 6\ISCC.exe",
            "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe") | Where-Object { $_ -and (Test-Path $_) } | Select-Object -First 1
    }
    if ($iscc) {
        $version = (Get-Content (Join-Path $root 'wails.json') -Raw | ConvertFrom-Json).info.productVersion
        $out = Join-Path ([IO.Path]::GetTempPath()) 'legaj-verify-installer'
        Invoke-Step 'installer (iscc)' {
            & $iscc /Q "/O$out" "/DMyAppVersion=$version-verify" (Join-Path $root 'packaging\legaj.iss')
            if ($LASTEXITCODE -eq 0) { Remove-Item -Recurse -Force $out -ErrorAction SilentlyContinue }
        }
    } elseif ($env:CI) {
        Write-Host 'verify: Inno Setup (ISCC.exe) is required in CI.' -ForegroundColor Red
        exit 1
    } else {
        Write-Host 'skip installer (iscc): Inno Setup 6 is not installed' -ForegroundColor Yellow
    }
}

Write-Host 'verify: all green' -ForegroundColor Green
exit 0
