# Runs the live Gemini suite (R69) against the real API with your own key.
#
#   powershell -NoProfile -ExecutionPolicy Bypass -File scripts\live.ps1
#   powershell -NoProfile -ExecutionPolicy Bypass -File scripts\live.ps1 -Run 'Diagnose|ResumeRead' -Model gemini-3.1-flash-lite
#
# The letter evaluation (R96) runs only with LEGAJ_EVAL_HOME set to a copy of
# a data folder and LEGAJ_EVAL_OUT to an output folder (TestLetterEval's doc
# comment lists LEGAJ_EVAL_ARMS, _RUNS and _JOBS):
#   $env:LEGAJ_EVAL_HOME = 'C:\path\to\copy'; $env:LEGAJ_EVAL_OUT = 'C:\path\to\out'
#   powershell -NoProfile -ExecutionPolicy Bypass -File scripts\live.ps1 -Run TestLetterEval
#
# The key is asked for with hidden input, so it never lands in PowerShell's
# history file. It lives only in this process's environment for the run and
# is removed afterwards. The suite uses a scratch LEGAJ_HOME in %TEMP%, never
# LeGaJ's real data folder, and sends only synthetic data. It never runs in CI.
param(
    [string]$Run = '',
    [string]$Model = ''
)

$ErrorActionPreference = 'Stop'
$repo = Split-Path -Parent $PSScriptRoot
$go = 'C:\Program Files\Go\bin\go.exe'

$secure = Read-Host -AsSecureString 'Gemini API key (input hidden)'
$bstr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
try {
    $env:LEGAJ_LIVE_GEMINI_KEY = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($bstr)
} finally {
    [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($bstr)
}
if ($env:LEGAJ_LIVE_GEMINI_KEY) { $env:LEGAJ_LIVE_GEMINI_KEY = $env:LEGAJ_LIVE_GEMINI_KEY.Trim() }
if (-not $env:LEGAJ_LIVE_GEMINI_KEY) {
    Write-Host 'No key entered; nothing was sent.' -ForegroundColor Yellow
    exit 1
}
# Ctrl+V in this hidden prompt types the ^V character instead of pasting,
# and some terminals wrap a paste in control codes. Such a key fails before
# anything is sent, and the suite would report it as "couldn't reach Gemini"
# (2026-12-21's first run). Check its characters first, without showing them:
# only characters a key can't hold are named, by their code.
$bad = @($env:LEGAJ_LIVE_GEMINI_KEY.ToCharArray() | Where-Object { [int]$_ -lt 0x21 -or [int]$_ -gt 0x7E })
if ($bad.Count -gt 0) {
    Remove-Item Env:LEGAJ_LIVE_GEMINI_KEY -ErrorAction SilentlyContinue
    $codes = ($bad | ForEach-Object { 'U+{0:X4}' -f [int]$_ } | Select-Object -Unique) -join ', '
    Write-Host "That key holds $($bad.Count) character(s) an API key can't have ($codes). Nothing was sent." -ForegroundColor Yellow
    if ($bad -contains [char]0x16) {
        Write-Host 'Ctrl+V typed ^V instead of pasting. Paste with a right-click, then press Enter.' -ForegroundColor Yellow
    } elseif ($bad -contains [char]0x1B) {
        Write-Host 'The terminal wrapped the paste in control codes. Paste with a right-click, or run this from a plain Windows PowerShell window.' -ForegroundColor Yellow
    } else {
        Write-Host 'Copy the key again from Google AI Studio and paste it with a right-click.' -ForegroundColor Yellow
    }
    exit 1
}

# Run in an open session (.\scripts\live.ps1) instead of with -File, this
# script shares that session's environment: restore what it changes.
$savedHome = $env:LEGAJ_HOME
$savedModel = $env:LEGAJ_LIVE_GEMINI_MODEL

$scratch = Join-Path $env:TEMP ('legaj-live-' + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $scratch | Out-Null
$env:LEGAJ_HOME = $scratch
if ($Model) { $env:LEGAJ_LIVE_GEMINI_MODEL = $Model }

# An evaluation run drafts dozens of letters, past go test's 10-minute default.
$testArgs = @('test', '-tags', 'live', '-count=1', '-v', '-timeout', '3h')
if ($Run) { $testArgs += @('-run', $Run) }
$testArgs += './internal/live/...'

$code = 1
Push-Location $repo
try {
    & $go @testArgs
    $code = $LASTEXITCODE
} finally {
    Pop-Location
    Remove-Item Env:LEGAJ_LIVE_GEMINI_KEY -ErrorAction SilentlyContinue
    # Put back what the session had (gate V3-1 CR9).
    if ($null -eq $savedHome) { Remove-Item Env:LEGAJ_HOME -ErrorAction SilentlyContinue } else { $env:LEGAJ_HOME = $savedHome }
    if ($null -eq $savedModel) { Remove-Item Env:LEGAJ_LIVE_GEMINI_MODEL -ErrorAction SilentlyContinue } else { $env:LEGAJ_LIVE_GEMINI_MODEL = $savedModel }
    Remove-Item -Recurse -Force $scratch -ErrorAction SilentlyContinue
}
exit $code
