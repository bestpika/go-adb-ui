param(
    [Parameter(Mandatory = $true)][string]$Expected,
    [switch]$Confirmed
)
$ErrorActionPreference = 'Stop'
if (-not $Confirmed) { throw '尚未確認本次升版授權；不會寫入 VERSION' }
$root = Split-Path $PSScriptRoot -Parent
Push-Location $root
try {
    go run ./cmd/versiontool -root $root -bump -confirmed -expected $Expected
    if ($LASTEXITCODE -ne 0) { throw '升版失敗；請保留並核對 VERSION、升版紀錄與鎖，不可盲目重送' }
} finally { Pop-Location }
