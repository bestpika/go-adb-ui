param([switch]$Release)
$ErrorActionPreference = 'Stop'
$flags = '-H windowsgui'
$root = Split-Path $PSScriptRoot -Parent
Push-Location $root
try {
    $arguments = @('run', './cmd/versiontool', '-root', $root, '-check')
    if (-not $Release) { $arguments += '-allow-missing' }
    $version = & go @arguments
    if ($LASTEXITCODE -ne 0) { throw 'VERSION 或升版紀錄驗證失敗；建置不會自動升版' }
    if ($version) { $flags += " -X github.com/bestpika/go-adb-ui/internal/buildinfo.Version=$version" }
    New-Item -ItemType Directory -Path (Join-Path $root 'dist') -Force | Out-Null
    go build -trimpath "-ldflags=$flags" -o (Join-Path $root 'dist\GoAdbUI.exe') ./cmd/go-adb-ui
    if ($LASTEXITCODE -ne 0) { throw '建置失敗' }
} finally { Pop-Location }
