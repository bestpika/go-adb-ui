param([switch]$Release)
$ErrorActionPreference = 'Stop'
$root = Split-Path $PSScriptRoot -Parent
$utf8 = [Text.UTF8Encoding]::new($false)
$temporary = Join-Path $env:LOCALAPPDATA ('Temp\opencode\go-adb-ui-package-' + [guid]::NewGuid())

function Write-Text($Path, $Text) {
    [IO.File]::WriteAllText($Path, (($Text -replace "`r?`n", "`r`n") + "`r`n"), $utf8)
}

function Copy-Licenses($Source, $Destination) {
    $found = @(Get-ChildItem -LiteralPath $Source -File -Recurse | Where-Object {
        $_.Name -match '^(LICENSE|LICENCE|COPYING|NOTICE|COPYRIGHT|PATENTS|OFL)([._-].*)?$'
    })
    if ($found.Count -eq 0) { throw "來源沒有可辨識的授權檔：$Source" }
    foreach ($file in $found) {
        $relative = [IO.Path]::GetRelativePath($Source, $file.FullName)
        $target = Join-Path $Destination $relative
        New-Item -ItemType Directory -Path (Split-Path $target -Parent) -Force | Out-Null
        Copy-Item -LiteralPath $file.FullName -Destination $target
    }
    return $found.Count
}

Push-Location $root
try {
    $status = & git status --porcelain
    if ($LASTEXITCODE -ne 0 -or $status) { throw '請先分開提交程式碼與文件；交付只接受乾淨工作樹' }
    $revision = & git rev-parse HEAD
    if ($LASTEXITCODE -ne 0) { throw '無法讀取原碼提交' }
    $short = $revision.Substring(0, 12)
    & go mod download all
    if ($LASTEXITCODE -ne 0) { throw '固定相依原碼下載失敗' }
    & git diff --quiet -- go.mod go.sum
    if ($LASTEXITCODE -ne 0) { throw '相依雜湊不完整；請先檢查並提交，再重新封裝' }
    & (Join-Path $PSScriptRoot 'Build.ps1') -Release:$Release
    $directory = Join-Path $temporary 'GoAdbUI'
    New-Item -ItemType Directory -Path (Join-Path $directory 'docs') -Force | Out-Null
    Copy-Item -LiteralPath (Join-Path $root 'dist\GoAdbUI.exe') -Destination $directory
    foreach ($name in @('README.md', 'SPEC.md', 'CHANGELOG.md')) {
        Copy-Item -LiteralPath (Join-Path $root $name) -Destination $directory
    }
    Copy-Item -LiteralPath (Join-Path $root 'docs') -Destination $directory -Recurse -Force
    $source = Join-Path $directory 'source.zip'
    & git archive --format=zip "--output=$source" HEAD
    if ($LASTEXITCODE -ne 0) { throw '原碼封裝失敗' }
    $modules = & go list -m -f '{{.Path}}|{{.Version}}|{{.Dir}}|{{if .Replace}}replace{{end}}' all
    if ($LASTEXITCODE -ne 0) { throw '相依清單取得失敗' }
    $index = @('# 隨附第三方授權索引', '', '由固定模組來源複製原文，包含跨平台及測試相依；清單不代表全部均連入執行檔。', '', '| 模組 | 版本 | 授權資料夾 | 檔案數 |', '| --- | --- | --- | --- |')
    $number = 0
    foreach ($line in $modules) {
        $parts = $line.Split('|')
        if ($parts.Count -ne 4 -or $parts[3]) { throw '拒絕本機或其他 replace 相依' }
        if ($parts[0] -eq 'github.com/bestpika/go-adb-ui') { continue }
        if (!$parts[1] -or !$parts[2]) { throw "相依版本或原碼缺失：$($parts[0])" }
        $number++
        $folder = 'module-{0:d3}' -f $number
        $count = Copy-Licenses $parts[2] (Join-Path $directory "third-party\$folder")
        $index += "| $($parts[0]) | $($parts[1]) | $folder | $count |"
    }
    $goRoot = & go env GOROOT
    if ($LASTEXITCODE -ne 0) { throw 'Go 工具鏈位置取得失敗' }
    $count = Copy-Licenses $goRoot (Join-Path $directory 'third-party\go')
    $goVersion = & go version
    $index += "| Go 工具鏈及隨附元件 | $goVersion | go | $count |"
    $fontDestination = Join-Path $directory 'third-party\iansui'
    New-Item -ItemType Directory -Path $fontDestination -Force | Out-Null
    Copy-Item -LiteralPath (Join-Path $root 'internal\ui\fonts\OFL.txt') -Destination $fontDestination
    $index += '| 芫荽字型 | v1.020 | iansui | 1 |'
    Write-Text (Join-Path $directory 'third-party\INDEX.md') ($index -join "`n")
    $metadata = & go version -m (Join-Path $directory 'GoAdbUI.exe')
    if ($LASTEXITCODE -ne 0) { throw '執行檔建置資訊讀取失敗' }
    Write-Text (Join-Path $directory 'BUILD-INFO.txt') ($metadata -join "`n")
    $manifest = [ordered]@{
        format = 1
        sourceCommit = $revision
        builtAtUTC = [DateTime]::UtcNow.ToString('o')
        release = [bool]$Release
        executableSHA256 = (Get-FileHash (Join-Path $directory 'GoAdbUI.exe') -Algorithm SHA256).Hash.ToLowerInvariant()
        sourceSHA256 = (Get-FileHash $source -Algorithm SHA256).Hash.ToLowerInvariant()
        toolsBundled = $false
        acceptance = '開發交付；完整限制見 docs/VALIDATION.md，未執行實機驗收'
    }
    Write-Text (Join-Path $directory 'MANIFEST.json') ($manifest | ConvertTo-Json)
    $hashes = @(Get-ChildItem -LiteralPath $directory -Recurse -File | Sort-Object FullName | ForEach-Object {
        (Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLowerInvariant() + '  ' + [IO.Path]::GetRelativePath($directory, $_.FullName).Replace('\', '/')
    })
    Write-Text (Join-Path $directory 'SHA256SUMS.txt') ($hashes -join "`n")
    $destination = Join-Path $root "dist\GoAdbUI-$short.zip"
    if (Test-Path -LiteralPath $destination) { throw '同提交交付包已存在；保留原件，不覆寫' }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    [IO.Compression.ZipFile]::CreateFromDirectory($temporary, $destination)
    Write-Output "交付包：$destination"
} finally {
    Pop-Location
    if (Test-Path -LiteralPath $temporary) { Remove-Item -LiteralPath $temporary -Recurse -Force }
}
