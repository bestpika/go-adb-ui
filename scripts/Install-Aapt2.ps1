param([string]$Destination = (Join-Path $PSScriptRoot '..\.tools\aapt2'))
$ErrorActionPreference = 'Stop'
$version = '9.4.1-15978811'
$base = "https://dl.google.com/dl/android/maven2/com/android/tools/build/aapt2/$version/aapt2-$version-windows.jar"
$target = Join-Path $Destination $version
if (Test-Path (Join-Path $target 'aapt2.exe')) { & (Join-Path $target 'aapt2.exe') version; exit $LASTEXITCODE }
$temp = Join-Path $env:LOCALAPPDATA ('Temp\opencode\aapt2-' + [guid]::NewGuid())
New-Item -ItemType Directory -Path $temp -Force | Out-Null
try {
    $jar = Join-Path $temp 'aapt2.jar'
    Invoke-WebRequest -Uri $base -OutFile $jar
    $checksum = (Invoke-WebRequest -Uri "$base.sha1").Content
    if ($checksum -is [byte[]]) { $checksum = [Text.Encoding]::UTF8.GetString($checksum) }
    $expected = ([string]$checksum).Trim()
    if ($expected -notmatch '^[0-9a-fA-F]{40}$' -or (Get-FileHash $jar -Algorithm SHA1).Hash -ne $expected) { throw '官方校驗值不符' }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zip = [IO.Compression.ZipFile]::OpenRead($jar)
    try {
        New-Item -ItemType Directory -Path $target -Force | Out-Null
        foreach ($entry in $zip.Entries) {
            if ($entry.FullName -match '^(aapt2\.exe|[^/\\]+\.dll|NOTICE|LICENSE)$') {
                if ($entry.Length -gt 100MB) { throw '封裝內容超出限制' }
                [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, (Join-Path $target $entry.Name), $false)
            }
        }
    } finally { $zip.Dispose() }
    if (!(Test-Path (Join-Path $target 'aapt2.exe'))) { throw '官方封裝未包含 aapt2.exe' }
    & (Join-Path $target 'aapt2.exe') version
    if ($LASTEXITCODE -ne 0) { throw 'AAPT2 無法啟動' }
} finally {
    # 僅清理由本次建立的專用隨機目錄。
    if (Test-Path $temp) { Remove-Item -LiteralPath $temp -Recurse -Force }
}
