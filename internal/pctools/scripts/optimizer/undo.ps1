# PC Optimizer - UNDO: restore everything apply.ps1 changed, using backup.json

$ErrorActionPreference = 'SilentlyContinue'
$here       = Split-Path -Parent $MyInvocation.MyCommand.Path
$backupPath = Join-Path $here 'backup.json'
$resultPath = Join-Path $here 'undo-result.json'

Add-Type -AssemblyName System.Windows.Forms
$opts = [System.Windows.Forms.MessageBoxOptions]::RtlReading -bor [System.Windows.Forms.MessageBoxOptions]::RightAlign
function Show-Msg([string]$m) {
    if ($env:SB_HEADLESS) { return }   # Smile Booster shows the result itself
    [System.Windows.Forms.MessageBox]::Show($m, [string]'PC Optimizer', [System.Windows.Forms.MessageBoxButtons]::OK, [System.Windows.Forms.MessageBoxIcon]::Information, [System.Windows.Forms.MessageBoxDefaultButton]::Button1, $opts) | Out-Null
}

if (-not (Test-Path -LiteralPath $backupPath)) {
    Show-Msg "لا يوجد شيء للتراجع عنه — لم يتم تطبيق أي تغيير بعد."
    exit
}
$backup = Get-Content -LiteralPath $backupPath -Raw -Encoding UTF8 | ConvertFrom-Json
$result = New-Object System.Collections.ArrayList

# Services: restore original start type, start again if it was running
foreach ($s in @($backup.Services | Where-Object { $_ })) {
    $mode = switch ($s.StartMode) {
        'Auto'     { if ($s.DelayedAutoStart) { 'delayed-auto' } else { 'auto' } }
        'Manual'   { 'demand' }
        'Disabled' { 'disabled' }
        default    { 'auto' }
    }
    & sc.exe config "$($s.Name)" start= $mode | Out-Null
    if ($s.State -eq 'Running') { Start-Service -Name $s.Name }
    $now = Get-CimInstance Win32_Service -Filter "Name='$($s.Name)'"
    [void]$result.Add([pscustomobject]@{ Kind = 'Service'; Name = $s.Name; Now = "$($now.StartMode)/$($now.State)" })
}

# Scheduled tasks: enable again
foreach ($t in @($backup.Tasks | Where-Object { $_ })) {
    Enable-ScheduledTask -TaskPath $t.TaskPath -TaskName $t.TaskName | Out-Null
    $now = Get-ScheduledTask -TaskPath $t.TaskPath -TaskName $t.TaskName
    [void]$result.Add([pscustomobject]@{ Kind = 'Task'; Name = "$($t.TaskPath)$($t.TaskName)"; Now = [string]$now.State })
}

# Store app startup: restore previous state
$sad = 'HKCU:\Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\SystemAppData'
foreach ($st in @($backup.Store | Where-Object { $_ })) {
    $key = "$sad\$($st.Package)\$($st.TaskId)"
    Set-ItemProperty -LiteralPath $key -Name State -Value ([int]$st.OldState) -Type DWord
    [void]$result.Add([pscustomobject]@{ Kind = 'Startup'; Name = $st.TaskId; Now = (Get-ItemProperty -LiteralPath $key -Name State).State })
}

# Startup entries (Run keys / Startup folders): put back the old StartupApproved value
$approvedBase = @{
    HKCU_Run = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run'
    HKLM_Run = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run'
    HKLM_Run32 = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run32'
    UserStartupFolder = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\StartupFolder'
    CommonStartupFolder = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\StartupFolder'
}
foreach ($sp in @($backup.Startup | Where-Object { $_ })) {
    $base = $approvedBase[[string]$sp.Source]
    if (-not $base) { continue }
    if ($sp.Approved) { Set-ItemProperty -LiteralPath $base -Name $sp.Entry -Value ([Convert]::FromBase64String([string]$sp.Approved)) -Type Binary }
    else { Remove-ItemProperty -LiteralPath $base -Name $sp.Entry -ErrorAction SilentlyContinue }
    [void]$result.Add([pscustomobject]@{ Kind = 'Startup'; Name = $sp.Entry; Now = 'restored' })
}

@($result) | ConvertTo-Json -Depth 4 | Out-File -LiteralPath $resultPath -Encoding UTF8
Rename-Item -LiteralPath $backupPath -NewName ('backup-restored-' + (Get-Date -Format 'yyyyMMdd-HHmmss') + '.json')

Show-Msg "تم إرجاع كل شيء كما كان ✅`n`nيفضّل إعادة تشغيل الجهاز."
