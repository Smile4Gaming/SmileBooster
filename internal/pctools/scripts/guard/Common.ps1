# PCGuard - Common.ps1
# T picks the text for the program language (Smile Booster sets SB_LANG=en or ar).
function T([string]$ar, [string]$en) { if ($env:SB_LANG -eq 'ar') { return $ar }; return $en }
# Shared helpers for Scan.ps1 and Fix.ps1. This file only defines functions and settings.

$ErrorActionPreference = 'SilentlyContinue'
Set-StrictMode -Off

$script:AppRoot = $PSScriptRoot
$script:ReportsRoot = Join-Path $script:AppRoot 'Reports'
$script:QuarantineRoot = Join-Path $script:AppRoot 'Quarantine'
$script:AppTitle = (T 'حارس الجهاز - PCGuard' 'PC protection - PCGuard')

Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
Add-Type -AssemblyName System.Web.Extensions
[System.Windows.Forms.Application]::EnableVisualStyles()

$script:Ser = New-Object System.Web.Script.Serialization.JavaScriptSerializer
$script:Ser.MaxJsonLength = [int]::MaxValue
$script:Ser.RecursionLimit = 256

# Processes that this tool must never stop (chat/streaming apps, game launchers, anti-cheat, Windows core).
$script:ProtectedProcRx = '(?i)^(discord|discordptb|discordcanary|discorddevelopment|obs|obs32|obs64|obs-browser-page|streamlabs.*|steam|steamservice|steamwebhelper|beservice|bedaisy|battleye.*|easyanticheat.*|eac.*launcher|vgc|vgtray|escapefromtarkov|bsglauncher|goxlr.*|streamdeck|explorer|svchost|csrss|lsass|winlogon|services|smss|wininit|dwm|system|registry|msmpeng|nissrv|securityhealth.*|claude|smilebooster|ffmpeg)$'

# --------------------------------------------------------------------------------------------
# Admin / elevation
# --------------------------------------------------------------------------------------------
function Test-IsAdmin {
    $id = [Security.Principal.WindowsIdentity]::GetCurrent()
    return ([Security.Principal.WindowsPrincipal]$id).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}

function Invoke-SelfElevate([string]$ScriptPath, [string]$ExtraArgs = '') {
    if (Test-IsAdmin) { return $false }
    if ($env:SB_HEADLESS) { return $false }   # Smile Booster already runs as administrator
    $psExe = Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
    $argLine = "-NoProfile -ExecutionPolicy Bypass -STA -WindowStyle Hidden -File `"$ScriptPath`" $ExtraArgs"
    try {
        Start-Process -FilePath $psExe -Verb RunAs -WindowStyle Hidden -ArgumentList $argLine -ErrorAction Stop | Out-Null
    } catch {
        Show-Msg (T "البرنامج يحتاج صلاحية المسؤول عشان يقدر يفحص الجهاز كامل.`n`nشغّله مرة ثانية واضغط (نعم) لما يطلب الصلاحية." "The program needs administrator rights to scan the whole PC.`n`nRun it again and press (Yes) when it asks for permission.") 'Warning' | Out-Null
    }
    return $true
}

# --------------------------------------------------------------------------------------------
# Arabic UI helpers (WinForms)
# --------------------------------------------------------------------------------------------
function Show-Msg([string]$Text, [string]$Icon = 'Information', [string]$Buttons = 'OK') {
    # Smile Booster runs this tool hidden and asks its own questions first: no message boxes.
    if ($env:SB_HEADLESS) { if ($Buttons -match 'Yes') { return [System.Windows.Forms.DialogResult]::Yes }; return [System.Windows.Forms.DialogResult]::OK }
    $opts = [System.Windows.Forms.MessageBoxOptions]::RightAlign -bor [System.Windows.Forms.MessageBoxOptions]::RtlReading
    return [System.Windows.Forms.MessageBox]::Show($Text, $script:AppTitle,
        [System.Windows.Forms.MessageBoxButtons]::$Buttons,
        [System.Windows.Forms.MessageBoxIcon]::$Icon,
        [System.Windows.Forms.MessageBoxDefaultButton]::Button1, $opts)
}

function New-ProgressUI([string]$Title) {
    if ($env:SB_HEADLESS) { return @{ Headless = $true } }   # progress goes to $env:SB_PROGRESS instead
    $f = New-Object System.Windows.Forms.Form
    $f.Text = $script:AppTitle
    $f.Width = 600; $f.Height = 210
    $f.StartPosition = 'CenterScreen'
    $f.FormBorderStyle = 'FixedDialog'
    $f.MaximizeBox = $false
    $f.RightToLeft = [System.Windows.Forms.RightToLeft]::Yes
    $f.RightToLeftLayout = $true
    $f.ShowInTaskbar = $true

    $l1 = New-Object System.Windows.Forms.Label
    $l1.Font = New-Object System.Drawing.Font('Segoe UI', 13, [System.Drawing.FontStyle]::Bold)
    $l1.AutoSize = $false; $l1.Left = 14; $l1.Top = 14; $l1.Width = 556; $l1.Height = 34
    $l1.Text = $Title

    $l2 = New-Object System.Windows.Forms.Label
    $l2.Font = New-Object System.Drawing.Font('Segoe UI', 11)
    $l2.AutoSize = $false; $l2.Left = 14; $l2.Top = 54; $l2.Width = 556; $l2.Height = 30
    $l2.Text = '...'

    $pb = New-Object System.Windows.Forms.ProgressBar
    $pb.Left = 14; $pb.Top = 94; $pb.Width = 556; $pb.Height = 26
    $pb.Minimum = 0; $pb.Maximum = 100; $pb.RightToLeftLayout = $true

    $l3 = New-Object System.Windows.Forms.Label
    $l3.Font = New-Object System.Drawing.Font('Segoe UI', 9)
    $l3.AutoSize = $false; $l3.Left = 14; $l3.Top = 128; $l3.Width = 556; $l3.Height = 24
    $l3.ForeColor = [System.Drawing.Color]::DimGray
    $l3.Text = (T 'لا تسكّر هذي النافذة لين يخلص.' 'Don''t close this window until it finishes.')

    $f.Controls.AddRange(@($l1, $l2, $pb, $l3))
    $f.Show()
    [System.Windows.Forms.Application]::DoEvents()
    return @{ Form = $f; Step = $l2; Bar = $pb; Note = $l3 }
}

function Set-Progress($ui, [int]$Pct, [string]$Text) {
    if ($env:SB_PROGRESS) { try { [IO.File]::WriteAllText($env:SB_PROGRESS, ([string][Math]::Max(0, [Math]::Min(100, $Pct)) + '|' + $Text), (New-Object System.Text.UTF8Encoding($false))) } catch {} }
    if (-not $ui -or $ui.Headless) { return }
    try {
        if ($Text) { $ui.Step.Text = $Text }
        $ui.Bar.Value = [Math]::Max(0, [Math]::Min(100, $Pct))
        [System.Windows.Forms.Application]::DoEvents()
    } catch {}
}

function Close-ProgressUI($ui) { if ($ui -and $ui.Form) { try { $ui.Form.Close(); $ui.Form.Dispose() } catch {} } }

# Runs an external program without freezing the window.
function Invoke-Waiting([string]$File, [string]$ArgLine, [int]$TimeoutSec = 600, [switch]$Visible) {
    $style = 'Hidden'; if ($Visible) { $style = 'Normal' }
    try {
        if ($ArgLine) { $p = Start-Process -FilePath $File -ArgumentList $ArgLine -WindowStyle $style -PassThru -ErrorAction Stop }
        else { $p = Start-Process -FilePath $File -WindowStyle $style -PassThru -ErrorAction Stop }
    } catch { return $null }
    $sw = [Diagnostics.Stopwatch]::StartNew()
    while (-not $p.HasExited) {
        Start-Sleep -Milliseconds 250
        [System.Windows.Forms.Application]::DoEvents()
        if ($sw.Elapsed.TotalSeconds -gt $TimeoutSec) { return $null }
    }
    return $p.ExitCode
}

# --------------------------------------------------------------------------------------------
# JSON / files
# --------------------------------------------------------------------------------------------
function Read-JsonFile([string]$Path) {
    try {
        if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) { return $null }
        return $script:Ser.DeserializeObject([IO.File]::ReadAllText($Path))
    } catch { return $null }
}

function Write-JsonFile($Obj, [string]$Path) {
    $json = ConvertTo-Json -InputObject $Obj -Depth 8
    [IO.File]::WriteAllText($Path, $json, (New-Object System.Text.UTF8Encoding($false)))
}

function Write-TextFile([string]$Text, [string]$Path) {
    [IO.File]::WriteAllText($Path, $Text, (New-Object System.Text.UTF8Encoding($true)))
}

function DictGet($d, [string]$Key) {
    if ($null -eq $d) { return $null }
    if ($d -is [System.Collections.IDictionary]) {
        # Dictionary<,> and Hashtable have ContainsKey; OrderedDictionary only has Contains.
        try { if ($d.ContainsKey($Key)) { return $d[$Key] } else { return $null } } catch {}
        try { if ($d.Contains($Key)) { return $d[$Key] } } catch {}
    }
    return $null
}

# --------------------------------------------------------------------------------------------
# File signatures
# --------------------------------------------------------------------------------------------
$script:SigCache = @{}
function Get-FileSig([string]$Path) {
    if (-not $Path) { return [pscustomobject]@{ Exists = $false; Status = 'NoPath'; Signed = $false; Signer = ''; IsMicrosoft = $false; Company = ''; Description = '' } }
    $key = $Path.ToLowerInvariant()
    if ($script:SigCache.ContainsKey($key)) { return $script:SigCache[$key] }
    $r = [pscustomobject]@{ Exists = $false; Status = 'Missing'; Signed = $false; Signer = ''; IsMicrosoft = $false; Company = ''; Description = '' }
    if (Test-Path -LiteralPath $Path -PathType Leaf) {
        $r.Exists = $true
        $s = Get-AuthenticodeSignature -LiteralPath $Path
        if ($s) {
            $r.Status = [string]$s.Status
            $r.Signed = ($r.Status -eq 'Valid')
            if ($s.SignerCertificate) {
                try { $r.Signer = $s.SignerCertificate.GetNameInfo([Security.Cryptography.X509Certificates.X509NameType]::SimpleName, $false) } catch { $r.Signer = $s.SignerCertificate.Subject }
            }
        }
        try {
            $vi = (Get-Item -LiteralPath $Path -Force).VersionInfo
            $r.Company = [string]$vi.CompanyName
            $r.Description = [string]$vi.FileDescription
        } catch {}
        $r.IsMicrosoft = ($r.Signed -and $r.Signer -match '(?i)^Microsoft')
    }
    $script:SigCache[$key] = $r
    return $r
}

function Get-Sha256([string]$Path) {
    try { return (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash } catch { return '' }
}

# --------------------------------------------------------------------------------------------
# Path / name heuristics
# --------------------------------------------------------------------------------------------
$script:UserDirList = @($env:APPDATA, $env:LOCALAPPDATA, $env:TEMP, $env:ProgramData,
    (Join-Path $env:SystemDrive 'Users\Public'), (Join-Path $env:USERPROFILE 'Downloads'),
    (Join-Path $env:USERPROFILE 'Desktop'), (Join-Path $env:USERPROFILE 'Documents'),
    (Join-Path $env:SystemRoot 'Temp'), (Join-Path $env:USERPROFILE 'AppData\LocalLow')) |
    Where-Object { $_ } | ForEach-Object { $_.TrimEnd('\') } | Select-Object -Unique
$script:UserDirRx = '(?i)^(' + ((@($script:UserDirList) | ForEach-Object { [regex]::Escape($_) }) -join '|') + ')\\'

function Test-UserPath([string]$Path) {
    if (-not $Path) { return $false }
    return ([Environment]::ExpandEnvironmentVariables($Path) -match $script:UserDirRx)
}

# 'C:\Users\x\AppData\Roaming\Elgato\StreamDeck\Plugins\a\b.exe' -> 'Elgato\StreamDeck'
function Get-AppRootKey([string]$Path) {
    $p = [Environment]::ExpandEnvironmentVariables($Path)
    foreach ($root in (@($script:UserDirList) | Sort-Object Length -Descending)) {
        if ($p.StartsWith($root + '\', [StringComparison]::OrdinalIgnoreCase)) {
            $parts = @($p.Substring($root.Length + 1) -split '\\')
            if ($parts.Count -ge 3) { return ($parts[0] + '\' + $parts[1]) }
            return $parts[0]
        }
    }
    return (Split-Path $p -Parent)
}

function Test-RandomName([string]$Name) {
    if (-not $Name) { return $false }
    $b = [IO.Path]::GetFileNameWithoutExtension($Name)
    if ($b -notmatch '^[A-Za-z0-9]{7,32}$') { return $false }
    $letters = ($b -replace '[^A-Za-z]', '')
    if ($letters.Length -lt 6) { return $false }
    $vowels = ($letters -replace '[^aeiouyAEIOUY]', '').Length
    $ratio = $vowels / $letters.Length
    $digits = ($b -replace '[^0-9]', '').Length
    $changes = 0; $prev = ''
    foreach ($ch in $b.ToCharArray()) {
        if ([char]::IsUpper($ch)) { $t = 'U' } elseif ([char]::IsLower($ch)) { $t = 'L' } else { $t = 'D' }
        if ($prev -and $t -ne $prev) { $changes++ }
        $prev = $t
    }
    # longest run of lower-case consonants (CamelCase words and acronyms like "GoXLR" do not count)
    $maxRun = 0; $run = 0
    foreach ($ch in $b.ToCharArray()) {
        if ([char]::IsLower($ch) -and 'aeiou'.IndexOf($ch) -lt 0) { $run++; if ($run -gt $maxRun) { $maxRun = $run } } else { $run = 0 }
    }
    if ($digits -ge 2 -and $changes -ge 4 -and $ratio -le 0.35) { return $true }
    if ($digits -ge 3 -and $changes -ge 6) { return $true }
    if ($ratio -le 0.15 -and $changes -ge 4) { return $true }
    return ($ratio -le 0.3 -and $changes -ge 3 -and $maxRun -ge 4)
}

function Get-ExeFromCommand([string]$Command) {
    if (-not $Command) { return $null }
    $c = [Environment]::ExpandEnvironmentVariables($Command.Trim())
    if ($c -match '^"([^"]+)"') { return $Matches[1] }
    if ($c -match '^(.+?\.(exe|com|bat|cmd|vbs|vbe|js|jse|wsf|ps1|scr|pif|cpl|hta|dll|lnk|msi))(\s|,|$)') { return $Matches[1] }
    return ($c -split '\s+')[0]
}

function Resolve-SystemExe([string]$Exe) {
    if (-not $Exe) { return $Exe }
    if ($Exe -match '\\') { return $Exe }
    $n = $Exe; if ($n -notmatch '\.\w{2,4}$') { $n = "$n.exe" }
    foreach ($d in @((Join-Path $env:SystemRoot 'System32'), $env:SystemRoot, (Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0'))) {
        $c = Join-Path $d $n
        if (Test-Path -LiteralPath $c) { return $c }
    }
    return $Exe
}

# Command lines that malware commonly uses.
$script:RxSuspiciousCmd = '(?i)(-e(nc|ncodedcommand)?\s+[A-Za-z0-9+/=]{40,}|frombase64string|downloadstring|downloadfile|downloaddata|invoke-expression|\biex\s*\(|\|\s*iex\b|net\.webclient|start-bitstransfer|invoke-webrequest[^|]*\|\s*iex|mshta(\.exe)?["'']?\s+["'']?(https?:|javascript:|vbscript:)|regsvr32[^\n]*/i:\s*https?:|rundll32(\.exe)?["'']?\s+javascript:|certutil[^\n]*(-urlcache|-decode)|bitsadmin[^\n]*/transfer|-nop\b[^\n]*-w(indowstyle)?\s+h(idden)?)'
$script:RxLolbin = '(?i)\\(powershell|pwsh|cmd|wscript|cscript|mshta|rundll32|regsvr32|certutil|bitsadmin|msiexec|conhost|forfiles|curl|wmic)\.exe$'

# The owner's own programs (made by him, not signed). They are never reported as suspicious.
# The owner's own tools: Smile Booster and the Smile4Gaming channel tools (S4G-...).
$script:OwnAppsRx = '(?i)\\Smile ?Booster\\|\\Smile4Gaming[^\\|]*\\|\\S4G-[^\\|]*\\'

# Addresses inside the owner's own network: the home router range, Tailscale
# (100.64.0.0/10, *.ts.net), this PC, or a bare device name like "smile-server".
$script:TailscaleIpRx = '^100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\.'
function Test-PrivateHost([string]$HostName) {
    if (-not $HostName) { return $false }
    $h = $HostName.Trim().TrimEnd('.').Trim('[', ']')
    if ($h -match '^(10\.|192\.168\.|127\.|169\.254\.)' -or $h -match '^172\.(1[6-9]|2\d|3[01])\.' -or $h -match $script:TailscaleIpRx) { return $true }
    if ($h -match '(?i)^(::1$|f[cd][0-9a-f]{0,2}:|fe80:)') { return $true }
    if ($h -match '(?i)\.(ts\.net|local|lan|home\.arpa)$') { return $true }
    return ($h -match '^[A-Za-z][A-Za-z0-9-]*$')
}

# Decides how risky a command (startup entry, task action, service path) is.
function Get-CommandRisk([string]$Command) {
    $res = [pscustomobject]@{ Level = 'ok'; Exe = $null; Reason = ''; SigStatus = ''; Signer = ''; Target = $null }
    if (-not $Command) { return $res }
    $exp = [Environment]::ExpandEnvironmentVariables($Command)
    $exe = Resolve-SystemExe (Get-ExeFromCommand $Command)
    $res.Exe = $exe
    if ($exe -match $script:OwnAppsRx) { return $res }
    if ($exp -match $script:RxSuspiciousCmd) {
        $res.Level = 'high'
        $res.Reason = (T 'الأمر فيه طريقة تشغيل يستخدمها المخترقين عادةً، مثل تنزيل كود من الإنترنت أو تشغيل كود مخفي.' 'The command uses a method attackers often use, like downloading code from the internet or running hidden code.')
        return $res
    }
    if ($exe -match $script:RxLolbin) {
        if ($exp -match '(?i)([A-Z]:\\[^"''<>|\r\n]+?\.(js|jse|vbs|vbe|wsf|hta|ps1|bat|cmd|dll|exe|scr))') {
            $t = $Matches[1]; $res.Target = $t
            if (Test-UserPath $t) {
                $res.Level = 'high'
                $res.Reason = (T 'يشغّل ملف موجود في مجلد المستخدم أو مجلد مؤقت عن طريق أداة من Windows، وهذي طريقة معروفة عند البرامج الضارة.' 'It runs a file in the user folder or a temp folder through a Windows tool, a method known from malware.')
                $ts = Get-FileSig $t
                if ($ts.Signed) { $res.Level = 'ok'; $res.Reason = '' }
                return $res
            }
        }
        return $res
    }
    $sig = Get-FileSig $exe
    $res.SigStatus = $sig.Status; $res.Signer = $sig.Signer
    if (-not $sig.Exists) {
        $res.Level = 'missing'
        $res.Reason = (T 'الملف اللي يشير له مو موجود. غالباً بقايا برنامج انمسح.' 'The file it points to doesn''t exist. Usually leftovers of a removed program.')
        return $res
    }
    if ($sig.Status -eq 'HashMismatch') {
        $res.Level = 'high'
        $res.Reason = (T 'توقيع الملف مكسور، يعني الملف تعدّل بعد ما وقّعته الشركة.' 'The file''s signature is broken, which means the file was changed after the company signed it.')
        return $res
    }
    if (-not $sig.Signed) {
        if (Test-UserPath $exe) {
            $res.Level = 'high'
            $res.Reason = (T 'ملف غير موقّع من أي شركة، وموجود في مجلد المستخدم أو مجلد مؤقت.' 'A file not signed by any company, sitting in the user folder or a temp folder.')
        } else {
            $res.Level = 'unsigned'
            $res.Reason = (T 'ملف غير موقّع من أي شركة. كثير من البرامج المجانية الأصلية غير موقّعة، فإذا تعرف البرنامج خله.' 'A file not signed by any company. Many genuine free programs aren''t signed, so if you know the program, keep it.')
        }
        $leaf = Split-Path $exe -Leaf
        $parentLeaf = Split-Path (Split-Path $exe -Parent) -Leaf
        if ((Test-RandomName $leaf) -or (Test-RandomName $parentLeaf)) {
            $res.Level = 'critical'
            $res.Reason = $res.Reason + (T ' واسم الملف أو المجلد عشوائي، وهذي علامة قوية على برنامج ضار.' ' The file or folder name is random, which is a strong sign of malware.')
        }
    }
    return $res
}

# --------------------------------------------------------------------------------------------
# Fast limited file walker (skips huge cache folders and links)
# --------------------------------------------------------------------------------------------
function Get-FilesLimited([string]$Root, [int]$MaxDepth, [string]$ExcludeDirRx, [string]$IncludeExtRx, [datetime]$Since, [int]$Max = 4000) {
    $res = New-Object System.Collections.Generic.List[object]
    if (-not $Root -or -not (Test-Path -LiteralPath $Root)) { return , $res }
    $q = New-Object System.Collections.Generic.Queue[object]
    $q.Enqueue(@($Root, 0))
    while ($q.Count -gt 0 -and $res.Count -lt $Max) {
        $cur = $q.Dequeue(); $dir = [string]$cur[0]; $depth = [int]$cur[1]
        try {
            foreach ($f in [IO.Directory]::EnumerateFiles($dir)) {
                if ($f -notmatch $IncludeExtRx) { continue }
                try {
                    $fi = New-Object IO.FileInfo($f)
                    if ($fi.CreationTime -ge $Since -or $fi.LastWriteTime -ge $Since) { $res.Add($fi) }
                } catch {}
                if ($res.Count -ge $Max) { break }
            }
        } catch {}
        if ($depth -lt $MaxDepth) {
            try {
                foreach ($sub in [IO.Directory]::EnumerateDirectories($dir)) {
                    $name = [IO.Path]::GetFileName($sub)
                    if ($ExcludeDirRx -and $name -match $ExcludeDirRx) { continue }
                    try { if (([IO.File]::GetAttributes($sub) -band [IO.FileAttributes]::ReparsePoint) -ne 0) { continue } } catch { continue }
                    $q.Enqueue(@($sub, ($depth + 1)))
                }
            } catch {}
        }
    }
    return , $res
}

# --------------------------------------------------------------------------------------------
# Findings
# --------------------------------------------------------------------------------------------
$script:SevRank = @{ critical = 4; high = 3; medium = 2; low = 1; info = 0 }
$script:SevAr = @{ critical = (T 'حرج' 'Critical'); high = (T 'عالي' 'High'); medium = (T 'متوسط' 'Medium'); low = (T 'منخفض' 'Low'); info = (T 'للعلم' 'Info') }
$script:CatAr = [ordered]@{
    defender  = (T 'حماية Windows و Defender' 'Windows protection and Defender')
    process   = (T 'البرامج الشغالة الحين' 'Programs running now')
    network   = (T 'الاتصالات بالإنترنت' 'Internet connections')
    startup   = (T 'البرامج اللي تشتغل تلقائياً' 'Programs that start automatically')
    browser   = (T 'المتصفحات والإضافات' 'Browsers and extensions')
    shortcut  = (T 'اختصارات المتصفحات' 'Browser shortcuts')
    games     = (T 'لانشرات الألعاب و Discord' 'Game launchers and Discord')
    accounts  = (T 'الحسابات والإيميلات' 'Accounts and emails')
    programs  = (T 'البرامج المثبتة' 'Installed programs')
    files     = (T 'ملفات مشبوهة' 'Suspicious files')
    registry  = (T 'الريجستري وسياسات النظام' 'Registry and system policies')
    certs     = (T 'الشهادات وإعدادات الشبكة' 'Certificates and network settings')
    storage   = (T 'صلاحيات الأقراص والمشاركة' 'Drive permissions and sharing')
    remote    = (T 'التحكم عن بعد والمستخدمين' 'Remote control and users')
    changes   = (T 'تغييرات من آخر فحص' 'Changes since the last scan')
}
$script:Findings = New-Object System.Collections.Generic.List[object]
$script:FindingKeys = New-Object 'System.Collections.Generic.HashSet[string]'
$script:FindingSeq = 0

function Add-Finding {
    param(
        [string]$Sev, [string]$Cat, [string]$Title, [string]$Why,
        [string]$Advice = '', [string]$Item = '', $Data = $null, $Fix = $null, [string]$FixAr = ''
    )
    $key = ($Cat + '|' + $Title + '|' + $Item).ToLowerInvariant()
    if (-not $script:FindingKeys.Add($key)) { return }
    $script:FindingSeq++
    $script:Findings.Add([pscustomobject][ordered]@{
            Id = ('F{0:D3}' -f $script:FindingSeq)
            Severity = $Sev
            SeverityAr = $script:SevAr[$Sev]
            Category = $Cat
            CategoryAr = $script:CatAr[$Cat]
            Title = $Title
            Why = $Why
            Advice = $Advice
            Item = $Item
            Data = $Data
            Fix = $Fix
            FixAr = $FixAr
        })
}

function Get-RegValueSafe([string]$Key, [string]$Name) {
    try {
        $i = Get-Item -LiteralPath $Key -ErrorAction Stop
        return $i.GetValue($Name, $null, 'DoNotExpandEnvironmentNames')
    } catch { return $null }
}

function Get-UninstallEntries {
    $roots = @('HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall',
        'HKLM:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall',
        'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall')
    $list = New-Object System.Collections.Generic.List[object]
    foreach ($r in $roots) {
        foreach ($k in @(Get-ChildItem -LiteralPath $r -ErrorAction SilentlyContinue)) {
            $p = Get-ItemProperty -LiteralPath $k.PSPath -ErrorAction SilentlyContinue
            if (-not $p -or -not $p.DisplayName) { continue }
            if ($p.SystemComponent -eq 1 -and -not $p.UninstallString) { continue }
            $list.Add([pscustomobject]@{
                    Name = [string]$p.DisplayName; Version = [string]$p.DisplayVersion; Publisher = [string]$p.Publisher
                    InstallDate = [string]$p.InstallDate; InstallLocation = [string]$p.InstallLocation; DisplayIcon = [string]$p.DisplayIcon
                    UninstallString = [string]$p.UninstallString; QuietUninstallString = [string]$p.QuietUninstallString
                    Key = $k.Name; KeyName = $k.PSChildName; Scope = $(if ($r -like 'HKCU*') { 'User' } else { 'Machine' })
                })
        }
    }
    return , $list
}

function ConvertTo-HtmlText([string]$s) { return [System.Net.WebUtility]::HtmlEncode([string]$s) }

# 'HKCU:\x', 'Registry::HKEY_..\x', 'Microsoft.PowerShell.Core\Registry::...' -> 'HKEY_CURRENT_USER\x'
function ConvertTo-NativeKey([string]$k) {
    if (-not $k) { return $k }
    $k = $k -replace '^Microsoft\.PowerShell\.Core\\Registry::', ''
    $k = $k -replace '^Registry::', ''
    $k = $k -replace '^(?i)HKCU:\\', 'HKEY_CURRENT_USER\'
    $k = $k -replace '^(?i)HKLM:\\', 'HKEY_LOCAL_MACHINE\'
    $k = $k -replace '^(?i)HKCU\\', 'HKEY_CURRENT_USER\'
    $k = $k -replace '^(?i)HKLM\\', 'HKEY_LOCAL_MACHINE\'
    return $k
}

function Get-KnownFolder([string]$ShellName) {
    try { return (New-Object -ComObject Shell.Application).Namespace("shell:$ShellName").Self.Path } catch { return $null }
}
