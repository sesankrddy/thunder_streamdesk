$ErrorActionPreference = 'SilentlyContinue'
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false
Add-Type -AssemblyName System.Runtime.WindowsRuntime
Add-Type -AssemblyName System.Drawing
$asTask = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`1' })[0]
function Await($op, $type) { $t = $asTask.MakeGenericMethod($type).Invoke($null, @($op)); if ($t.Wait(3000)) { $t.Result } }
$mgrT = [Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager, Windows.Media.Control, ContentType = WindowsRuntime]
$propT = [Windows.Media.Control.GlobalSystemMediaTransportControlsSessionMediaProperties, Windows.Media.Control, ContentType = WindowsRuntime]
$strT = [Windows.Storage.Streams.IRandomAccessStreamWithContentType, Windows.Storage.Streams, ContentType = WindowsRuntime]
$mgr = Await ($mgrT::RequestAsync()) $mgrT
function Cover($thumb) {
  try {
    $s = Await ($thumb.OpenReadAsync()) $strT
    $net = [System.IO.WindowsRuntimeStreamExtensions]::AsStreamForRead($s)
    $img = [System.Drawing.Image]::FromStream($net)
    $k = [Math]::Min(1, 480 / [Math]::Max($img.Width, $img.Height))
    $bmp = New-Object System.Drawing.Bitmap $img, ([int]($img.Width * $k)), ([int]($img.Height * $k))
    $ms = New-Object System.IO.MemoryStream
    $bmp.Save($ms, [System.Drawing.Imaging.ImageFormat]::Jpeg)
    $img.Dispose(); $bmp.Dispose(); $net.Dispose()
    'data:image/jpeg;base64,' + [Convert]::ToBase64String($ms.ToArray())
  } catch { '' }
}
$last = ''; $tries = 0
while ($true) {
  $o = @{ title = ''; artist = ''; playing = $false; pos = 0; dur = 0; art = '' }
  $s = $mgr.GetCurrentSession()
  if ($s) {
    $p = Await ($s.TryGetMediaPropertiesAsync()) $propT
    $t = $s.GetTimelineProperties()
    $o.title = [string]$p.Title; $o.artist = [string]$p.Artist
    $o.playing = ([string]$s.GetPlaybackInfo().PlaybackStatus) -eq 'Playing'
    $o.dur = [double]$t.EndTime.TotalSeconds; $o.pos = [double]$t.Position.TotalSeconds
    if ($o.playing -and $t.LastUpdatedTime.Year -gt 2000) { $o.pos += ([DateTimeOffset]::Now - $t.LastUpdatedTime).TotalSeconds }
    if ($o.dur -gt 0) { $o.pos = [Math]::Min($o.pos, $o.dur) }
    $k = $o.title + '|' + $o.artist
    if ($k -ne $last) { $last = $k; $tries = 3 }
    # covers often arrive a moment after the title
    if ($tries -gt 0 -and $p.Thumbnail) { $o.art = [string](Cover $p.Thumbnail); $tries-- }
  }
  try { [Console]::Out.WriteLine(($o | ConvertTo-Json -Compress)); [Console]::Out.Flush() } catch { exit }
  Start-Sleep -Milliseconds 900
}
