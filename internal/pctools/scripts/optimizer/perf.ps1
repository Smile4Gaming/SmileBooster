# PC Optimizer - performance check (READ-ONLY: changes nothing)
# Output: perf-report.json next to this script.

$ErrorActionPreference = 'SilentlyContinue'
$here = Split-Path -Parent $MyInvocation.MyCommand.Path
$out  = Join-Path $here 'perf-report.json'
$rep  = [ordered]@{ Time = (Get-Date).ToString('s') }

# ---------- CPU / board / BIOS ----------
$cpu  = Get-CimInstance Win32_Processor | Select-Object -First 1
$bios = Get-CimInstance Win32_BIOS
$bb   = Get-CimInstance Win32_BaseBoard
$os   = Get-CimInstance Win32_OperatingSystem
$rep.System = [ordered]@{
    CPU = $cpu.Name; CPU_MaxMHz = $cpu.MaxClockSpeed
    Board = "$($bb.Manufacturer) $($bb.Product)"
    BIOS_Version = $bios.SMBIOSBIOSVersion
    BIOS_Date = $(if ($bios.ReleaseDate) { $bios.ReleaseDate.ToString('yyyy-MM-dd') } else { $null })
    OS = $os.Caption; Build = "$($os.BuildNumber)"; DisplayVersion = (Get-ItemProperty 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion').DisplayVersion
    PowerPlan = (powercfg /getactivescheme) -join ' '
}

# ---------- RAM speed ----------
$rep.RAM = @(Get-CimInstance Win32_PhysicalMemory | ForEach-Object {
    [pscustomobject][ordered]@{
        Slot = $_.DeviceLocator; Maker = $_.Manufacturer; Part = ("$($_.PartNumber)").Trim()
        SizeGB = [math]::Round($_.Capacity / 1GB, 0)
        RatedSpeed = $_.Speed; RunningSpeed = $_.ConfiguredClockSpeed
    }
})

# ---------- Disks: which drive letter is on which physical disk ----------
$phys = @{}
Get-PhysicalDisk | ForEach-Object { $phys[[string]$_.DeviceId] = $_ }
$rep.Drives = @(Get-Partition | Where-Object { $_.DriveLetter } | ForEach-Object {
    $part = $_
    $pd  = $phys[[string]$part.DiskNumber]
    $vol = Get-Volume -DriveLetter $part.DriveLetter
    [pscustomobject][ordered]@{
        Letter = "$($part.DriveLetter):"; Disk = $pd.FriendlyName; Bus = [string]$pd.BusType; Media = [string]$pd.MediaType
        SizeGB = [math]::Round($vol.Size / 1GB, 0); FreeGB = [math]::Round($vol.SizeRemaining / 1GB, 0); Label = $vol.FileSystemLabel
    }
})

# ---------- Where is Tarkov installed ----------
$found = New-Object System.Collections.ArrayList
$uninst = @('HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*',
            'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*',
            'HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*')
$apps = Get-ItemProperty $uninst
foreach ($a in $apps) {
    if ($a.DisplayName -match 'Tarkov|BsgLauncher|Battlestate') {
        [void]$found.Add([pscustomobject]@{ Source = 'Uninstall'; Name = $a.DisplayName; Path = $a.InstallLocation })
    }
}
$roots = New-Object System.Collections.ArrayList   # each: @{ Path; Depth }
Get-PSDrive -PSProvider FileSystem | Where-Object { $_.Root -match '^[A-Z]:\\$' } | ForEach-Object {
    $drv = $_.Root
    [void]$roots.Add(@{ Path = $drv; Depth = 1 })
    foreach ($sub in 'Battlestate Games', 'Games', 'Program Files', 'Program Files (x86)') {
        $p = Join-Path $drv $sub
        if (Test-Path -LiteralPath $p) { [void]$roots.Add(@{ Path = $p; Depth = 2 }) }
    }
}
# Steam libraries
$steamCfgs = @('E:\Program Files (x86)\Steam\steamapps\libraryfolders.vdf', 'C:\Program Files (x86)\Steam\steamapps\libraryfolders.vdf')
$steamReg = (Get-ItemProperty 'HKCU:\Software\Valve\Steam' -ErrorAction SilentlyContinue).SteamPath
if ($steamReg) { $steamCfgs += (Join-Path ($steamReg -replace '/', '\') 'steamapps\libraryfolders.vdf') }
$steamCfgs = @($steamCfgs | Select-Object -Unique)
foreach ($cfg in $steamCfgs) {
    if (Test-Path -LiteralPath $cfg) {
        Select-String -LiteralPath $cfg -Pattern '"path"\s+"([^"]+)"' | ForEach-Object {
            $lib = ($_.Matches[0].Groups[1].Value -replace '\\\\', '\') + '\steamapps\common'
            if (Test-Path -LiteralPath $lib) { [void]$roots.Add(@{ Path = $lib; Depth = 1 }) }
        }
    }
}
foreach ($r in $roots) {
    Get-ChildItem -LiteralPath $r.Path -Filter 'EscapeFromTarkov*.exe' -Recurse -Depth $r.Depth -File | ForEach-Object {
        [void]$found.Add([pscustomobject]@{ Source = 'File'; Name = $_.Name; Path = $_.DirectoryName })
    }
}
$rep.Tarkov = @($found | Sort-Object Path -Unique)

# ---------- Monitors: current vs. best refresh rate ----------
Add-Type -TypeDefinition @"
using System;
using System.Runtime.InteropServices;
public class DispInfo {
  [StructLayout(LayoutKind.Sequential, CharSet=CharSet.Unicode)]
  public struct DEVMODE {
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst=32)] public string dmDeviceName;
    public short dmSpecVersion; public short dmDriverVersion; public short dmSize; public short dmDriverExtra; public int dmFields;
    public int dmPositionX; public int dmPositionY; public int dmDisplayOrientation; public int dmDisplayFixedOutput;
    public short dmColor; public short dmDuplex; public short dmYResolution; public short dmTTOption; public short dmCollate;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst=32)] public string dmFormName;
    public short dmLogPixels; public int dmBitsPerPel; public int dmPelsWidth; public int dmPelsHeight;
    public int dmDisplayFlags; public int dmDisplayFrequency;
    public int dmICMMethod; public int dmICMIntent; public int dmMediaType; public int dmDitherType;
    public int dmReserved1; public int dmReserved2; public int dmPanningWidth; public int dmPanningHeight;
  }
  [StructLayout(LayoutKind.Sequential, CharSet=CharSet.Unicode)]
  public struct DISPLAY_DEVICE {
    public int cb;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst=32)] public string DeviceName;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst=128)] public string DeviceString;
    public int StateFlags;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst=128)] public string DeviceID;
    [MarshalAs(UnmanagedType.ByValTStr, SizeConst=128)] public string DeviceKey;
  }
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern bool EnumDisplaySettings(string deviceName, int modeNum, ref DEVMODE devMode);
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern bool EnumDisplayDevices(string lpDevice, uint iDevNum, ref DISPLAY_DEVICE lpDisplayDevice, uint dwFlags);
}
"@

# Friendly names from EDID
$edidNames = @{}
Get-CimInstance -Namespace root\wmi -ClassName WmiMonitorID | ForEach-Object {
    $code = ($_.InstanceName -split '\\')[1]
    $nm = (($_.UserFriendlyName | Where-Object { $_ -ne 0 }) | ForEach-Object { [char]$_ }) -join ''
    if ($code) { $edidNames[$code] = $nm }
}

$monitors = New-Object System.Collections.ArrayList
$i = 0
while ($true) {
    $dd = New-Object DispInfo+DISPLAY_DEVICE
    $dd.cb = [Runtime.InteropServices.Marshal]::SizeOf([type][DispInfo+DISPLAY_DEVICE])
    if (-not [DispInfo]::EnumDisplayDevices([NullString]::Value, [uint32]$i, [ref]$dd, 0)) { break }
    $i++
    if (($dd.StateFlags -band 1) -eq 0) { continue }   # not part of the desktop
    $name = $dd.DeviceName

    $md = New-Object DispInfo+DISPLAY_DEVICE
    $md.cb = $dd.cb
    [void][DispInfo]::EnumDisplayDevices($name, 0, [ref]$md, 0)
    $code = $null
    if ($md.DeviceID -match 'MONITOR\\([^\\]+)\\') { $code = $Matches[1] }

    $cur = New-Object DispInfo+DEVMODE
    $cur.dmSize = [int16][Runtime.InteropServices.Marshal]::SizeOf([type][DispInfo+DEVMODE])
    [void][DispInfo]::EnumDisplaySettings($name, -1, [ref]$cur)

    $maxAtRes = 0; $maxAny = 0; $maxAnyRes = ''
    $m = 0
    while ($true) {
        $dm = New-Object DispInfo+DEVMODE
        $dm.dmSize = $cur.dmSize
        if (-not [DispInfo]::EnumDisplaySettings($name, $m, [ref]$dm)) { break }
        $m++
        if ($dm.dmPelsWidth -eq $cur.dmPelsWidth -and $dm.dmPelsHeight -eq $cur.dmPelsHeight -and $dm.dmDisplayFrequency -gt $maxAtRes) { $maxAtRes = $dm.dmDisplayFrequency }
        if ($dm.dmDisplayFrequency -gt $maxAny) { $maxAny = $dm.dmDisplayFrequency; $maxAnyRes = "$($dm.dmPelsWidth)x$($dm.dmPelsHeight)" }
        if ($m -gt 5000) { break }
    }
    [void]$monitors.Add([pscustomobject][ordered]@{
        Display = $name; Primary = [bool]($dd.StateFlags -band 4); GPU = $dd.DeviceString
        Monitor = $(if ($code -and $edidNames[$code]) { $edidNames[$code] } else { $md.DeviceString }); Code = $code
        Resolution = "$($cur.dmPelsWidth)x$($cur.dmPelsHeight)"; CurrentHz = $cur.dmDisplayFrequency
        MaxHzAtThisResolution = $maxAtRes; MaxHzAny = $maxAny; MaxHzAnyResolution = $maxAnyRes
    })
}
$rep.Monitors = @($monitors)

# ---------- NVIDIA: Resizable BAR, PCIe link, driver ----------
$smi = $null
foreach ($p in "$env:windir\System32\nvidia-smi.exe", "$env:ProgramFiles\NVIDIA Corporation\NVSMI\nvidia-smi.exe") { if (Test-Path -LiteralPath $p) { $smi = $p; break } }
if ($smi) {
    $rep.NvidiaQuery = (& $smi --query-gpu=name,driver_version,memory.total,pcie.link.gen.max,pcie.link.width.max,pcie.link.width.current --format=csv) -join "`n"
    $q = (& $smi -q) -join "`n"
    $bar1 = $null
    if ($q -match 'BAR1 Memory Usage\s*\n\s*Total\s*:\s*([0-9]+\s*MiB)') { $bar1 = $Matches[1] }
    $rep.Nvidia_BAR1_Total = $bar1
}

# ---------- Windows gaming settings (info only) ----------
$gm  = (Get-ItemProperty 'HKCU:\Software\Microsoft\GameBar').AutoGameModeEnabled
$hag = (Get-ItemProperty 'HKLM:\SYSTEM\CurrentControlSet\Control\GraphicsDrivers').HwSchMode
$rep.Windows = [ordered]@{
    GameMode = $(if ($null -eq $gm) { 'default(on)' } elseif ($gm -eq 1) { 'on' } else { 'off' })
    HAGS     = $(if ($hag -eq 2) { 'on' } elseif ($hag -eq 1) { 'off' } else { 'default' })
}

# ---------- Driver versions ----------
$rep.Drivers = @($apps | Where-Object { $_.DisplayName -match 'AMD Chipset|NVIDIA Graphics Driver|NVIDIA App' } |
    Select-Object @{n='Name';e={$_.DisplayName}}, @{n='Version';e={$_.DisplayVersion}} -Unique)

$rep | ConvertTo-Json -Depth 5 | Out-File -LiteralPath $out -Encoding UTF8

if ($env:SB_HEADLESS) { exit }   # Smile Booster shows the result itself
Add-Type -AssemblyName System.Windows.Forms
$opts = [System.Windows.Forms.MessageBoxOptions]::RtlReading -bor [System.Windows.Forms.MessageBoxOptions]::RightAlign
$msg  = "انتهى فحص الأداء ✅`n`nلم يتم تغيير أي شيء.`n`nارجع إلى Claude واكتب: خلصت"
[System.Windows.Forms.MessageBox]::Show([string]$msg, [string]'PC Optimizer', [System.Windows.Forms.MessageBoxButtons]::OK, [System.Windows.Forms.MessageBoxIcon]::Information, [System.Windows.Forms.MessageBoxDefaultButton]::Button1, $opts) | Out-Null
