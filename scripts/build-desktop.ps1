<#
.SYNOPSIS
  Builds the DropAnything desktop app (bin\DropAnything.exe).

.DESCRIPTION
  Builds the phone page and the desktop UI, then the Go app with them embedded.

  Default: a release build. No console window (-H windowsgui), no WebView
  developer tools or startup log (-tags production), paths trimmed.

  -Dev: a development build. Keeps the console window with logs and the
  right-click "Inspect" developer tools, for debugging.

.EXAMPLE
  .\scripts\build-desktop.ps1
  .\scripts\build-desktop.ps1 -Dev
  .\scripts\build-desktop.ps1 -Version 0.2.0
#>
param(
  [switch]$Dev,
  [string]$Version = "dev",
  [switch]$SkipFrontend
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
try {
  if (-not $SkipFrontend) {
    foreach ($dir in "mobile", "desktop") {
      Write-Host "Building $dir web UI..."
      Push-Location $dir
      try {
        if (-not (Test-Path node_modules)) { npm ci; if ($LASTEXITCODE) { throw "npm ci failed in $dir" } }
        npm run build; if ($LASTEXITCODE) { throw "npm run build failed in $dir" }
      } finally { Pop-Location }
    }
  }

  # Windows resources: the icon File Explorer shows for the exe and the
  # details in its Properties. Windows wants a numeric version.
  $fileVersion = if ($Version -match '^v?(\d+\.\d+\.\d+)') { $Matches[1] } else { "0.0.0" }
  Write-Host "Embedding icon and version info ($fileVersion)..."
  go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64,arm64 --out cmd/dropanything/rsrc `
    --icon cmd/dropanything/appicon.png --manifest none `
    --product-name DropAnything --file-description DropAnything --original-filename DropAnything.exe `
    --product-version $fileVersion --file-version $fileVersion
  if ($LASTEXITCODE) { throw "go-winres failed" }

  $ldflags = "-X main.version=$Version"
  $goArgs = @("build", "-trimpath", "-o", "bin/DropAnything.exe")
  if ($Dev) {
    Write-Host "Building development app (console window, developer tools)..."
  } else {
    Write-Host "Building release app..."
    $ldflags = "-H windowsgui $ldflags"
    $goArgs += @("-tags", "production")
  }
  $goArgs += @("-ldflags", $ldflags, "./cmd/dropanything")
  go @goArgs
  if ($LASTEXITCODE) { throw "go build failed" }
  Write-Host "Done: bin\DropAnything.exe"
} finally {
  Pop-Location
}
