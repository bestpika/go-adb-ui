param([string]$Executable = (Join-Path $PSScriptRoot '..\dist\GoAdbUI.exe'), [switch]$Dark, [switch]$Small)
$ErrorActionPreference = 'Stop'
$directory = Join-Path $env:LOCALAPPDATA ('Temp\opencode\go-adb-ui-smoke-' + [guid]::NewGuid())
New-Item -ItemType Directory -Path $directory -Force | Out-Null
if ($Dark) { [IO.File]::WriteAllText((Join-Path $directory 'settings.json'), '{"Dark":true}', [Text.UTF8Encoding]::new($false)) }
$p = Start-Process -FilePath $Executable -ArgumentList @('-smoke','-smoke-seconds','15','-data-dir',('"' + $directory + '"')) -PassThru
try {
    Start-Sleep -Seconds 5
    $p.Refresh()
    if ($p.HasExited -or $p.MainWindowHandle -eq 0) { throw 'GUI window did not open' }
    Add-Type -AssemblyName System.Drawing
    Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public class GoAdbUICapture {
    [StructLayout(LayoutKind.Sequential)] public struct Rect { public int Left, Top, Right, Bottom; }
    [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out Rect r);
    [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr dc, uint flags);
    [DllImport("user32.dll")] public static extern bool MoveWindow(IntPtr h, int x, int y, int width, int height, bool repaint);
}
'@
    if ($Small) {
        if (![GoAdbUICapture]::MoveWindow($p.MainWindowHandle,80,80,850,600,$true)) { throw 'Cannot resize test window' }
        Start-Sleep -Seconds 1
    }
    $rect = New-Object GoAdbUICapture+Rect
    if (![GoAdbUICapture]::GetWindowRect($p.MainWindowHandle,[ref]$rect)) { throw 'Cannot read window bounds' }
    $bitmap = New-Object Drawing.Bitmap ($rect.Right-$rect.Left),($rect.Bottom-$rect.Top)
    $graphics = [Drawing.Graphics]::FromImage($bitmap)
    $dc = $graphics.GetHdc()
    try { $captured = [GoAdbUICapture]::PrintWindow($p.MainWindowHandle,$dc,2) }
    finally { $graphics.ReleaseHdc($dc) }
    try { if ($captured) { $bitmap.Save((Join-Path $directory 'window.png')) } }
    finally { $graphics.Dispose(); $bitmap.Dispose() }
    if (!$p.WaitForExit(30000)) { throw 'GUI did not close in time' }
    if ($p.ExitCode -ne 0) { throw "GUI exited with $($p.ExitCode)" }
    Write-Output "GUI smoke passed. Isolated artifacts: $directory"
} finally {
    if (!$p.HasExited) { $p.Kill(); $p.WaitForExit() }
    $p.Dispose()
}
