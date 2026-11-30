# ND01 minimal performance sampler.
# Launches one scene, samples its process tree, and writes JSON to -Out.
param(
  [Parameter(Mandatory = $true)][string]$Exe,
  [string]$Arguments = "",
  [Parameter(Mandatory = $true)][string]$Out,
  [int]$TimeoutSec = 60,
  [int]$IntervalMs = 500
)

$ErrorActionPreference = 'Stop'
$started = Get-Date
$proc = Start-Process -FilePath $Exe -ArgumentList $Arguments -PassThru
$root = [int]$proc.Id
$deadline = $started.AddSeconds($TimeoutSec)
$samples = @()

while (-not $proc.HasExited -and (Get-Date) -lt $deadline) {
  $all = Get-CimInstance Win32_Process | Select-Object ProcessId, ParentProcessId
  $tree = [System.Collections.Generic.HashSet[int]]::new()
  [void]$tree.Add($root)
  $changed = $true
  while ($changed) {
    $changed = $false
    foreach ($p in $all) {
      if ($tree.Contains([int]$p.ParentProcessId) -and -not $tree.Contains([int]$p.ProcessId)) {
        [void]$tree.Add([int]$p.ProcessId)
        $changed = $true
      }
    }
  }
  $ids = @($tree)
  $perf = Get-CimInstance Win32_PerfFormattedData_PerfProc_Process |
    Where-Object { $ids -contains [int]$_.IDProcess }
  $ws = [int64]0
  $pb = [int64]0
  foreach ($p in $perf) {
    $ws += [int64]$p.WorkingSetPrivate
    $pb += [int64]$p.PrivateBytes
  }
  $handles = 0
  $threads = 0
  foreach ($p in (Get-Process -Id $ids -ErrorAction SilentlyContinue)) {
    $handles += $p.HandleCount
    $threads += $p.Threads.Count
  }
  $samples += [pscustomobject]@{
    tMs                   = [math]::Round(((Get-Date) - $started).TotalMilliseconds)
    workingSetPrivateBytes = $ws
    privateBytes           = $pb
    handles                = $handles
    threads                = $threads
    processes              = $ids.Count
  }
  Start-Sleep -Milliseconds $IntervalMs
}

$proc.WaitForExit(5000) | Out-Null
if (-not $proc.HasExited) {
  try { $proc.Kill() } catch { }
}

function Get-Median([object[]]$values) {
  if (-not $values -or $values.Count -eq 0) { return 0 }
  $sorted = @($values | Sort-Object)
  $mid = [int]($sorted.Count / 2)
  if ($sorted.Count % 2 -eq 0) { return ($sorted[$mid - 1] + $sorted[$mid]) / 2 }
  return $sorted[$mid]
}

$summary = [pscustomobject]@{
  sampleCount               = $samples.Count
  medianWorkingSetPrivate   = Get-Median @($samples | ForEach-Object { $_.workingSetPrivateBytes })
  peakWorkingSetPrivate     = ($samples | Measure-Object workingSetPrivateBytes -Maximum).Maximum
  medianPrivateBytes        = Get-Median @($samples | ForEach-Object { $_.privateBytes })
  peakPrivateBytes          = ($samples | Measure-Object privateBytes -Maximum).Maximum
  medianHandles             = Get-Median @($samples | ForEach-Object { $_.handles })
  peakHandles               = ($samples | Measure-Object handles -Maximum).Maximum
  medianThreads             = Get-Median @($samples | ForEach-Object { $_.threads })
  peakThreads               = ($samples | Measure-Object threads -Maximum).Maximum
}

$data = [pscustomobject]@{
  exe       = $Exe
  arguments = $Arguments
  rootPid   = $root
  exitCode  = $(if ($proc.HasExited) { $proc.ExitCode } else { $null })
  samples   = $samples
  summary   = $summary
}
$json = $data | ConvertTo-Json -Depth 6
[System.IO.File]::WriteAllText($Out, $json, (New-Object System.Text.UTF8Encoding($false)))
Write-Output $Out
