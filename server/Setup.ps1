# S4G-APP setup for SMILE-SERVER.
# 1. Puts the Smile Booster site in C:\S4G-APP\site.
# 2. Adds the site to the Caddy that is already installed (its own port, this PC only).
# 3. Links app.smileserver.uk to it through the Cloudflare Tunnel that is already installed.
# 4. Adds a nightly job: update the site from GitHub, keep a copy of every
#    Smile Booster installer, and back everything up to D:\Backup\S4G-APP.
# Every file it changes is copied first (name.bak-date), and nothing is deleted.
#Requires -RunAsAdministrator
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$Root      = 'C:\S4G-APP'
$Site      = Join-Path $Root 'site'
$Tools     = Join-Path $Root 'tools'
$Logs      = Join-Path $Root 'logs'
$Downloads = Join-Path $Root 'downloads'
$HostName  = 'app.smileserver.uk'
$Here      = Split-Path -Parent $MyInvocation.MyCommand.Path
$Stamp     = Get-Date -Format 'yyyyMMdd-HHmm'
$report    = New-Object System.Collections.Generic.List[string]
$port      = $null
$needWeb   = $false   # the Cloudflare part has to be done on Cloudflare's website

function Ok($en, $ar)   { Write-Host "[ok] $en" -ForegroundColor Green;  $report.Add("✔ $ar") }
function Bad($en, $ar)  { Write-Host "[!]  $en" -ForegroundColor Yellow; $report.Add("⚠ $ar") }
function Info($en, $ar) { Write-Host "[i]  $en" -ForegroundColor Cyan;   $report.Add("• $ar") }
# Runs a program and returns its exit code and output. Windows PowerShell treats
# anything a program prints to stderr as an error, so this runs with 'Continue'.
function Run($exe, [string[]]$argList) {
    $prev = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    try { $o = @(& $exe @argList 2>&1 | ForEach-Object { "$_" }); $code = $LASTEXITCODE }
    finally { $ErrorActionPreference = $prev }
    [pscustomobject]@{ Code = $code; Out = ($o | Select-Object -Last 2) -join ' ' }
}

foreach ($d in $Root, $Site, $Tools, $Logs, $Downloads) { New-Item -ItemType Directory -Force -Path $d | Out-Null }
Start-Transcript -Path (Join-Path $Logs 'setup.log') -Append | Out-Null
Write-Host ''
Write-Host '  S4G-APP setup  -  Smile Booster site on this server' -ForegroundColor Red
Write-Host ''

# ---------------------------------------------------------------- 1. files
try {
    robocopy (Join-Path $Here 'site') $Site /MIR /R:1 /W:1 /NJH /NJS /NFL /NDL /NP | Out-Null
    if ($LASTEXITCODE -ge 8) { throw "robocopy $LASTEXITCODE" }
    Copy-Item (Join-Path $Here 'update.ps1') $Tools -Force
    Get-ChildItem $Root -Recurse -File | Unblock-File -ErrorAction SilentlyContinue
    Ok 'Site files are in C:\S4G-APP\site' 'انحطت ملفات الموقع في C:\S4G-APP\site'
} catch {
    Bad "Could not copy the site files: $($_.Exception.Message)" 'ما قدرت أنسخ ملفات الموقع. صوّر هالتقرير وأرسله لـ Claude.'
}

# ---------------------------------------------------------------- 2. Caddy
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

$caddyOk = $false
try {
    $c = Get-CaddySetup
    if (-not $c.Exe -or -not (Test-Path $c.Exe)) { throw 'caddy.exe not found' }
    if (-not $c.Config) { throw 'Caddyfile not found' }
    Info "Caddy: $($c.Exe)" "لقيت Caddy في: $($c.Exe)"
    Info "Caddyfile: $($c.Config)" "وملف إعداداته: $($c.Config)"
    $text = Get-Content $c.Config -Raw
    if ($text -match 'S4G-APP') {
        if ($text -match '(?m)^\s*http://:(\d+)\s*\{\s*#\s*S4G-APP') { $port = [int]$Matches[1] }
        elseif ($text -match '#\s*S4G-APP[^\r\n]*\r?\nhttp://:(\d+)') { $port = [int]$Matches[1] }
        Ok "The site was already in the Caddyfile (port $port)" "الموقع موجود أصلاً في إعدادات Caddy (المنفذ $port)"
        $caddyOk = $true
    } else {
        $port = 8090
        while (Get-NetTCPConnection -LocalPort $port -State Listen -ErrorAction SilentlyContinue) { $port++ }
        Copy-Item $c.Config "$($c.Config).bak-$Stamp" -Force
        $block = @"

# S4G-APP: Smile Booster site, added by the S4G-APP setup on $(Get-Date -Format 'yyyy-MM-dd')
http://:$port {
	bind 127.0.0.1
	root * C:/S4G-APP/site
	encode zstd gzip
	file_server
	@assets path /assets/*
	header @assets Cache-Control "public, max-age=86400"
	@page path / /index.html
	header @page Cache-Control "no-cache"
}
"@
        [IO.File]::AppendAllText($c.Config, ($block -replace "`r?`n", "`r`n"), (New-Object Text.UTF8Encoding $false))
        try {
            $r1 = Run $c.Exe @('validate', '--config', $c.Config, '--adapter', 'caddyfile')
            if ($r1.Code -ne 0) { throw "the Caddyfile check failed: $($r1.Out)" }
            $r2 = Run $c.Exe @('reload', '--config', $c.Config, '--adapter', 'caddyfile')
            if ($r2.Code -ne 0) {
                if ($c.Service) { Restart-Service -Name $c.Service.Name -Force; Start-Sleep 3 }
                else { throw "Caddy could not reload: $($r2.Out)" }
            }
        } catch {
            Copy-Item "$($c.Config).bak-$Stamp" $c.Config -Force
            $null = Run $c.Exe @('reload', '--config', $c.Config, '--adapter', 'caddyfile')
            throw "$($_.Exception.Message) (the Caddyfile was put back as it was)"
        }
        Ok "Site added to Caddy on port $port (this PC only)" "انضاف الموقع لـ Caddy على المنفذ $port (يفتح من هالجهاز بس، والناس توصله عن طريق Cloudflare)"
        $caddyOk = $true
    }
    if (-not $port) { $caddyOk = $false; throw 'could not tell which port the site uses' }
    $r = $null
    foreach ($try in 1..5) {
        Start-Sleep 2
        try { $r = Invoke-WebRequest "http://127.0.0.1:$port/" -UseBasicParsing -TimeoutSec 10; break } catch { $r = $null }
    }
    if ($r -and $r.StatusCode -eq 200 -and $r.Content -match 'Smile Booster') {
        Ok "The site opens on this PC: http://127.0.0.1:$port" "الموقع يفتح على السيرفر: http://127.0.0.1:$port"
    } else {
        Bad 'Caddy answered, but not with the site' 'Caddy رد بس مو بالموقع. صوّر هالتقرير وأرسله لـ Claude.'
    }
} catch {
    Bad "Caddy: $($_.Exception.Message)" "ما خلص جزء Caddy: $($_.Exception.Message). صوّر هالتقرير وأرسله لـ Claude."
}

# ---------------------------------------------------------------- 3. Cloudflare Tunnel
try {
    if (-not $caddyOk) { throw 'skipped because the Caddy part did not finish' }
    $svc = Get-CimInstance Win32_Service -ErrorAction SilentlyContinue | Where-Object { $_.Name -match 'cloudflared' -or $_.PathName -match 'cloudflared' } | Select-Object -First 1
    $proc = Get-CimInstance Win32_Process -Filter "Name='cloudflared.exe'" -ErrorAction SilentlyContinue | Select-Object -First 1
    $cmd = if ($svc) { $svc.PathName } elseif ($proc) { $proc.CommandLine } else { '' }
    if (-not $cmd) { throw 'cloudflared not found' }
    $exe = if ($cmd -match '^\s*"([^"]+)"') { $Matches[1] } elseif ($cmd -match '^\s*(\S+)') { $Matches[1] } else { $null }
    if ($cmd -match '--token') {
        $needWeb = $true
        Info 'The tunnel is managed from the Cloudflare website' "الـ Tunnel حقك ينضبط من موقع Cloudflare. باقي خطوة وحدة هناك: تضيف app.smileserver.uk ويروح لـ http://127.0.0.1:$port"
    } else {
        $cfg = $null
        if ($cmd -match '--config[ =]+"?([^"]+?)"?(\s|$)') { $cfg = $Matches[1] }
        if (-not $cfg -or -not (Test-Path $cfg)) {
            $cands = @("$env:SystemRoot\System32\config\systemprofile\.cloudflared\config.yml", "$env:USERPROFILE\.cloudflared\config.yml", "$env:ProgramData\cloudflared\config.yml", 'C:\cloudflared\config.yml')
            if ($exe) { $cands += (Join-Path (Split-Path $exe) 'config.yml') }
            $cands += (Get-ChildItem 'C:\Users\*\.cloudflared\config.yml' -ErrorAction SilentlyContinue | ForEach-Object FullName)
            $cfg = $cands | Where-Object { $_ -and (Test-Path $_) } | Select-Object -First 1
        }
        if (-not $cfg) { throw 'config.yml not found' }
        Info "Tunnel settings: $cfg" "لقيت إعدادات الـ Tunnel في: $cfg"
        $lines = New-Object Collections.Generic.List[string]
        foreach ($ln in @(Get-Content $cfg)) { $lines.Add($ln) }
        if (($lines -join "`n") -match [regex]::Escape($HostName)) {
            Ok 'app.smileserver.uk was already in the tunnel' 'app.smileserver.uk موجود أصلاً في الـ Tunnel'
        } else {
            $i = -1
            for ($k = 0; $k -lt $lines.Count; $k++) { if ($lines[$k] -match '^\s*-\s*service:\s*http_status:\d+') { $i = $k } }
            if ($i -lt 0) { throw 'no catch-all rule (http_status:404) in config.yml' }
            $indent = ($lines[$i] -replace '^(\s*)-.*$', '$1')
            Copy-Item $cfg "$cfg.bak-$Stamp" -Force
            $lines.Insert($i, "$indent  service: http://127.0.0.1:$port")
            $lines.Insert($i, "$indent- hostname: $HostName")
            [IO.File]::WriteAllLines($cfg, $lines, (New-Object Text.UTF8Encoding $false))
            $r3 = Run $exe @('tunnel', '--config', $cfg, 'ingress', 'validate')
            if ($r3.Code -ne 0) {
                Copy-Item "$cfg.bak-$Stamp" $cfg -Force
                throw "the tunnel settings check failed, put back as it was: $($r3.Out)"
            }
            Ok 'app.smileserver.uk added to the tunnel' 'انضاف app.smileserver.uk للـ Tunnel'
        }
        $tid = $null; $certPath = $null
        $m1 = Select-String -Path $cfg -Pattern '^\s*tunnel:\s*(\S+)' | Select-Object -First 1
        if ($m1) { $tid = $m1.Matches[0].Groups[1].Value.Trim('"') }
        $m2 = Select-String -Path $cfg -Pattern '^\s*origincert:\s*(\S+)' | Select-Object -First 1
        if ($m2) { $certPath = $m2.Matches[0].Groups[1].Value.Trim('"') }
        $dnsArgs = @('tunnel')
        if ($certPath) { $dnsArgs += @('--origincert', $certPath) }
        $dnsArgs += @('route', 'dns', "$tid", $HostName)
        $r4 = if ($tid) { Run $exe $dnsArgs } else { [pscustomobject]@{ Code = 1; Out = 'no tunnel id' } }
        if ($r4.Code -eq 0 -or $r4.Out -match 'already') {
            Ok 'DNS record for app.smileserver.uk is ready' 'عنوان app.smileserver.uk انربط في Cloudflare'
        } else {
            $needWeb = $true
            Info 'DNS record has to be added on the Cloudflare website' "باقي تضيف عنوان app في Cloudflare (DNS): CNAME يروح لـ $tid.cfargotunnel.com"
        }
        if ($svc) { Restart-Service -Name $svc.Name -Force; Ok 'Tunnel restarted' 'الـ Tunnel اشتغل من جديد بالإعدادات الجديدة' }
        else { Info 'Restart cloudflared yourself' 'سكّر برنامج cloudflared وشغّله مرة ثانية' }
    }
} catch {
    Bad "Tunnel: $($_.Exception.Message)" "ما خلص جزء الـ Tunnel: $($_.Exception.Message). صوّر هالتقرير وأرسله لـ Claude."
}

# ---------------------------------------------------------------- 4. nightly job + backup
try {
    $action   = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument "-NoProfile -ExecutionPolicy Bypass -File `"$Tools\update.ps1`""
    $trigger  = New-ScheduledTaskTrigger -Daily -At '3:30AM'
    $settings = New-ScheduledTaskSettingsSet -StartWhenAvailable -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit (New-TimeSpan -Hours 2)
    $princ    = New-ScheduledTaskPrincipal -UserId 'SYSTEM' -LogonType ServiceAccount -RunLevel Highest
    Register-ScheduledTask -TaskName 'S4G-APP nightly' -Action $action -Trigger $trigger -Settings $settings -Principal $princ -Force | Out-Null
    Ok 'Nightly job added (3:30 AM)' 'انضافت مهمة كل ليلة الساعة 3:30 الفجر: تحدّث الموقع من GitHub، وتحفظ نسخة من كل إصدار للبرنامج، وتسوي نسخة احتياطية في D:\Backup\S4G-APP'
    Write-Host '     Running it once now (downloads the latest installer, about 64 MB)...'
    $null = Run 'powershell.exe' @('-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', "$Tools\update.ps1")
    # and a small check every 10 minutes, so a change shows on the site right away
    $act2 = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument "-NoProfile -NonInteractive -ExecutionPolicy Bypass -File `"$Tools\update.ps1`" -Check"
    $trg2 = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(10) -RepetitionInterval (New-TimeSpan -Minutes 10)
    Register-ScheduledTask -TaskName 'S4G-APP check' -Action $act2 -Trigger $trg2 -Settings $settings -Principal $princ -Force | Out-Null
    $last = Get-Content (Join-Path $Logs 'update.log') -Tail 6 -ErrorAction SilentlyContinue
    if (Test-Path "$Downloads\latest\SmileBoosterSetup.exe") {
        Ok 'Latest installer saved' "انحفظت آخر نسخة من البرنامج في C:\S4G-APP\downloads (نسخة $((Get-Content "$Downloads\latest\version.txt" -ErrorAction SilentlyContinue)))"
    } else { Bad 'Installer not saved yet' 'نسخة البرنامج ما انحفظت للحين. بتنحفظ الليلة بروحها.' }
    if (Test-Path 'D:\Backup\S4G-APP\site\index.html') { Ok 'Backup copy made' 'انسوت أول نسخة احتياطية في D:\Backup\S4G-APP' }
    else { Bad 'Backup copy not made' 'النسخة الاحتياطية ما انسوت (يمكن الهارديسك D مو موجود). صوّر هالتقرير وأرسله لـ Claude.' }
    $last | ForEach-Object { Write-Host "     $_" }
} catch {
    Bad "Nightly job: $($_.Exception.Message)" "ما انضافت المهمة الليلية: $($_.Exception.Message)"
}

# ---------------------------------------------------------------- report
$head = @('تقرير تثبيت موقع S4G-APP', "التاريخ: $(Get-Date -Format 'yyyy-MM-dd HH:mm')", '')
$tail = @('')
if ($needWeb) { $tail += 'الخطوة الباقية: قول لـ Claude «خلص التثبيت» وبيكمل معاك جزء Cloudflare من الموقع.' }
else { $tail += 'افتح الموقع من أي جهاز: https://app.smileserver.uk (أول مرة ممكن ياخذ دقيقة أو دقيقتين).' }
$tail += 'التفاصيل الكاملة بالإنجليزي في: C:\S4G-APP\logs\setup.log'
$all = $head + $report + $tail
$rep = Join-Path $Logs 'setup-report.txt'
[IO.File]::WriteAllLines($rep, $all, (New-Object Text.UTF8Encoding $true))
try { Copy-Item $rep (Join-Path $Here 'setup-report.txt') -Force } catch {}
Stop-Transcript | Out-Null
Start-Process notepad.exe $rep
Write-Host ''
Write-Host '  Done. The report is open in Notepad.' -ForegroundColor Red
