# S4G-APP reviews: the small program that keeps the reviews shown on
# app.smileserver.uk, set up on SMILE-SERVER.
# 1. Puts s4g-reviews.exe in C:\S4G-APP\tools (reviews are kept in C:\S4G-APP\reviews,
#    which the nightly job already backs up to D:\Backup\S4G-APP).
# 2. Starts it with Windows ("S4G-APP reviews" in Task Scheduler), restarting it if it stops.
# 3. Tells Caddy to send /api/* on the site to it (the Caddyfile is copied first).
# Run it as administrator, with s4g-reviews.exe next to it.
#Requires -RunAsAdministrator
param([switch]$OnlyService) # steps 1 and 2 only (used by the automatic test)
$ErrorActionPreference = 'Stop'
$Root  = 'C:\S4G-APP'
$Tools = Join-Path $Root 'tools'
$Data  = Join-Path $Root 'reviews'
$Here  = Split-Path -Parent $MyInvocation.MyCommand.Path
$Stamp = Get-Date -Format 'yyyyMMdd-HHmm'
$Api   = '127.0.0.1:8787'
function Run($exe, [string[]]$argList) {
    $prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    try { $o = @(& $exe @argList 2>&1 | ForEach-Object { "$_" }); $code = $LASTEXITCODE }
    finally { $ErrorActionPreference = $prev }
    [pscustomobject]@{ Code = $code; Out = ($o | Select-Object -Last 2) -join ' ' }
}

function Get-CaddySetup {
    $exe = $null; $cfg = $null; $svc = $null; $dir = $null
    $proc = Get-CimInstance Win32_Process -Filter "Name='caddy.exe'" -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($proc) {
        $exe = $proc.ExecutablePath
        if ($proc.CommandLine -match '--config[ =]+"([^"]+)"') { $cfg = $Matches[1] }
        elseif ($proc.CommandLine -match '--config[ =]+(\S+)') { $cfg = $Matches[1] }
    }
    $svc = Get-CimInstance Win32_Service -ErrorAction SilentlyContinue | Where-Object { $_.Name -match 'caddy' -or $_.PathName -match 'caddy' } | Select-Object -First 1
    if ($svc) {
        if (-not $exe -and $svc.PathName -match 'caddy[^\\/]*\.exe') {
            if ($svc.PathName -match '^\s*"([^"]+)"') { $exe = $Matches[1] } elseif ($svc.PathName -match '^\s*(\S+)') { $exe = $Matches[1] }
            if ($exe -notmatch 'caddy') { $exe = $null }
        }
        if (-not $cfg -and $svc.PathName -match '--config[ =]+"?([^"]+?)"?(\s|$)') { $cfg = $Matches[1] }
        # services wrapped by NSSM keep the real command in the registry
        $p = "HKLM:\SYSTEM\CurrentControlSet\Services\$($svc.Name)\Parameters"
        if (Test-Path $p) {
            $nssm = Get-ItemProperty $p -ErrorAction SilentlyContinue
            if (-not $exe -and $nssm.Application) { $exe = $nssm.Application }
            if (-not $cfg -and $nssm.AppParameters -match '--config[ =]+"?([^"]+?)"?(\s|$)') { $cfg = $Matches[1] }
            if ($nssm.AppDirectory) { $dir = $nssm.AppDirectory }
        }
    }
    if (-not $exe) {
        $c = Get-Command caddy.exe -ErrorAction SilentlyContinue
        if ($c) { $exe = $c.Source }
    }
    if (-not $exe) {
        foreach ($d in 'C:\caddy', 'C:\Caddy', 'C:\Program Files\Caddy', 'C:\Tools\caddy', 'C:\Server\caddy', 'D:\caddy', 'D:\Server\caddy', "$env:USERPROFILE\caddy") {
            if (Test-Path "$d\caddy.exe") { $exe = "$d\caddy.exe"; break }
        }
    }
    if ($cfg -and -not [IO.Path]::IsPathRooted($cfg)) {
        $base = if ($dir) { $dir } elseif ($exe) { Split-Path $exe } else { $null }
        if ($base) { $cfg = Join-Path $base $cfg }
    }
    if (-not $cfg -or -not (Test-Path $cfg)) {
        $cfg = $null
        foreach ($d in @($dir, $(if ($exe) { Split-Path $exe }), 'C:\caddy', 'C:\Caddy', 'C:\Program Files\Caddy', 'C:\Tools\caddy', 'C:\Server\caddy', 'D:\caddy', 'D:\Server\caddy', "$env:USERPROFILE\caddy") | Where-Object { $_ }) {
            if (Test-Path "$d\Caddyfile") { $cfg = "$d\Caddyfile"; break }
        }
    }
    [pscustomobject]@{ Exe = $exe; Config = $cfg; Service = $svc }
}

# ---------------------------------------------------------------- 1. the program
New-Item -ItemType Directory -Force -Path $Tools, $Data | Out-Null
$exe = Join-Path $Tools 's4g-reviews.exe'
Get-ScheduledTask -TaskName 'S4G-APP reviews' -ErrorAction SilentlyContinue | Stop-ScheduledTask -ErrorAction SilentlyContinue
Get-Process s4g-reviews -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Start-Sleep 1
Copy-Item (Join-Path $Here 's4g-reviews.exe') $exe -Force
Unblock-File $exe -ErrorAction SilentlyContinue
Write-Host "[ok] program: $exe"

# ---------------------------------------------------------------- 2. start with Windows
$action   = New-ScheduledTaskAction -Execute $exe -Argument "-addr $Api -data `"$Data`"" -WorkingDirectory $Tools
$trigger  = New-ScheduledTaskTrigger -AtStartup
$settings = New-ScheduledTaskSettingsSet -StartWhenAvailable -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartInterval (New-TimeSpan -Minutes 1) -RestartCount 999 -MultipleInstances IgnoreNew
# It runs as Windows' "Local Service": the account with the fewest rights. It
# can read its own program and write its own folder, and nothing else here.
function Rights([string]$path, [string[]]$grants) {
    $r = Run 'icacls.exe' (@($path, '/inheritance:r', '/grant:r') + $grants)
    if ($r.Code -ne 0) { throw "could not set the rights of ${path}: $($r.Out)" }
}
# *S-1-5-18 Windows, *S-1-5-32-544 administrators, *S-1-5-19 Local Service, *S-1-5-32-545 users
$me = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
Rights $Tools @('*S-1-5-18:(OI)(CI)F', '*S-1-5-32-544:(OI)(CI)F', '*S-1-5-32-545:(OI)(CI)RX', '*S-1-5-19:(OI)(CI)RX')
Rights $Data  @('*S-1-5-18:(OI)(CI)F', '*S-1-5-32-544:(OI)(CI)F', '*S-1-5-19:(OI)(CI)M', "*${me}:(OI)(CI)RX")
foreach ($p in $Tools, $Data) { $null = Run 'icacls.exe' @("$p\*", '/reset', '/T', '/C', '/Q') }
Write-Host '[ok] its folders can only be changed by who needs to'

function Start-Reviews([string]$account) {
    $level = if ($account -eq 'SYSTEM') { 'Highest' } else { 'Limited' }
    $princ = New-ScheduledTaskPrincipal -UserId $account -LogonType ServiceAccount -RunLevel $level
    Register-ScheduledTask -TaskName 'S4G-APP reviews' -Action $action -Trigger $trigger -Settings $settings -Principal $princ -Force | Out-Null
    Start-ScheduledTask -TaskName 'S4G-APP reviews'
    foreach ($i in 1..10) {
        Start-Sleep 1
        try { if ((Invoke-WebRequest "http://$Api/api/health" -UseBasicParsing -TimeoutSec 5).Content -eq 'ok') { return $true } } catch {}
    }
    $false
}
if (-not (Start-Reviews 'NT AUTHORITY\LOCAL SERVICE')) {
    Stop-ScheduledTask -TaskName 'S4G-APP reviews' -ErrorAction SilentlyContinue
    # the site keeps its reviews while this is looked at
    if (Start-Reviews 'SYSTEM') { throw 'the reviews program did not start with fewer rights, so it runs as before' }
    throw "the reviews program did not start (see $Data\reviews.log)"
}
Write-Host '[ok] the reviews program runs with few rights, and starts with Windows'
if ($OnlyService) { return }

# ---------------------------------------------------------------- 3. Caddy
$c = Get-CaddySetup
if (-not $c.Exe -or -not $c.Config) { throw 'Caddy or its Caddyfile was not found' }
$text = Get-Content $c.Config -Raw
$m = [regex]::Match($text, '(?ms)http://:(\d+)\s*\{[^{}]*?root \* C:/S4G-APP/site')
if (-not $m.Success) { throw 'the S4G-APP block was not found in the Caddyfile' }
$port = $m.Groups[1].Value
if ($text -match 'reverse_proxy /api/\* 127\.0\.0\.1:8787') {
    Write-Host '[ok] Caddy already sends /api/* to the reviews program'
} else {
    Copy-Item $c.Config "$($c.Config).bak-$Stamp" -Force
    $new = $text.Substring(0, $m.Index) + [regex]::Replace($m.Value, '(root \* C:/S4G-APP/site)', "reverse_proxy /api/* $Api`r`n`t`$1", 1) + $text.Substring($m.Index + $m.Length)
    [IO.File]::WriteAllText($c.Config, $new, (New-Object Text.UTF8Encoding $false))
    try {
        $r1 = Run $c.Exe @('validate', '--config', $c.Config, '--adapter', 'caddyfile')
        if ($r1.Code -ne 0) { throw "the Caddyfile check failed: $($r1.Out)" }
        $r2 = Run $c.Exe @('reload', '--config', $c.Config, '--adapter', 'caddyfile')
        if ($r2.Code -ne 0) {
            if ($c.Service) { Restart-Service -Name $c.Service.Name -Force; Start-Sleep 3 } else { throw "Caddy could not reload: $($r2.Out)" }
        }
    } catch {
        Copy-Item "$($c.Config).bak-$Stamp" $c.Config -Force
        $null = Run $c.Exe @('reload', '--config', $c.Config, '--adapter', 'caddyfile')
        throw "$($_.Exception.Message) (the Caddyfile was put back as it was)"
    }
    Write-Host "[ok] Caddy sends /api/* to the reviews program (Caddyfile copied to .bak-$Stamp)"
}
$ok = $false
foreach ($i in 1..5) {
    Start-Sleep 1
    try { $j = Invoke-RestMethod "http://127.0.0.1:$port/api/reviews" -TimeoutSec 5; if ($null -ne $j.count) { $ok = $true; break } } catch {}
}
if (-not $ok) { throw "the site on port $port does not answer /api/reviews yet" }
Write-Host "[ok] the site answers /api/reviews ($($j.count) reviews)"
Write-Host "     admin key: $Data\admin-key.txt  -  admin page: https://app.smileserver.uk/api/admin"
# bring the new site (with its reviews section) now instead of tonight
Start-ScheduledTask -TaskName 'S4G-APP nightly' -ErrorAction SilentlyContinue
Write-Host '[ok] the site is being refreshed from GitHub now (a minute or two)'
Write-Host ''
Write-Host '  Done.' -ForegroundColor Red
