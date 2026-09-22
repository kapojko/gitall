$ErrorActionPreference = "Stop"
foreach ($p in @(20, 24, 32)) {
  $times = @()
  for ($i = 0; $i -lt 3; $i++) {
    $sw = [Diagnostics.Stopwatch]::StartNew()
    & .\bin\gitall.exe --dir D:\Source --parallel $p | Out-Null
    $sw.Stop()
    $times += [int]$sw.ElapsedMilliseconds
  }
  $avg = ($times | Measure-Object -Average).Average
  "parallel={0,-3}  avg={1,6} ms   runs: {2}" -f $p, [math]::Round($avg), ($times -join ", ")
}
