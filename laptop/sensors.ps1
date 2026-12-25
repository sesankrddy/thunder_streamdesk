$ErrorActionPreference = 'SilentlyContinue'
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false
while ($true) {
  $o = @{}
  $g = Get-CimInstance Win32_PerfFormattedData_GPUPerformanceCounters_GPUEngine | Where-Object { $_.Name -like '*engtype_3D' } | Measure-Object UtilizationPercentage -Sum
  if ($g) { $o.gpu = [Math]::Min(100, [int]$g.Sum) }
  $h = Get-CimInstance Win32_PerfFormattedData_Counters_ThermalZoneInformation | Measure-Object HighPrecisionTemperature -Maximum
  if ($h -and $h.Maximum -gt 2830) { $o.heat = [int]($h.Maximum / 10 - 273.15) }
  $n = Get-CimInstance Win32_PerfFormattedData_Tcpip_NetworkInterface | Measure-Object BytesTotalPersec -Sum
  if ($n) { $o.net = [Math]::Round($n.Sum * 8 / 1000000, 1) }
  try { [Console]::Out.WriteLine(($o | ConvertTo-Json -Compress)); [Console]::Out.Flush() } catch { exit }
  Start-Sleep -Milliseconds 1500
}
