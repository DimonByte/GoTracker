# Cross-compiles GoTracker for Windows, macOS and Linux into .\dist
# Usage:  .\build.ps1            (all platforms)
#         .\build.ps1 -Version 1.1.0
param([string]$Version = (Get-Content version.txt -Raw).Trim())
$ErrorActionPreference = "Stop"
$env:CGO_ENABLED = "0"   # pure-Go SQLite: no C compiler needed
New-Item -ItemType Directory -Force dist | Out-Null
$targets = @(
  @("windows","amd64",".exe"), @("windows","arm64",".exe"),
  @("linux","amd64",""), @("linux","arm64",""),
  @("darwin","amd64",""), @("darwin","arm64","")
)
foreach ($t in $targets) {
  $env:GOOS = $t[0]; $env:GOARCH = $t[1]
  $out = "dist/gotracker-$($t[0])-$($t[1])$($t[2])"
  Write-Host "building $out"
  # Windows: a GUI program, so double-clicking opens no console window
  $extra = if ($t[0] -eq "windows") { "-H windowsgui" } else { "" }
  go build -trimpath -ldflags "-s -w -X main.version=$Version $extra" -o $out .
}
Remove-Item Env:GOOS, Env:GOARCH
Copy-Item THIRD_PARTY_LICENSES.txt dist\THIRD_PARTY_LICENSES.txt -Force
Copy-Item LICENSE dist\LICENSE.txt -Force
Write-Host "done -> dist\"
