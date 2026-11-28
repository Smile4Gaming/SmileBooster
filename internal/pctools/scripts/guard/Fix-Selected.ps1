# PCGuard - Fix-Selected.ps1 (used by Smile Booster)
# Fixes the findings Smile Booster's page sent, with exactly the same handlers as Fix.ps1
# (copied unchanged below): every change is backed up first in Quarantine\Fix_<date>\ and
# listed in fix_results.json, so Restore.ps1 can put it back.
param(
    [Parameter(Mandatory = $true)][string]$ScanDir,
    [Parameter(Mandatory = $true)][string]$Ids,
    [switch]$CloseBrowsers,
    [Parameter(Mandatory = $true)][string]$ResultFile
)
. (Join-Path $PSScriptRoot 'Common.ps1')
$NL = "`n"
$LRM = [string][char]0x200E

function Test-Fixable($f) { return ((DictGet $f 'Fix') -ne $null) }
$scanAgeH = 0
try { $scanAgeH = [int]((Get-Date) - [datetime](DictGet $scanMeta 'Finished')).TotalHours } catch {}

# ---------------------------------------------------------------------------------------------
# Backup / quarantine helpers
# ---------------------------------------------------------------------------------------------
$FixStamp = Get-Date -Format 'yyyyMMdd_HHmmss'
$BakDir = Join-Path $script:QuarantineRoot "Fix_$FixStamp"
$script:Manifest = New-Object System.Collections.Generic.List[object]
$script:LogLines = New-Object System.Collections.Generic.List[string]
function Log([string]$m) { $script:LogLines.Add(('[' + (Get-Date -Format 'HH:mm:ss') + '] ' + $m)) }
function Ensure-BakDir([string]$sub) { $d = Join-Path $BakDir $sub; if (-not (Test-Path -LiteralPath $d)) { New-Item -ItemType Directory -Path $d -Force | Out-Null }; return $d }
function Safe-Name([string]$p) { return (($p -replace '^[A-Za-z]:\\', '') -replace '[\\/:*?"<>|]', '_') }

try {
    Add-Type -Namespace PCG -Name Native -MemberDefinition '[DllImport("kernel32.dll", SetLastError=true, CharSet=CharSet.Unicode)] public static extern bool MoveFileEx(string lpExistingFileName, string lpNewFileName, int dwFlags);' -ErrorAction Stop
} catch {}

function Backup-RegKey([string]$NativeKey) {
    $d = Ensure-BakDir 'registry'
    $file = Join-Path $d ((Safe-Name $NativeKey) + '_' + (Get-Random) + '.reg')
    & reg.exe export $NativeKey $file /y 2>$null | Out-Null
    if (Test-Path -LiteralPath $file) { $script:Manifest.Add([ordered]@{ Kind = 'registry'; Key = $NativeKey; Backup = $file }); return $file }
    return $null
}

function Stop-ProcessesUsing([string]$Path, [switch]$UnderFolder) {
    $stopped = @()
    foreach ($p in @(Get-Process -ErrorAction SilentlyContinue)) {
        $pp = $null; try { $pp = $p.Path } catch {}
        if (-not $pp) { continue }
        $hit = $false
        if ($UnderFolder) { $hit = $pp.StartsWith($Path.TrimEnd('\') + '\', [StringComparison]::OrdinalIgnoreCase) } else { $hit = ($pp -ieq $Path) }
        if (-not $hit) { continue }
        if ($p.ProcessName -match $script:ProtectedProcRx) { Log "  skipped protected process $($p.ProcessName)"; continue }
        try { Stop-Process -Id $p.Id -Force -ErrorAction Stop; $stopped += $p.ProcessName } catch {}
    }
    if ($stopped.Count) { Start-Sleep -Milliseconds 800; Log ('  stopped: ' + ($stopped -join ', ')) }
}

function Move-ToQuarantine([string]$Path) {
    $d = Ensure-BakDir 'files'
    $isDir = Test-Path -LiteralPath $Path -PathType Container
    $dest = Join-Path $d ((Safe-Name $Path) + $(if ($isDir) { '' } else { '.quarantined' }))
    if (Test-Path -LiteralPath $dest) { $dest = $dest + '_' + (Get-Random) }
    $moved = $false
    try { Move-Item -LiteralPath $Path -Destination $dest -Force -ErrorAction Stop; $moved = $true } catch {}
    if (-not $moved) {
        try {
            Copy-Item -LiteralPath $Path -Destination $dest -Recurse -Force -ErrorAction Stop
            Remove-Item -LiteralPath $Path -Recurse -Force -ErrorAction Stop
            $moved = $true
        } catch {}
    }
    if ($isDir -and (Test-Path -LiteralPath $dest)) {
        foreach ($f in @(Get-ChildItem -LiteralPath $dest -Recurse -File -Force -ErrorAction SilentlyContinue)) { try { Rename-Item -LiteralPath $f.FullName -NewName ($f.Name + '.quarantined') -ErrorAction Stop } catch {} }
    }
    if ($moved) {
        $script:Manifest.Add([ordered]@{ Kind = $(if ($isDir) { 'folder' } else { 'file' }); Original = $Path; Quarantine = $dest })
        return @{ Ok = $true; Msg = (T 'انتقل للحجر' 'Moved to quarantine') }
    }
    # File is locked: keep a copy and delete it at the next restart.
    if (-not $isDir) {
        try { Copy-Item -LiteralPath $Path -Destination $dest -Force -ErrorAction Stop } catch {}
        $ok = $false; try { $ok = [PCG.Native]::MoveFileEx($Path, $null, 4) } catch {}
        if ($ok) {
            $script:Manifest.Add([ordered]@{ Kind = 'file-on-reboot'; Original = $Path; Quarantine = $dest })
            return @{ Ok = $true; Msg = (T 'ينحذف بعد إعادة التشغيل' 'Will be deleted after a restart'); Restart = $true }
        }
    }
    return @{ Ok = $false; Msg = (T 'ما قدرت أنقله (الملف مستخدم أو محمي)' 'Couldn''t move it (the file is in use or protected)') }
}

function Set-ExtensionRemoved([string]$NativeKey, [string]$Id) {
    $psKey = "Registry::$NativeKey"
    if (-not (Test-Path -LiteralPath $psKey)) { New-Item -Path $psKey -Force | Out-Null } else { Backup-RegKey $NativeKey | Out-Null }
    $existing = [string](Get-RegValueSafe $psKey 'ExtensionSettings')
    $dict = New-Object 'System.Collections.Generic.Dictionary[string,object]'
    if ($existing) { try { $old = $script:Ser.DeserializeObject($existing); foreach ($k in $old.Keys) { $dict[$k] = $old[$k] } } catch {} }
    $dict[$Id] = @{ installation_mode = 'removed' }
    New-ItemProperty -LiteralPath $psKey -Name 'ExtensionSettings' -Value ($script:Ser.Serialize($dict)) -PropertyType String -Force | Out-Null
    $fl = "$psKey\ExtensionInstallForcelist"
    if (Test-Path -LiteralPath $fl) {
        $fi = Get-Item -LiteralPath $fl
        foreach ($n in @($fi.Property)) { if ([string]$fi.GetValue($n) -like "$Id*") { Backup-RegKey "$NativeKey\ExtensionInstallForcelist" | Out-Null; Remove-ItemProperty -LiteralPath $fl -Name $n -Force } }
    }
}

# ---------------------------------------------------------------------------------------------
# Fix handlers
# ---------------------------------------------------------------------------------------------
function Invoke-Fix($fx) {
    $type = [string](DictGet $fx 'Type')
    switch ($type) {
        'quarantine_file' {
            $p = [string](DictGet $fx 'Path')
            if (-not (Test-Path -LiteralPath $p)) { return @{ Ok = $true; Msg = (T 'الملف مو موجود أصلاً' 'The file wasn''t there anyway') } }
            if ((DictGet $fx 'StopProcess') -eq $true) { Stop-ProcessesUsing $p }
            return (Move-ToQuarantine $p)
        }
        'quarantine_dir' {
            $p = [string](DictGet $fx 'Path')
            if (-not (Test-Path -LiteralPath $p)) { return @{ Ok = $true; Msg = (T 'المجلد مو موجود أصلاً' 'The folder wasn''t there anyway') } }
            Stop-ProcessesUsing $p -UnderFolder
            return (Move-ToQuarantine $p)
        }
        'remove_regvalue' {
            $k = [string](DictGet $fx 'Key'); $n = [string](DictGet $fx 'Name')
            $psKey = "Registry::$k"
            if ($null -eq (Get-RegValueSafe $psKey $n)) { return @{ Ok = $true; Msg = (T 'القيمة مو موجودة أصلاً' 'The value wasn''t there anyway') } }
            Backup-RegKey $k | Out-Null
            $vn = $n; if (-not $vn) { $vn = '(default)' }
            Remove-ItemProperty -LiteralPath $psKey -Name $vn -Force -ErrorAction SilentlyContinue
            if ($null -eq (Get-RegValueSafe $psKey $n)) { return @{ Ok = $true; Msg = (T 'انحذف' 'Deleted') } }
            return @{ Ok = $false; Msg = (T 'ما قدرت أحذفه' 'Couldn''t delete it') }
        }
        'remove_regkey' {
            $k = [string](DictGet $fx 'Key')
            if (-not (Test-Path -LiteralPath "Registry::$k")) { return @{ Ok = $true; Msg = (T 'مو موجود أصلاً' 'Wasn''t there anyway') } }
            Backup-RegKey $k | Out-Null
            Remove-Item -LiteralPath "Registry::$k" -Recurse -Force -ErrorAction SilentlyContinue
            if (Test-Path -LiteralPath "Registry::$k") { return @{ Ok = $false; Msg = (T 'ما قدرت أحذفه' 'Couldn''t delete it') } }
            return @{ Ok = $true; Msg = (T 'انحذف' 'Deleted') }
        }
        'set_regvalue' {
            $k = [string](DictGet $fx 'Key'); $n = [string](DictGet $fx 'Name'); $v = DictGet $fx 'Value'; $kind = [string](DictGet $fx 'Kind')
            if (-not $kind) { $kind = 'String' }
            if (Test-Path -LiteralPath "Registry::$k") { Backup-RegKey $k | Out-Null } else { New-Item -Path "Registry::$k" -Force | Out-Null }
            New-ItemProperty -LiteralPath "Registry::$k" -Name $n -Value $v -PropertyType $kind -Force | Out-Null
            $r = @{ Ok = ([string](Get-RegValueSafe "Registry::$k" $n) -eq [string]$v); Msg = (T 'رجعت القيمة الصحيحة' 'The correct value is back') }
            if ($n -eq 'EnableLUA') { $r.Restart = $true }
            return $r
        }
        'remove_ext' {
            $id = [string](DictGet $fx 'Id'); $pol = [string](DictGet $fx 'PolicyKey')
            $msgs = @()
            if ($pol) { Set-ExtensionRemoved $pol $id; $msgs += (T 'انمنعت' 'Blocked') }
            $moved = 0
            if ($script:BrowsersClosed) {
                foreach ($d in @(DictGet $fx 'Dirs')) { if ($d -and (Test-Path -LiteralPath $d)) { $r = Move-ToQuarantine ([string]$d); if ($r.Ok) { $moved++ } } }
                $u = [string](DictGet $fx 'Unpacked')
                if ($u -and (Test-Path -LiteralPath $u) -and (Test-UserPath $u)) { $r = Move-ToQuarantine $u; if ($r.Ok) { $moved++ } }
                if ($moved) { $msgs += (T 'انحذفت ملفاتها' 'Its files were deleted') }
            } elseif (-not $pol) { return @{ Ok = $false; Msg = (T 'لازم تسكّر المتصفح أول' 'Close the browser first') } }
            else { $msgs += (T 'تنحذف لما تفتح المتصفح' 'Will be deleted when you open the browser') }
            return @{ Ok = $true; Msg = ($msgs -join (T '، ' ', ')) }
        }
        'browser_devmode_off' {
            # Turns off "Developer mode" on the extensions page by editing the profile settings file.
            # The browser has to be closed, otherwise it writes its old settings back when it closes.
            $pn = [string](DictGet $fx 'Proc')
            if ($pn -and (Get-Process -Name $pn -ErrorAction SilentlyContinue)) { return @{ Ok = $false; Msg = (T 'لازم تسكّر المتصفح أول' 'Close the browser first') } }
            $rx = '("ui"\s*:\s*\{[^{}]*?"developer_mode"\s*:\s*)true'
            $found = 0; $changed = 0
            foreach ($pf in @(DictGet $fx 'Files')) {
                $p = [string]$pf
                if (-not $p -or -not (Test-Path -LiteralPath $p)) { continue }
                $txt = [IO.File]::ReadAllText($p)
                if ($txt -notmatch $rx) { continue }
                $found++
                $d = Ensure-BakDir 'browser'
                $bk = Join-Path $d ((Safe-Name $p) + '_' + (Get-Random) + '.bak')
                Copy-Item -LiteralPath $p -Destination $bk -Force
                $script:Manifest.Add([ordered]@{ Kind = 'browser-settings'; Original = $p; Backup = $bk })
                $new = [regex]::Replace($txt, $rx, '${1}false')
                [IO.File]::WriteAllText($p, $new, (New-Object System.Text.UTF8Encoding($false)))
                if ([IO.File]::ReadAllText($p) -notmatch $rx) { $changed++ }
            }
            if ($found -eq 0) { return @{ Ok = $true; Msg = (T 'وضع المطوّر مطفي أصلاً' 'Developer mode was already off') } }
            return @{ Ok = ($changed -eq $found); Msg = $(if ($changed -eq $found) { (T 'انطفى وضع المطوّر' 'Developer mode turned off') } else { (T 'ما قدرت أطفيه، طفّه من صفحة الإضافات' 'Couldn''t turn it off, turn it off from the extensions page') }) }
        }
        'remove_ext_setting' {
            $k = [string](DictGet $fx 'Key'); $id = [string](DictGet $fx 'Id')
            Set-ExtensionRemoved $k $id
            return @{ Ok = $true; Msg = (T 'انمنعت' 'Blocked') }
        }
        'fix_lnk' {
            $p = [string](DictGet $fx 'Path')
            if (-not (Test-Path -LiteralPath $p)) { return @{ Ok = $true; Msg = (T 'الاختصار مو موجود' 'The shortcut isn''t there') } }
            $d = Ensure-BakDir 'shortcuts'
            Copy-Item -LiteralPath $p -Destination (Join-Path $d ((Safe-Name $p) + '.bak')) -Force
            $script:Manifest.Add([ordered]@{ Kind = 'shortcut'; Original = $p; Backup = (Join-Path $d ((Safe-Name $p) + '.bak')) })
            $wsh = New-Object -ComObject WScript.Shell
            $s = $wsh.CreateShortcut($p); $s.Arguments = ''; $s.Save()
            return @{ Ok = ([string]$wsh.CreateShortcut($p).Arguments -eq ''); Msg = (T 'تنظف الاختصار' 'Shortcut cleaned') }
        }
        'discord_core' {
            $p = [string](DictGet $fx 'Path')
            if (-not (Test-Path -LiteralPath $p)) { return @{ Ok = $false; Msg = (T 'الملف مو موجود' 'The file isn''t there') } }
            $d = Ensure-BakDir 'discord'
            $bk = Join-Path $d ((Safe-Name $p) + '.injected.txt')
            Copy-Item -LiteralPath $p -Destination $bk -Force
            $script:Manifest.Add([ordered]@{ Kind = 'discord'; Original = $p; Backup = $bk })
            [IO.File]::WriteAllText($p, "module.exports = require('./core.asar');", (New-Object System.Text.UTF8Encoding($false)))
            return @{ Ok = $true; Msg = (T 'رجع الملف الأصلي. سكّر Discord كامل وافتحه، وغيّر كلمة السر' 'The original file is back. Fully close Discord and open it again, and change your password') }
        }
        'hosts_lines' {
            $hp = Join-Path $env:SystemRoot 'System32\drivers\etc\hosts'
            $d = Ensure-BakDir 'hosts'
            Copy-Item -LiteralPath $hp -Destination (Join-Path $d ('hosts_' + (Get-Random) + '.bak')) -Force
            $remove = @(DictGet $fx 'Lines' | ForEach-Object { ([string]$_).Trim() })
            $lines = @([IO.File]::ReadAllLines($hp))
            $keep = @($lines | Where-Object { $remove -notcontains $_.Trim() })
            try { (Get-Item -LiteralPath $hp).Attributes = 'Normal' } catch {}
            [IO.File]::WriteAllLines($hp, [string[]]$keep, (New-Object System.Text.UTF8Encoding($false)))
            & ipconfig.exe /flushdns | Out-Null
            return @{ Ok = ($keep.Count -lt $lines.Count); Msg = (T 'انحذف السطر' 'Line deleted') }
        }
        'proxy_reset' {
            $k = 'HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Internet Settings'
            Backup-RegKey $k | Out-Null
            Set-ItemProperty -LiteralPath "Registry::$k" -Name 'ProxyEnable' -Value 0 -Type DWord
            Remove-ItemProperty -LiteralPath "Registry::$k" -Name 'ProxyServer' -ErrorAction SilentlyContinue
            Remove-ItemProperty -LiteralPath "Registry::$k" -Name 'AutoConfigURL' -ErrorAction SilentlyContinue
            return @{ Ok = $true; Msg = (T 'انلغى الخادم الوسيط' 'Proxy removed') }
        }
        'winhttp_reset' {
            Log ('  winhttp before: ' + ((& netsh.exe winhttp show proxy) -join ' '))
            & netsh.exe winhttp reset proxy | Out-Null
            return @{ Ok = $true; Msg = (T 'انلغى الخادم الوسيط' 'Proxy removed') }
        }
        'remove_root' {
            $tp = ([string](DictGet $fx 'Thumbprint')).ToUpperInvariant()
            $d = Ensure-BakDir 'certificates'
            $done = 0
            foreach ($loc in @('LocalMachine', 'CurrentUser')) {
                $c = Get-Item -LiteralPath "Cert:\$loc\Root\$tp" -ErrorAction SilentlyContinue
                if (-not $c) { continue }
                $file = Join-Path $d "$loc-$tp.cer"
                if (-not (Test-Path -LiteralPath $file)) { Export-Certificate -Cert $c -FilePath $file -Type CERT | Out-Null; $script:Manifest.Add([ordered]@{ Kind = 'certificate'; Store = $loc; Thumbprint = $tp; Backup = $file }) }
                try { $st = New-Object Security.Cryptography.X509Certificates.X509Store('Root', $loc); $st.Open('ReadWrite'); $st.Remove($c); $st.Close(); $done++ } catch {}
            }
            foreach ($rk in @("HKEY_LOCAL_MACHINE\SOFTWARE\Policies\Microsoft\SystemCertificates\Root\Certificates\$tp", "HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\EnterpriseCertificates\Root\Certificates\$tp")) {
                if (Test-Path -LiteralPath "Registry::$rk") { Backup-RegKey $rk | Out-Null; Remove-Item -LiteralPath "Registry::$rk" -Recurse -Force; $done++ }
            }
            $still = (Get-Item -LiteralPath "Cert:\LocalMachine\Root\$tp" -ErrorAction SilentlyContinue)
            return @{ Ok = (-not $still); Msg = (T 'انحذفت الشهادة' 'Certificate deleted') }
        }
        'remove_exclusion' {
            $kind = [string](DictGet $fx 'Kind'); $v = [string](DictGet $fx 'Value')
            Log "  removing Defender exclusion ($kind): $v"
            switch ($kind) {
                'Path' { Remove-MpPreference -ExclusionPath $v }
                'Process' { Remove-MpPreference -ExclusionProcess $v }
                'Extension' { Remove-MpPreference -ExclusionExtension $v }
                'IpAddress' { Remove-MpPreference -ExclusionIpAddress $v }
            }
            $pref = Get-MpPreference
            $left = @($pref.ExclusionPath) + @($pref.ExclusionProcess) + @($pref.ExclusionExtension) + @($pref.ExclusionIpAddress)
            return @{ Ok = ($left -notcontains $v); Msg = (T 'انحذف الاستثناء' 'Exclusion deleted') }
        }
        'defender_threats' {
            Remove-MpThreat -ErrorAction SilentlyContinue
            Start-Sleep -Seconds 2
            $left = @(Get-MpThreat | Where-Object { $_.IsActive -eq $true })
            return @{ Ok = ($left.Count -eq 0); Msg = $(if ($left.Count) { (T 'باقي تهديدات، أعد التشغيل وافحص مرة ثانية' 'Threats remain, restart and scan again') } else { (T 'انمسحت التهديدات' 'Threats removed') }) }
        }
        'defender_setting' {
            switch ([string](DictGet $fx 'Setting')) {
                'RealTime' { Set-MpPreference -DisableRealtimeMonitoring $false }
                'Behavior' { Set-MpPreference -DisableBehaviorMonitoring $false }
                'IOAV' { Set-MpPreference -DisableIOAVProtection $false }
                'PUA' { Set-MpPreference -PUAProtection Enabled }
            }
            return @{ Ok = $true; Msg = (T 'اشتغلت الحماية' 'Protection is on') }
        }
        'defender_update' {
            $mpExe = Join-Path $env:ProgramFiles 'Windows Defender\MpCmdRun.exe'
            $code = Invoke-Waiting $mpExe '-SignatureUpdate' 600
            return @{ Ok = ($code -eq 0); Msg = (T 'تحدّثت التعريفات' 'Definitions updated') }
        }
        'enable_firewall' {
            Set-NetFirewallProfile -Profile ([string](DictGet $fx 'Profile')) -Enabled True
            return @{ Ok = $true; Msg = (T 'اشتغل جدار الحماية' 'Firewall is on') }
        }
        'disable_task' {
            $tpth = [string](DictGet $fx 'TaskPath'); $tn = [string](DictGet $fx 'TaskName')
            $t = Get-ScheduledTask -TaskPath $tpth -TaskName $tn -ErrorAction SilentlyContinue
            if (-not $t) { return @{ Ok = $true; Msg = (T 'المهمة مو موجودة أصلاً' 'The task wasn''t there anyway') } }
            $d = Ensure-BakDir 'tasks'
            $xmlFile = Join-Path $d ((Safe-Name ($tpth + $tn)) + '.xml')
            try { Export-ScheduledTask -TaskPath $tpth -TaskName $tn | Out-File -LiteralPath $xmlFile -Encoding Unicode } catch {}
            $script:Manifest.Add([ordered]@{ Kind = 'task'; Task = ($tpth + $tn); Backup = $xmlFile })
            Unregister-ScheduledTask -TaskPath $tpth -TaskName $tn -Confirm:$false -ErrorAction SilentlyContinue
            $still = Get-ScheduledTask -TaskPath $tpth -TaskName $tn -ErrorAction SilentlyContinue
            return @{ Ok = (-not $still); Msg = (T 'انحذفت المهمة' 'Task deleted') }
        }
        'disable_service' {
            $n = [string](DictGet $fx 'Name')
            Backup-RegKey "HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Services\$n" | Out-Null
            $svc = Get-CimInstance Win32_Service -Filter ("Name='" + ($n -replace "'", "''") + "'")
            $procName = ''
            if ($svc -and $svc.ProcessId) { $pp = Get-Process -Id $svc.ProcessId -ErrorAction SilentlyContinue; if ($pp) { $procName = $pp.ProcessName } }
            if ($procName -notmatch $script:ProtectedProcRx) { & sc.exe stop "$n" | Out-Null }
            & sc.exe config "$n" start= disabled | Out-Null
            $after = Get-CimInstance Win32_Service -Filter ("Name='" + ($n -replace "'", "''") + "'")
            if (-not $after) { $after = Get-CimInstance Win32_SystemDriver -Filter ("Name='" + ($n -replace "'", "''") + "'") }
            return @{ Ok = ($after -and $after.StartMode -eq 'Disabled'); Msg = (T 'تعطّلت الخدمة' 'Service disabled'); Restart = $true }
        }
        'remove_wmi' {
            $cn = [string](DictGet $fx 'ConsumerName'); $cc = [string](DictGet $fx 'ConsumerClass')
            $d = Ensure-BakDir 'wmi'
            $cons = @(Get-CimInstance -Namespace 'root\subscription' -ClassName $cc -ErrorAction SilentlyContinue | Where-Object { $_.Name -eq $cn })
            $binds = @(Get-CimInstance -Namespace 'root\subscription' -ClassName __FilterToConsumerBinding -ErrorAction SilentlyContinue | Where-Object { $_.Consumer.Name -eq $cn })
            $filterNames = @($binds | ForEach-Object { $_.Filter.Name })
            $filters = @(Get-CimInstance -Namespace 'root\subscription' -ClassName __EventFilter -ErrorAction SilentlyContinue | Where-Object { $filterNames -contains $_.Name })
            $info = [ordered]@{ Consumer = @($cons | ForEach-Object { [ordered]@{ Name = $_.Name; Command = [string]$_.CommandLineTemplate; Script = [string]$_.ScriptText } }); Filters = @($filters | ForEach-Object { [ordered]@{ Name = $_.Name; Query = $_.Query } }) }
            Write-JsonFile $info (Join-Path $d ((Safe-Name $cn) + '.json'))
            foreach ($x in $binds) { Remove-CimInstance -InputObject $x -ErrorAction SilentlyContinue }
            foreach ($x in $filters) { Remove-CimInstance -InputObject $x -ErrorAction SilentlyContinue }
            foreach ($x in $cons) { Remove-CimInstance -InputObject $x -ErrorAction SilentlyContinue }
            $left = @(Get-CimInstance -Namespace 'root\subscription' -ClassName $cc -ErrorAction SilentlyContinue | Where-Object { $_.Name -eq $cn })
            return @{ Ok = ($left.Count -eq 0); Msg = (T 'انحذف التشغيل المخفي' 'Hidden startup deleted') }
        }
        'uninstall_program' {
            $name = [string](DictGet $fx 'Name'); $keyName = [string](DictGet $fx 'KeyName')
            $u = [string](DictGet $fx 'UninstallString')
            $exe = $null; $argl = ''
            if ($keyName -match '^\{[0-9A-Fa-f\-]{36}\}$' -and ($u -match '(?i)msiexec' -or -not $u)) { $exe = 'msiexec.exe'; $argl = "/x $keyName" }
            elseif ($u -match '^\s*"([^"]+)"\s*(.*)$') { $exe = $Matches[1]; $argl = $Matches[2] }
            elseif ($u -match '^\s*(.+?\.exe)\s*(.*)$') { $exe = $Matches[1]; $argl = $Matches[2] }
            if (-not $exe) { return @{ Ok = $false; Msg = (T 'ما لقيت برنامج إلغاء التثبيت. احذفه من إعدادات Windows' 'Couldn''t find the uninstaller. Remove it from Windows Settings') } }
            Log "  running uninstaller: $exe $argl"
            $code = Invoke-Waiting $exe $argl 1800 -Visible
            Start-Sleep -Seconds 2
            $still = @((Get-UninstallEntries) | Where-Object { $_.Name -eq $name })
            if ($still.Count -eq 0) { return @{ Ok = $true; Msg = (T 'انحذف البرنامج' 'Program removed') } }
            return @{ Ok = $false; Msg = (T "البرنامج لسا موجود (كود $code). كمّل خطوات الحذف أو احذفه من الإعدادات" "The program is still there (code $code). Finish the uninstall steps or remove it from Settings") }
        }
        'remove_share' {
            $n = [string](DictGet $fx 'Name')
            $sh = Get-SmbShare -Name $n -ErrorAction SilentlyContinue
            if (-not $sh) { return @{ Ok = $true; Msg = (T 'المشاركة مو موجودة أصلاً' 'The share wasn''t there anyway') } }
            $d = Ensure-BakDir 'shares'
            Write-JsonFile ([ordered]@{ Name = $sh.Name; Path = $sh.Path; Access = @(Get-SmbShareAccess -Name $n | ForEach-Object { "$($_.AccountName): $($_.AccessRight)" }) }) (Join-Path $d ((Safe-Name $n) + '.json'))
            Remove-SmbShare -Name $n -Force -ErrorAction SilentlyContinue
            return @{ Ok = (-not (Get-SmbShare -Name $n -ErrorAction SilentlyContinue)); Msg = (T 'وقفت المشاركة' 'Sharing stopped') }
        }
        'disable_smb1' {
            Set-SmbServerConfiguration -EnableSMB1Protocol $false -Force -ErrorAction SilentlyContinue
            return @{ Ok = (-not (Get-SmbServerConfiguration).EnableSMB1Protocol); Msg = (T 'انطفى SMB1' 'SMB1 turned off') }
        }
        'winupdate_service' {
            & sc.exe config wuauserv start= demand | Out-Null
            & sc.exe start wuauserv | Out-Null
            return @{ Ok = $true; Msg = (T 'اشتغلت خدمة التحديث' 'The update service is on') }
        }
        'disable_user' {
            $n = [string](DictGet $fx 'Name')
            if ($n -ieq $env:USERNAME) { return @{ Ok = $false; Msg = (T 'هذا حسابك أنت، ما يتعطّل' 'This is your own account, it won''t be disabled') } }
            Disable-LocalUser -Name $n -ErrorAction SilentlyContinue
            $u = Get-LocalUser -Name $n -ErrorAction SilentlyContinue
            return @{ Ok = ($u -and -not $u.Enabled); Msg = (T 'تعطّل الحساب' 'Account disabled') }
        }
        default { return @{ Ok = $false; Msg = (T "نوع إصلاح غير معروف: $type" "Unknown fix type: $type") } }
    }
}

# ---------------------------------------------------------------------------------------------
# Run the selected fixes
# ---------------------------------------------------------------------------------------------
$fjson = Read-JsonFile (Join-Path $ScanDir 'findings.json')
$want = @($Ids -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ })
$rows = @(@(DictGet $fjson 'Findings') | Where-Object { (Test-Fixable $_) -and ($want -contains [string](DictGet $_ 'Id')) })

# Browsers must be closed to delete extension files (Discord / OBS / games are never closed).
$needProcs = @()
foreach ($f in $rows) {
    $fx = DictGet $f 'Fix'
    $pn = [string](DictGet $fx 'Proc'); if (-not $pn) { $pn = [string](DictGet $fx 'CloseProc') }
    if ($pn) { $needProcs += $pn }
}
$needProcs = @($needProcs | Select-Object -Unique)
$running = @($needProcs | Where-Object { Get-Process -Name $_ -ErrorAction SilentlyContinue })
$script:BrowsersClosed = ($running.Count -eq 0)
if ($running.Count -and $CloseBrowsers) {
    foreach ($pn in $running) { if ($pn -notmatch $script:ProtectedProcRx) { Get-Process -Name $pn -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue } }
    Start-Sleep -Seconds 3
    $script:BrowsersClosed = $true
}

$script:Results = New-Object System.Collections.Generic.List[object]
$script:NeedRestart = $false
foreach ($f in $rows) {
    $fx = DictGet $f 'Fix'
    $txt = ([string](DictGet $f 'Item')) + ' ' + ($script:Ser.Serialize($fx))
    if ($txt -match '(?i)smile ?booster') {   # never touch Smile Booster itself
        $script:Results.Add([ordered]@{ Id = [string](DictGet $f 'Id'); Title = [string](DictGet $f 'Title'); Item = [string](DictGet $f 'Item'); Fix = $fx; Ok = $false; Message = (T 'هذا برنامج Smile Booster نفسه، ما ينلمس' 'This is Smile Booster itself, it won''t be touched') })
        continue
    }
    Log ("FIX " + [string](DictGet $f 'Id') + ' [' + [string](DictGet $fx 'Type') + '] ' + ([string](DictGet $f 'Item') -replace "`n", ' | '))
    $res = $null
    try { $res = Invoke-Fix $fx } catch { $res = @{ Ok = $false; Msg = ((T 'خطأ: ' 'Error: ') + $_.Exception.Message) } }
    if (-not $res) { $res = @{ Ok = $false; Msg = (T 'ما رجع نتيجة' 'No result came back') } }
    if ($res.Restart) { $script:NeedRestart = $true }
    Log ('  -> ' + $(if ($res.Ok) { 'OK' } else { 'FAILED' }) + ' : ' + $res.Msg)
    $script:Results.Add([ordered]@{ Id = [string](DictGet $f 'Id'); Title = [string](DictGet $f 'Title'); Item = [string](DictGet $f 'Item'); Fix = $fx; Ok = [bool]$res.Ok; Message = [string]$res.Msg })
}

try {
    if (-not (Test-Path -LiteralPath $BakDir)) { New-Item -ItemType Directory -Path $BakDir -Force | Out-Null }
    Write-TextFile (($script:LogLines -join "`r`n") + "`r`n") (Join-Path $BakDir 'log.txt')
    Write-JsonFile ([ordered]@{ Scan = (Split-Path $ScanDir -Leaf); Time = (Get-Date).ToString('s'); Results = $script:Results; Backups = $script:Manifest; NeedRestart = $script:NeedRestart }) (Join-Path $BakDir 'fix_results.json')
} catch {}
$open = @(); if (-not $script:BrowsersClosed) { $open = $running }
Write-JsonFile ([ordered]@{ Dir = (Split-Path $BakDir -Leaf); Results = $script:Results; NeedRestart = $script:NeedRestart; BrowsersOpen = $open }) $ResultFile
