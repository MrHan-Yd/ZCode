# ND01 manual matrix environment evidence.
# Writes a JSON snapshot to the system temp directory; nothing is committed.
param(
  [string]$OutDir = $env:TEMP
)

$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms

$screens = [System.Windows.Forms.Screen]::AllScreens | ForEach-Object {
  [pscustomobject]@{
    DeviceName  = $_.DeviceName
    Primary     = $_.Primary
    Bounds      = $_.Bounds.ToString()
    WorkingArea = $_.WorkingArea.ToString()
  }
}
$video = Get-CimInstance Win32_VideoController |
  Select-Object Name, DriverVersion, CurrentHorizontalResolution, CurrentVerticalResolution
$os = Get-CimInstance Win32_OperatingSystem |
  Select-Object Caption, Version, BuildNumber
$logPixels = (Get-ItemProperty 'HKCU:\Control Panel\Desktop' -Name LogPixels -ErrorAction SilentlyContinue).LogPixels

$data = [pscustomobject]@{
  CapturedAt = (Get-Date).ToString('o')
  OS         = $os
  LogPixels  = $logPixels
  Screens    = $screens
  Video      = $video
}

$path = Join-Path $OutDir 'nd01-manual-env.json'
$json = $data | ConvertTo-Json -Depth 5
[System.IO.File]::WriteAllText($path, $json, (New-Object System.Text.UTF8Encoding($false)))
Write-Output $path
