# Makes the site update by itself within 10 minutes of any change on GitHub:
# puts the newer update.ps1 in place and adds the job "S4G-APP check".
# The nightly job stays as it is (it also makes the backup).
#Requires -RunAsAdministrator
$ErrorActionPreference = 'Stop'
$Here  = Split-Path -Parent $MyInvocation.MyCommand.Path
$Tools = 'C:\S4G-APP\tools'; $Log = 'C:\S4G-APP\logs\update.log'
$cur = "$Tools\update.ps1"; $bak = "$Tools\update-old.ps1"; $task = 'S4G-APP check'
if (-not (Test-Path 'C:\S4G-APP\site')) { throw 'the site is not on this PC (C:\S4G-APP). Nothing was changed.' }
if ((Test-Path $cur) -and (Get-FileHash $cur).Hash -ne (Get-FileHash "$Here\update.ps1").Hash) { Copy-Item $cur $bak -Force }
try {
    Copy-Item "$Here\update.ps1" $cur -Force
    Unblock-File $cur
    Remove-Item "$Tools\check-state.json" -Force -ErrorAction SilentlyContinue
    Write-Host '     asking GitHub now, a minute or two...'
    & powershell.exe -NoProfile -ExecutionPolicy Bypass -File $cur -Check | Out-Host
    if (-not (Test-Path "$Tools\check-state.json")) { throw 'the first check did not work' }
    $st = Get-Content "$Tools\check-state.json" -Raw | ConvertFrom-Json
    if (-not $st.seen -or $st.error) { throw "the first check did not work $($st.error)" }
    if (-not (Test-Path 'C:\S4G-APP\site\index.html')) { throw 'the site has no first page' }

    $a = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument "-NoProfile -NonInteractive -ExecutionPolicy Bypass -File `"$cur`" -Check"
    $t = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(2) -RepetitionInterval (New-TimeSpan -Minutes 10)
    $s = New-ScheduledTaskSettingsSet -StartWhenAvailable -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -MultipleInstances IgnoreNew -ExecutionTimeLimit (New-TimeSpan -Hours 1)
    $p = New-ScheduledTaskPrincipal -UserId 'SYSTEM' -LogonType ServiceAccount -RunLevel Highest
    Register-ScheduledTask -TaskName $task -Action $a -Trigger $t -Settings $s -Principal $p -Force | Out-Null
    Start-ScheduledTask -TaskName $task
    foreach ($i in 1..30) { Start-Sleep 2; $x = Get-ScheduledTask $task; if ($x.State -eq 'Ready') { break } }
    $r = (Get-ScheduledTaskInfo $task).LastTaskResult
    if ($r -ne 0) { throw "the job answered $r" }
    Write-Host '[ok] the site updates by itself within 10 minutes of any change'
    Write-Host '[ok] the backup stays at 3:30 AM'
} catch {
    $why = $_.Exception.Message
    Unregister-ScheduledTask -TaskName $task -Confirm:$false -ErrorAction SilentlyContinue
    if (Test-Path $bak) { Copy-Item $bak $cur -Force }
    Write-Host "[!!] $why. The old way is back (every night at 3:30 AM)."
    $failed = $true
}
Write-Host ''
Get-Content $Log -Tail 8 -Encoding UTF8 | ForEach-Object { Write-Host "     $_" }
if ($failed) { exit 1 }
