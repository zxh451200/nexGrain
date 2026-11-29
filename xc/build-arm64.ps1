# xc/build-arm64.ps1 - Windows dev-machine build script (backend cross-compile to Linux/arm64).
# Usage:
#   Backend only :  powershell -ExecutionPolicy Bypass -File .\xc\build-arm64.ps1
#   With frontend:  powershell -ExecutionPolicy Bypass -File .\xc\build-arm64.ps1 -WithWeb
# Notes:
#   - Frontend `npm ci` is slow, so it is skipped by default; add -WithWeb to build it and
#     copy web/dist to xc/dist/web-dist.
#   - Consistent with docs-biz/12 section 2; no -tags embedweb (frontend shipped separately).
#   - ASCII-only source on purpose: UTF-8 without BOM so it parses on Windows PowerShell 5.1 and 7.
[CmdletBinding()]
param(
    [switch]$WithWeb
)

$ErrorActionPreference = "Stop"

$ScriptDir = $PSScriptRoot
$RepoRoot  = Split-Path -Parent $ScriptDir          # parent of xc/ = repo root
$DistDir   = Join-Path $ScriptDir "dist"            # xc/dist
New-Item -ItemType Directory -Force -Path $DistDir | Out-Null

Write-Host "==> [1/2] cross-compile backend (GOOS=linux GOARCH=arm64 CGO_ENABLED=0)"
$env:GOOS = "linux"
$env:GOARCH = "arm64"
$env:CGO_ENABLED = "0"
try {
    Push-Location $RepoRoot
    try {
        go build -trimpath -ldflags "-s -w" -o (Join-Path $DistDir "nexadmin-server") ./cmd/server
    } finally {
        Pop-Location
    }
} finally {
    # restore environment so later builds are not polluted
    Remove-Item Env:GOOS -ErrorAction SilentlyContinue
    Remove-Item Env:GOARCH -ErrorAction SilentlyContinue
    Remove-Item Env:CGO_ENABLED -ErrorAction SilentlyContinue
}

$bin = Join-Path $DistDir "nexadmin-server"
Write-Host ("==> backend artifact: {0} ({1} bytes)" -f $bin, (Get-Item $bin).Length)

if ($WithWeb) {
    Write-Host "==> [2/2] build frontend (web/dist)"
    Push-Location (Join-Path $RepoRoot "web")
    try {
        npm ci
        npm run build
    } finally {
        Pop-Location
    }
    $webOut = Join-Path $DistDir "web-dist"
    New-Item -ItemType Directory -Force -Path $webOut | Out-Null
    Copy-Item -Path (Join-Path $RepoRoot "web\dist\*") -Destination $webOut -Recurse -Force
    Write-Host ("==> frontend artifact: {0}" -f $webOut)
} else {
    Write-Host "==> [2/2] frontend build skipped (add -WithWeb to build it)"
}

Write-Host "==> done, output dir: $DistDir"