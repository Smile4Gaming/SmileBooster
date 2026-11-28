# PC Optimizer - apply-selected.ps1 (used by Smile Booster)
# Applies ONLY the items the user ticked in Smile Booster (listed in -ItemsFile).
# Nothing is uninstalled or deleted: startup entries and tasks are turned off and services set
# to Manual. The ORIGINAL state of every item is saved in backup.json first (an item already in
# the backup keeps its first saved state), so undo.ps1 can put everything back.
param([Parameter(Mandatory = $true)][string]$ItemsFile)

$ErrorActionPreference = 'SilentlyContinue'
$here       = Split-Path -Parent $MyInvocation.MyCommand.Path
$backupPath = Join-Path $here 'backup.json'
$resultPath = Join-Path $here 'apply-result.json'

# never touched, whatever the list says
$protected = '(?i)discord|obs|goxlr|tc-helicon|elgato|streamdeck|msi|mystic|lightkeeper|nvidia|nvcontainer|amd|radeon|realtek|battleye|beservice|easyanticheat|vanguard|vgc|faceit|steam|battlestate|bsg|smile ?booster|pawnio|defender|securityhealth|wscsvc|audiosrv|audioendpoint'

# startup entries: launchers such as Steam may be turned off at startup (their services stay)
$protectedStartup = '(?i)discord|obs|goxlr|tc-helicon|elgato|streamdeck|msi|mystic|nvidia|realtek|amd|radeon|smile ?booster|securityhealth'

$items = @(Get-Content -LiteralPath $ItemsFile -Raw -Encoding UTF8 | ConvertFrom-Json)

$backup = [ordered]@{ Created = (Get-Date).ToString('s'); Services = @(); Tasks = @(); Store = @(); Startup = @() }
if (Test-Path -LiteralPath $backupPath) {
    $old = Get-Content -LiteralPath $backupPath -Raw -Encoding UTF8 | ConvertFrom-Json
    $backup.Created  = $old.Created
    $backup.Services = @($old.Services | Where-Object { $_ })
    $backup.Tasks    = @($old.Tasks    | Where-Object { $_ })
    $backup.Store    = @($old.Store    | Where-Object { $_ })
    $backup.Startup  = @($old.Startup  | Where-Object { $_ })
}
$result = New-Object System.Collections.ArrayList
function Add-Result($kind, $name, $ok, $note) {
    [void]$result.Add([pscustomobject][ordered]@{ Kind = $kind; Name = $name; OK = $ok; Note = $note })
}

$approvedBase = @{
    HKCU_Run = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run'
    HKLM_Run = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run'
    HKLM_Run32 = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run32'
    UserStartupFolder = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\StartupFolder'
    CommonStartupFolder = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\StartupFolder'
}
$sad = 'HKCU:\Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\SystemAppData'

foreach ($it in $items) {
    $label = [string]$it.Name
    $rx = $protected; if ([string]$it.Kind -eq 'startup') { $rx = $protectedStartup }
    if ("$($it.Name) $($it.TaskPath) $($it.TaskName) $($it.Package) $($it.Entry)" -match $rx) { Add-Result $it.Kind $label $false 'protected'; continue }
    switch ([string]$it.Kind) {
        'service' {
            $name = [string]$it.Name
            $svc = Get-CimInstance Win32_Service -Filter ("Name='" + ($name -replace "'", "''") + "'")
            if (-not $svc) { Add-Result 'Service' $name $false 'not found'; break }
            if (-not ($backup.Services | Where-Object { $_.Name -eq $name })) {
                $backup.Services += [pscustomobject][ordered]@{ Name = $name; StartMode = $svc.StartMode; DelayedAutoStart = [bool]$svc.DelayedAutoStart; State = $svc.State }
            }
            $err = $null
            try { Set-Service -Name $name -StartupType Manual -ErrorAction Stop } catch { $err = $_.Exception.Message }
            try { Stop-Service -Name $name -Force -ErrorAction Stop } catch { if (-not $err) { $err = $_.Exception.Message } }
            $now = Get-CimInstance Win32_Service -Filter ("Name='" + ($name -replace "'", "''") + "'")
            Add-Result 'Service' $name ($now.StartMode -eq 'Manual') ("now: $($now.StartMode)/$($now.State)" + $(if ($err) { " | $err" } else { '' }))
        }
        'task' {
            $t = Get-ScheduledTask -TaskPath $it.TaskPath -TaskName $it.TaskName
            $full = "$($it.TaskPath)$($it.TaskName)"
            if (-not $t) { Add-Result 'Task' $full $false 'not found'; break }
            if ($t.State -eq 'Disabled') { Add-Result 'Task' $full $true 'already disabled'; break }
            if (-not ($backup.Tasks | Where-Object { $_.TaskPath -eq $t.TaskPath -and $_.TaskName -eq $t.TaskName })) {
                $backup.Tasks += [pscustomobject][ordered]@{ TaskPath = $t.TaskPath; TaskName = $t.TaskName }
            }
            if ($t.State -eq 'Running') { Stop-ScheduledTask -TaskPath $t.TaskPath -TaskName $t.TaskName }
            $err = $null
            try { Disable-ScheduledTask -TaskPath $t.TaskPath -TaskName $t.TaskName -ErrorAction Stop | Out-Null } catch { $err = $_.Exception.Message }
            $now = Get-ScheduledTask -TaskPath $t.TaskPath -TaskName $t.TaskName
            Add-Result 'Task' $full ([string]$now.State -eq 'Disabled') ("now: $($now.State)" + $(if ($err) { " | $err" } else { '' }))
        }
        'store' {
            $key = "$sad\$($it.Package)\$($it.TaskId)"
            $cur = (Get-ItemProperty -LiteralPath $key -Name State).State
            if ($null -eq $cur) { Add-Result 'Startup' $it.TaskId $false 'not found'; break }
            if (-not ($backup.Store | Where-Object { $_.Package -eq $it.Package -and $_.TaskId -eq $it.TaskId })) {
                $backup.Store += [pscustomobject][ordered]@{ Package = $it.Package; TaskId = $it.TaskId; OldState = [int]$cur }
            }
            Set-ItemProperty -LiteralPath $key -Name State -Value 1 -Type DWord
            $now = (Get-ItemProperty -LiteralPath $key -Name State).State
            Add-Result 'Startup' $it.TaskId ($now -eq 1) "state: $cur -> $now"
        }
        'startup' {
            # the same switch as Task Manager's "Disable": a StartupApproved value starting with 03
            $base = $approvedBase[[string]$it.Source]
            if (-not $base) { Add-Result 'Startup' $it.Entry $false 'unknown place'; break }
            if (-not (Test-Path -LiteralPath $base)) { New-Item -Path $base -Force | Out-Null }
            $cur = (Get-ItemProperty -LiteralPath $base -Name $it.Entry -ErrorAction SilentlyContinue).($it.Entry)
            if (-not ($backup.Startup | Where-Object { $_.Source -eq $it.Source -and $_.Entry -eq $it.Entry })) {
                $old64 = $null; if ($cur) { $old64 = [Convert]::ToBase64String([byte[]]$cur) }
                $backup.Startup += [pscustomobject][ordered]@{ Source = [string]$it.Source; Entry = [string]$it.Entry; Approved = $old64 }
            }
            $val = [byte[]](@(3, 0, 0, 0) + [BitConverter]::GetBytes([DateTime]::Now.ToFileTime()))
            Set-ItemProperty -LiteralPath $base -Name $it.Entry -Value $val -Type Binary
            $now = (Get-ItemProperty -LiteralPath $base -Name $it.Entry).($it.Entry)
            Add-Result 'Startup' $it.Entry ($now -and $now[0] -eq 3) 'turned off at startup'
        }
        default { Add-Result $it.Kind $label $false 'unknown kind' }
    }
}

$backup | ConvertTo-Json -Depth 5 | Out-File -LiteralPath $backupPath -Encoding UTF8
[ordered]@{ Time = (Get-Date).ToString('s'); Results = @($result) } | ConvertTo-Json -Depth 5 | Out-File -LiteralPath $resultPath -Encoding UTF8
