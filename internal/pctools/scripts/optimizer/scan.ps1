# PC Optimizer - read-only scan
# This script ONLY reads information. It does not stop, disable or delete anything.
# Output: report.json next to this script.

$ErrorActionPreference = 'SilentlyContinue'
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$out  = Join-Path $here 'report.json'

function Get-ExePath([string]$cmd) {
    if ([string]::IsNullOrWhiteSpace($cmd)) { return $null }
    $cmd = [Environment]::ExpandEnvironmentVariables($cmd.Trim())
    if ($cmd.StartsWith('"')) {
        $end = $cmd.IndexOf('"', 1)
        if ($end -gt 1) { return $cmd.Substring(1, $end - 1) }
    }
    $idx = $cmd.ToLower().IndexOf('.exe')
    if ($idx -ge 0) { return $cmd.Substring(0, $idx + 4) }
    return ($cmd -split ' ')[0]
}

function Get-FileInfo([string]$path) {
    $r = [ordered]@{ Company = $null; Product = $null; Description = $null }
    if ($path -and (Test-Path -LiteralPath $path)) {
        $vi = (Get-Item -LiteralPath $path).VersionInfo
        $r.Company     = $vi.CompanyName
        $r.Product     = $vi.ProductName
        $r.Description = $vi.FileDescription
    }
    return $r
}

# ---------------- System ----------------
$os = Get-CimInstance Win32_OperatingSystem
$cs = Get-CimInstance Win32_ComputerSystem
$system = [ordered]@{
    ScanTime      = (Get-Date).ToString('s')
    IsAdmin       = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
    OS            = $os.Caption
    Build         = $os.BuildNumber
    TotalRAM_GB   = [math]::Round($cs.TotalPhysicalMemory / 1GB, 1)
    FreeRAM_GB    = [math]::Round(($os.FreePhysicalMemory * 1KB) / 1GB, 1)
    Uptime_Hours  = [math]::Round(((Get-Date) - $os.LastBootUpTime).TotalHours, 1)
    ProcessCount  = (Get-Process).Count
    PowerPlan     = (powercfg /getactivescheme) -join ' '
    Printers      = @(Get-Printer | Select-Object -ExpandProperty Name)
}

# ---------------- Processes (grouped by name, sorted by RAM) ----------------
$procs = Get-Process
$processes = $procs | Group-Object ProcessName | ForEach-Object {
    $grp = $_; $g = $grp.Group
    $first = $g | Where-Object { $_.Path } | Select-Object -First 1
    [pscustomobject][ordered]@{
        Name        = $grp.Name
        Count       = $grp.Count
        RAM_MB      = [math]::Round((($g | Measure-Object WorkingSet64 -Sum).Sum) / 1MB, 1)
        Private_MB  = [math]::Round((($g | Measure-Object PrivateMemorySize64 -Sum).Sum) / 1MB, 1)
        CPU_Sec     = [math]::Round((($g | Measure-Object CPU -Sum).Sum), 1)
        HasWindow   = [bool]($g | Where-Object { $_.MainWindowHandle -ne 0 })
        Path        = $first.Path
        Company     = $first.Company
        Description = $first.Description
    }
} | Sort-Object RAM_MB -Descending

# ---------------- Startup: Run keys + Startup folders ----------------
function Get-Approved([string]$approvedKey, [string]$name) {
    $v = (Get-ItemProperty -LiteralPath $approvedKey -Name $name -ErrorAction SilentlyContinue).$name
    if ($null -eq $v -or $v.Length -eq 0) { return 'Enabled' }
    if (($v[0] % 2) -eq 0) { return 'Enabled' } else { return 'Disabled' }
}

$approvedBaseCU = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved'
$approvedBaseLM = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved'

$runSources = @(
    @{ Source = 'HKCU_Run';   Key = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run';             Approved = "$approvedBaseCU\Run" },
    @{ Source = 'HKLM_Run';   Key = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Run';             Approved = "$approvedBaseLM\Run" },
    @{ Source = 'HKLM_Run32'; Key = 'HKLM:\Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Run'; Approved = "$approvedBaseLM\Run32" }
)

$startup = New-Object System.Collections.ArrayList
foreach ($src in $runSources) {
    $item = Get-Item -LiteralPath $src.Key
    if (-not $item) { continue }
    foreach ($n in $item.GetValueNames()) {
        if ([string]::IsNullOrEmpty($n)) { continue }
        $cmd = [string]$item.GetValue($n)
        $exe = Get-ExePath $cmd
        $fi  = Get-FileInfo $exe
        [void]$startup.Add([pscustomobject][ordered]@{
            Source = $src.Source; Name = $n; Command = $cmd; Exe = $exe
            State = (Get-Approved $src.Approved $n)
            Company = $fi.Company; Product = $fi.Product; Description = $fi.Description
        })
    }
}

$folders = @(
    @{ Source = 'UserStartupFolder';   Path = [Environment]::GetFolderPath('Startup');       Approved = "$approvedBaseCU\StartupFolder" },
    @{ Source = 'CommonStartupFolder'; Path = [Environment]::GetFolderPath('CommonStartup'); Approved = "$approvedBaseLM\StartupFolder" }
)
$shell = New-Object -ComObject WScript.Shell
foreach ($f in $folders) {
    Get-ChildItem -LiteralPath $f.Path -File | Where-Object { $_.Name -ne 'desktop.ini' } | ForEach-Object {
        $target = $_.FullName
        if ($_.Extension -eq '.lnk') { $target = $shell.CreateShortcut($_.FullName).TargetPath }
        $fi = Get-FileInfo $target
        [void]$startup.Add([pscustomobject][ordered]@{
            Source = $f.Source; Name = $_.Name; Command = $target; Exe = $target
            State = (Get-Approved $f.Approved $_.Name)
            Company = $fi.Company; Product = $fi.Product; Description = $fi.Description
        })
    }
}

# ---------------- Startup: Store (UWP) apps ----------------
$storeStartup = New-Object System.Collections.ArrayList
$sad = 'HKCU:\Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\SystemAppData'
Get-ChildItem -LiteralPath $sad | ForEach-Object {
    $pkg = $_.PSChildName
    Get-ChildItem -LiteralPath $_.PSPath | ForEach-Object {
        $p = Get-ItemProperty -LiteralPath $_.PSPath
        if ($null -ne $p.State) {
            $st = switch ([int]$p.State) { 0 {'Disabled'} 1 {'DisabledByUser'} 2 {'Enabled'} 3 {'DisabledByPolicy'} 4 {'EnabledByPolicy'} default {"Unknown($($p.State))"} }
            [void]$storeStartup.Add([pscustomobject][ordered]@{ Package = $pkg; TaskId = $_.PSChildName; State = $st })
        }
    }
}

# ---------------- Scheduled tasks (non-Microsoft, not disabled) ----------------
$tasks = Get-ScheduledTask | Where-Object { $_.TaskPath -notlike '\Microsoft\*' -and $_.State -ne 'Disabled' } | ForEach-Object {
    $t = $_; $act = ($t.Actions | Select-Object -First 1)
    $exe = if ($act.Execute) { [Environment]::ExpandEnvironmentVariables($act.Execute.Trim('"')) } else { $null }
    $fi  = Get-FileInfo $exe
    $trig = @($t.Triggers | ForEach-Object { $_.CimClass.CimClassName -replace 'MSFT_Task','' -replace 'Trigger','' })
    [pscustomobject][ordered]@{
        TaskName = $t.TaskName; TaskPath = $t.TaskPath; State = [string]$t.State
        Triggers = ($trig -join ','); Execute = $exe; Arguments = $act.Arguments
        Author = $t.Author; Company = $fi.Company; Description = $fi.Description
    }
}

# ---------------- Services ----------------
$optionalMs = @('DiagTrack','dmwappushservice','SysMain','WSearch','Spooler','Fax','MapsBroker','RetailDemo',
                'RemoteRegistry','XblAuthManager','XblGameSave','XboxNetApiSvc','XboxGipSvc','WerSvc','lfsvc',
                'PhoneSvc','WbioSrvc','wisvc','TrkWks','WpcMonSvc','SEMgrSvc','icssvc','SharedAccess','WMPNetworkSvc')
$procById = @{}
foreach ($p in $procs) { $procById[$p.Id] = $p }

$services = Get-CimInstance Win32_Service | ForEach-Object {
    $s = $_; $exe = Get-ExePath $s.PathName
    $fi  = Get-FileInfo $exe
    $isMs = ($fi.Company -like '*Microsoft*') -or ($exe -like "$env:windir\*" -and -not $fi.Company)
    if ((-not $isMs) -or ($optionalMs -contains $_.Name)) {
        $ram = $null
        if ($_.ProcessId -and $procById.ContainsKey([int]$_.ProcessId) -and ($exe -notlike '*svchost.exe')) {
            $ram = [math]::Round($procById[[int]$_.ProcessId].WorkingSet64 / 1MB, 1)
        }
        [pscustomobject][ordered]@{
            Name = $_.Name; DisplayName = $_.DisplayName; State = $_.State; StartMode = $_.StartMode
            DelayedStart = $_.DelayedAutoStart; Exe = $exe; RAM_MB = $ram
            Company = $fi.Company; IsMicrosoft = [bool]$isMs; Description = $_.Description
        }
    }
} | Sort-Object IsMicrosoft, Name

# ---------------- Write report ----------------
$report = [ordered]@{
    System       = $system
    Processes    = @($processes)
    Startup      = @($startup)
    StoreStartup = @($storeStartup)
    Tasks        = @($tasks)
    Services     = @($services)
}
$report | ConvertTo-Json -Depth 6 | Out-File -LiteralPath $out -Encoding UTF8

if ($env:SB_HEADLESS) { exit }   # Smile Booster shows the result itself
Add-Type -AssemblyName System.Windows.Forms
$msg = "انتهى الفحص بنجاح ✅`n`nلم يتم إيقاف أو حذف أي شيء.`n`nارجع إلى Claude واكتب: خلصت"
$opts = [System.Windows.Forms.MessageBoxOptions]::RtlReading -bor [System.Windows.Forms.MessageBoxOptions]::RightAlign
[System.Windows.Forms.MessageBox]::Show([string]$msg, [string]'PC Optimizer', [System.Windows.Forms.MessageBoxButtons]::OK, [System.Windows.Forms.MessageBoxIcon]::Information, [System.Windows.Forms.MessageBoxDefaultButton]::Button1, $opts) | Out-Null
