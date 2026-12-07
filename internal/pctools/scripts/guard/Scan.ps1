# PCGuard - Scan.ps1
# Full security scan. READ-ONLY: it does not delete, stop or change anything on the PC.
# The only things it starts are a Microsoft Defender quick scan and certutil (to download Microsoft's
# official list of trusted root certificates for comparison).
# Results: Reports\Scan_<date>\report.html (Arabic, for the owner), report.json + findings.json (for Claude).

param([switch]$NoDefenderScan)

. (Join-Path $PSScriptRoot 'Common.ps1')
. (Join-Path $PSScriptRoot 'Report.ps1')

$extra = ''
if ($NoDefenderScan) { $extra = '-NoDefenderScan' }
if (Invoke-SelfElevate $PSCommandPath $extra) { exit }

$NL = "`n"
$ScanStart = Get-Date
$Stamp = $ScanStart.ToString('yyyyMMdd_HHmmss')
$OutDir = Join-Path $script:ReportsRoot "Scan_$Stamp"
New-Item -ItemType Directory -Path $OutDir -Force | Out-Null
$ErrLog = Join-Path $OutDir 'errors.log'
function Write-Err([string]$Step, $Err) {
    try { Add-Content -LiteralPath $ErrLog -Value ("[$Step] " + $Err.Exception.Message + ' (line ' + $Err.InvocationInfo.ScriptLineNumber + ')') -Encoding UTF8 } catch {}
}

$Inv = [ordered]@{}
$Accounts = New-Object System.Collections.Generic.List[object]
$Since30 = $ScanStart.AddDays(-30)
$FlaggedPids = New-Object 'System.Collections.Generic.HashSet[int]'
$Uninst = @()
$wsh = New-Object -ComObject WScript.Shell

function Add-Account([string]$Account, [string]$Where, [string]$Type) {
    if (-not $Account) { return }
    foreach ($a in $Accounts) { if ($a.Account -eq $Account -and $a.Where -eq $Where) { return } }
    $link = ''
    if ($Account -match '(?i)@(gmail|googlemail)\.com$') { $link = 'https://myaccount.google.com/device-activity' }
    elseif ($Account -match '(?i)@(hotmail|outlook|live|msn|windowslive)\.') { $link = 'https://account.live.com/Activity' }
    elseif ($Account -match '(?i)@(yahoo|ymail|rocketmail)\.') { $link = 'https://login.yahoo.com/account/activity' }
    elseif ($Account -match '(?i)@(icloud|me|mac)\.com$') { $link = 'https://account.apple.com' }
    elseif ($Type -eq 'Steam') { $link = 'https://store.steampowered.com/twofactor/manage' }
    elseif ($Type -eq 'Battle.net') { $link = 'https://account.battle.net/security' }
    elseif ($Type -eq 'Epic Games') { $link = 'https://www.epicgames.com/account/password' }
    $Accounts.Add([pscustomobject][ordered]@{ Account = $Account; Where = $Where; Type = $Type; SecurityPage = $link })
}

# ---------------------------------------------------------------------------------------------
# Safety check: a game with anti-cheat is running
# ---------------------------------------------------------------------------------------------
$gameRunning = @(Get-Process -Name 'BEService', 'BEService_x64', 'EasyAntiCheat', 'EasyAntiCheat_EOS', 'EscapeFromTarkov', 'EscapeFromTarkov_BE' -ErrorAction SilentlyContinue)
if ($gameRunning.Count -gt 0) {
    $ans = Show-Msg ((T "فيه لعبة شغالة عليها حماية ضد الغش." "A game with anti-cheat is running.") + $NL + $NL + (T "الفحص ما يلمس اللعبة، بس الأفضل تسكّر اللعبة أول وبعدين تشغّل الفحص." "The scan doesn't touch the game, but it's better to close the game first and then run the scan.") + $NL + $NL + (T "تبي تكمل الفحص الحين؟" "Continue the scan now?")) 'Warning' 'YesNo'
    if ($ans -ne [System.Windows.Forms.DialogResult]::Yes) { exit }
}

$ui = New-ProgressUI (T 'جاري فحص الجهاز...' 'Scanning the PC...')
$TotalSteps = 15
function Step([int]$n, [string]$text) { Set-Progress $ui ([int](($n - 1) * 100 / $TotalSteps)) ((T "الخطوة $n من $TotalSteps" "Step $n of $TotalSteps") + ': ' + $text) }

# =============================================================================================
# 1. Microsoft Defender
# =============================================================================================
Step 1 (T 'حماية Windows Defender' 'Windows Defender protection')
$DefenderNormal = $false
try {
    $mp = Get-MpComputerStatus
    $pref = Get-MpPreference
    $avs = @(Get-CimInstance -Namespace 'root\SecurityCenter2' -ClassName AntiVirusProduct -ErrorAction SilentlyContinue)
    $otherAv = @($avs | Where-Object { $_.displayName -notmatch '(?i)Windows Defender|Microsoft Defender' } | ForEach-Object { [string]$_.displayName })
    $DefenderNormal = ([string]$mp.AMRunningMode -eq 'Normal')
    $sigAgeDays = $null
    if ($mp.AntivirusSignatureLastUpdated) { $sigAgeDays = [int]((Get-Date) - $mp.AntivirusSignatureLastUpdated).TotalDays }
    $Inv.defender = [ordered]@{
        RunningMode = [string]$mp.AMRunningMode; ServiceEnabled = $mp.AMServiceEnabled; AntivirusEnabled = $mp.AntivirusEnabled
        RealTime = $mp.RealTimeProtectionEnabled; BehaviorMonitor = $mp.BehaviorMonitorEnabled; DownloadScan = $mp.IoavProtectionEnabled
        TamperProtection = $mp.IsTamperProtected; SignatureAgeDays = $sigAgeDays; QuickScanAgeDays = $mp.QuickScanAge
        PUAProtection = $pref.PUAProtection; OtherAntivirus = $otherAv
        ExclusionPath = @($pref.ExclusionPath); ExclusionProcess = @($pref.ExclusionProcess)
        ExclusionExtension = @($pref.ExclusionExtension); ExclusionIp = @($pref.ExclusionIpAddress)
    }

    if ($otherAv.Count -eq 0 -and -not $mp.RealTimeProtectionEnabled) {
        Add-Finding -Sev critical -Cat defender -Title (T 'الحماية الفورية في Defender مطفية' 'Defender real-time protection is off') `
            -Why (T 'جهازك ما فيه برنامج حماية ثاني، والحماية الفورية مطفية. يعني أي ملف ضار يقدر يشتغل بدون ما أحد يوقفه.' 'Your PC has no other antivirus, and real-time protection is off. Any harmful file can run without anything stopping it.') `
            -Item 'Real-time protection: Off' -Fix @{ Type = 'defender_setting'; Setting = 'RealTime' } -FixAr (T 'تشغيل الحماية الفورية' 'Turn on real-time protection')
    }
    if ($DefenderNormal) {
        if (-not $mp.BehaviorMonitorEnabled) {
            Add-Finding -Sev high -Cat defender -Title (T 'مراقبة تصرفات البرامج في Defender مطفية' 'Defender behavior monitoring is off') `
                -Why (T 'هذي الميزة تكتشف البرامج الضارة من تصرفاتها حتى لو كانت جديدة.' 'This feature catches malware by what it does, even when it''s new.') `
                -Item 'Behavior monitoring: Off' -Fix @{ Type = 'defender_setting'; Setting = 'Behavior' } -FixAr (T 'تشغيل المراقبة' 'Turn on monitoring')
        }
        if (-not $mp.IoavProtectionEnabled) {
            Add-Finding -Sev medium -Cat defender -Title (T 'فحص الملفات المنزّلة في Defender مطفي' 'Defender scanning of downloaded files is off') `
                -Why (T 'Defender ما يفحص الملفات اللي تنزلها من الإنترنت لحظة تنزيلها.' 'Defender doesn''t scan files you download from the internet the moment they arrive.') `
                -Item 'IOAV protection: Off' -Fix @{ Type = 'defender_setting'; Setting = 'IOAV' } -FixAr (T 'تشغيل فحص التنزيلات' 'Turn on download scanning')
        }
        if ($mp.IsTamperProtected -eq $false) {
            Add-Finding -Sev medium -Cat defender -Title (T 'حماية العبث (Tamper Protection) مطفية' 'Tamper Protection is off') `
                -Why (T 'هذي الميزة تمنع البرامج الضارة من إطفاء Defender. البرنامج ما يقدر يشغّلها بنفسه، لازم تشغّلها أنت.' 'This feature stops malware from turning off Defender. The program can''t turn it on by itself; you have to turn it on.') `
                -Advice ((T "افتح أمان Windows، وبعدها:" "Open Windows Security, then:") + $NL + '§Virus & threat protection' + $NL + '§Manage settings' + $NL + '§Tamper Protection: On') `
                -Item 'Tamper Protection: Off'
        }
        if ($sigAgeDays -ne $null -and $sigAgeDays -gt 3) {
            Add-Finding -Sev medium -Cat defender -Title (T 'تعريفات الفيروسات في Defender قديمة' 'Defender virus definitions are old') `
                -Why (T "آخر تحديث لتعريفات الفيروسات كان قبل $sigAgeDays يوم. التعريفات القديمة ما تكتشف البرامج الضارة الجديدة." "The last virus definition update was $sigAgeDays days ago. Old definitions don't catch new malware.") `
                -Item "Signatures age: $sigAgeDays days" -Fix @{ Type = 'defender_update' } -FixAr (T 'تحديث التعريفات' 'Update definitions')
        }
        if ($pref.PUAProtection -ne 1) {
            Add-Finding -Sev medium -Cat defender -Title (T 'حماية البرامج غير المرغوبة (PUA) مطفية' 'Potentially unwanted app (PUA) protection is off') `
                -Why (T 'هذي الحماية توقف البرامج المزعجة اللي تنزل مع برامج ثانية، مثل أدوات تسريع الألعاب المشبوهة.' 'This protection stops annoying programs that come bundled with others, like shady game boosters.') `
                -Item 'PUAProtection: Off' -Fix @{ Type = 'defender_setting'; Setting = 'PUA' } -FixAr (T 'تشغيل حماية PUA' 'Turn on PUA protection')
        }
    }
    foreach ($kind in @('Path', 'Process', 'Extension', 'IpAddress')) {
        $vals = @()
        switch ($kind) { 'Path' { $vals = @($pref.ExclusionPath) } 'Process' { $vals = @($pref.ExclusionProcess) } 'Extension' { $vals = @($pref.ExclusionExtension) } 'IpAddress' { $vals = @($pref.ExclusionIpAddress) } }
        foreach ($v in $vals) {
            if (-not $v -or $v -match '^N/A') { continue }
            Add-Finding -Sev high -Cat defender -Title (T 'استثناء في Defender (مكان ما ينفحص)' 'Defender exclusion (a place that isn''t scanned)') `
                -Why (T 'Defender ما يفحص هذا المكان أبداً. البرامج الضارة تضيف استثناءات عشان تتخبى. إذا أنت ما ضفته بنفسك، احذفه.' 'Defender never scans this place. Malware adds exclusions to hide. If you didn''t add it yourself, delete it.') `
                -Item "Exclusion ($kind): $v" -Data @{ Kind = $kind; Value = $v } `
                -Fix @{ Type = 'remove_exclusion'; Kind = $kind; Value = $v } -FixAr (T 'حذف الاستثناء' 'Delete the exclusion')
        }
    }

    # Group-policy values that weaken Defender
    $defPolRoot = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows Defender'
    $badVals = @{ DisableAntiSpyware = 1; DisableAntiVirus = 1; DisableRealtimeMonitoring = 1; DisableBehaviorMonitoring = 1; DisableIOAVProtection = 1
        DisableOnAccessProtection = 1; DisableScanOnRealtimeEnable = 1; DisableRoutinelyTakingAction = 1; ServiceKeepAlive = 0; AllowFastServiceStartup = 0
        PUAProtection = 0; SpynetReporting = 0; SubmitSamplesConsent = 2; DisableBlockAtFirstSeen = 1; DisableArchiveScanning = 1; DisableScriptScanning = 1
        DisableLocalAdminMerge = 1; DisableEnhancedNotifications = 1 }
    if (Test-Path -LiteralPath $defPolRoot) {
        $keys = @(Get-Item -LiteralPath $defPolRoot) + @(Get-ChildItem -LiteralPath $defPolRoot -Recurse)
        $polList = @()
        foreach ($k in $keys) {
            foreach ($n in @($k.Property)) {
                $v = $k.GetValue($n)
                $polList += "$($k.Name)\$n = $v"
                $nk = ConvertTo-NativeKey $k.Name
                if ($k.Name -match '\\Exclusions\\(Paths|Processes|Extensions|IpAddresses)$') {
                    Add-Finding -Sev high -Cat defender -Title (T 'استثناء في Defender مفروض عن طريق سياسة' 'Defender exclusion forced by a policy') `
                        -Why (T 'هذا الاستثناء مكتوب في سياسات النظام، فما يبان بسهولة. البرامج الضارة تستخدم هذي الطريقة عشان Defender ما يفحصها.' 'This exclusion is written in system policies, so it''s hard to see. Malware uses this method so Defender doesn''t scan it.') `
                        -Item "$($Matches[1]): $n" -Fix @{ Type = 'remove_regvalue'; Key = $nk; Name = $n } -FixAr (T 'حذف الاستثناء' 'Delete the exclusion')
                } elseif ($badVals.ContainsKey($n) -and [string]$v -eq [string]$badVals[$n]) {
                    $sev = 'high'; if ($n -eq 'DisableLocalAdminMerge') { $sev = 'medium' }
                    Add-Finding -Sev $sev -Cat defender -Title (T 'إعداد يضعّف Defender مفروض عن طريق سياسة' 'A setting that weakens Defender, forced by a policy') `
                        -Why (T 'هذا الإعداد يخلي Defender أضعف، وما يتغيّر من شاشة الإعدادات العادية. لقينا إعدادات مثله في جهازك قبل، وكانت من البرنامج الضار.' 'This setting makes Defender weaker and can''t be changed from the normal settings screen. We found settings like it on your PC before, and they came from the malware.') `
                        -Item "$n = $v" -Fix @{ Type = 'remove_regvalue'; Key = $nk; Name = $n } -FixAr (T 'حذف الإعداد' 'Delete the setting')
                }
            }
        }
        $Inv.defender.Policies = $polList
    }

    # Defender quick scan (window stays responsive)
    if ($DefenderNormal -and -not $NoDefenderScan) {
        Set-Progress $ui 4 (T 'الخطوة 1 من 15: فحص سريع بـ Windows Defender (ممكن ياخذ كم دقيقة)...' 'Step 1 of 15: quick scan with Windows Defender (can take a few minutes)...')
        $mpExe = Join-Path $env:ProgramFiles 'Windows Defender\MpCmdRun.exe'
        if (Test-Path -LiteralPath $mpExe) { $null = Invoke-Waiting $mpExe '-Scan -ScanType 1' 1800 }
    }
    $active = @(Get-MpThreat | Where-Object { $_.IsActive -eq $true })
    foreach ($t in $active) {
        Add-Finding -Sev critical -Cat defender -Title (T 'تهديد نشط اكتشفه Defender' 'Active threat found by Defender') `
            -Why (T 'Defender لقى برنامج ضار وما خلّص التعامل معه.' 'Defender found malware and hasn''t finished dealing with it.') `
            -Item ([string]$t.ThreatName + ' | ' + ((@($t.Resources) | Select-Object -First 3) -join ' ; ')) `
            -Fix @{ Type = 'defender_threats' } -FixAr (T 'مسح التهديدات بـ Defender' 'Remove the threats with Defender')
    }
    $threatNames = @{}
    foreach ($t in @(Get-MpThreat)) { $threatNames[[string]$t.ThreatID] = [string]$t.ThreatName }
    $Inv.defender.Detections30Days = @(Get-MpThreatDetection | Where-Object { $_.InitialDetectionTime -ge $Since30 } | ForEach-Object {
            [ordered]@{ Time = $_.InitialDetectionTime.ToString('s'); Threat = $threatNames[[string]$_.ThreatID]; Status = [string]$_.ThreatStatusID; Process = [string]$_.ProcessName; Files = ((@($_.Resources) | Select-Object -First 3) -join ' ; ') }
        })
} catch { Write-Err 'defender' $_ }

# =============================================================================================
# 2. Running processes
# =============================================================================================
Step 2 (T 'البرامج الشغالة الحين' 'Programs running now')
$Procs = @()
$PById = @{}
try {
    $Procs = @(Get-CimInstance Win32_Process)
    foreach ($p in $Procs) { $PById[[int]$p.ProcessId] = $p }
    $browserExeRx = '(?i)^(chrome|msedge|brave|opera|vivaldi|browser|firefox|chromium)\.exe$'
    $procInv = New-Object System.Collections.Generic.List[object]
    $unsignedGroups = @{}
    foreach ($p in $Procs) {
        $path = [string]$p.ExecutablePath
        $cl = [string]$p.CommandLine
        $sig = $null; if ($path) { $sig = Get-FileSig $path }
        $parent = $PById[[int]$p.ParentProcessId]
        $parentName = ''; if ($parent) { $parentName = [string]$parent.Name }
        $clShort = $cl; if ($clShort.Length -gt 300) { $clShort = $clShort.Substring(0, 300) }
        $procInv.Add([pscustomobject][ordered]@{ Name = [string]$p.Name; PID = [int]$p.ProcessId; Parent = $parentName; Path = $path; Signed = $(if ($sig) { $sig.Signed } else { $null }); Signer = $(if ($sig) { $sig.Signer } else { '' }); CommandLine = $clShort })

        if ($p.Name -match $browserExeRx -and $cl -match '(?i)--remote-debugging-(port|pipe)|--load-extension|--headless') {
            [void]$FlaggedPids.Add([int]$p.ProcessId)
            Add-Finding -Sev critical -Cat process -Title (T 'متصفح شغال بوضع يسمح بالتحكم فيه من برنامج ثاني' 'A browser is running in a mode that lets another program control it') `
                -Why ((T 'المتصفح شغال بأمر خاص يخلي برنامج ثاني يقرا الكوكيز وجلسات الدخول أو يحمّل إضافة مخفية. هذي أشهر طريقة لسرقة الحسابات.' 'The browser runs with a special command that lets another program read cookies and logins or load a hidden extension. This is the most common way accounts get stolen.') + $NL + (T 'إذا أنت مبرمج وتستخدم أداة اختبار، ممكن يكون طبيعي.' 'If you''re a developer using a testing tool, this may be normal.')) `
                -Advice (T 'سكّر المتصفح كامل وافتحه من جديد، وبعدها شغّل الفحص مرة ثانية.' 'Fully close the browser and open it again, then run the scan again.') `
                -Item ("$($p.Name) (PID $($p.ProcessId)) parent=$parentName" + $NL + $clShort) -Data @{ PID = $p.ProcessId; CommandLine = $clShort; Parent = $parentName }
            continue
        }
        # The Claude app's own SSH connection to a device on the owner's network (his home server).
        # Its remote command can look like an attacker's (encoded PowerShell), so check it first.
        if ($p.Name -ieq 'ssh.exe' -and $parentName -ieq 'claude.exe' -and $path -match '(?i)\\System32\\OpenSSH\\ssh\.exe$') {
            $sshHost = ''
            if ($cl -match '(?i)-o\s+"?Hostname=([^\s"]+)') { $sshHost = $Matches[1] }
            $psig = $null; if ($parent.ExecutablePath) { $psig = Get-FileSig ([string]$parent.ExecutablePath) }
            if ((Test-PrivateHost $sshHost) -and $psig -and $psig.Signed -and [string]$psig.Signer -match '(?i)anthropic') {
                Add-Finding -Sev info -Cat process -Title (T 'Claude متصل بجهاز داخل شبكتك' 'Claude is connected to a device on your network') `
                    -Why (T 'برنامج Claude فاتح اتصال SSH مع جهاز داخل شبكة بيتك أو شبكة Tailscale حقتك، مثل السيرفر. هذا طبيعي.' 'The Claude app has an SSH connection to a device on your home network or your Tailscale network, like your server. This is normal.') `
                    -Item ("$($p.Name) parent=$parentName" + $NL + "-> $sshHost")
                continue
            }
        }
        if ($cl -and $cl -match $script:RxSuspiciousCmd) {
            [void]$FlaggedPids.Add([int]$p.ProcessId)
            Add-Finding -Sev high -Cat process -Title (T 'برنامج شغال بأمر مشبوه' 'A program is running with a suspicious command') `
                -Why (T 'البرنامج شغال بأمر فيه طريقة يستخدمها المخترقين، مثل تنزيل كود من الإنترنت وتشغيله، أو تشغيل كود مخفي.' 'The program runs with a command attackers use, like downloading code from the internet and running it, or running hidden code.') `
                -Item ("$($p.Name) (PID $($p.ProcessId)) parent=$parentName" + $NL + $clShort) -Data @{ PID = $p.ProcessId; Path = $path; Parent = $parentName }
            continue
        }
        if ($path -and $path -notmatch $script:OwnAppsRx -and $sig -and $sig.Exists -and -not $sig.Signed -and (Test-UserPath $path)) {
            $sev = 'medium'
            $why = (T 'برنامج شغال الحين، وملفه غير موقّع من أي شركة، وموجود في مجلد المستخدم أو مجلد مؤقت.' 'A program running now whose file isn''t signed by any company, in the user folder or a temp folder.')
            if ($sig.Status -eq 'HashMismatch') { $sev = 'high'; $why = (T 'برنامج شغال الحين وتوقيعه مكسور، يعني الملف تعدّل بعد ما وقّعته الشركة.' 'A program running now with a broken signature, which means the file was changed after the company signed it.') }
            if ((Test-RandomName (Split-Path $path -Leaf)) -or (Test-RandomName (Split-Path (Split-Path $path -Parent) -Leaf))) {
                $sev = 'critical'; $why = $why + (T ' واسم الملف أو المجلد عشوائي، وهذي علامة قوية على برنامج ضار.' ' The file or folder name is random, which is a strong sign of malware.')
            }
            if ($sev -eq 'medium') {
                # Collected per program folder: many unsigned helpers from one app (e.g. Stream Deck plugins) are reported once.
                $gk = Get-AppRootKey $path
                if (-not $unsignedGroups.ContainsKey($gk)) { $unsignedGroups[$gk] = New-Object System.Collections.Generic.List[object] }
                $unsignedGroups[$gk].Add([pscustomobject]@{ Name = [string]$p.Name; PID = [int]$p.ProcessId; Path = $path; Company = $sig.Company })
                continue
            }
            [void]$FlaggedPids.Add([int]$p.ProcessId)
            Add-Finding -Sev $sev -Cat process -Title (T 'برنامج شغال غير موقّع في مجلد مستخدم' 'Unsigned program running from a user folder') -Why $why `
                -Advice (T 'إذا تعرف البرنامج وتستخدمه (مثل أداة حملتها بنفسك)، خله. إذا ما تعرفه، اختر إصلاحه.' 'If you know the program and use it (like a tool you downloaded yourself), keep it. If you don''t know it, choose to fix it.') `
                -Item ("$($p.Name) (PID $($p.ProcessId))" + $NL + $path) -Data @{ PID = $p.ProcessId; Path = $path; SHA256 = (Get-Sha256 $path); Company = $sig.Company } `
                -Fix @{ Type = 'quarantine_file'; Path = $path; StopProcess = $true } -FixAr (T 'إيقاف البرنامج ونقله للحجر' 'Stop the program and move it to quarantine')
        }
    }
    foreach ($gk in @($unsignedGroups.Keys)) {
        $g = $unsignedGroups[$gk]
        if ($g.Count -ge 3 -or $gk -match '(?i)Elgato\\StreamDeck') {
            $names = (@($g | Select-Object -First 10 | ForEach-Object { $_.Name }) -join ', ')
            Add-Finding -Sev low -Cat process -Title (T "برامج صغيرة غير موقّعة تابعة لبرنامج واحد ($($g.Count))" "Small unsigned programs that belong to one program ($($g.Count))") `
                -Why ((T 'فيه ' 'There are ') + $g.Count + (T ' برامج شغالة من نفس مجلد البرنامج، وكلها غير موقّعة. غالباً هذي إضافات لبرنامج تستخدمه (مثل إضافات Stream Deck)، وهذا طبيعي.' ' programs running from the same program folder, all unsigned. These are usually add-ons for a program you use (like Stream Deck plugins), and that''s normal.')) `
                -Advice (T 'إذا ما تعرف البرنامج اللي في اسم المجلد، قول لـ Claude يشيك عليه.' 'If you don''t know the program in the folder name, ask Claude to check it.') `
                -Item ($gk + $NL + $names) -Data @{ Folder = $gk; Processes = @($g | ForEach-Object { $_.Path }) } -FixAr (T 'ما يحتاج إصلاح' 'No fix needed')
        } else {
            foreach ($x in $g) {
                [void]$FlaggedPids.Add($x.PID)
                Add-Finding -Sev medium -Cat process -Title (T 'برنامج شغال غير موقّع في مجلد مستخدم' 'Unsigned program running from a user folder') `
                    -Why (T 'برنامج شغال الحين، وملفه غير موقّع من أي شركة، وموجود في مجلد المستخدم أو مجلد مؤقت.' 'A program running now whose file isn''t signed by any company, in the user folder or a temp folder.') `
                    -Advice (T 'إذا تعرف البرنامج وتستخدمه (مثل أداة حملتها بنفسك)، خله. إذا ما تعرفه، اختر إصلاحه.' 'If you know the program and use it (like a tool you downloaded yourself), keep it. If you don''t know it, choose to fix it.') `
                    -Item ("$($x.Name) (PID $($x.PID))" + $NL + $x.Path) -Data @{ PID = $x.PID; Path = $x.Path; SHA256 = (Get-Sha256 $x.Path); Company = $x.Company } `
                    -Fix @{ Type = 'quarantine_file'; Path = $x.Path; StopProcess = $true } -FixAr (T 'إيقاف البرنامج ونقله للحجر' 'Stop the program and move it to quarantine')
            }
        }
    }
    $Inv.processes = $procInv
} catch { Write-Err 'processes' $_ }

# =============================================================================================
# 3. Network connections
# =============================================================================================
Step 3 (T 'الاتصالات بالإنترنت' 'Internet connections')
try {
    $suspPorts = @(4444, 1337, 31337, 6667, 6697, 9001, 9030, 9050, 9150, 3333, 14444, 45700)
    $conns = @(Get-NetTCPConnection -State Established -ErrorAction SilentlyContinue | Where-Object { $_.RemoteAddress -notmatch '^(127\.|::1$|0\.0\.0\.0$|::$|::ffff:127\.)' })
    $netInv = New-Object System.Collections.Generic.List[object]
    foreach ($g in ($conns | Group-Object OwningProcess)) {
        $procId = [int]$g.Name
        $p = $PById[$procId]
        $pname = ''; $ppath = ''
        if ($p) { $pname = [string]$p.Name; $ppath = [string]$p.ExecutablePath }
        $remotes = @($g.Group | ForEach-Object { "$($_.RemoteAddress):$($_.RemotePort)" } | Select-Object -Unique)
        $netInv.Add([pscustomobject][ordered]@{ Process = $pname; PID = $procId; Path = $ppath; Connections = $g.Count; Remotes = (@($remotes | Select-Object -First 12) -join ', ') })
        if ($FlaggedPids.Contains($procId)) {
            Add-Finding -Sev high -Cat network -Title (T 'برنامج مشبوه متصل بالإنترنت الحين' 'A suspicious program is connected to the internet now') `
                -Why (T 'نفس البرنامج المشبوه اللي في قسم "البرامج الشغالة" عنده اتصال مفتوح بالإنترنت، يعني ممكن يرسل بيانات.' 'The same suspicious program from the "Programs running now" section has an open internet connection, so it may be sending data.') `
                -Item ("$pname (PID $procId)" + $NL + (@($remotes | Select-Object -First 6) -join ', ')) -Data @{ PID = $procId; Remotes = $remotes }
        }
        foreach ($c in $g.Group) {
            if ($suspPorts -contains [int]$c.RemotePort) {
                Add-Finding -Sev medium -Cat network -Title (T 'اتصال على منفذ يستخدمه المخترقين عادةً' 'Connection on a port attackers often use') `
                    -Why (T 'هذا المنفذ مشهور عند أدوات التحكم عن بعد الضارة أو برامج تعدين العملات أو شبكة Tor.' 'This port is known for harmful remote-control tools, coin miners or the Tor network.') `
                    -Item "$pname (PID $procId) -> $($c.RemoteAddress):$($c.RemotePort)" -Data @{ PID = $procId; Remote = "$($c.RemoteAddress):$($c.RemotePort)" }
            }
        }
    }
    $Inv.network = $netInv
    $listen = @(Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object { $_.LocalAddress -notmatch '^(127\.|::1$)' })
    $Inv.listeningPorts = @($listen | ForEach-Object { $pp = $PById[[int]$_.OwningProcess]; [ordered]@{ Port = $_.LocalPort; Address = $_.LocalAddress; Process = $(if ($pp) { [string]$pp.Name } else { '' }) } } | Sort-Object { $_.Port } -Unique)
    foreach ($l in $listen) {
        if ($FlaggedPids.Contains([int]$l.OwningProcess)) {
            $pp = $PById[[int]$l.OwningProcess]
            Add-Finding -Sev high -Cat network -Title (T 'برنامج مشبوه فاتح منفذ يستقبل اتصالات' 'A suspicious program has a port open for incoming connections') `
                -Why (T 'البرنامج ينتظر اتصالات من برة، وهذا ممكن يخلي أحد يتحكم بجهازك.' 'The program is waiting for connections from outside, which could let someone control your PC.') `
                -Item "$([string]$pp.Name) port $($l.LocalPort)"
        }
    }
} catch { Write-Err 'network' $_ }

# =============================================================================================
# 4. Startup entries, Winlogon, IFEO, AppInit
# =============================================================================================
Step 4 (T 'البرامج اللي تشتغل مع تشغيل الجهاز' 'Programs that run when the PC starts')
$startupInv = New-Object System.Collections.Generic.List[object]
try {
    $runKeys = @('HKCU:\Software\Microsoft\Windows\CurrentVersion\Run', 'HKCU:\Software\Microsoft\Windows\CurrentVersion\RunOnce',
        'HKLM:\Software\Microsoft\Windows\CurrentVersion\Run', 'HKLM:\Software\Microsoft\Windows\CurrentVersion\RunOnce',
        'HKLM:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Run', 'HKLM:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\RunOnce',
        'HKCU:\Software\Microsoft\Windows\CurrentVersion\Policies\Explorer\Run', 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Policies\Explorer\Run')
    foreach ($k in $runKeys) {
        $item = Get-Item -LiteralPath $k -ErrorAction SilentlyContinue
        if (-not $item) { continue }
        foreach ($n in @($item.Property)) {
            $vn = $n; if ($n -eq '(default)') { $vn = '' }
            $cmd = [string]$item.GetValue($vn, $null, 'DoNotExpandEnvironmentNames')
            $risk = Get-CommandRisk $cmd
            $startupInv.Add([pscustomobject][ordered]@{ Where = $k; Name = $n; Command = $cmd; Signer = $risk.Signer; Risk = $risk.Level })
            $fix = @{ Type = 'remove_regvalue'; Key = (ConvertTo-NativeKey $k); Name = $vn }
            switch ($risk.Level) {
                { $_ -in 'critical', 'high' } {
                    Add-Finding -Sev $risk.Level -Cat startup -Title (T 'برنامج مشبوه يشتغل تلقائياً مع الجهاز' 'A suspicious program starts automatically with the PC') -Why $risk.Reason `
                        -Item ("$n" + $NL + $cmd) -Data @{ Key = $k; Name = $n; Command = $cmd; Exe = $risk.Exe } -Fix $fix -FixAr (T 'حذف التشغيل التلقائي' 'Delete the automatic start')
                }
                'unsigned' {
                    Add-Finding -Sev low -Cat startup -Title (T 'برنامج غير موقّع يشتغل تلقائياً مع الجهاز' 'An unsigned program starts automatically with the PC') -Why $risk.Reason `
                        -Advice (T 'إذا تعرف البرنامج، خله. إذا ما تعرفه، احذف التشغيل التلقائي.' 'If you know the program, keep it. If you don''t, delete the automatic start.') `
                        -Item ("$n" + $NL + $cmd) -Data @{ Key = $k; Name = $n; Command = $cmd } -Fix $fix -FixAr (T 'حذف التشغيل التلقائي' 'Delete the automatic start')
                }
                'missing' {
                    Add-Finding -Sev low -Cat startup -Title (T 'تشغيل تلقائي لبرنامج محذوف' 'Automatic start for a removed program') -Why $risk.Reason `
                        -Item ("$n" + $NL + $cmd) -Fix $fix -FixAr (T 'حذف المدخل القديم' 'Delete the old entry')
                }
            }
        }
    }
    foreach ($f in @([Environment]::GetFolderPath('Startup'), [Environment]::GetFolderPath('CommonStartup'))) {
        if (-not $f -or -not (Test-Path -LiteralPath $f)) { continue }
        foreach ($it in @(Get-ChildItem -LiteralPath $f -File -Force -ErrorAction SilentlyContinue | Where-Object { $_.Name -ne 'desktop.ini' })) {
            $cmd = $it.FullName
            $risk = $null
            if ($it.Extension -ieq '.lnk') {
                try { $s = $wsh.CreateShortcut($it.FullName); $cmd = '"' + $s.TargetPath + '" ' + $s.Arguments } catch {}
                $risk = Get-CommandRisk $cmd
            } elseif ($it.Extension -match '(?i)^\.(vbs|vbe|js|jse|wsf|hta|ps1|bat|cmd)$') {
                $risk = [pscustomobject]@{ Level = 'high'; Reason = (T 'ملف سكربت موضوع في مجلد بدء التشغيل عشان يشتغل كل مرة تشغّل فيها الجهاز. البرامج العادية ما تسوي كذا.' 'A script file placed in the Startup folder so it runs every time you turn on the PC. Normal programs don''t do that.'); Signer = ''; Exe = $it.FullName }
            } else { $risk = Get-CommandRisk ('"' + $it.FullName + '"') }
            $startupInv.Add([pscustomobject][ordered]@{ Where = $f; Name = $it.Name; Command = $cmd; Signer = $risk.Signer; Risk = $risk.Level })
            if ($risk.Level -in 'critical', 'high', 'unsigned') {
                $sev = $risk.Level; if ($sev -eq 'unsigned') { $sev = 'low' }
                Add-Finding -Sev $sev -Cat startup -Title (T 'ملف مشبوه في مجلد بدء التشغيل' 'Suspicious file in the Startup folder') -Why $risk.Reason `
                    -Item ($it.FullName + $NL + $cmd) -Data @{ Path = $it.FullName; Command = $cmd } `
                    -Fix @{ Type = 'quarantine_file'; Path = $it.FullName } -FixAr (T 'نقل الملف للحجر' 'Move the file to quarantine')
            } elseif ($risk.Level -eq 'missing') {
                Add-Finding -Sev low -Cat startup -Title (T 'اختصار في بدء التشغيل لبرنامج محذوف' 'Startup shortcut for a removed program') -Why $risk.Reason `
                    -Item $it.FullName -Fix @{ Type = 'quarantine_file'; Path = $it.FullName } -FixAr (T 'حذف الاختصار القديم' 'Delete the old shortcut')
            }
        }
    }
    # Winlogon
    $wl = 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon'
    $shell = [string](Get-RegValueSafe $wl 'Shell')
    if ($shell -and $shell.Trim() -notmatch '^(?i)explorer\.exe,?$') {
        Add-Finding -Sev critical -Cat startup -Title (T 'واجهة Windows تشغّل برنامج إضافي مع تسجيل الدخول' 'The Windows shell starts an extra program at sign-in') `
            -Why (T 'المفروض قيمة هذا الإعداد تكون explorer.exe بس. أي برنامج زيادة يشتغل كل مرة تدخل Windows.' 'This setting should be explorer.exe only. Any extra program runs every time you sign in to Windows.') `
            -Item "Winlogon Shell = $shell" -Fix @{ Type = 'set_regvalue'; Key = (ConvertTo-NativeKey $wl); Name = 'Shell'; Value = 'explorer.exe'; Kind = 'String' } -FixAr (T 'إرجاع القيمة الأصلية' 'Put the original value back')
    }
    $ui0 = [string](Get-RegValueSafe $wl 'Userinit')
    if ($ui0 -and $ui0.Trim() -notmatch '^(?i)[a-z]:\\windows\\system32\\userinit\.exe,?$') {
        Add-Finding -Sev critical -Cat startup -Title (T 'إعداد تسجيل الدخول في Windows يشغّل برنامج إضافي' 'The Windows sign-in setting starts an extra program') `
            -Why (T 'المفروض يشغّل userinit.exe بس. البرامج الضارة تضيف نفسها هنا عشان تشتغل قبل أي شي.' 'It should run userinit.exe only. Malware adds itself here to run before anything else.') `
            -Item "Winlogon Userinit = $ui0" -Fix @{ Type = 'set_regvalue'; Key = (ConvertTo-NativeKey $wl); Name = 'Userinit'; Value = "$env:SystemRoot\system32\userinit.exe,"; Kind = 'String' } -FixAr (T 'إرجاع القيمة الأصلية' 'Put the original value back')
    }
    $hkcuWl = 'HKCU:\Software\Microsoft\Windows NT\CurrentVersion\Winlogon'
    $ushell = [string](Get-RegValueSafe $hkcuWl 'Shell')
    if ($ushell) {
        Add-Finding -Sev critical -Cat startup -Title (T 'واجهة Windows متغيّرة لحسابك' 'The Windows shell is changed for your account') `
            -Why (T 'فيه إعداد يغيّر واجهة Windows لحسابك أنت بس. هذا مو موجود في الأجهزة العادية.' 'There''s a setting that changes the Windows shell for your account only. Normal PCs don''t have this.') `
            -Item "HKCU Winlogon Shell = $ushell" -Fix @{ Type = 'remove_regvalue'; Key = (ConvertTo-NativeKey $hkcuWl); Name = 'Shell' } -FixAr (T 'حذف الإعداد' 'Delete the setting')
    }
    # IFEO debuggers
    foreach ($root in @('HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Image File Execution Options', 'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows NT\CurrentVersion\Image File Execution Options')) {
        foreach ($k in @(Get-ChildItem -LiteralPath $root -ErrorAction SilentlyContinue)) {
            $d = [string]$k.GetValue('Debugger')
            if (-not $d) { continue }
            Add-Finding -Sev high -Cat startup -Title (T 'برنامج يتخطف تشغيل برنامج ثاني' 'A program hijacks the launch of another program') `
                -Why ((T 'كل ما تشغّل ' 'Every time you run ') + $k.PSChildName + (T '، Windows يشغّل بداله البرنامج المكتوب هنا. البرامج الضارة تستخدم هذا عشان تمنعك تفتح أدوات الحماية مثل مدير المهام. إذا أنت ركّبت Process Explorer بداله، ممكن يكون طبيعي.' ', Windows runs the program written here instead. Malware uses this to stop you from opening protection tools like Task Manager. If you set up Process Explorer as a replacement, this may be normal.')) `
                -Item ($k.PSChildName + ' -> ' + $d) -Fix @{ Type = 'remove_regvalue'; Key = (ConvertTo-NativeKey $k.Name); Name = 'Debugger' } -FixAr (T 'حذف التخطيف' 'Delete the hijack')
        }
    }
    foreach ($k in @('HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Windows', 'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows NT\CurrentVersion\Windows')) {
        $dlls = [string](Get-RegValueSafe $k 'AppInit_DLLs')
        $load = Get-RegValueSafe $k 'LoadAppInit_DLLs'
        if ($dlls.Trim() -and $load -eq 1) {
            Add-Finding -Sev high -Cat startup -Title (T 'ملف DLL ينحقن في كل البرامج' 'A DLL injected into every program') `
                -Why (T 'فيه ملف مضبوط يدخل داخل كل برنامج يشتغل. هذي طريقة قديمة تستخدمها البرامج الضارة.' 'A file is set up to load inside every program that runs. This is an old method malware uses.') `
                -Item "AppInit_DLLs = $dlls" -Fix @{ Type = 'set_regvalue'; Key = (ConvertTo-NativeKey $k); Name = 'AppInit_DLLs'; Value = ''; Kind = 'String' } -FixAr (T 'تفريغ الإعداد' 'Clear the setting')
        }
    }
} catch { Write-Err 'startup' $_ }
$Inv.startup = $startupInv

# =============================================================================================
# 5. Scheduled tasks, services, drivers, WMI
# =============================================================================================
Step 5 (T 'المهام المجدولة والخدمات' 'Scheduled tasks and services')
try {
    $taskInv = New-Object System.Collections.Generic.List[object]
    foreach ($t in @(Get-ScheduledTask -ErrorAction SilentlyContinue)) {
        $isMs = $t.TaskPath -like '\Microsoft\*'
        foreach ($a in @($t.Actions)) {
            $exe = [string]$a.Execute
            if (-not $exe) { continue }
            $cmd = '"' + $exe.Trim('"') + '" ' + [string]$a.Arguments
            $risk = Get-CommandRisk $cmd
            if ($isMs -and $risk.Level -eq 'ok') { continue }
            $taskInv.Add([pscustomobject][ordered]@{ Task = ($t.TaskPath + $t.TaskName); State = [string]$t.State; Author = [string]$t.Author; Command = $cmd; Signer = $risk.Signer; Risk = $risk.Level; Hidden = [bool]$t.Settings.Hidden })
            $sev = $null; $why = $risk.Reason
            if ($risk.Level -in 'critical', 'high') { $sev = $risk.Level }
            elseif ($risk.Level -eq 'unsigned') { $sev = 'low' }
            elseif ($risk.Level -eq 'missing' -and -not $isMs) { $sev = 'low' }
            if ($isMs -and $risk.Exe -and $risk.Exe -notmatch '(?i)^[a-z]:\\windows\\' -and $risk.Level -ne 'ok' -and $risk.Level -ne 'missing') {
                $sev = 'critical'; $why = (T 'مهمة متخفية داخل مجلد مهام Microsoft، بس البرنامج اللي تشغّله مو من Windows. ' 'A task hiding inside the Microsoft tasks folder, but the program it runs isn''t from Windows. ') + $why
            }
            if (-not $sev) { continue }
            $title = (T 'مهمة مجدولة مشبوهة' 'Suspicious scheduled task')
            if ($risk.Level -eq 'missing') { $title = (T 'مهمة مجدولة لبرنامج محذوف' 'Scheduled task for a removed program') }
            elseif ($sev -eq 'low') { $title = (T 'مهمة مجدولة لبرنامج غير موقّع' 'Scheduled task for an unsigned program') }
            Add-Finding -Sev $sev -Cat startup -Title $title -Why $why `
                -Item (($t.TaskPath + $t.TaskName) + $NL + $cmd) -Data @{ TaskPath = $t.TaskPath; TaskName = $t.TaskName; Command = $cmd; Author = [string]$t.Author } `
                -Fix @{ Type = 'disable_task'; TaskPath = $t.TaskPath; TaskName = $t.TaskName } -FixAr (T 'حذف المهمة (مع نسخة احتياطية)' 'Delete the task (with a backup)')
        }
    }
    $Inv.tasks = $taskInv

    $svcInv = New-Object System.Collections.Generic.List[object]
    foreach ($s in @(Get-CimInstance Win32_Service)) {
        $pn = [string]$s.PathName
        if (-not $pn -or $pn -match '(?i)\\system32\\svchost\.exe') { continue }
        $risk = Get-CommandRisk $pn
        $sg = Get-FileSig $risk.Exe
        if (-not $sg.IsMicrosoft) { $svcInv.Add([pscustomobject][ordered]@{ Name = [string]$s.Name; Display = [string]$s.DisplayName; State = [string]$s.State; Start = [string]$s.StartMode; Path = $pn; Signer = $sg.Signer; Risk = $risk.Level }) }
        $fix = @{ Type = 'disable_service'; Name = [string]$s.Name }
        if ($risk.Level -in 'critical', 'high') {
            Add-Finding -Sev $risk.Level -Cat startup -Title (T 'خدمة مشبوهة في Windows' 'Suspicious Windows service') -Why $risk.Reason `
                -Item ([string]$s.Name + ' (' + [string]$s.DisplayName + ')' + $NL + $pn) -Data @{ Name = $s.Name; Path = $pn; Start = $s.StartMode; State = $s.State } -Fix $fix -FixAr (T 'إيقاف الخدمة وتعطيلها' 'Stop and disable the service')
        } elseif ($risk.Level -eq 'missing' -and $s.StartMode -eq 'Auto') {
            Add-Finding -Sev low -Cat startup -Title (T 'خدمة تشير لبرنامج محذوف' 'Service pointing to a removed program') -Why $risk.Reason `
                -Item ([string]$s.Name + $NL + $pn) -Fix $fix -FixAr (T 'تعطيل الخدمة' 'Disable the service')
        }
    }
    $Inv.services = $svcInv

    foreach ($d in @(Get-CimInstance Win32_SystemDriver)) {
        $p2 = [string]$d.PathName
        if (-not $p2) { continue }
        $p2 = $p2 -replace '^\\\?\?\\', '' -replace '(?i)^\\SystemRoot\\', ($env:SystemRoot + '\') -replace '(?i)^System32\\', ($env:SystemRoot + '\System32\')
        if (-not (Test-UserPath $p2)) { continue }
        $sg = Get-FileSig $p2
        if ($sg.Signed -or -not $sg.Exists) { continue }   # signed drivers from tools like CPU-Z / NZXT CAM are normal
        $sev = 'critical'; $why = (T 'تعريف (Driver) غير موقّع ويشتغل من مجلد مستخدم. التعريفات تشتغل بأعلى صلاحية في الجهاز.' 'An unsigned driver running from a user folder. Drivers run with the highest rights on the PC.')
        Add-Finding -Sev $sev -Cat startup -Title (T 'تعريف نظام في مكان غير طبيعي' 'System driver in an unusual place') -Why $why -Item ([string]$d.Name + $NL + $p2) `
            -Fix @{ Type = 'disable_service'; Name = [string]$d.Name } -FixAr (T 'تعطيل التعريف' 'Disable the driver')
    }

    $consumers = @(Get-CimInstance -Namespace 'root\subscription' -ClassName CommandLineEventConsumer -ErrorAction SilentlyContinue) +
    @(Get-CimInstance -Namespace 'root\subscription' -ClassName ActiveScriptEventConsumer -ErrorAction SilentlyContinue)
    $Inv.wmi = @($consumers | ForEach-Object { [ordered]@{ Name = [string]$_.Name; Class = $_.CimClass.CimClassName; Command = [string]$_.CommandLineTemplate; Script = [string]$_.ScriptFileName } })
    foreach ($c in $consumers) {
        $what = [string]$c.CommandLineTemplate; if (-not $what) { $what = [string]$c.ScriptFileName + ' ' + ([string]$c.ScriptText).Substring(0, [Math]::Min(200, ([string]$c.ScriptText).Length)) }
        Add-Finding -Sev critical -Cat startup -Title (T 'تشغيل مخفي عن طريق WMI' 'Hidden startup through WMI') `
            -Why (T 'فيه أمر مخفي داخل WMI يشتغل تلقائياً. هذي من أخفى الطرق اللي تستخدمها البرامج الضارة عشان ترجع حتى بعد مسحها.' 'A hidden command inside WMI runs automatically. This is one of the most hidden methods malware uses to come back even after it''s removed.') `
            -Item ([string]$c.Name + $NL + $what) -Fix @{ Type = 'remove_wmi'; ConsumerName = [string]$c.Name; ConsumerClass = $c.CimClass.CimClassName } -FixAr (T 'حذف التشغيل المخفي' 'Delete the hidden startup')
    }
} catch { Write-Err 'tasks_services' $_ }

# =============================================================================================
# 6. Browsers, extensions, signed-in accounts
# =============================================================================================
Step 6 (T 'المتصفحات والإضافات' 'Browsers and extensions')
$KnownBadExt = @{
    'pbljkjcbdchpohlkonioccgjkcmgkgja' = 'Fake "Save to Google Drive" (malware found on this PC on 31 Oct 2026)'
    'jpgljfpmoofbmlieejglhonfofmahini' = 'Tuxler residential VPN (shares your internet with strangers)'
    'knkpjhkhlfebmefnommmehegjgglnkdm' = 'Video Downloader professional (removed on 31 Oct 2026)'
    'mcfncmgpoefggbpeloigfonenlmamgjf' = 'Tab Manager for Chrome (removed on 31 Oct 2026)'
    'laameccjpleogmfhilmffpdbiibgbekf' = 'Tab Suspender (removed on 31 Oct 2026)'
}
$TrustedExt = @('cjpalhdlnbpafiamejdnhcphjbkeiagm', 'ddkjiahejlhfcafbddmgiahcphecmpfh', 'gighmmpiobklfepjocnamgkkbiglidom', 'cfhdojbkjhnklbpkdaibdccddilifddb',
    'nngceckbapebfimnlniiiahkandclblb', 'hdokiejnpimakedhajhdlcegeplioahd', 'aeblfdkhhhdcdjpifhhbdiojplfjncoa', 'kbfnbcaeplbcioakkpcpgfkobkghlhen',
    'aapbdbdomjkkjkaonfhkkikfgjllcleb', 'ghbmnnjooekpmoecnnnilnnbdlolhkhi', 'jhnleheckmknfcgijgkadoemagpecfol', 'eimadpbcbfnmbkopoojfekhnkhdbieeh',
    'fcoeoabgfenejglbffodgkkbkcdhcgfn', 'gebbhagfogifgggkldgodflihgfeippi', 'mnjggcdmjocbbbhaepdhchncahnbgone', 'nmmhkkegccagdldgiimedpiccmgmieda',
    'pkedcjkdefgpdelpbcmbmeomcjbeemfm')
$BrowserDefs = @(
    @{ Name = 'Chrome'; Dir = "$env:LOCALAPPDATA\Google\Chrome\User Data"; Proc = 'chrome'; Pol = 'HKEY_LOCAL_MACHINE\SOFTWARE\Policies\Google\Chrome' },
    @{ Name = 'Chrome Beta'; Dir = "$env:LOCALAPPDATA\Google\Chrome Beta\User Data"; Proc = 'chrome'; Pol = 'HKEY_LOCAL_MACHINE\SOFTWARE\Policies\Google\Chrome' },
    @{ Name = 'Chrome Canary'; Dir = "$env:LOCALAPPDATA\Google\Chrome SxS\User Data"; Proc = 'chrome'; Pol = 'HKEY_LOCAL_MACHINE\SOFTWARE\Policies\Google\Chrome' },
    @{ Name = 'Edge'; Dir = "$env:LOCALAPPDATA\Microsoft\Edge\User Data"; Proc = 'msedge'; Pol = 'HKEY_LOCAL_MACHINE\SOFTWARE\Policies\Microsoft\Edge' },
    @{ Name = 'Brave'; Dir = "$env:LOCALAPPDATA\BraveSoftware\Brave-Browser\User Data"; Proc = 'brave'; Pol = 'HKEY_LOCAL_MACHINE\SOFTWARE\Policies\BraveSoftware\Brave' },
    @{ Name = 'Opera'; Dir = "$env:APPDATA\Opera Software\Opera Stable"; Proc = 'opera'; Pol = '' },
    @{ Name = 'Opera GX'; Dir = "$env:APPDATA\Opera Software\Opera GX Stable"; Proc = 'opera'; Pol = '' },
    @{ Name = 'Vivaldi'; Dir = "$env:LOCALAPPDATA\Vivaldi\User Data"; Proc = 'vivaldi'; Pol = '' },
    @{ Name = 'Yandex'; Dir = "$env:LOCALAPPDATA\Yandex\YandexBrowser\User Data"; Proc = 'browser'; Pol = '' },
    @{ Name = 'Chromium'; Dir = "$env:LOCALAPPDATA\Chromium\User Data"; Proc = 'chrome'; Pol = 'HKEY_LOCAL_MACHINE\SOFTWARE\Policies\Chromium' }
)

function Resolve-ExtName($Val, [string]$VerDir, $Manifest) {
    if ($Val -is [string] -and $Val -match '^__MSG_(.+)__$' -and $VerDir) {
        $key = $Matches[1]
        $locs = @()
        $dl = DictGet $Manifest 'default_locale'; if ($dl) { $locs += [string]$dl }
        $locs += @('en', 'en_US', 'en_GB')
        foreach ($loc in $locs) {
            $m = Read-JsonFile (Join-Path $VerDir "_locales\$loc\messages.json")
            if ($m) { foreach ($k in $m.Keys) { if ($k -ieq $key) { return [string](DictGet $m[$k] 'message') } } }
        }
    }
    return [string]$Val
}

$extInv = New-Object System.Collections.Generic.List[object]
$browserInv = New-Object System.Collections.Generic.List[object]
try {
    foreach ($b in $BrowserDefs) {
        if (-not (Test-Path -LiteralPath $b.Dir)) { continue }
        $localState = Read-JsonFile (Join-Path $b.Dir 'Local State')
        $infoCache = DictGet (DictGet $localState 'profile') 'info_cache'
        $profiles = @()
        if (Test-Path -LiteralPath (Join-Path $b.Dir 'Preferences')) { $profiles += Get-Item -LiteralPath $b.Dir }
        $profiles += @(Get-ChildItem -LiteralPath $b.Dir -Directory -Force -ErrorAction SilentlyContinue |
            Where-Object { ($_.Name -eq 'Default' -or $_.Name -like 'Profile *') -and (Test-Path -LiteralPath (Join-Path $_.FullName 'Preferences')) })
        foreach ($prof in $profiles) {
            $profName = $prof.Name
            $settings = @{}
            $devMode = $false
            $devFiles = @()
            $prefsMain = $null
            foreach ($pf in @('Secure Preferences', 'Preferences')) {
                $j = Read-JsonFile (Join-Path $prof.FullName $pf)
                if (-not $j) { continue }
                if ($pf -eq 'Preferences') { $prefsMain = $j }
                $s = DictGet (DictGet $j 'extensions') 'settings'
                if ($s) { foreach ($key in $s.Keys) { if (-not $settings.ContainsKey($key)) { $settings[$key] = $s[$key] } } }
                if ((DictGet (DictGet (DictGet $j 'extensions') 'ui') 'developer_mode') -eq $true) { $devMode = $true; $devFiles += (Join-Path $prof.FullName $pf) }
            }
            # signed-in accounts
            $emails = @()
            $ic = DictGet $infoCache $profName
            $un = [string](DictGet $ic 'user_name'); if ($un) { $emails += $un }
            foreach ($ai in @(DictGet $prefsMain 'account_info')) { $e = [string](DictGet $ai 'email'); if ($e) { $emails += $e } }
            $emails = @($emails | Where-Object { $_ } | Select-Object -Unique)
            foreach ($e in $emails) { Add-Account $e "$($b.Name) - $profName" 'Browser' }
            $browserInv.Add([pscustomobject][ordered]@{ Browser = $b.Name; Profile = $profName; ProfileName = [string](DictGet $ic 'name'); Accounts = ($emails -join ', '); DeveloperMode = $devMode })
            if ($devMode) {
                Add-Finding -Sev low -Cat browser -Title (T "وضع المطوّر مفعّل في $($b.Name)" "Developer mode is on in $($b.Name)") `
                    -Why (T 'وضع المطوّر يسمح بتركيب إضافات من ملفات في الجهاز بدل المتجر، وهذي الطريقة اللي انزرعت فيها الإضافة الضارة قبل. إذا ما تبرمج إضافات، طفّه.' 'Developer mode lets extensions be installed from files on the PC instead of the store, which is how the harmful extension was planted before. If you don''t build extensions, turn it off.') `
                    -Advice ((T 'افتح صفحة الإضافات في المتصفح:' 'Open the extensions page in the browser:') + $NL + '§chrome://extensions' + $NL + (T 'وطفّ الخيار اللي فوق على اليمين:' 'and turn off the switch at the top right:') + $NL + '§Developer mode') `
                    -Item "$($b.Name) / $profName" `
                    -Fix @{ Type = 'browser_devmode_off'; Browser = $b.Name; Proc = $b.Proc; Files = @($devFiles | Sort-Object { $_ -like '*\Secure Preferences' }) } -FixAr (T 'إطفاء وضع المطوّر (يسكّر المتصفح)' 'Turn off developer mode (closes the browser)')
            }

            $extRoot = Join-Path $prof.FullName 'Extensions'
            $ids = @()
            $diskIds = @()
            if (Test-Path -LiteralPath $extRoot) { $diskIds = @(Get-ChildItem -LiteralPath $extRoot -Directory -Force -ErrorAction SilentlyContinue | Where-Object { $_.Name -match '^[a-p]{32}$' } | ForEach-Object { $_.Name }) }
            $ids = @(@($diskIds) + @($settings.Keys) | Select-Object -Unique)
            foreach ($id in $ids) {
                $st = $settings[$id]
                $loc = 0; if ($st) { $loc = [int](DictGet $st 'location') }
                if ($loc -eq 5 -or $loc -eq 10) { continue }
                if (-not $st -and $diskIds -contains $id) {
                    if ($TrustedExt -contains $id) { continue }
                    Add-Finding -Sev low -Cat browser -Title (T "ملفات إضافة غير مسجلة في $($b.Name)" "Unregistered extension files in $($b.Name)") `
                        -Why (T 'فيه مجلد إضافة موجود في ملفات المتصفح بس المتصفح ما يعرفه. غالباً بقايا إضافة انحذفت أو انقفلت، ونادراً تكون ملفات مزروعة.' 'An extension folder is in the browser''s files, but the browser doesn''t know it. Usually leftovers of a removed or blocked extension, and rarely planted files.') `
                        -Item ("$($b.Name) / $profName / $id" + $NL + (Join-Path $extRoot $id)) -Fix @{ Type = 'quarantine_dir'; Path = (Join-Path $extRoot $id) } -FixAr (T 'نقل المجلد للحجر' 'Move the folder to quarantine')
                    continue
                }
                $idDir = Join-Path $extRoot $id
                $verDir = $null
                if (Test-Path -LiteralPath $idDir) { $v = Get-ChildItem -LiteralPath $idDir -Directory -Force -ErrorAction SilentlyContinue | Sort-Object LastWriteTime -Descending | Select-Object -First 1; if ($v) { $verDir = $v.FullName } }
                $stPath = [string](DictGet $st 'path')
                if (-not $verDir -and $stPath) {
                    if (-not [IO.Path]::IsPathRooted($stPath)) { $stPath = Join-Path $idDir $stPath }
                    if (Test-Path -LiteralPath $stPath) { $verDir = $stPath }
                }
                $mf = $null; if ($verDir) { $mf = Read-JsonFile (Join-Path $verDir 'manifest.json') }
                if (-not $mf) { $mf = DictGet $st 'manifest' }
                if (-not $verDir -and -not $mf) {
                    # Only a leftover entry in the browser settings; the extension files are gone.
                    if ($KnownBadExt.ContainsKey($id)) {
                        Add-Finding -Sev info -Cat browser -Title (T "بقايا تسجيل لإضافة ضارة محذوفة في $($b.Name)" "Leftover entry of a removed harmful extension in $($b.Name)") `
                            -Why ((T 'ملفات الإضافة انحذفت، وباقي بس اسمها في إعدادات المتصفح. المتصفح ممنوع يرجّعها بسياسة الحماية اللي حطيناها، فما فيها خطر: ' 'The extension files were deleted, and only its name is left in the browser settings. The browser is blocked from bringing it back by the protection policy we set, so there''s no danger: ') + $KnownBadExt[$id]) `
                            -Item ("id: $id" + $NL + "$($b.Name) / $profName")
                    }
                    continue
                }
                $name = Resolve-ExtName (DictGet $mf 'name') $verDir $mf
                if (-not $name) { $name = '(unknown)' }
                $ver = [string](DictGet $mf 'version')
                $perms = @(@(DictGet $mf 'permissions') | Where-Object { $_ -is [string] })
                $hostPerms = @(@(DictGet $mf 'host_permissions') | Where-Object { $_ -is [string] })
                $csMatches = @(); foreach ($cs in @(DictGet $mf 'content_scripts')) { $csMatches += @(DictGet $cs 'matches') }
                $allHostList = @($perms + $hostPerms + $csMatches)
                $allHosts = [bool](@($allHostList | Where-Object { $_ -eq '<all_urls>' -or $_ -match '^(\*|https?)://\*/' }).Count)
                $riskApis = @($perms | Where-Object { $_ -in @('cookies', 'debugger', 'proxy', 'nativeMessaging', 'management', 'webRequestBlocking', 'desktopCapture', 'clipboardRead', 'privacy', 'contentSettings') })
                $danger = ($perms -contains 'debugger') -or ($perms -contains 'proxy') -or ($riskApis.Count -gt 0 -and $allHosts)
                $updUrl = [string](DictGet $mf 'update_url')
                $storeUpd = (-not $updUrl) -or ($updUrl -match '(?i)clients2\.google\.com|clients2\.googleusercontent\.com|edge\.microsoft\.com|extension-updates\.opera\.com|update\.yandex|vivaldi')
                $fromWs = DictGet $st 'from_webstore'
                $disabled = $false
                $dr = DictGet $st 'disable_reasons'
                if ($dr -and @($dr).Count -gt 0) { $disabled = $true }
                if ((DictGet $st 'state') -eq 0) { $disabled = $true }
                $impersonates = $name -match '(?i)google|chrome|drive|docs|gmail|youtube|microsoft|edge|brave|adobe|defender|security|update|translate'

                $sev = $null; $why = ''
                if ($KnownBadExt.ContainsKey($id)) { $sev = 'critical'; $why = (T 'إضافة معروفة إنها ضارة أو إنها تستخدم إنترنتك لناس ثانيين: ' 'An extension known to be harmful or to use your internet for other people: ') + $KnownBadExt[$id] }
                elseif ($loc -eq 8) { $sev = 'critical'; $why = (T 'الإضافة انحملت عن طريق أمر تشغيل مخفي (load-extension)، وهذي نفس طريقة الإضافة الضارة اللي لقيناها في جهازك قبل.' 'The extension was loaded through a hidden launch command (load-extension), the same method as the harmful extension we found on your PC before.') }
                elseif ($loc -eq 4 -and $impersonates) { $sev = 'critical'; $why = (T 'إضافة محمّلة يدوياً من مجلد في الجهاز (مو من المتجر)، واسمها ينتحل اسم شركة معروفة. هذي بالضبط طريقة الإضافة الضارة اللي لقيناها قبل.' 'An extension loaded by hand from a folder on the PC (not from the store), with a name that impersonates a known company. This is exactly how the harmful extension we found before worked.') }
                elseif ($loc -eq 4) { $sev = 'high'; $why = (T 'إضافة محمّلة يدوياً من مجلد في الجهاز، مو من متجر الإضافات. إذا أنت ما سويتها بنفسك، احذفها.' 'An extension loaded by hand from a folder on the PC, not from the extension store. If you didn''t make it yourself, delete it.') }
                elseif ($loc -eq 7 -or $loc -eq 9) { $sev = 'high'; $why = (T 'إضافة مفروضة على المتصفح عن طريق سياسة، يعني ما تقدر تشيلها من المتصفح نفسه. البرامج الضارة تستخدم هذي الطريقة.' 'An extension forced on the browser by a policy, so you can''t remove it from the browser itself. Malware uses this method.') }
                elseif (-not $storeUpd) { $sev = 'high'; $why = (T 'الإضافة تتحدّث من موقع غير المتجر الرسمي، يعني صاحبها يقدر يغيّر كودها بأي وقت بدون مراجعة.' 'The extension updates from a site other than the official store, so its owner can change its code any time without review.') }
                elseif (($loc -eq 2 -or $loc -eq 3 -or $loc -eq 6) -and $fromWs -ne $true) { $sev = 'low'; $why = (T 'إضافة ركّبها برنامج ثاني مثبت في جهازك (مثل برنامج التنزيل IDM)، مو أنت. إذا تعرف البرنامج، عادي.' 'An extension installed by another program on your PC (like the IDM downloader), not by you. If you know the program, it''s fine.') }
                elseif ($danger -and ($TrustedExt -notcontains $id)) { $sev = 'low'; $why = (T 'الإضافة من المتجر الرسمي، بس عندها صلاحيات قوية مثل قراءة الكوكيز أو التحكم بالاتصال على كل المواقع. تأكد إنك تعرفها وتحتاجها.' 'The extension is from the official store, but it has strong permissions like reading cookies or controlling connections on every site. Make sure you know it and need it.') }

                $extInv.Add([pscustomobject][ordered]@{ Browser = $b.Name; Profile = $profName; Id = $id; Name = $name; Version = $ver; Enabled = (-not $disabled); Location = $loc; FromStore = [bool]($loc -eq 1 -and $storeUpd); RiskyPermissions = (($riskApis + $(if ($allHosts) { 'all-sites' })) -join ','); Risk = $(if ($sev) { $sev } else { 'ok' }) })
                if ($sev) {
                    $unpacked = ''; if ($loc -eq 4 -or $loc -eq 8) { $unpacked = $verDir }
                    $dirs = @(); if (Test-Path -LiteralPath $idDir) { $dirs += $idDir }
                    $fix = $null; $fixAr = ''
                    if ($sev -ne 'low') { $fix = @{ Type = 'remove_ext'; Browser = $b.Name; Proc = $b.Proc; PolicyKey = $b.Pol; Id = $id; Dirs = $dirs; Unpacked = $unpacked }; $fixAr = (T 'حذف الإضافة ومنع رجوعها' 'Delete the extension and block it from coming back') }
                    else { $fix = @{ Type = 'remove_ext'; Browser = $b.Name; Proc = $b.Proc; PolicyKey = $b.Pol; Id = $id; Dirs = $dirs; Unpacked = '' }; $fixAr = (T 'حذف الإضافة (لو ما تحتاجها)' 'Delete the extension (if you don''t need it)') }
                    Add-Finding -Sev $sev -Cat browser -Title (T "إضافة مشبوهة في $($b.Name): $name" "Suspicious extension in $($b.Name): $name") -Why $why `
                        -Item ("$name  v$ver" + $NL + "id: $id" + $NL + "$($b.Name) / $profName" + $(if ($unpacked) { $NL + "folder: $unpacked" } else { '' })) `
                        -Data @{ Browser = $b.Name; Profile = $profName; Id = $id; Name = $name; Location = $loc; Permissions = $perms; Hosts = $allHostList; UpdateUrl = $updUrl; Disabled = $disabled } `
                        -Fix $fix -FixAr $fixAr
                }
            }
        }
    }

    # Firefox
    $ffIni = Join-Path $env:APPDATA 'Mozilla\Firefox\profiles.ini'
    if (Test-Path -LiteralPath $ffIni) {
        $ffProfiles = @()
        $cur = @{}
        foreach ($line in [IO.File]::ReadAllLines($ffIni)) {
            if ($line -match '^\[') { if ($cur.Path) { $ffProfiles += $cur }; $cur = @{} }
            elseif ($line -match '^Path=(.+)$') { $cur.Path = $Matches[1] }
            elseif ($line -match '^IsRelative=(\d)') { $cur.Rel = $Matches[1] }
        }
        if ($cur.Path) { $ffProfiles += $cur }
        foreach ($fp in $ffProfiles) {
            $pdir = $fp.Path -replace '/', '\'
            if ($fp.Rel -eq '1') { $pdir = Join-Path (Join-Path $env:APPDATA 'Mozilla\Firefox') $pdir }
            if (-not (Test-Path -LiteralPath $pdir)) { continue }
            $su = Read-JsonFile (Join-Path $pdir 'signedInUser.json')
            $fe = [string](DictGet (DictGet $su 'accountData') 'email')
            if ($fe) { Add-Account $fe ("Firefox - " + (Split-Path $pdir -Leaf)) 'Browser' }
            $browserInv.Add([pscustomobject][ordered]@{ Browser = 'Firefox'; Profile = (Split-Path $pdir -Leaf); ProfileName = ''; Accounts = $fe; DeveloperMode = $false })
            $ej = Read-JsonFile (Join-Path $pdir 'extensions.json')
            foreach ($ad in @(DictGet $ej 'addons')) {
                if ([string](DictGet $ad 'type') -ne 'extension') { continue }
                $loc = [string](DictGet $ad 'location')
                if ($loc -match '^app-(system|builtin)') { continue }
                $aname = [string](DictGet (DictGet $ad 'defaultLocale') 'name')
                $aid = [string](DictGet $ad 'id')
                $signed = DictGet $ad 'signedState'
                $src = [string](DictGet $ad 'sourceURI')
                # Mozilla's own add-ons (New Tab and friends) are signed as system/privileged (signedState 3 or 4)
                # and update from Mozilla servers outside the add-ons store. They are part of Firefox itself.
                $mozSigned = ($signed -ne $null -and [int]$signed -ge 3)
                $mozOwn = ($aid -match '(?i)@mozilla\.(org|com)$') -and ($signed -ne $null -and [int]$signed -ge 2) -and ((-not $src) -or $src -match '(?i)^https://([a-z0-9\-]+\.)*(mozilla\.(org|net|com)|mozaws\.net)/')
                $sev = $null; $why = ''
                if ($mozSigned -or $mozOwn) { $loc = 'mozilla-builtin' }
                if ($mozSigned -or $mozOwn) { }
                elseif ($signed -ne $null -and [int]$signed -le 0) { $sev = 'high'; $why = (T 'إضافة Firefox غير موقّعة من Mozilla. Firefox العادي ما يقبل إضافات غير موقّعة، فهذي ممكن تكون مزروعة.' 'A Firefox extension not signed by Mozilla. Normal Firefox doesn''t accept unsigned extensions, so this may be planted.') }
                elseif ($src -and $src -notmatch '(?i)addons\.mozilla\.org|addons\.cdn\.mozilla\.net') { $sev = 'medium'; $why = (T 'إضافة Firefox متركّبة من موقع غير متجر Mozilla.' 'A Firefox extension installed from a site other than the Mozilla store.') }
                $extInv.Add([pscustomobject][ordered]@{ Browser = 'Firefox'; Profile = (Split-Path $pdir -Leaf); Id = $aid; Name = $aname; Version = [string](DictGet $ad 'version'); Enabled = [bool](DictGet $ad 'active'); Location = $loc; FromStore = (-not $sev); RiskyPermissions = ''; Risk = $(if ($sev) { $sev } else { 'ok' }) })
                if ($sev) {
                    $xpi = Join-Path $pdir ("extensions\$aid.xpi")
                    $apath = [string](DictGet $ad 'path')
                    if (-not (Test-Path -LiteralPath $xpi) -and $apath -and (Test-Path -LiteralPath $apath) -and (Test-UserPath $apath)) { $xpi = $apath }
                    $fix = $null; $fixAr = (T 'حذف الإضافة' 'Delete the extension'); $adv = ''
                    if (Test-Path -LiteralPath $xpi) {
                        $ft = 'quarantine_file'; if (Test-Path -LiteralPath $xpi -PathType Container) { $ft = 'quarantine_dir' }
                        $fix = @{ Type = $ft; Path = $xpi; CloseProc = 'firefox' }
                    } else {
                        $fixAr = (T 'احذفها من Firefox نفسه' 'Delete it from Firefox itself')
                        $adv = ((T 'ملف الإضافة مو موجود في مكانه، فما أقدر أحذفه من هني. افتح هذي الصفحة في Firefox واحذفها منها:' 'The extension file isn''t in its place, so I can''t delete it from here. Open this page in Firefox and delete it there:') + $NL + '§about:addons')
                    }
                    Add-Finding -Sev $sev -Cat browser -Title (T "إضافة مشبوهة في Firefox: $aname" "Suspicious extension in Firefox: $aname") -Why $why -Advice $adv -Item ("$aname" + $NL + "id: $aid") -Fix $fix -FixAr $fixAr
                }
            }
        }
    }
} catch { Write-Err 'browsers' $_ }
$Inv.browsers = $browserInv
$Inv.extensions = $extInv

# Browser policies and external extension registrations
try {
    $polInv = New-Object System.Collections.Generic.List[object]
    $polRoots = @('HKLM:\SOFTWARE\Policies\Google\Chrome', 'HKCU:\SOFTWARE\Policies\Google\Chrome', 'HKLM:\SOFTWARE\Policies\Microsoft\Edge', 'HKCU:\SOFTWARE\Policies\Microsoft\Edge',
        'HKLM:\SOFTWARE\Policies\BraveSoftware\Brave', 'HKCU:\SOFTWARE\Policies\BraveSoftware\Brave', 'HKLM:\SOFTWARE\Policies\Chromium', 'HKCU:\SOFTWARE\Policies\Chromium',
        'HKLM:\SOFTWARE\Policies\Mozilla\Firefox', 'HKCU:\SOFTWARE\Policies\Mozilla\Firefox')
    foreach ($root in $polRoots) {
        if (-not (Test-Path -LiteralPath $root)) { continue }
        $keys = @(Get-Item -LiteralPath $root) + @(Get-ChildItem -LiteralPath $root -Recurse -ErrorAction SilentlyContinue)
        foreach ($k in $keys) {
            $nk = ConvertTo-NativeKey $k.Name
            foreach ($n in @($k.Property)) {
                $v = [string]$k.GetValue($n)
                $polInv.Add([pscustomobject][ordered]@{ Key = $k.Name; Name = $n; Value = $(if ($v.Length -gt 400) { $v.Substring(0, 400) } else { $v }) })
                if ($k.PSChildName -eq 'ExtensionInstallForcelist') {
                    Add-Finding -Sev high -Cat browser -Title (T 'إضافة مفروضة على المتصفح بالقوة (Policy)' 'An extension forced on the browser (Policy)') `
                        -Why (T 'هذا الإعداد يركّب إضافة غصب ويمنعك تشيلها. إذا أنت مو في شركة تدير جهازك، فهذا غالباً من برنامج ضار.' 'This setting installs an extension by force and stops you from removing it. If your PC isn''t managed by a company, this is usually from malware.') `
                        -Item ("$($k.Name)" + $NL + $v) -Fix @{ Type = 'remove_regvalue'; Key = $nk; Name = $n } -FixAr (T 'حذف الإضافة المفروضة' 'Delete the forced extension')
                } elseif ($n -eq 'ExtensionSettings') {
                    $es = $null; try { $es = $script:Ser.DeserializeObject($v) } catch {}
                    if ($es -is [System.Collections.IDictionary]) {
                        foreach ($eid in @($es.Keys)) {
                            $mode = [string](DictGet $es[$eid] 'installation_mode')
                            if ($mode -in 'force_installed', 'normal_installed') {
                                Add-Finding -Sev high -Cat browser -Title (T 'إضافة مفروضة على المتصفح بالقوة (Policy)' 'An extension forced on the browser (Policy)') `
                                    -Why (T 'فيه إعداد يركّب هذي الإضافة غصب. إذا أنت مو في شركة تدير جهازك، فهذا غالباً من برنامج ضار.' 'A setting installs this extension by force. If your PC isn''t managed by a company, this is usually from malware.') `
                                    -Item ("$($k.Name)" + $NL + "$eid ($mode)") -Fix @{ Type = 'remove_ext_setting'; Key = $nk; Id = $eid } -FixAr (T 'حذف الإضافة المفروضة' 'Delete the forced extension')
                            }
                        }
                    }
                } elseif ($n -match '^(ProxyMode|ProxyServer|ProxyPacUrl|ProxySettings|ProxyServerMode)$') {
                    Add-Finding -Sev high -Cat browser -Title (T 'المتصفح مجبور يمر على خادم وسيط (Proxy)' 'The browser is forced through a proxy') `
                        -Why (T 'كل تصفحك ممكن يمر على جهاز ثاني يقدر يشوفه أو يغيّره. هذا من أخطر الإعدادات إذا ما حطيته أنت.' 'All your browsing may pass through another computer that can see or change it. This is one of the most dangerous settings if you didn''t set it.') `
                        -Item "$($k.Name)\$n = $v" -Fix @{ Type = 'remove_regvalue'; Key = $nk; Name = $n } -FixAr (T 'حذف الإعداد' 'Delete the setting')
                } elseif ($n -match '^(HomepageLocation|NewTabPageLocation|DefaultSearchProviderSearchURL|DefaultSearchProviderName|DefaultSearchProviderEnabled)$' -or $k.PSChildName -eq 'RestoreOnStartupURLs') {
                    Add-Finding -Sev medium -Cat browser -Title (T 'صفحة البداية أو محرك البحث مفروض على المتصفح' 'The start page or search engine is forced on the browser') `
                        -Why (T 'فيه إعداد يغيّر صفحة البداية أو محرك البحث ويمنعك تغيّره. هذي حركة برامج "خاطف المتصفح".' 'A setting changes the start page or search engine and stops you from changing it. This is what "browser hijacker" programs do.') `
                        -Item "$($k.Name)\$n = $v" -Fix @{ Type = 'remove_regvalue'; Key = $nk; Name = $n } -FixAr (T 'حذف الإعداد' 'Delete the setting')
                } elseif ($n -eq 'DeveloperToolsAvailability' -and $v -eq '2') {
                    Add-Finding -Sev medium -Cat browser -Title (T 'أدوات المطوّر مقفولة في المتصفح' 'Developer tools are locked in the browser') `
                        -Why (T 'بعض البرامج الضارة تقفل أدوات المطوّر عشان ما تقدر تكشفها.' 'Some malware locks developer tools so you can''t catch it.') `
                        -Item "$($k.Name)\$n = $v" -Fix @{ Type = 'remove_regvalue'; Key = $nk; Name = $n } -FixAr (T 'حذف الإعداد' 'Delete the setting')
                }
            }
        }
    }
    $Inv.browserPolicies = $polInv

    foreach ($root in @('HKLM:\SOFTWARE\Google\Chrome\Extensions', 'HKLM:\SOFTWARE\WOW6432Node\Google\Chrome\Extensions', 'HKCU:\SOFTWARE\Google\Chrome\Extensions',
            'HKLM:\SOFTWARE\Microsoft\Edge\Extensions', 'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Edge\Extensions', 'HKCU:\SOFTWARE\Microsoft\Edge\Extensions',
            'HKLM:\SOFTWARE\BraveSoftware\Brave-Browser\Extensions', 'HKLM:\SOFTWARE\WOW6432Node\BraveSoftware\Brave-Browser\Extensions', 'HKCU:\SOFTWARE\BraveSoftware\Brave-Browser\Extensions')) {
        foreach ($e in @(Get-ChildItem -LiteralPath $root -ErrorAction SilentlyContinue)) {
            $eu = [string]$e.GetValue('update_url'); $ep = [string]$e.GetValue('path')
            $sev = 'medium'; $why = (T 'برنامج في جهازك سجّل إضافة عشان تنضاف للمتصفح تلقائياً، من ملف موجود في جهازك.' 'A program on your PC registered an extension to be added to the browser automatically, from a file on your PC.')
            if ($KnownBadExt.ContainsKey($e.PSChildName)) { $sev = 'critical'; $why = (T 'تسجيل تلقائي لإضافة معروفة إنها ضارة: ' 'Automatic registration of an extension known to be harmful: ') + $KnownBadExt[$e.PSChildName] }
            elseif ($eu -match '(?i)clients2\.google\.com|edge\.microsoft\.com' -or (-not $eu -and -not $ep) -or $TrustedExt -contains $e.PSChildName) { continue }   # store extension suggested by an installed app (Google Drive, Claude...)
            elseif ($ep -match '(?i)^[a-z]:\\program files') { $sev = 'low'; $why = (T 'برنامج مثبت في جهازك (مثل برنامج التنزيل IDM) سجّل إضافته عشان تنضاف للمتصفح. إذا تعرف البرنامج، عادي.' 'A program installed on your PC (like the IDM downloader) registered its extension to be added to the browser. If you know the program, it''s fine.') }
            Add-Finding -Sev $sev -Cat browser -Title (T 'إضافة تنضاف للمتصفح تلقائياً من الريجستري' 'An extension added to the browser automatically from the registry') -Why $why `
                -Item ($e.Name + $NL + 'update_url=' + [string]$e.GetValue('update_url') + ' path=' + [string]$e.GetValue('path')) `
                -Fix @{ Type = 'remove_regkey'; Key = (ConvertTo-NativeKey $e.Name) } -FixAr (T 'حذف التسجيل' 'Delete the registration')
        }
    }
} catch { Write-Err 'browser_policies' $_ }

# =============================================================================================
# 7. Shortcuts (browser shortcuts with hidden arguments)
# =============================================================================================
Step 7 (T 'اختصارات المتصفحات' 'Browser shortcuts')
try {
    $lnkInv = New-Object System.Collections.Generic.List[object]
    $lnkRoots = @((Join-Path $env:USERPROFILE 'Desktop'), (Join-Path $env:PUBLIC 'Desktop'), (Join-Path $env:APPDATA 'Microsoft\Windows\Start Menu'),
        (Join-Path $env:ProgramData 'Microsoft\Windows\Start Menu'), (Join-Path $env:APPDATA 'Microsoft\Internet Explorer\Quick Launch'), (Get-KnownFolder 'Desktop')) | Select-Object -Unique
    $browserTargetRx = '(?i)\\(chrome|msedge|brave|vivaldi|firefox|browser|chromium)\.exe$|opera[^\\]*\\(launcher|opera)\.exe$'
    foreach ($r in $lnkRoots) {
        if (-not $r -or -not (Test-Path -LiteralPath $r)) { continue }
        foreach ($f in @(Get-ChildItem -LiteralPath $r -Recurse -Depth 4 -Filter *.lnk -Force -ErrorAction SilentlyContinue)) {
            try { $s = $wsh.CreateShortcut($f.FullName) } catch { continue }
            $t = [string]$s.TargetPath; $a = [string]$s.Arguments
            $base = [IO.Path]::GetFileNameWithoutExtension($f.Name)
            if ($t -match $browserTargetRx) {
                $lnkInv.Add([pscustomobject][ordered]@{ Shortcut = $f.FullName; Target = $t; Arguments = $a })
                if ($a -match '(?i)--load-extension|--remote-debugging|--disable-extensions-except|--headless') {
                    Add-Finding -Sev critical -Cat shortcut -Title (T 'اختصار متصفح معدّل يحمّل شي مخفي' 'A changed browser shortcut that loads something hidden') `
                        -Why (T 'الاختصار اللي تفتح منه المتصفح فيه أمر مخفي يحمّل إضافة أو يفتح باب للتحكم بالمتصفح. هذي طريقة معروفة لسرقة الحسابات.' 'The shortcut you open the browser from has a hidden command that loads an extension or opens a door to control the browser. This is a known way to steal accounts.') `
                        -Item ($f.FullName + $NL + "$t $a") -Fix @{ Type = 'fix_lnk'; Path = $f.FullName } -FixAr (T 'تنظيف الاختصار' 'Clean the shortcut')
                } elseif ($a -match '(?i)https?://') {
                    Add-Finding -Sev medium -Cat shortcut -Title (T 'اختصار متصفح يفتح موقع معيّن غصب' 'A browser shortcut that forces a certain website') `
                        -Why (T 'الاختصار مضبوط يفتح موقع معيّن كل مرة. هذي حركة برامج "خاطف المتصفح"، إلا إذا أنت ضبطته.' 'The shortcut is set to open a certain website every time. This is what "browser hijacker" programs do, unless you set it.') `
                        -Item ($f.FullName + $NL + "$t $a") -Fix @{ Type = 'fix_lnk'; Path = $f.FullName } -FixAr (T 'تنظيف الاختصار' 'Clean the shortcut')
                }
            } elseif ($base -match '(?i)^(google chrome|chrome|microsoft edge|edge|brave|opera|opera gx|firefox|vivaldi)$' -and $t -match '(?i)\\(cmd|powershell|pwsh|wscript|cscript|mshta|rundll32)\.exe$') {
                Add-Finding -Sev critical -Cat shortcut -Title (T 'اختصار باسم متصفح يشغّل شي ثاني' 'A shortcut named like a browser that runs something else') `
                    -Why (T 'الاختصار اسمه اسم متصفح، بس يشغّل أداة أوامر من Windows. هذا تمويه معروف عند البرامج الضارة.' 'The shortcut has a browser''s name but runs a Windows command tool. This is a known malware disguise.') `
                    -Item ($f.FullName + $NL + "$t $a") -Fix @{ Type = 'quarantine_file'; Path = $f.FullName } -FixAr (T 'نقل الاختصار للحجر' 'Move the shortcut to quarantine')
            }
        }
    }
    $Inv.browserShortcuts = $lnkInv
} catch { Write-Err 'shortcuts' $_ }

# =============================================================================================
# 8. Game launchers and Discord
# =============================================================================================
Step 8 (T 'لانشرات الألعاب و Discord' 'Game launchers and Discord')
$Uninst = Get-UninstallEntries
try {
    $gameInv = New-Object System.Collections.Generic.List[object]
    # ---- Discord (token-stealer injection check) ----
    foreach ($flavor in @('Discord', 'DiscordPTB', 'DiscordCanary', 'DiscordDevelopment')) {
        $base = Join-Path $env:LOCALAPPDATA $flavor
        if (-not (Test-Path -LiteralPath $base)) { continue }
        $apps = @(Get-ChildItem -LiteralPath $base -Directory -Filter 'app-*' -ErrorAction SilentlyContinue | Sort-Object Name -Descending)
        foreach ($app in $apps) {
            $exe = Get-ChildItem -LiteralPath $app.FullName -Filter 'Discord*.exe' -File -ErrorAction SilentlyContinue | Select-Object -First 1
            $sg = $null; if ($exe) { $sg = Get-FileSig $exe.FullName }
            $state = 'clean'
            foreach ($cd in @(Get-ChildItem -LiteralPath (Join-Path $app.FullName 'modules') -Directory -Filter 'discord_desktop_core-*' -ErrorAction SilentlyContinue)) {
                $coreDir = Join-Path $cd.FullName 'discord_desktop_core'
                $idx = Join-Path $coreDir 'index.js'
                if (Test-Path -LiteralPath $idx) {
                    $txt = ''; try { $txt = [IO.File]::ReadAllText($idx).Trim() } catch {}
                    if ($txt -ne "module.exports = require('./core.asar');" -and $txt -ne 'module.exports = require("./core.asar");') {
                        $state = 'INJECTED'
                        Add-Finding -Sev critical -Cat games -Title (T "$flavor معدّل لسرقة حسابك" "$flavor changed to steal your account") `
                            -Why ((T 'ملف أساسي في Discord انضاف له كود. هذي أشهر طريقة لسرقة حسابات Discord: الكود يرسل رمز دخولك للمخترق كل ما تفتح Discord.' 'Code was added to a core Discord file. This is the most common way Discord accounts get stolen: the code sends your login token to the attacker every time you open Discord.') + $NL + (T 'بعد الإصلاح لازم تطلع من Discord كامل وترجع تفتحه، وتغيّر كلمة سر Discord.' 'After the fix you must fully quit Discord and open it again, and change your Discord password.')) `
                            -Advice ((T 'بعد الإصلاح: غيّر كلمة سر Discord من الإعدادات، وهذا يطلّع المخترق من حسابك.' 'After the fix: change your Discord password in its settings, which kicks the attacker out of your account.') + $NL + '§User Settings > My Account > Change Password') `
                            -Item ($idx + $NL + 'size: ' + $txt.Length + ' chars') -Data @{ Path = $idx; Preview = $txt.Substring(0, [Math]::Min(300, $txt.Length)) } `
                            -Fix @{ Type = 'discord_core'; Path = $idx } -FixAr (T 'إرجاع الملف الأصلي' 'Put the original file back')
                    }
                    $extra = @(Get-ChildItem -LiteralPath $coreDir -Force -ErrorAction SilentlyContinue | Where-Object { $_.Name -notin @('index.js', 'core.asar', 'package.json') })
                    # Discord unpacks its tray / badge icons into an 'app' folder; that is normal if it holds only images.
                    $extra = @($extra | Where-Object {
                            -not ($_.PSIsContainer -and $_.Name -eq 'app' -and
                                @(Get-ChildItem -LiteralPath $_.FullName -Recurse -File -Force -ErrorAction SilentlyContinue | Where-Object { $_.Extension -notmatch '(?i)^\.(png|ico|svg|jpg|gif|webp)$' }).Count -eq 0)
                        })
                    if ($extra.Count) {
                        Add-Finding -Sev medium -Cat games -Title (T "ملفات زيادة داخل ملفات $flavor الأساسية" "Extra files inside the core $flavor files") `
                            -Why (T 'مجلد Discord الأساسي المفروض فيه 3 ملفات بس. أي ملف زيادة ممكن يكون كود مزروع.' 'The core Discord folder should have only 3 files. Any extra file may be planted code.') `
                            -Item ($coreDir + $NL + (($extra | ForEach-Object { $_.Name }) -join ', ')) -Data @{ Folder = $coreDir; Extra = @($extra | ForEach-Object { $_.Name }) }
                    }
                }
            }
            if (Test-Path -LiteralPath (Join-Path $app.FullName 'resources\_app.asar')) {
                Add-Finding -Sev low -Cat games -Title (T "$flavor معدّل بأداة مود (مثل Vencord)" "$flavor changed with a mod tool (like Vencord)") `
                    -Why (T 'أدوات تعديل Discord مو ضارة بالضرورة، بس تخالف شروط Discord، والنسخ المزيفة منها تسرق الحسابات.' 'Discord mod tools aren''t necessarily harmful, but they break Discord''s terms, and fake copies of them steal accounts.') -Item $app.FullName
            }
            $gameInv.Add([pscustomobject][ordered]@{ Name = "$flavor ($($app.Name))"; Path = $(if ($exe) { $exe.FullName } else { '' }); Signed = $(if ($sg) { $sg.Signed } else { $null }); Signer = $(if ($sg) { $sg.Signer } else { '' }); Status = $state })
            if ($sg -and -not $sg.Signed) {
                Add-Finding -Sev high -Cat games -Title (T "ملف $flavor غير موقّع" "Unsigned $flavor file") -Why (T 'برنامج Discord الأصلي موقّع من شركة Discord. ملف غير موقّع يعني ممكن يكون معدّل أو مزيّف.' 'The real Discord app is signed by Discord. An unsigned file means it may be changed or fake.') `
                    -Advice (T 'احذف Discord ونزّله من جديد من الموقع الرسمي discord.com' 'Uninstall Discord and download it again from the official site discord.com') -Item $exe.FullName
            }
            break   # only the newest app-* folder is used by Discord
        }
    }
    if (Test-Path -LiteralPath (Join-Path $env:APPDATA 'BetterDiscord')) {
        Add-Finding -Sev low -Cat games -Title (T 'BetterDiscord موجود' 'BetterDiscord is installed') -Why (T 'أداة تعديل لـ Discord. مو ضارة بالضرورة، بس الإضافات والثيمات اللي تنزلها لها ممكن تسرق الحساب.' 'A Discord mod tool. Not necessarily harmful, but the plugins and themes you download for it can steal your account.') -Item (Join-Path $env:APPDATA 'BetterDiscord')
    }

    # ---- Launchers: is the launcher file genuine (signed by the right company)? ----
    $steamExe = [string](Get-RegValueSafe 'HKCU:\Software\Valve\Steam' 'SteamExe')
    $steamPath = [string](Get-RegValueSafe 'HKCU:\Software\Valve\Steam' 'SteamPath')
    $launchers = @(
        @{ Name = 'Steam'; Signer = 'Valve'; Exe = 'steam.exe'; Paths = @(($steamExe -replace '/', '\'), "${env:ProgramFiles(x86)}\Steam\steam.exe"); Uninst = '^Steam$'; Sub = @('steam.exe') },
        @{ Name = 'Epic Games Launcher'; Signer = 'Epic Games'; Exe = 'EpicGamesLauncher.exe'; Paths = @("${env:ProgramFiles(x86)}\Epic Games\Launcher\Portal\Binaries\Win64\EpicGamesLauncher.exe"); Uninst = 'Epic Games Launcher'; Sub = @('Launcher\Portal\Binaries\Win64\EpicGamesLauncher.exe', 'Portal\Binaries\Win64\EpicGamesLauncher.exe') },
        @{ Name = 'EA app'; Signer = 'Electronic Arts'; Exe = 'EADesktop.exe'; Paths = @("$env:ProgramFiles\Electronic Arts\EA Desktop\EA Desktop\EADesktop.exe"); Uninst = '^EA app$|^EA$'; Sub = @('EA Desktop\EADesktop.exe', 'EADesktop.exe') },
        @{ Name = 'Battle.net'; Signer = 'Blizzard'; Exe = 'Battle.net.exe'; Paths = @("${env:ProgramFiles(x86)}\Battle.net\Battle.net Launcher.exe", "${env:ProgramFiles(x86)}\Battle.net\Battle.net.exe"); Uninst = '^Battle\.net$'; Sub = @('Battle.net Launcher.exe') },
        @{ Name = 'Ubisoft Connect'; Signer = 'Ubisoft'; Exe = 'UbisoftConnect.exe'; Paths = @("${env:ProgramFiles(x86)}\Ubisoft\Ubisoft Game Launcher\UbisoftConnect.exe", "${env:ProgramFiles(x86)}\Ubisoft\Ubisoft Game Launcher\upc.exe"); Uninst = 'Ubisoft Connect|Uplay'; Sub = @('UbisoftConnect.exe', 'upc.exe') },
        @{ Name = 'Riot Client'; Signer = 'Riot Games'; Exe = 'RiotClientServices.exe'; Paths = @('C:\Riot Games\Riot Client\RiotClientServices.exe'); Uninst = '^Riot Client$'; Sub = @('Riot Client\RiotClientServices.exe') },
        @{ Name = 'Rockstar Games Launcher'; Signer = 'Rockstar|Take-Two'; Exe = 'Launcher.exe'; Paths = @("$env:ProgramFiles\Rockstar Games\Launcher\Launcher.exe"); Uninst = 'Rockstar Games Launcher'; Sub = @('Launcher.exe') },
        @{ Name = 'GOG Galaxy'; Signer = 'GOG'; Exe = 'GalaxyClient.exe'; Paths = @("${env:ProgramFiles(x86)}\GOG Galaxy\GalaxyClient.exe"); Uninst = 'GOG GALAXY'; Sub = @('GalaxyClient.exe') },
        @{ Name = 'BSG Launcher (Escape from Tarkov)'; Signer = 'Battlestate'; Exe = 'BsgLauncher.exe'; Paths = @(); Uninst = 'BsgLauncher|Battlestate Games Launcher'; Sub = @('BsgLauncher.exe') }
    )
    foreach ($l in $launchers) {
        $cands = New-Object System.Collections.Generic.List[string]
        foreach ($p in $l.Paths) { if ($p) { $cands.Add($p) } }
        foreach ($u in @($Uninst | Where-Object { $_.Name -match $l.Uninst })) {
            if ($u.InstallLocation) { foreach ($s in $l.Sub) { $cands.Add((Join-Path $u.InstallLocation $s)) } }
            if ($u.DisplayIcon) { $di = ($u.DisplayIcon -split ',')[0].Trim('"'); if ($di -match '(?i)\.exe$' -and (Split-Path $di -Leaf) -ieq $l.Exe) { $cands.Add($di) } }
        }
        foreach ($p in $Procs) { if ([string]$p.Name -ieq $l.Exe -and $p.ExecutablePath) { $cands.Add([string]$p.ExecutablePath) } }
        $found = $null
        foreach ($c in $cands) { if ($c -and (Test-Path -LiteralPath $c -PathType Leaf)) { $found = $c; break } }
        if (-not $found) { continue }
        $sg = Get-FileSig $found
        $match = ($sg.Signer -match ('(?i)' + $l.Signer))
        $gameInv.Add([pscustomobject][ordered]@{ Name = $l.Name; Path = $found; Signed = $sg.Signed; Signer = $sg.Signer; Status = $(if (-not $sg.Signed) { 'NOT SIGNED' } elseif (-not $match) { 'signer differs' } else { 'genuine' }) })
        if (-not $sg.Signed) {
            Add-Finding -Sev high -Cat games -Title (T "ملف $($l.Name) مو أصلي أو معدّل" "The $($l.Name) file isn't genuine or was changed") `
                -Why (T "برنامج $($l.Name) الأصلي يكون موقّع من الشركة. هذا الملف غير موقّع أو توقيعه مكسور، يعني ممكن يكون معدّل أو مزيّف." "The real $($l.Name) is signed by its company. This file is unsigned or its signature is broken, so it may be changed or fake.") `
                -Advice (T 'احذف البرنامج ونزّله من جديد من موقعه الرسمي.' 'Uninstall the program and download it again from its official site.') -Item ($found + $NL + "signature: $($sg.Status)")
        } elseif (-not $match) {
            Add-Finding -Sev low -Cat games -Title (T "ملف $($l.Name) موقّع من شركة غير متوقعة" "The $($l.Name) file is signed by an unexpected company") `
                -Why (T 'الملف موقّع، بس من شركة غير الشركة المتوقعة. غالباً عادي (شركة تابعة)، بس للعلم.' 'The file is signed, but by a company other than the expected one. Usually fine (a related company), just so you know.') -Item ($found + $NL + "signer: $($sg.Signer)")
        }
    }

    # ---- Steam accounts ----
    if ($steamPath) {
        $lu = Join-Path ($steamPath -replace '/', '\') 'config\loginusers.vdf'
        if (Test-Path -LiteralPath $lu) {
            $txt = [IO.File]::ReadAllText($lu)
            foreach ($m in [regex]::Matches($txt, '"(7656\d{13})"\s*\{([^}]*)\}')) {
                $blk = $m.Groups[2].Value
                $acc = ''; $per = ''
                if ($blk -match '"AccountName"\s+"([^"]*)"') { $acc = $Matches[1] }
                if ($blk -match '"PersonaName"\s+"([^"]*)"') { $per = $Matches[1] }
                Add-Account ("$acc ($per)") 'Steam' 'Steam'
            }
        }
    }
    # ---- Battle.net saved accounts ----
    $bnc = Read-JsonFile (Join-Path $env:APPDATA 'Battle.net\Battle.net.config')
    $saved = [string](DictGet (DictGet $bnc 'Client') 'SavedAccountNames')
    foreach ($a in ($saved -split ',')) { if ($a.Trim()) { Add-Account $a.Trim() 'Battle.net' 'Battle.net' } }
    # ---- Emails stored in launcher settings (only e-mail addresses are read; tokens are never read) ----
    $emailRx = '[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}'
    foreach ($pair in @(@{ Dir = (Join-Path $env:APPDATA 'Battlestate Games\BsgLauncher'); Type = 'Battlestate (Tarkov)' }, @{ Dir = (Join-Path $env:LOCALAPPDATA 'EpicGamesLauncher\Saved\Config'); Type = 'Epic Games' })) {
        if (-not (Test-Path -LiteralPath $pair.Dir)) { continue }
        foreach ($f in @(Get-ChildItem -LiteralPath $pair.Dir -Recurse -Depth 2 -File -ErrorAction SilentlyContinue | Where-Object { $_.Length -lt 2MB -and $_.Extension -match '(?i)^(\.json|\.ini|\.cfg|)$' })) {
            try { $t = [IO.File]::ReadAllText($f.FullName) } catch { continue }
            foreach ($m in [regex]::Matches($t, $emailRx)) { if ($m.Value -notmatch '(?i)@(battlestategames|escapefromtarkov|epicgames|unrealengine)\.') { Add-Account $m.Value $pair.Type $pair.Type } }
        }
    }
    $Inv.games = $gameInv
} catch { Write-Err 'games' $_ }

# =============================================================================================
# 9. Accounts & e-mail programs on this PC (names only, never passwords)
# =============================================================================================
Step 9 (T 'الحسابات والإيميلات الموجودة في الجهاز' 'Accounts and emails on the PC')
try {
    foreach ($k in @(Get-ChildItem -LiteralPath 'HKCU:\Software\Microsoft\IdentityCRL\StoredIdentities' -ErrorAction SilentlyContinue)) { Add-Account $k.PSChildName 'Windows (Microsoft account)' 'Microsoft' }
    foreach ($k in @(Get-ChildItem -LiteralPath 'HKCU:\Software\Microsoft\IdentityCRL\UserExtendedProperties' -ErrorAction SilentlyContinue)) { Add-Account $k.PSChildName 'Windows (Microsoft account)' 'Microsoft' }
    foreach ($k in @(Get-ChildItem -LiteralPath 'HKCU:\Software\Microsoft\Office\16.0\Common\Identity\Identities' -ErrorAction SilentlyContinue)) {
        $e = [string]$k.GetValue('EmailAddress'); if ($e) { Add-Account $e 'Microsoft Office / Outlook' 'Microsoft' }
    }
    $olRoot = 'HKCU:\Software\Microsoft\Office\16.0\Outlook\Profiles'
    foreach ($k in @(Get-ChildItem -LiteralPath $olRoot -Recurse -ErrorAction SilentlyContinue | Where-Object { $_.Property -contains 'Account Name' })) {
        $raw = $k.GetValue('Account Name')
        $name = ''; if ($raw -is [byte[]]) { $name = [Text.Encoding]::Unicode.GetString($raw).Trim([char]0) } else { $name = [string]$raw }
        if ($name -match '@') { Add-Account $name 'Outlook (classic)' 'Mail' }
    }
    $tb = Join-Path $env:APPDATA 'Thunderbird\Profiles'
    foreach ($pj in @(Get-ChildItem -LiteralPath $tb -Recurse -Depth 1 -Filter 'prefs.js' -ErrorAction SilentlyContinue)) {
        foreach ($m in [regex]::Matches([IO.File]::ReadAllText($pj.FullName), 'mail\.identity\.id\d+\.useremail",\s*"([^"]+)"')) { Add-Account $m.Groups[1].Value 'Thunderbird' 'Mail' }
    }
    # Credential Manager: names of saved logins only
    $credTargets = New-Object System.Collections.Generic.List[object]
    $cur = $null
    foreach ($line in @(& cmdkey.exe /list 2>$null)) {
        if ($line -match '^\s*Target:\s*(.+)$') { $cur = [ordered]@{ Target = $Matches[1].Trim(); User = '' }; $credTargets.Add($cur) }
        elseif ($line -match '^\s*User:\s*(.+)$' -and $cur) { $cur.User = $Matches[1].Trim() }
    }
    foreach ($c in $credTargets) { if ($c.User -match '@') { Add-Account $c.User 'Windows Credential Manager' 'Saved login' } }
    $Inv.credentialManager = $credTargets
    $Inv.mailPrograms = @($Uninst | Where-Object { $_.Name -match '(?i)outlook|thunderbird|canary mail|em client|mailbird|spark|postbox|windows mail' } | ForEach-Object { $_.Name } | Select-Object -Unique)
} catch { Write-Err 'accounts' $_ }
$Inv.accounts = $Accounts

# =============================================================================================
# 10. Installed programs
# =============================================================================================
Step 10 (T 'البرامج المثبتة' 'Installed programs')
try {
    $RxBad = '(?i)(tuxler|syner\s*integration|sare\s*level|segurazo|wave\s*browser|wavesor|onelaunch|webnavigator|shift\s*browser|pc\s*app\s*store|bytefence|reimage|restoro|search\s*baron|kmspico|kms\s*auto|mypc\s*backup)'
    $RxProxyware = '(?i)(honeygain|pawns\.app|^pawns|iproyal|earnapp|peer2profit|packetstream|repocket|traffmonetizer|bitping|hola\s*vpn|^hola\b|urban\s*vpn|1clickvpn)'
    $RxPup = '(?i)(driverpack|driver\s*booster|driver\s*easy|driver\s*support|advanced\s*systemcare|smart\s*game\s*booster|wise\s*game\s*booster|game\s*fire|pc\s*optimizer|slimware|360\s*total\s*security|baidu|opera\s*browser\s*assistant|format\s*factory|utorrent|bittorrent|avast\s*secure\s*browser|avg\s*secure\s*browser|ccleaner\s*browser)'
    $RxRemote = '(?i)(anydesk|teamviewer|rustdesk|screenconnect|connectwise\s*control|splashtop|atera|netsupport|radmin|ultravnc|tightvnc|realvnc|vnc\s*server|ammyy|supremo|logmein|remote\s*utilities|meshagent|mesh\s*agent|dwservice|zoho\s*assist|getscreen|aeroadmin|chrome\s*remote\s*desktop)'
    $RxCheat = '(?i)(cheat\s*engine|wemod|artmoney|extreme\s*injector|fling\s*trainer|plitch|process\s*hacker)'
    $progInv = New-Object System.Collections.Generic.List[object]
    foreach ($u in $Uninst) {
        $tag = ''
        if ($u.Name -match '(?i)smile\s*booster') { $tag = 'own app' }
        elseif ($u.Name -match $RxBad -or $u.Publisher -match $RxBad) { $tag = 'malware/adware' }
        elseif ($u.Name -match $RxProxyware -or $u.Publisher -match $RxProxyware) { $tag = 'proxyware' }
        elseif ($u.Name -match $RxRemote) { $tag = 'remote access' }
        elseif ($u.Name -match $RxPup -or $u.Publisher -match $RxPup) { $tag = 'unwanted' }
        elseif ($u.Name -match $RxCheat) { $tag = 'cheat tool' }
        $installed = ''
        if ($u.InstallDate -match '^\d{8}$') { try { $installed = [datetime]::ParseExact($u.InstallDate, 'yyyyMMdd', $null).ToString('yyyy-MM-dd') } catch {} }
        $progInv.Add([pscustomobject][ordered]@{ Name = $u.Name; Version = $u.Version; Publisher = $u.Publisher; Installed = $installed; Scope = $u.Scope; Tag = $tag })
        $fix = @{ Type = 'uninstall_program'; Name = $u.Name; UninstallString = $u.UninstallString; QuietUninstallString = $u.QuietUninstallString; KeyName = $u.KeyName }
        $item = $u.Name + ' ' + $u.Version + $NL + 'publisher: ' + $u.Publisher
        switch ($tag) {
            'malware/adware' { Add-Finding -Sev high -Cat programs -Title (T "برنامج ضار أو إعلاني: $($u.Name)" "Malware or adware: $($u.Name)") -Why (T 'هذا البرنامج معروف إنه ضار أو إنه ينزل برامج وإعلانات بدون إذن.' 'This program is known to be harmful or to install programs and ads without permission.') -Item $item -Fix $fix -FixAr (T 'إلغاء التثبيت' 'Uninstall') }
            'proxyware' { Add-Finding -Sev high -Cat programs -Title (T "برنامج يشارك إنترنتك مع غرباء: $($u.Name)" "A program that shares your internet with strangers: $($u.Name)") -Why (T 'هذا النوع (مثل Tuxler اللي مسحناه) يخلي ناس ثانيين يستخدمون إنترنتك وعنوانك. لو أحد سوّى شي غلط من خلاله، يطلع باسمك.' 'This type (like Tuxler, which we removed) lets other people use your internet and your address. If someone does something wrong through it, it shows up under your name.') -Item $item -Fix $fix -FixAr (T 'إلغاء التثبيت' 'Uninstall') }
            'remote access' { Add-Finding -Sev medium -Cat remote -Title (T "برنامج تحكم عن بعد: $($u.Name)" "Remote-control program: $($u.Name)") -Why (T 'هذا البرنامج يسمح لأحد يتحكم بجهازك من بعيد. إذا أنت تستخدمه وتعرفه، خله. إذا ما تعرف ليش موجود، احذفه.' 'This program lets someone control your PC from far away. If you use it and know it, keep it. If you don''t know why it''s there, remove it.') -Item $item -Fix $fix -FixAr (T 'إلغاء التثبيت' 'Uninstall') }
            'unwanted' { Add-Finding -Sev medium -Cat programs -Title (T "برنامج غير مرغوب فيه: $($u.Name)" "Unwanted program: $($u.Name)") -Why (T 'مو فيروس، بس معروف إنه ينزل برامج إضافية أو إعلانات، أو يسوي تغييرات ما تحتاجها.' 'Not a virus, but known to install extra programs or ads, or make changes you don''t need.') -Item $item -Fix $fix -FixAr (T 'إلغاء التثبيت' 'Uninstall') }
            'cheat tool' { Add-Finding -Sev low -Cat programs -Title (T "أداة تعديل ألعاب: $($u.Name)" "Game modding tool: $($u.Name)") -Why (T 'هذي الأدوات ممكن تسبب باند في الألعاب اللي عليها حماية ضد الغش (مثل تركوف). وبعضها ينزل برامج إضافية مع التثبيت.' 'These tools can get you banned in games with anti-cheat (like Tarkov). Some also install extra programs during setup.') -Item $item -Fix $fix -FixAr (T 'إلغاء التثبيت' 'Uninstall') }
        }
    }
    $Inv.programs = $progInv
    $Inv.recentPrograms = @($progInv | Where-Object { $_.Installed -and ([datetime]$_.Installed) -ge $Since30 })
    # running remote tools (portable ones)
    foreach ($p in $Procs) {
        if ([string]$p.Name -match $RxRemote -or [string]$p.ExecutablePath -match '(?i)\\(anydesk|rustdesk|teamviewer)[^\\]*\.exe$') {
            Add-Finding -Sev medium -Cat remote -Title (T "برنامج تحكم عن بعد شغال الحين: $($p.Name)" "Remote-control program running now: $($p.Name)") `
                -Why (T 'برنامج يسمح لأحد يتحكم بجهازك شغال الحين. إذا ما تعرف ليش شغال، اعتبره خطير.' 'A program that lets someone control your PC is running now. If you don''t know why it''s running, treat it as dangerous.') -Item ([string]$p.ExecutablePath)
        }
    }
} catch { Write-Err 'programs' $_ }

# =============================================================================================
# 11. Suspicious files (last 30 days, user folders)
# =============================================================================================
Step 11 (T 'الملفات المشبوهة في مجلدات المستخدم' 'Suspicious files in user folders')
# Scripts the owner uses on purpose. Each one is accepted only when its content matches what it should be,
# so a different file that just borrows the name is still checked like any other.
function Test-KnownSafeScript($fi) {
    try {
        # Tarkov Pilot: the Tarkov Market website's script for the live map. A launcher writes it to %TEMP% each time it starts.
        # It only reads the game's screenshots and log files and talks to tarkov-market.com.
        if ($fi.Name -ieq 'TarkovPilot-run.ps1' -and $fi.DirectoryName -ieq ([IO.Path]::GetFullPath($env:TEMP).TrimEnd('\')) -and $fi.Length -lt 64KB) {
            $t = [IO.File]::ReadAllText($fi.FullName)
            if ($t -notmatch 'https://tarkov-market\.com/api/be/pilot/script/webhook') { return $false }
            foreach ($m in [regex]::Matches($t, '(?i)https?://[^\s"''`]+')) { if ($m.Value -notmatch '(?i)^https://tarkov-market\.com/') { return $false } }
            if ($t -match '(?i)Invoke-Expression|\biex\b|DownloadString|DownloadFile|Invoke-WebRequest|Start-BitsTransfer|Net\.WebClient|Start-Process|FromBase64String|-enc(odedcommand)?\b|Add-MpPreference|Set-MpPreference|Register-ScheduledTask|schtasks|Set-ItemProperty|New-ItemProperty|reg(\.exe)?\s+add|\.exe\b') { return $false }
            return $true
        }
    } catch {}
    return $false
}
# Uninstallers made with NSIS (a very common free installer maker) copy themselves to %TEMP%\~nsu*.tmp\
# (as Un.exe, Un_A.exe or the older Au_.exe) and run from there, so they can delete their own original file.
# These copies are often left behind after a program is removed or updated. A file counts as one only when
# everything matches: the name, the ~nsu folder sitting right inside a temp folder, a normal size, and the
# NSIS mark inside the file. Anything else is checked like any other file.
function Test-NsisUninstallCopy($fi) {
    try {
        if ($fi.Name -notmatch '^(Un|Un_[A-Z]|[A-Z]u_)\.exe$') { return $false }
        if ($fi.Directory.Name -notmatch '^~nsu[0-9A-Z]{0,2}\.tmp$') { return $false }
        $parent = $fi.Directory.Parent.FullName.TrimEnd('\')
        $temps = @($env:TEMP, $env:TMP, [IO.Path]::GetTempPath(), (Join-Path $env:LOCALAPPDATA 'Temp'), (Join-Path $env:SystemRoot 'Temp')) |
            Where-Object { $_ } | ForEach-Object { [IO.Path]::GetFullPath($_).TrimEnd('\') }
        if ($temps -notcontains $parent) { return $false }
        if ($fi.Length -lt 20KB -or $fi.Length -gt 20MB) { return $false }
        $text = [Text.Encoding]::GetEncoding(28591).GetString([IO.File]::ReadAllBytes($fi.FullName))
        return ($text.IndexOf('NullsoftInst', [StringComparison]::Ordinal) -ge 0)
    } catch {}
    return $false
}
try {
    $peRx = '(?i)\.(exe|scr|com|pif|cpl|dll)$'
    $scriptRx = '(?i)\.(vbs|vbe|js|jse|wsf|hta|ps1|bat|cmd|jar)$'
    $allRx = '(?i)\.(exe|scr|com|pif|cpl|dll|msi|vbs|vbe|js|jse|wsf|hta|ps1|bat|cmd|jar)$'
    $dblRx = '(?i)\.(pdf|docx?|xlsx?|pptx?|jpe?g|png|gif|txt|mp3|mp4|zip|rar|7z)\s*\.(exe|scr|com|pif|bat|cmd|js|vbs|hta|lnk|msi)$'
    $skipRx = '(?i)^(Packages|WindowsApps|node_modules|npm-cache|\.npm|pip|Cache|Code Cache|GPUCache|ShaderCache|DawnCache|DawnGraphiteCache|GrShaderCache|CrashDumps|D3DSCache|INetCache|WebCache|IconCache|Package Cache|Windows Defender|Google|BraveSoftware|Mozilla|Opera Software|Vivaldi|Yandex|Edge|EdgeWebView|EdgeUpdate|OneDrive|Teams|NVIDIA|NVIDIA Corporation|Steam|htmlcache|JetBrains|\.vscode|site-packages|Lib|Scripts|Squirrel.*|SquirrelTemp|Discord|DiscordPTB|DiscordCanary|Spotify|Battle\.net|EpicGamesLauncher|Electronic Arts|Riot Games|Ubisoft Game Launcher|Battlestate Games|Claude|Claude-Data|AnthropicClaude|Microsoft Office|Adobe|assembly|Installer|WinGet|Programs|Temp)$'
    $downloads = Get-KnownFolder 'Downloads'
    $roots = @(
        @{ Path = $env:TEMP; Depth = 3; Kind = 'temp' },
        @{ Path = (Join-Path $env:SystemRoot 'Temp'); Depth = 2; Kind = 'temp' },
        @{ Path = $env:APPDATA; Depth = 4; Kind = 'appdata' },
        @{ Path = $env:LOCALAPPDATA; Depth = 4; Kind = 'appdata' },
        @{ Path = (Join-Path $env:USERPROFILE 'AppData\LocalLow'); Depth = 3; Kind = 'appdata' },
        @{ Path = $env:ProgramData; Depth = 3; Kind = 'appdata' },
        @{ Path = (Join-Path $env:SystemDrive 'Users\Public'); Depth = 3; Kind = 'appdata' },
        @{ Path = $downloads; Depth = 2; Kind = 'downloads' },
        @{ Path = (Join-Path $env:USERPROFILE 'Downloads'); Depth = 2; Kind = 'downloads' },
        @{ Path = (Get-KnownFolder 'Desktop'); Depth = 1; Kind = 'downloads' }
    )
    $seen = New-Object 'System.Collections.Generic.HashSet[string]'
    $fileCount = 0
    $flagged = 0
    foreach ($r in $roots) {
        if (-not $r.Path -or -not $seen.Add($r.Path.ToLowerInvariant())) { continue }
        $files = Get-FilesLimited $r.Path $r.Depth $skipRx $allRx $Since30 4000
        foreach ($fi in $files) {
            if ($flagged -ge 300) { break }
            $fileCount++
            if ($fileCount % 50 -eq 0) { [System.Windows.Forms.Application]::DoEvents() }
            $full = $fi.FullName
            if ($full -match $script:OwnAppsRx) { continue }
            if ($fi.Name -match $scriptRx -and (Test-KnownSafeScript $fi)) { continue }
            $hidden = (($fi.Attributes -band [IO.FileAttributes]::Hidden) -ne 0)
            $rnd = (Test-RandomName $fi.Name) -or (Test-RandomName $fi.Directory.Name)
            $relDepth = ($full.Substring($r.Path.Length).Trim('\') -split '\\').Count - 1
            $sev = $null; $why = ''
            $title = (T 'ملف مشبوه' 'Suspicious file')
            $adv = (T 'إذا تعرف الملف (مثلاً برنامج نزلته بنفسك)، خله. إذا ما تعرفه، انقله للحجر.' 'If you know the file (for example a program you downloaded yourself), keep it. If you don''t, move it to quarantine.')
            if ($fi.Name -match $dblRx) {
                $sev = 'high'; $why = (T 'الملف يتظاهر إنه مستند أو صورة، بس هو في الحقيقة برنامج (امتداد مزدوج). هذي حيلة مشهورة.' 'The file pretends to be a document or a picture, but it''s actually a program (double extension). This is a famous trick.')
            } elseif ($r.Kind -eq 'downloads') {
                if ($fi.Name -match '(?i)\.(scr|pif|com|hta|vbs|vbe|js|jse|wsf)$') { $sev = 'medium'; $why = (T 'نوع ملف خطير في التنزيلات (سكربت أو شاشة توقف). نادراً تحتاج ملفات مثل هذي.' 'A dangerous file type in Downloads (a script or screensaver). You rarely need files like these.') }
            } elseif ($fi.Name -match $scriptRx) {
                if ($fi.Extension -ieq '.js' -and $relDepth -gt 1 -and -not $rnd) { continue }
                if ($fi.Extension -match '(?i)^\.(bat|cmd)$' -and -not $rnd -and -not $hidden -and $r.Kind -ne 'temp') { continue }
                $sev = 'medium'; $why = (T 'ملف سكربت جديد في مجلد مستخدم أو مجلد مؤقت. البرامج الضارة تستخدم سكربتات مثل هذي عشان تشتغل وتنزّل أشياء.' 'A new script file in a user folder or a temp folder. Malware uses scripts like these to run and download things.')
                if ($rnd -or $hidden) { $sev = 'high'; $why = $why + (T ' والملف مخفي أو اسمه أو اسم مجلده عشوائي.' ' The file is hidden, or its name or folder name is random.') }
            } elseif ($fi.Name -match $peRx) {
                $isDll = $fi.Extension -ieq '.dll'
                if ($isDll -and -not $rnd -and -not $hidden -and $r.Kind -ne 'temp') { continue }
                $sg = Get-FileSig $full
                if ($sg.Signed) { continue }
                if (-not $hidden -and -not $rnd -and $sg.Status -ne 'HashMismatch' -and (Test-NsisUninstallCopy $fi)) {
                    $sev = 'low'
                    $title = (T 'بقايا من حذف برنامج' 'Leftover from removing a program')
                    $why = (T 'هذي نسخة مؤقتة يسويها برنامج الحذف لما تشيل برنامج أو لما برنامج يتحدث. بعد ما يخلص، أحياناً تبقى في المجلد المؤقت. الأداة شيّكت على اسمها ومكانها ومحتواها، وكلها تطابق.' 'A temporary copy an uninstaller makes when you remove a program or when a program updates. When it finishes, it is sometimes left in the temp folder. Its name, place and content were checked, and they all match.')
                    $adv = (T 'ما يحتاجها أي برنامج. تقدر تنقلها للحجر بأمان، أو تتركها.' 'No program needs it. You can safely move it to quarantine, or leave it.')
                } elseif ($fi.Extension -match '(?i)^\.(scr|pif|com)$') { $sev = 'high'; $why = (T 'نوع ملف تنفيذي نادر الاستخدام (يستخدمه المخترقين للتمويه)، وغير موقّع.' 'A rarely used executable file type (attackers use it to disguise themselves), and unsigned.') }
                else { $sev = 'medium'; $why = (T 'برنامج جديد غير موقّع من أي شركة، في مجلد مستخدم أو مجلد مؤقت.' 'A new program not signed by any company, in a user folder or a temp folder.') }
                if ($sg.Status -eq 'HashMismatch') { $sev = 'high'; $why = (T 'توقيع الملف مكسور، يعني الملف تعدّل بعد ما وقّعته الشركة.' 'The file''s signature is broken, which means the file was changed after the company signed it.') }
                if ($rnd -or $hidden) { $sev = 'high'; $why = $why + (T ' والملف مخفي أو اسمه أو اسم مجلده عشوائي.' ' The file is hidden, or its name or folder name is random.') }
            }
            if (-not $sev) { continue }
            $flagged++
            Add-Finding -Sev $sev -Cat files -Title $title -Why $why `
                -Advice $adv `
                -Item ($full + $NL + 'created: ' + $fi.CreationTime.ToString('yyyy-MM-dd HH:mm') + '  size: ' + [Math]::Round($fi.Length / 1KB) + ' KB') `
                -Data @{ Path = $full; SHA256 = (Get-Sha256 $full); Created = $fi.CreationTime.ToString('s'); Hidden = $hidden } `
                -Fix @{ Type = 'quarantine_file'; Path = $full; StopProcess = $true } -FixAr (T 'نقل الملف للحجر' 'Move the file to quarantine')
        }
    }
    # random-named folders that contain programs or scripts (like the malware folders found on 31 Oct)
    foreach ($base in @($env:LOCALAPPDATA, $env:APPDATA, $env:ProgramData, $env:TEMP, (Join-Path $env:USERPROFILE 'AppData\LocalLow'))) {
        if (-not $base -or -not (Test-Path -LiteralPath $base)) { continue }
        foreach ($d in @(Get-ChildItem -LiteralPath $base -Directory -Force -ErrorAction SilentlyContinue)) {
            if (-not (Test-RandomName $d.Name)) { continue }
            $exes = @(Get-ChildItem -LiteralPath $d.FullName -Recurse -Depth 2 -File -Force -ErrorAction SilentlyContinue | Where-Object { $_.Name -match $allRx -or $_.Extension -match '(?i)^\.(json|dat|bin)$' } | Select-Object -First 30)
            if (-not $exes.Count) { continue }
            $hasCode = @($exes | Where-Object { $_.Name -match $allRx }).Count -gt 0
            $sev = 'medium'; if ($hasCode) { $sev = 'high' }
            Add-Finding -Sev $sev -Cat files -Title (T 'مجلد باسم عشوائي فيه برامج أو سكربتات' 'A folder with a random name that holds programs or scripts') `
                -Why (T 'اسم المجلد حروف عشوائية، وهذي نفس طريقة المجلدات الضارة اللي لقيناها في جهازك قبل (مثل VqxyhGxeNu).' 'The folder name is random letters, the same pattern as the harmful folders we found on your PC before (like VqxyhGxeNu).') `
                -Item ($d.FullName + $NL + (($exes | Select-Object -First 6 | ForEach-Object { $_.Name }) -join ', ')) `
                -Data @{ Path = $d.FullName; Files = @($exes | ForEach-Object { $_.FullName }) } `
                -Fix @{ Type = 'quarantine_dir'; Path = $d.FullName } -FixAr (T 'نقل المجلد للحجر' 'Move the folder to quarantine')
        }
    }
    $Inv.filesChecked = $fileCount
} catch { Write-Err 'files' $_ }

# =============================================================================================
# 12. System settings in the registry (firewall, UAC, SmartScreen, Task Manager, updates)
# =============================================================================================
Step 12 (T 'إعدادات النظام في الريجستري' 'System settings in the registry')
try {
    foreach ($fw in @(Get-NetFirewallProfile -ErrorAction SilentlyContinue)) {
        if ($fw.Enabled -eq $false -or [string]$fw.Enabled -eq 'False') {
            Add-Finding -Sev high -Cat registry -Title (T "جدار الحماية مطفي ($($fw.Name))" "Firewall is off ($($fw.Name))") -Why (T 'جدار الحماية يمنع الاتصالات الغريبة من الدخول لجهازك.' 'The firewall stops strange connections from getting into your PC.') `
                -Item "Firewall profile $($fw.Name): Off" -Fix @{ Type = 'enable_firewall'; Profile = [string]$fw.Name } -FixAr (T 'تشغيل جدار الحماية' 'Turn on the firewall')
        }
    }
    $sysPol = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System'
    if ((Get-RegValueSafe $sysPol 'EnableLUA') -eq 0) {
        Add-Finding -Sev high -Cat registry -Title (T 'التحكم بحساب المستخدم (UAC) مطفي' 'User Account Control (UAC) is off') -Why (T 'بدون UAC، أي برنامج يقدر ياخذ صلاحية المسؤول بدون ما يسألك. يحتاج إعادة تشغيل بعد الإصلاح.' 'Without UAC, any program can take administrator rights without asking you. Needs a restart after the fix.') `
            -Item 'EnableLUA = 0' -Fix @{ Type = 'set_regvalue'; Key = (ConvertTo-NativeKey $sysPol); Name = 'EnableLUA'; Value = 1; Kind = 'DWord' } -FixAr (T 'تشغيل UAC' 'Turn on UAC')
    }
    if ((Get-RegValueSafe $sysPol 'ConsentPromptBehaviorAdmin') -eq 0) {
        Add-Finding -Sev medium -Cat registry -Title (T 'البرامج تاخذ صلاحية المسؤول بدون ما تسألك' 'Programs get administrator rights without asking you') -Why (T 'المفروض Windows يسألك قبل ما يعطي أي برنامج صلاحية المسؤول.' 'Windows should ask you before giving any program administrator rights.') `
            -Item 'ConsentPromptBehaviorAdmin = 0' -Fix @{ Type = 'set_regvalue'; Key = (ConvertTo-NativeKey $sysPol); Name = 'ConsentPromptBehaviorAdmin'; Value = 5; Kind = 'DWord' } -FixAr (T 'إرجاع السؤال' 'Bring the prompt back')
    }
    foreach ($k in @('HKCU:\Software\Microsoft\Windows\CurrentVersion\Policies\System', $sysPol)) {
        foreach ($n in @('DisableTaskMgr', 'DisableRegistryTools')) {
            if ((Get-RegValueSafe $k $n) -eq 1) {
                Add-Finding -Sev high -Cat registry -Title (T 'أداة من أدوات Windows مقفولة' 'A Windows tool is locked') `
                    -Why (T 'مدير المهام أو محرر الريجستري مقفول. البرامج الضارة تقفلهم عشان ما تقدر تكتشفها أو توقفها.' 'Task Manager or Registry Editor is locked. Malware locks them so you can''t find it or stop it.') `
                    -Item "$k\$n = 1" -Fix @{ Type = 'remove_regvalue'; Key = (ConvertTo-NativeKey $k); Name = $n } -FixAr (T 'فتح الأداة' 'Unlock the tool')
            }
        }
    }
    if ((Get-RegValueSafe 'HKCU:\Software\Policies\Microsoft\Windows\System' 'DisableCMD') -ge 1) {
        Add-Finding -Sev high -Cat registry -Title (T 'موجه الأوامر مقفول' 'Command Prompt is locked') -Why (T 'البرامج الضارة أحياناً تقفل أدوات Windows عشان ما تقدر تتخلص منها.' 'Malware sometimes locks Windows tools so you can''t get rid of it.') `
            -Item 'DisableCMD' -Fix @{ Type = 'remove_regvalue'; Key = 'HKEY_CURRENT_USER\Software\Policies\Microsoft\Windows\System'; Name = 'DisableCMD' } -FixAr (T 'فتح الأداة' 'Unlock the tool')
    }
    if ((Get-RegValueSafe 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\System' 'EnableSmartScreen') -eq 0) {
        Add-Finding -Sev medium -Cat registry -Title (T 'SmartScreen مطفي بسياسة' 'SmartScreen is turned off by a policy') -Why (T 'SmartScreen يحذّرك قبل تشغيل برامج غريبة نزلتها من الإنترنت.' 'SmartScreen warns you before running strange programs you downloaded from the internet.') `
            -Item 'EnableSmartScreen = 0' -Fix @{ Type = 'remove_regvalue'; Key = 'HKEY_LOCAL_MACHINE\SOFTWARE\Policies\Microsoft\Windows\System'; Name = 'EnableSmartScreen' } -FixAr (T 'حذف السياسة' 'Delete the policy')
    }
    if ((Get-RegValueSafe 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU' 'NoAutoUpdate') -eq 1) {
        Add-Finding -Sev medium -Cat registry -Title (T 'تحديثات Windows التلقائية مطفية' 'Automatic Windows updates are off') -Why (T 'بدون تحديثات، الثغرات تبقى مفتوحة في جهازك.' 'Without updates, security holes stay open on your PC.') `
            -Item 'NoAutoUpdate = 1' -Fix @{ Type = 'remove_regvalue'; Key = 'HKEY_LOCAL_MACHINE\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU'; Name = 'NoAutoUpdate' } -FixAr (T 'حذف السياسة' 'Delete the policy')
    }
    $wu = Get-CimInstance Win32_Service -Filter "Name='wuauserv'"
    if ($wu -and $wu.StartMode -eq 'Disabled') {
        Add-Finding -Sev high -Cat registry -Title (T 'خدمة تحديث Windows معطّلة' 'The Windows Update service is disabled') -Why (T 'خدمة التحديث معطّلة، فالجهاز ما ياخذ أي تحديث أمني.' 'The update service is disabled, so the PC gets no security updates.') `
            -Item 'wuauserv: Disabled' -Fix @{ Type = 'winupdate_service' } -FixAr (T 'تشغيل خدمة التحديث' 'Turn on the update service')
    }
    foreach ($n in @('DisableSR', 'DisableConfig')) {
        if ((Get-RegValueSafe 'HKLM:\SOFTWARE\Policies\Microsoft\Windows NT\SystemRestore' $n) -eq 1) {
            Add-Finding -Sev medium -Cat registry -Title (T 'استعادة النظام مقفولة بسياسة' 'System Restore is locked by a policy') -Why (T 'بعض البرامج الضارة تقفل استعادة النظام عشان ما ترجع جهازك لحالة سليمة.' 'Some malware locks System Restore so you can''t bring your PC back to a healthy state.') `
                -Item "$n = 1" -Fix @{ Type = 'remove_regvalue'; Key = 'HKEY_LOCAL_MACHINE\SOFTWARE\Policies\Microsoft\Windows NT\SystemRestore'; Name = $n } -FixAr (T 'حذف السياسة' 'Delete the policy')
        }
    }
    foreach ($n in @('NoControlPanel', 'NoRun', 'NoFolderOptions')) {
        if ((Get-RegValueSafe 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Policies\Explorer' $n) -eq 1) {
            Add-Finding -Sev medium -Cat registry -Title (T 'جزء من إعدادات Windows مقفول' 'Part of Windows Settings is locked') -Why (T 'فيه سياسة تقفل جزء من إعدادات Windows. إذا جهازك مو تابع لشركة، فغالباً من برنامج ضار.' 'A policy locks part of Windows Settings. If your PC doesn''t belong to a company, it''s usually from malware.') `
                -Item "$n = 1" -Fix @{ Type = 'remove_regvalue'; Key = 'HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Policies\Explorer'; Name = $n } -FixAr (T 'حذف السياسة' 'Delete the policy')
        }
    }
    if ((Get-RegValueSafe 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced' 'HideFileExt') -ne 0) {
        Add-Finding -Sev low -Cat registry -Title (T 'امتدادات الملفات مخفية' 'File extensions are hidden') `
            -Why ((T 'لما الامتدادات مخفية، البرنامج الضار اللي اسمه مثلاً:' 'When extensions are hidden, a harmful program named for example:') + $NL + '§photo.jpg.exe' + $NL + (T 'يبان لك كأنه صورة، وتنخدع وتفتحه. إظهار الامتدادات يحميك من هذي الحيلة.' 'looks like a picture to you, and you get fooled into opening it. Showing extensions protects you from this trick.')) `
            -Item 'HideFileExt = 1' -Fix @{ Type = 'set_regvalue'; Key = 'HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced'; Name = 'HideFileExt'; Value = 0; Kind = 'DWord' } -FixAr (T 'إظهار الامتدادات' 'Show extensions')
    }
    $lastHf = Get-HotFix -ErrorAction SilentlyContinue | Where-Object { $_.InstalledOn } | Sort-Object InstalledOn -Descending | Select-Object -First 1
    if ($lastHf) {
        $Inv.lastWindowsUpdate = $lastHf.InstalledOn.ToString('yyyy-MM-dd')
        if (((Get-Date) - $lastHf.InstalledOn).TotalDays -gt 60) {
            Add-Finding -Sev medium -Cat registry -Title (T 'آخر تحديث Windows قديم' 'The last Windows update is old') -Why ((T 'آخر تحديث تركّب كان يوم ' 'The last update was installed on ') + $lastHf.InstalledOn.ToString('yyyy-MM-dd') + (T '. التحديثات تسد الثغرات اللي يستغلها المخترقين.' '. Updates close the holes attackers use.')) `
                -Advice ((T 'افتح الإعدادات وبعدها:' 'Open Settings, then:') + $NL + '§Windows Update' + $NL + '§Check for updates') -Item ('Last update: ' + $lastHf.InstalledOn.ToString('yyyy-MM-dd'))
        }
    }
} catch { Write-Err 'registry' $_ }

# =============================================================================================
# 13. Root certificates, hosts file, proxy, DNS
# =============================================================================================
Step 13 (T 'الشهادات وإعدادات الشبكة' 'Certificates and network settings')
try {
    $known = New-Object 'System.Collections.Generic.HashSet[string]' ([StringComparer]::OrdinalIgnoreCase)
    $wuOk = $false
    $sst = Join-Path $env:TEMP ('pcguard_roots_' + [guid]::NewGuid().ToString('N') + '.sst')
    $null = Invoke-Waiting 'certutil.exe' "-generateSSTFromWU `"$sst`"" 90
    if (Test-Path -LiteralPath $sst) {
        try {
            $col = New-Object Security.Cryptography.X509Certificates.X509Certificate2Collection
            $col.Import($sst)
            foreach ($c in $col) { [void]$known.Add($c.Thumbprint) }
            $wuOk = ($known.Count -gt 100)
        } catch {}
        Remove-Item -LiteralPath $sst -Force -ErrorAction SilentlyContinue
    }
    $builtin = @('A43489159A520F0D93D032CCAF37E7FE20A8B419', 'CDD4EEAE6000AC7F40C3802C171E30148030C072', '3B1EFD3A66EA28B16697394703A72CA340A05BD5',
        '8F43288AD272F3103B6FB1428485EA3014C0BCFE', '245C97DF7514E7CF2DF8BE72AE957B9E04741E85', '7F88CD7223F3C813818C994614A89C99FA3B5247',
        '18F7C1FCC3090203FD5BAA2F861A754976C8DD25', 'BE36A4562FB2EE05DBB3D32323ADF445084ED656', '92B46C76E13054E104F230517E6E504D43AB10B5')
    foreach ($b in $builtin) { [void]$known.Add($b) }
    # Checked by hand on this PC (Nov 2026) and kept on purpose: Xbox Live IPsec CAs (Xbox app / Game Bar),
    # Comodo AAA Certificate Services, the Battle.net local certificate and EA anti-cheat (Javelin) certificates.
    $knownGood = @('645984515AB9FB7AE8065B9DDB0E908F8E870ED5', 'EBE112F56D5FE0BA23289319C89D7784A10CEB61', 'D1EB23A46D17D68FD92564C2F1F1601764D8E349',
        '540D8BB826FA6ACB7A11B416AFAA42ACF67346BF', '103D027631B3B617F7E2051710AFC584986ACDF2', 'CFF746C534683778BB5A301CBFB4087C34A2B9D6')
    $rootInv = New-Object System.Collections.Generic.List[object]
    $stores = @(
        @{ Reg = 'HKLM:\SOFTWARE\Microsoft\SystemCertificates\ROOT\Certificates'; Cert = 'Cert:\LocalMachine\Root'; Where = 'LocalMachine' },
        @{ Reg = 'HKCU:\Software\Microsoft\SystemCertificates\Root\Certificates'; Cert = 'Cert:\CurrentUser\Root'; Where = 'CurrentUser' },
        @{ Reg = 'HKLM:\SOFTWARE\Policies\Microsoft\SystemCertificates\Root\Certificates'; Cert = 'Cert:\LocalMachine\Root'; Where = 'Policy' },
        @{ Reg = 'HKLM:\SOFTWARE\Microsoft\EnterpriseCertificates\Root\Certificates'; Cert = 'Cert:\LocalMachine\Root'; Where = 'Enterprise' }
    )
    foreach ($s in $stores) {
        foreach ($k in @(Get-ChildItem -LiteralPath $s.Reg -ErrorAction SilentlyContinue)) {
            $tp = $k.PSChildName.ToUpperInvariant()
            $c = Get-Item -LiteralPath (Join-Path $s.Cert $tp) -ErrorAction SilentlyContinue
            $subj = ''; $nb = ''; $na = ''
            if ($c) { $subj = $c.Subject; $nb = $c.NotBefore.ToString('yyyy-MM-dd'); $na = $c.NotAfter.ToString('yyyy-MM-dd') }
            $official = $known.Contains($tp)
            # A key without a Blob value holds only settings that Windows keeps for a root certificate (for example from the
            # automatic root update); there is no certificate in it. Deleting it is pointless because Windows writes it again.
            $propsOnly = (-not $c) -and ($null -eq (Get-RegValueSafe $k.PSPath 'Blob'))
            $rootInv.Add([pscustomobject][ordered]@{ Store = $s.Where; Thumbprint = $tp; Subject = $subj; NotBefore = $nb; NotAfter = $na; Official = ($official -or ($knownGood -contains $tp)); SettingsOnly = $propsOnly })
            if ($official -or ($knownGood -contains $tp)) { continue }
            if ($propsOnly) {
                Add-Finding -Sev info -Cat certs -Title (T 'إعدادات شهادة يحفظها Windows بنفسه (مو شهادة)' 'Certificate settings Windows saves by itself (not a certificate)') `
                    -Why (T 'هذا مدخل فيه إعدادات بس لشهادة جذر، وما فيه شهادة فعلية. Windows يكتبه بنفسه وقت تحديث الشهادات، ولو انحذف يرجع. ما فيه أي خطر.' 'This entry only holds settings for a root certificate, with no actual certificate. Windows writes it by itself when it updates certificates, and it comes back if deleted. No danger at all.') `
                    -Item ("thumbprint: $tp ($($s.Where))")
                continue
            }
            $sev = $null
            $vendorRx = '(?i)microsoft|xbl |xbox|blizzard|battle\.net|electronic arts|riot games|valve|epic games|ubisoft|rockstar|battlestate|nvidia|razer|logitech|corsair|steelseries|asus|msi |elgato|comodo|sectigo|usertrust|digicert|globalsign|verisign|thawte|geotrust|entrust|godaddy|starfield|baltimore|isrg|amazon|apple|google trust|avast|avg |kaspersky|eset|bitdefender|norton|mcafee|malwarebytes|adobe|fiddler|docker|virtualbox|oracle'
            $why = (T 'الشهادات الجذرية تخلي جهازك يثق بأي موقع موقّع منها. شهادة غريبة هنا تسمح لأحد يتجسس على الاتصالات المشفّرة أو يزوّر مواقع. إذا تعرف البرنامج اللي ضافها، خلها.' 'Root certificates make your PC trust any site they sign. A strange certificate here could let someone spy on encrypted connections or fake websites. If you know the program that added it, keep it.')
            if ($wuOk) {
                if (-not $subj) { $sev = 'medium'; $why = (T 'شهادة مسجلة في النظام بس ما قدرت أقرا تفاصيلها. غالباً بقايا قديمة.' 'A certificate registered in the system, but its details couldn''t be read. Usually old leftovers.') }
                elseif ($subj -match $vendorRx) { $sev = 'low'; $why = (T 'شهادة من شركة معروفة (غالباً ركّبها برنامج أو لعبة، مثل حماية ضد الغش أو تطبيق Xbox). مو من القائمة الرسمية، بس غالباً طبيعية.' 'A certificate from a known company (usually installed by a program or game, like anti-cheat or the Xbox app). Not from the official list, but usually normal.') }
                else { $sev = 'high' }
            }
            elseif ($s.Where -eq 'CurrentUser' -and $subj -notmatch $vendorRx) { $sev = 'medium' }
            if (-not $sev) { continue }
            Add-Finding -Sev $sev -Cat certs -Title (T 'شهادة جذر مو من القائمة الرسمية' 'Root certificate not from the official list') `
                -Why $why `
                -Item ($subj + $NL + "thumbprint: $tp ($($s.Where))" + $NL + "valid: $nb -> $na") -Data @{ Thumbprint = $tp; Store = $s.Where; Subject = $subj } `
                -Fix @{ Type = 'remove_root'; Thumbprint = $tp } -FixAr (T 'حذف الشهادة (مع نسخة احتياطية)' 'Delete the certificate (with a backup)')
        }
    }
    $Inv.rootCertificates = [ordered]@{ OfficialListDownloaded = $wuOk; Certificates = $rootInv }

    # hosts file
    $hostsPath = Join-Path $env:SystemRoot 'System32\drivers\etc\hosts'
    # [IO.File] instead of Get-Content: Get-Content attaches drive/provider objects to every line,
    # which makes the JSON report explode in size.
    $hostsLines = @(); try { $hostsLines = [IO.File]::ReadAllLines($hostsPath) } catch {}
    $active = @($hostsLines | Where-Object { $_.Trim() -and $_.Trim() -notmatch '^#' })
    $Inv.hosts = $active
    $secRx = '(?i)(microsoft|windowsupdate|windows\.com|defender|virustotal|malwarebytes|kaspersky|eset|avast|avg\.com|bitdefender|norton|mcafee|sophos|google|gmail|youtube|steam|discord|epicgames|battlestate|escapefromtarkov|ea\.com|battle\.net|paypal|apple|icloud|live\.com|outlook|hotmail|facebook|instagram)'
    $tailscale = 0
    foreach ($line in $active) {
        $parts = @($line.Trim() -split '\s+')
        if ($parts.Count -lt 2) { continue }
        $ip = $parts[0]; $names = @($parts[1..($parts.Count - 1)] | Where-Object { $_ -notmatch '^#' })
        if (@($names | Where-Object { $_ -notmatch '(?i)^localhost(\.localdomain)?$|^ip6-' }).Count -eq 0) { continue }
        # Tailscale writes the names of the owner's own devices here (100.64.0.0/10, *.ts.net)
        if ($ip -match $script:TailscaleIpRx -and @($names | Where-Object { $_ -match '(?i)\.ts\.net\.?$' }).Count -and
            @($names | Where-Object { $_ -notmatch '(?i)\.ts\.net\.?$' -and $_ -notmatch '^[A-Za-z0-9-]+$' }).Count -eq 0) { $tailscale++; continue }
        $sev = 'low'; $why = (T 'سطر في ملف hosts يحجب موقع. بعض البرامج تضيف أسطر مثل هذي (مثلاً لحجب الإعلانات)، فإذا تعرفه خله.' 'A line in the hosts file that blocks a website. Some programs add lines like this (for example to block ads), so if you know it, keep it.')
        if (@($names | Where-Object { $_ -match $secRx }).Count) {
            $sev = 'high'; $why = (T 'ملف hosts يغيّر وين يروح جهازك لما تفتح موقع مهم (حماية، تحديثات، ألعاب، أو إيميل). المخترقين يسوون كذا عشان يمنعون التحديث أو يودونك لموقع مزيّف.' 'The hosts file changes where your PC goes when you open an important site (security, updates, games or email). Attackers do this to block updates or send you to a fake site.')
        } elseif ($ip -notmatch '^(0\.0\.0\.0|127\.0\.0\.1|::1?|::)$') {
            $sev = 'medium'; $why = (T 'ملف hosts يحوّل موقع لعنوان ثاني غير الأصلي.' 'The hosts file sends a website to an address other than the real one.')
        }
        Add-Finding -Sev $sev -Cat certs -Title (T 'سطر غير طبيعي في ملف hosts' 'Unusual line in the hosts file') -Why $why -Item $line `
            -Fix @{ Type = 'hosts_lines'; Lines = @($line) } -FixAr (T 'حذف السطر (مع نسخة احتياطية)' 'Delete the line (with a backup)')
    }
    if ($tailscale) {
        Add-Finding -Sev info -Cat certs -Title (T "ملف hosts فيه أسماء أجهزتك من Tailscale ($tailscale)" "The hosts file has your device names from Tailscale ($tailscale)") `
            -Why (T 'برنامج Tailscale يكتب أسماء أجهزتك في ملف hosts عشان يلقون بعض بالاسم. هذا طبيعي.' 'Tailscale writes your device names into the hosts file so they can find each other by name. This is normal.') `
            -Item 'Tailscale (*.ts.net)'
    }

    # proxy
    $inet = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings'
    $pe = Get-RegValueSafe $inet 'ProxyEnable'; $ps = [string](Get-RegValueSafe $inet 'ProxyServer'); $pac = [string](Get-RegValueSafe $inet 'AutoConfigURL')
    $Inv.proxy = [ordered]@{ ProxyEnable = $pe; ProxyServer = $ps; AutoConfigURL = $pac; WinHttp = ((& netsh.exe winhttp show proxy 2>$null) -join ' ').Trim() }
    if (($pe -eq 1 -and $ps) -or $pac) {
        Add-Finding -Sev high -Cat certs -Title (T 'الإنترنت في جهازك يمر على خادم وسيط (Proxy)' 'Your PC''s internet goes through a proxy') `
            -Why (T 'كل تصفحك ممكن يمر على جهاز ثاني يقدر يشوفه أو يغيّره. إذا أنت ما حطيته (مثلاً لشغل أو VPN تعرفه)، فهذا خطير.' 'All your browsing may pass through another computer that can see or change it. If you didn''t set it (for work or a VPN you know), this is dangerous.') `
            -Item ("ProxyServer: $ps" + $NL + "AutoConfigURL: $pac") -Fix @{ Type = 'proxy_reset' } -FixAr (T 'إلغاء الخادم الوسيط' 'Remove the proxy')
    }
    if ($Inv.proxy.WinHttp -and $Inv.proxy.WinHttp -notmatch '(?i)direct access|وصول مباشر') {
        Add-Finding -Sev medium -Cat certs -Title (T 'خدمات Windows تمر على خادم وسيط' 'Windows services go through a proxy') -Why (T 'إعداد WinHTTP يخلي تحديثات وخدمات Windows تمر على جهاز ثاني.' 'A WinHTTP setting makes Windows updates and services go through another computer.') `
            -Item $Inv.proxy.WinHttp -Fix @{ Type = 'winhttp_reset' } -FixAr (T 'إلغاء الخادم الوسيط' 'Remove the proxy')
    }

    # DNS
    $pubDns = '^(8\.8\.8\.8|8\.8\.4\.4|1\.1\.1\.1|1\.0\.0\.1|9\.9\.9\.9|149\.112\.112\.112|208\.67\.22[02]\.22[02]|94\.140\.1[45]\.1[45]|76\.76\.(2|10)\.\d+|185\.228\.16[89]\.\d+|4\.2\.2\.\d)$'
    $dnsInv = New-Object System.Collections.Generic.List[object]
    foreach ($d in @(Get-DnsClientServerAddress -AddressFamily IPv4 -ErrorAction SilentlyContinue | Where-Object { $_.ServerAddresses })) {
        $dnsInv.Add([pscustomobject][ordered]@{ Adapter = $d.InterfaceAlias; Servers = ($d.ServerAddresses -join ', ') })
        foreach ($srv in $d.ServerAddresses) {
            if ($srv -match '^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|127\.|169\.254\.)' -or $srv -match $pubDns) { continue }
            Add-Finding -Sev low -Cat certs -Title (T 'خادم DNS غير معروف' 'Unknown DNS server') `
                -Why (T 'خادم DNS هو اللي يترجم أسماء المواقع. خادم غريب يقدر يوديك لمواقع مزيّفة. غالباً هذا خادم شركة الإنترنت حقك، بس تأكد.' 'A DNS server translates website names. A strange server can send you to fake sites. Usually this is your internet provider''s server, but make sure.') `
                -Item "$($d.InterfaceAlias): $srv"
        }
    }
    $Inv.dns = $dnsInv
} catch { Write-Err 'certs_network' $_ }

# =============================================================================================
# 14. Disk permissions and shared folders
# =============================================================================================
Step 14 (T 'صلاحيات الأقراص والمجلدات المشاركة' 'Drive permissions and shared folders')
try {
    $writeMask = 0x2 -bor 0x4 -bor 0x40000 -bor 0x80000 -bor 0x10000000 -bor 0x40000000
    $fullMask = 0x1F01FF
    $broadRx = '(?i)^(Everyone|BUILTIN\\Users|NT AUTHORITY\\Authenticated Users|BUILTIN\\Guests|NT AUTHORITY\\ANONYMOUS LOGON|كل الأشخاص|الجميع)$'
    $storInv = New-Object System.Collections.Generic.List[object]
    function Get-BroadWrite([string]$Path, [switch]$FullOnly, [switch]$EveryoneOnly) {
        $out = @()
        $acl = Get-Acl -LiteralPath $Path -ErrorAction SilentlyContinue
        if (-not $acl) { return $out }
        foreach ($r in $acl.Access) {
            if ($r.AccessControlType -ne 'Allow') { continue }
            if (($r.PropagationFlags -band [Security.AccessControl.PropagationFlags]::InheritOnly) -ne 0) { continue }
            $id = [string]$r.IdentityReference
            if ($id -notmatch $broadRx) { continue }
            if ($EveryoneOnly -and $id -notmatch '(?i)^(Everyone|كل الأشخاص|الجميع)$') { continue }
            $rights = [int]$r.FileSystemRights
            if ($FullOnly) { if (($rights -band $fullMask) -ne $fullMask -and ($rights -band 0x10000000) -eq 0) { continue } }
            elseif (($rights -band $writeMask) -eq 0) { continue }
            $out += "$id : $($r.FileSystemRights)"
        }
        return $out
    }
    foreach ($disk in @(Get-CimInstance Win32_LogicalDisk -Filter 'DriveType=3')) {
        $root = $disk.DeviceID + '\'
        $isSys = ($disk.DeviceID -ieq $env:SystemDrive)
        $acl = Get-Acl -LiteralPath $root -ErrorAction SilentlyContinue
        $storInv.Add([pscustomobject][ordered]@{ Drive = $disk.DeviceID; Label = [string]$disk.VolumeName; SizeGB = [Math]::Round($disk.Size / 1GB); FreeGB = [Math]::Round($disk.FreeSpace / 1GB); Owner = $(if ($acl) { [string]$acl.Owner } else { '' }); Access = $(if ($acl) { (@($acl.Access | ForEach-Object { "$($_.IdentityReference): $($_.FileSystemRights)" }) -join ' | ') } else { '' }) })
        $ev = @(Get-BroadWrite $root -EveryoneOnly)
        if ($ev.Count) {
            $sev = 'low'; if ($isSys) { $sev = 'medium' }
            Add-Finding -Sev $sev -Cat storage -Title (T "القرص $($disk.DeviceID) مفتوح للكتابة لأي أحد (Everyone)" "Drive $($disk.DeviceID) is open for anyone to write (Everyone)") `
                -Why (T 'أي حساب أو برنامج يقدر يكتب ويعدّل في هذا القرص. هذا يسهّل على البرامج الضارة تخبي ملفاتها، وأخطر إذا القرص مشارك في الشبكة.' 'Any account or program can write and change things on this drive. That makes it easy for malware to hide its files, and it''s worse if the drive is shared on the network.') -Item ($root + $NL + ($ev -join $NL))
        }
    }
    $sysDirs = @($env:SystemRoot, (Join-Path $env:SystemRoot 'System32'), $env:ProgramFiles, ${env:ProgramFiles(x86)})
    foreach ($d in $sysDirs) {
        if (-not $d -or -not (Test-Path -LiteralPath $d)) { continue }
        $bw = @(Get-BroadWrite $d)
        if ($bw.Count) {
            Add-Finding -Sev high -Cat storage -Title (T 'مجلد نظام مفتوح للكتابة لكل المستخدمين' 'A system folder is open for every user to write') `
                -Why (T 'المفروض بس Windows والمسؤول يقدرون يعدلون هذا المجلد. لو أي برنامج يقدر يكتب فيه، يقدر يبدّل ملفات النظام.' 'Only Windows and the administrator should be able to change this folder. If any program can write to it, it can swap system files.') -Item ($d + $NL + ($bw -join $NL))
        }
    }
    foreach ($pd in @(([Environment]::GetEnvironmentVariable('Path', 'Machine')) -split ';' | Where-Object { $_ } | ForEach-Object { [Environment]::ExpandEnvironmentVariables($_) } | Select-Object -Unique)) {
        if (-not (Test-Path -LiteralPath $pd)) { continue }
        $bw = @(Get-BroadWrite $pd)
        if ($bw.Count) {
            Add-Finding -Sev low -Cat storage -Title (T 'مجلد في مسار النظام (PATH) يقدر أي برنامج يكتب فيه' 'A folder in the system path (PATH) that any program can write to') `
                -Why (T 'برنامج ضار يقدر يحط ملف بنفس اسم ملف نظام في هذا المجلد، وبرامج ثانية تشغّله بالغلط.' 'Malware could put a file with the same name as a system file in this folder, and other programs would run it by mistake.') -Item ($pd + $NL + ($bw -join $NL))
        }
    }
    $Inv.drives = $storInv
    $shares = @(Get-SmbShare -ErrorAction SilentlyContinue | Where-Object { $_.Name -notmatch '^(ADMIN\$|IPC\$|[A-Za-z]\$|print\$)$' })
    $Inv.shares = @($shares | ForEach-Object { [ordered]@{ Name = $_.Name; Path = $_.Path; Access = (@(Get-SmbShareAccess -Name $_.Name -ErrorAction SilentlyContinue | ForEach-Object { "$($_.AccountName): $($_.AccessRight)" }) -join ' | ') } })
    foreach ($sh in $shares) {
        $acc = @(Get-SmbShareAccess -Name $sh.Name -ErrorAction SilentlyContinue)
        $open = @($acc | Where-Object { [string]$_.AccountName -match '(?i)Everyone|Guest|ANONYMOUS|كل الأشخاص' -and [string]$_.AccessRight -match '(?i)Full|Change' })
        $sev = 'medium'; $why = (T 'هذا المجلد مشارك على الشبكة، يعني أجهزة ثانية على نفس الشبكة تقدر توصله.' 'This folder is shared on the network, so other devices on the same network can reach it.')
        if ($open.Count -or $sh.Path -match '^[A-Za-z]:\\?$') { $sev = 'high'; $why = (T 'مجلد أو قرص كامل مشارك على الشبكة، وأي أحد يقدر يعدّل فيه. البرامج الضارة تنتشر بين الأجهزة بهذي الطريقة.' 'A whole folder or drive is shared on the network, and anyone can change it. Malware spreads between devices this way.') }
        Add-Finding -Sev $sev -Cat storage -Title (T "مجلد مشارك على الشبكة: $($sh.Name)" "Folder shared on the network: $($sh.Name)") -Why $why -Advice (T 'إذا ما تستخدم المشاركة، أوقفها.' 'If you don''t use sharing, stop it.') `
            -Item ($sh.Path + $NL + (($acc | ForEach-Object { "$($_.AccountName): $($_.AccessRight)" }) -join ' | ')) -Fix @{ Type = 'remove_share'; Name = $sh.Name } -FixAr (T 'إيقاف المشاركة' 'Stop sharing')
    }
    $smb = Get-SmbServerConfiguration -ErrorAction SilentlyContinue
    if ($smb -and $smb.EnableSMB1Protocol) {
        Add-Finding -Sev medium -Cat storage -Title (T 'بروتوكول المشاركة القديم SMB1 شغال' 'The old sharing protocol SMB1 is on') -Why (T 'SMB1 قديم وفيه ثغرات خطيرة (استخدمها فيروس WannaCry).' 'SMB1 is old and has serious holes (the WannaCry virus used them).') `
            -Item 'EnableSMB1Protocol = True' -Fix @{ Type = 'disable_smb1' } -FixAr (T 'إطفاء SMB1' 'Turn off SMB1')
    }
    $Inv.bitlocker = @(Get-BitLockerVolume -ErrorAction SilentlyContinue | ForEach-Object { [ordered]@{ Drive = $_.MountPoint; Protection = [string]$_.ProtectionStatus; Status = [string]$_.VolumeStatus } })
} catch { Write-Err 'storage' $_ }

# =============================================================================================
# 15. Remote access and local user accounts
# =============================================================================================
Step 15 (T 'التحكم عن بعد وحسابات المستخدمين' 'Remote control and user accounts')
try {
    $ts = 'HKLM:\SYSTEM\CurrentControlSet\Control\Terminal Server'
    if ((Get-RegValueSafe $ts 'fDenyTSConnections') -eq 0) {
        Add-Finding -Sev medium -Cat remote -Title (T 'سطح المكتب البعيد (RDP) شغال' 'Remote Desktop (RDP) is on') -Why (T 'يسمح لأحد يدخل جهازك من الشبكة إذا عرف كلمة السر. إذا ما تستخدمه، طفّه.' 'It lets someone get into your PC from the network if they know the password. If you don''t use it, turn it off.') `
            -Item 'fDenyTSConnections = 0' -Fix @{ Type = 'set_regvalue'; Key = (ConvertTo-NativeKey $ts); Name = 'fDenyTSConnections'; Value = 1; Kind = 'DWord' } -FixAr (T 'إطفاء سطح المكتب البعيد' 'Turn off Remote Desktop')
    }
    $ra = 'HKLM:\SYSTEM\CurrentControlSet\Control\Remote Assistance'
    if ((Get-RegValueSafe $ra 'fAllowToGetHelp') -eq 1) {
        Add-Finding -Sev low -Cat remote -Title (T 'المساعدة عن بعد شغالة' 'Remote Assistance is on') -Why (T 'تسمح لأحد تعطيه دعوة يتحكم بجهازك. المحتالين يطلبون من الناس يفعّلونها.' 'It lets someone you invite control your PC. Scammers ask people to turn it on.') `
            -Item 'fAllowToGetHelp = 1' -Fix @{ Type = 'set_regvalue'; Key = (ConvertTo-NativeKey $ra); Name = 'fAllowToGetHelp'; Value = 0; Kind = 'DWord' } -FixAr (T 'إطفاء المساعدة عن بعد' 'Turn off Remote Assistance')
    }
    $sshd = Get-Service -Name sshd -ErrorAction SilentlyContinue
    if ($sshd -and $sshd.Status -eq 'Running') {
        Add-Finding -Sev medium -Cat remote -Title (T 'خادم SSH شغال' 'SSH server is on') -Why (T 'يسمح بالدخول على جهازك بالأوامر من الشبكة. إذا ما ركّبته أنت، طفّه.' 'It allows logging in to your PC with commands from the network. If you didn''t set it up, turn it off.') -Item 'sshd: Running' `
            -Fix @{ Type = 'disable_service'; Name = 'sshd' } -FixAr (T 'إيقاف الخدمة' 'Stop the service')
    }
    $me = $env:USERNAME
    $users = @(Get-LocalUser -ErrorAction SilentlyContinue)
    $admins = @(Get-LocalGroupMember -SID 'S-1-5-32-544' -ErrorAction SilentlyContinue | ForEach-Object { ([string]$_.Name -split '\\')[-1] })
    $Inv.localUsers = @($users | ForEach-Object { [ordered]@{ Name = $_.Name; Enabled = $_.Enabled; Admin = ($admins -contains $_.Name); LastLogon = $(if ($_.LastLogon) { $_.LastLogon.ToString('yyyy-MM-dd') } else { '' }); Created = $(if ($_.PasswordLastSet) { $_.PasswordLastSet.ToString('yyyy-MM-dd') } else { '' }) } })
    foreach ($u in $users) {
        if (-not $u.Enabled) { continue }
        $sidEnd = ([string]$u.SID) -replace '^.*-(\d+)$', '$1'
        if ($sidEnd -eq '501') {
            Add-Finding -Sev medium -Cat remote -Title (T 'حساب الضيف (Guest) مفعّل' 'The Guest account is on') -Why (T 'حساب الضيف يسمح لأي أحد يدخل جهازك بدون كلمة سر.' 'The Guest account lets anyone get into your PC without a password.') -Item $u.Name `
                -Fix @{ Type = 'disable_user'; Name = $u.Name } -FixAr (T 'تعطيل الحساب' 'Disable the account')
        } elseif ($sidEnd -eq '500') {
            Add-Finding -Sev medium -Cat remote -Title (T 'حساب المسؤول المدمج (Administrator) مفعّل' 'The built-in Administrator account is on') -Why (T 'هذا الحساب مقفول في الأجهزة العادية، والمخترقين يحاولون يدخلون منه.' 'This account is locked on normal PCs, and attackers try to get in through it.') -Item $u.Name `
                -Fix @{ Type = 'disable_user'; Name = $u.Name } -FixAr (T 'تعطيل الحساب' 'Disable the account')
        } elseif ($sidEnd -in @('503', '504')) { continue }
        elseif ($u.Name -ne $me) {
            $sev = 'medium'; $why = (T 'فيه حساب ثاني مفعّل في الجهاز. إذا هو لأحد من أهلك، عادي. إذا ما تعرفه، ممكن أحد سوّاه عشان يرجع يدخل جهازك.' 'Another account is active on the PC. If it belongs to someone in your family, it''s fine. If you don''t know it, someone may have made it to get back into your PC.')
            if ($admins -contains $u.Name) { $sev = 'high'; $why = (T 'فيه حساب ثاني مفعّل وعنده صلاحية المسؤول. إذا ما تعرفه، هذا خطير جداً.' 'Another account is active and has administrator rights. If you don''t know it, this is very dangerous.') }
            Add-Finding -Sev $sev -Cat remote -Title (T "حساب مستخدم ثاني في الجهاز: $($u.Name)" "Another user account on the PC: $($u.Name)") -Why $why -Item ($u.Name + ' (admin=' + ($admins -contains $u.Name) + ')') `
                -Fix @{ Type = 'disable_user'; Name = $u.Name } -FixAr (T 'تعطيل الحساب (ما ينحذف)' 'Disable the account (not deleted)')
        }
    }
} catch { Write-Err 'remote' $_ }

# =============================================================================================
# Changes since last scan
# =============================================================================================
Set-Progress $ui 97 (T 'مقارنة مع آخر فحص وكتابة التقرير...' 'Comparing with the last scan and writing the report...')
$Changes = New-Object System.Collections.Generic.List[object]
$snap = $null
try {
    $snap = [ordered]@{
        extensions = @($Inv.extensions | ForEach-Object { "$($_.Browser)|$($_.Profile)|$($_.Id)|$($_.Name)" })
        startup = @($Inv.startup | ForEach-Object { "$($_.Where)|$($_.Name)|$($_.Command)" })
        tasks = @($Inv.tasks | ForEach-Object { "$($_.Task)|$($_.Command)" })
        services = @($Inv.services | ForEach-Object { "$($_.Name)|$($_.Path)" })
        programs = @($Inv.programs | ForEach-Object { "$($_.Name)" } | Select-Object -Unique)
        roots = @($Inv.rootCertificates.Certificates | ForEach-Object { "$($_.Thumbprint)|$($_.Subject)" })
        users = @($Inv.localUsers | ForEach-Object { "$($_.Name)" })
        shares = @($Inv.shares | ForEach-Object { "$($_.Name)|$($_.Path)" })
        exclusions = @(@($Inv.defender.ExclusionPath) + @($Inv.defender.ExclusionProcess) + @($Inv.defender.ExclusionExtension) | Where-Object { $_ } | ForEach-Object { [string]$_ })
        accounts = @($Accounts | ForEach-Object { "$($_.Account)|$($_.Where)" })
    }
    $snapFile = Join-Path $script:ReportsRoot 'last_snapshot.json'
    $prev = Read-JsonFile $snapFile
    $labels = @{ extensions = (T 'إضافة متصفح' 'Browser extension'); startup = (T 'تشغيل تلقائي' 'Automatic start'); tasks = (T 'مهمة مجدولة' 'Scheduled task'); services = (T 'خدمة' 'Service'); programs = (T 'برنامج' 'Program'); roots = (T 'شهادة جذر' 'Root certificate'); users = (T 'حساب مستخدم' 'User account'); shares = (T 'مجلد مشارك' 'Shared folder'); exclusions = (T 'استثناء Defender' 'Defender exclusion'); accounts = (T 'حساب أو إيميل' 'Account or email') }
    $sevNew = @{ extensions = 'medium'; startup = 'medium'; tasks = 'medium'; services = 'low'; programs = 'info'; roots = 'high'; users = 'high'; shares = 'medium'; exclusions = 'high'; accounts = 'info' }
    # The fix offered for something new is the same one used for that kind of item elsewhere in the scan.
    function Get-ChangeFix([string]$Kind, [string]$X) {
        switch ($Kind) {
            'startup' {
                $it = @($Inv.startup | Where-Object { "$($_.Where)|$($_.Name)|$($_.Command)" -eq $X }) | Select-Object -First 1
                if (-not $it) { return $null }
                # Windows/Microsoft updates add and remove their own entries all the time (for example msedge_cleanup).
                if ([string]$it.Signer -match '^Microsoft ' -and [string]$it.Risk -eq 'ok') { return @{ Skip = $true } }
                if ([string]$it.Where -match '^HK') {
                    $vn = [string]$it.Name; if ($vn -eq '(default)') { $vn = '' }
                    return @{ Fix = @{ Type = 'remove_regvalue'; Key = (ConvertTo-NativeKey ([string]$it.Where)); Name = $vn }; FixAr = (T 'حذف التشغيل التلقائي (مع نسخة احتياطية)' 'Delete the automatic start (with a backup)') }
                }
                return @{ Fix = @{ Type = 'quarantine_file'; Path = (Join-Path ([string]$it.Where) ([string]$it.Name)) }; FixAr = (T 'نقل الملف للحجر' 'Move the file to quarantine') }
            }
            'tasks' {
                $it = @($Inv.tasks | Where-Object { "$($_.Task)|$($_.Command)" -eq $X }) | Select-Object -First 1
                if (-not $it) { return $null }
                if ([string]$it.Signer -match '^Microsoft ' -and [string]$it.Risk -eq 'ok' -and [string]$it.Command -notmatch $script:RxSuspiciousCmd) { return @{ Skip = $true } }
                $full = [string]$it.Task; $i = $full.LastIndexOf('\')
                return @{ Fix = @{ Type = 'disable_task'; TaskPath = $full.Substring(0, $i + 1); TaskName = $full.Substring($i + 1) }; FixAr = (T 'حذف المهمة (مع نسخة احتياطية)' 'Delete the task (with a backup)') }
            }
            'services' { return @{ Fix = @{ Type = 'disable_service'; Name = ($X -split '\|')[0] }; FixAr = (T 'تعطيل الخدمة' 'Disable the service') } }
            'roots' {
                $rt = ($X -split '\|')[0]
                if (@($knownGood) -contains $rt) { return @{ Skip = $true } }
                return @{ Fix = @{ Type = 'remove_root'; Thumbprint = $rt }; FixAr = (T 'حذف الشهادة (مع نسخة احتياطية)' 'Delete the certificate (with a backup)') }
            }
            'users' { return @{ Fix = @{ Type = 'disable_user'; Name = $X }; FixAr = (T 'تعطيل الحساب (ما ينحذف)' 'Disable the account (not deleted)') } }
            'shares' { return @{ Fix = @{ Type = 'remove_share'; Name = ($X -split '\|')[0] }; FixAr = (T 'وقف المشاركة' 'Stop sharing') } }
            'exclusions' {
                $ek = 'Path'
                if (@($Inv.defender.ExclusionProcess) -contains $X) { $ek = 'Process' } elseif (@($Inv.defender.ExclusionExtension) -contains $X) { $ek = 'Extension' }
                return @{ Fix = @{ Type = 'remove_exclusion'; Kind = $ek; Value = $X }; FixAr = (T 'حذف الاستثناء' 'Delete the exclusion') }
            }
            'extensions' {
                $p = $X -split '\|'
                if ($p.Count -lt 3) { return $null }
                $bd = @($BrowserDefs | Where-Object { $_.Name -eq $p[0] }) | Select-Object -First 1
                if (-not $bd) { return $null }
                $dirs = @(); $d = Join-Path $bd.Dir ($p[1] + '\Extensions\' + $p[2]); if (Test-Path -LiteralPath $d) { $dirs += $d }
                return @{ Fix = @{ Type = 'remove_ext'; Browser = $bd.Name; Proc = $bd.Proc; PolicyKey = $bd.Pol; Id = $p[2]; Dirs = $dirs; Unpacked = '' }; FixAr = (T 'حذف الإضافة (لو ما تحتاجها)' 'Delete the extension (if you don''t need it)') }
            }
        }
        return $null
    }
    # Who signed each startup entry, task and service, saved with the snapshot so the next scan can tell
    # a real update (same company) from something new that only looks like one.
    $signers = @{}
    foreach ($it in @($Inv.startup)) { if ($it) { $signers["$($it.Where)|$($it.Name)|$($it.Command)"] = [string]$it.Signer } }
    foreach ($it in @($Inv.tasks)) { if ($it) { $signers["$($it.Task)|$($it.Command)"] = [string]$it.Signer } }
    foreach ($it in @($Inv.services)) { if ($it) { $signers["$($it.Name)|$($it.Path)"] = [string]$it.Signer } }
    # Programs that update themselves keep their files in a folder named after the version, for example
    # ...\Chrome\Application\158.0.8127.107\, ...\Dropbox\Client\281.4.5455\ or Discord's ...\app-1.0.9200\.
    # After an update only that number changes, so for the comparison it is taken out. For startup entries,
    # tasks and services only a version folder in a path counts (never an address like \\10.0.0.5\);
    # program names (shown for information only) lose any version number.
    function Get-VersionlessKey([string]$Kind, [string]$S) {
        if ($Kind -eq 'programs') { return [regex]::Replace($S, '(?<![0-9A-Za-z.])v?\d+(?:\.\d+){1,4}(?![0-9A-Za-z.])', '#') }
        return [regex]::Replace($S, '(?<=[^\\]\\|[-_ ])v?\d+(?:\.\d+){1,4}(?=\\)', '#')
    }
    function Get-InvItem([string]$Kind, [string]$X) {
        switch ($Kind) {
            'startup' { return (@($Inv.startup | Where-Object { "$($_.Where)|$($_.Name)|$($_.Command)" -eq $X }) | Select-Object -First 1) }
            'tasks' { return (@($Inv.tasks | Where-Object { "$($_.Task)|$($_.Command)" -eq $X }) | Select-Object -First 1) }
            'services' { return (@($Inv.services | Where-Object { "$($_.Name)|$($_.Path)" -eq $X }) | Select-Object -First 1) }
        }
        return $null
    }
    # Returns the old line that $X replaced when $X is the same thing after an update, otherwise $null.
    # Startup entries, tasks and services count as updated only when the new file is signed by a company and
    # runs in a normal way, and (when the last scan saved it) the company is the same one as before.
    function Find-UpdatedFrom([string]$Kind, [string]$X, $Gone, $Used, $OldSigners) {
        $kx = Get-VersionlessKey $Kind $X
        if ($kx -ceq $X) { return $null }
        $sx = ''
        if ($Kind -ne 'programs') {
            $it = Get-InvItem $Kind $X
            if (-not $it -or [string]$it.Risk -ne 'ok' -or -not [string]$it.Signer) { return $null }
            $sx = [string]$it.Signer
        }
        foreach ($o in @($Gone)) {
            if (-not $o -or $Used.Contains($o)) { continue }
            if ((Get-VersionlessKey $Kind $o) -ne $kx) { continue }
            if ($sx) { $so = [string](DictGet $OldSigners $o); if ($so -and $so -ne $sx) { continue } }
            return $o
        }
        return $null
    }
    # Only these kinds can change by a normal update. Certificates, accounts, shares and Defender
    # exclusions are always compared exactly.
    $updKinds = @('startup', 'tasks', 'services', 'programs')
    if ($prev -and (DictGet $prev '_complete') -eq $true) {
        $oldSigners = DictGet $prev '_signers'
        foreach ($k in @($snap.Keys)) {
            $old = @(DictGet $prev $k | ForEach-Object { [string]$_ })
            $new = @($snap[$k])
            $gone = @($old | Where-Object { $new -notcontains $_ })
            $usedOld = New-Object 'System.Collections.Generic.HashSet[string]'
            foreach ($x in $new) {
                if ($old -notcontains $x) {
                    $was = $null
                    if ($updKinds -contains $k) { try { $was = Find-UpdatedFrom $k $x $gone $usedOld $oldSigners } catch { $was = $null } }
                    if ($was) {
                        # The same program after an update: listed in the changes table, not raised as a problem.
                        [void]$usedOld.Add($was)
                        $Changes.Add([pscustomobject][ordered]@{ Kind = $k; KindAr = $labels[$k]; Change = 'updated'; Item = $x; Old = $was })
                        continue
                    }
                    $Changes.Add([pscustomobject][ordered]@{ Kind = $k; KindAr = $labels[$k]; Change = 'added'; Item = $x })
                    if ($sevNew[$k] -eq 'info') { continue }
                    # Your own tools (Smile Booster, Smile4Gaming channel tools) are listed in the changes table but not raised as a problem.
                    if ($x -match $script:OwnAppsRx) { continue }
                    $cf = $null; try { $cf = Get-ChangeFix $k $x } catch {}
                    if ($cf -and $cf.Skip) { continue }
                    $cfFix = $null; $cfAr = ''; if ($cf) { $cfFix = $cf.Fix; $cfAr = $cf.FixAr }
                    Add-Finding -Sev $sevNew[$k] -Cat changes -Title ((T "انضاف من آخر فحص: " "Added since the last scan: ") + $labels[$k]) `
                        -Why (T 'هذا الشي ما كان موجود في الفحص اللي قبل. إذا أنت اللي ضفته، عادي.' 'This wasn''t there in the previous scan. If you added it, it''s fine.') -Item $x -Fix $cfFix -FixAr $cfAr
                }
            }
            foreach ($x in $gone) { if (-not $usedOld.Contains($x)) { $Changes.Add([pscustomobject][ordered]@{ Kind = $k; KindAr = $labels[$k]; Change = 'removed'; Item = $x }) } }
        }
        $Inv.previousScan = [string](DictGet $prev '_time')
    }
    $snap._signers = $signers
    $snap._time = $ScanStart.ToString('s')
    $snap._complete = $true
} catch { Write-Err 'changes' $_ }

# =============================================================================================
# Write reports
# =============================================================================================
$sorted = @($script:Findings | Sort-Object @{ Expression = { $script:SevRank[$_.Severity] }; Descending = $true }, Category)
$counts = [ordered]@{ critical = 0; high = 0; medium = 0; low = 0; info = 0 }
foreach ($f in $sorted) { $counts[$f.Severity]++ }
$Meta = [ordered]@{
    Tool = 'PCGuard'; Version = '1.3'; Computer = $env:COMPUTERNAME; User = $env:USERNAME
    Windows = [string](Get-CimInstance Win32_OperatingSystem).Caption; Build = [Environment]::OSVersion.Version.ToString()
    Started = $ScanStart.ToString('s'); Finished = (Get-Date).ToString('s'); Minutes = [Math]::Round(((Get-Date) - $ScanStart).TotalMinutes, 1)
    Counts = $counts; ReportFolder = $OutDir; DefenderQuickScan = ($DefenderNormal -and -not $NoDefenderScan)
}
try {
    Write-JsonFile ([ordered]@{ Meta = $Meta; Findings = $sorted }) (Join-Path $OutDir 'findings.json')
    Write-JsonFile ([ordered]@{ Meta = $Meta; Findings = $sorted; Changes = $Changes; Inventory = $Inv }) (Join-Path $OutDir 'report.json')
    # The comparison snapshot is saved only after a complete scan, so a stopped scan never pollutes the next comparison.
    if ($snap) { Write-JsonFile $snap (Join-Path $script:ReportsRoot 'last_snapshot.json') }
} catch { Write-Err 'write_json' $_ }
$htmlPath = Join-Path $OutDir 'report.html'
try {
    $html = Build-ReportHtml -Meta $Meta -Findings $sorted -Inv $Inv -Changes $Changes
    Write-TextFile $html $htmlPath
} catch { Write-Err 'write_html' $_ }
[IO.File]::WriteAllText((Join-Path $script:ReportsRoot 'LATEST.txt'), "Scan_$Stamp", (New-Object System.Text.UTF8Encoding($false)))

Close-ProgressUI $ui
if (-not $env:SB_HEADLESS) { try { Start-Process -FilePath $htmlPath } catch {} }
$msg = (T "خلص الفحص." "Scan finished.") + $NL + $NL + (T "حرج: $($counts.critical)    عالي: $($counts.high)    متوسط: $($counts.medium)    منخفض: $($counts.low)" "Critical: $($counts.critical)    High: $($counts.high)    Medium: $($counts.medium)    Low: $($counts.low)") + $NL + $NL
if (($counts.critical + $counts.high + $counts.medium) -gt 0) { $msg += (T 'فتحت لك التقرير. عشان تصلح المشاكل، شغّل الملف (2- إصلاح المشاكل).' 'I opened the report for you. To fix the problems, run the file (2- Fix problems).') }
else { $msg += (T 'ما لقيت مشاكل مهمة. فتحت لك التقرير.' 'No important problems found. I opened the report for you.') }
Show-Msg $msg 'Information' | Out-Null
