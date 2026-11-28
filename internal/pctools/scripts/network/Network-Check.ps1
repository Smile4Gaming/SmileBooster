# Network-Check.ps1 - READ-ONLY network diagnostics (Smile4Gaming PC)
# This script only READS settings and runs ping / trace / DNS tests.
# It does NOT change any setting on this PC.
# Output: Network-Report.txt and Backup-NIC-Settings.csv in the same folder.

$ErrorActionPreference = 'Continue'
$ProgressPreference = 'SilentlyContinue'
try { [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12 } catch {}

$dir = Split-Path -Parent $MyInvocation.MyCommand.Path
$reportPath = Join-Path $dir 'Network-Report.txt'
$backupPath = Join-Path $dir 'Backup-NIC-Settings.csv'
$sb = New-Object System.Text.StringBuilder

function W([string]$t) { [void]$sb.AppendLine($t) }
function Sec([string]$t) { W ''; W ('==================== ' + $t + ' ====================') }
function Tbl($obj) { W (($obj | Out-String -Width 300).TrimEnd()) }
function Step([string]$t) { Write-Host ('  [' + (Get-Date).ToString('HH:mm:ss') + '] ' + $t) -ForegroundColor Cyan }
function Save { [IO.File]::WriteAllText($reportPath, $sb.ToString(), (New-Object System.Text.UTF8Encoding($true))) }

function PingStats([string]$name, $vals) {
    $vals = @($vals)
    $n = $vals.Count
    if ($n -eq 0) { W ($name + ': NO DATA'); return }
    $ok = @($vals | Where-Object { $_ -ge 0 })
    $lost = $n - $ok.Count
    if ($ok.Count -eq 0) { W ($name + ': ALL LOST (' + $n + ' sent)'); return }
    $sorted = @($ok | Sort-Object)
    $min = $sorted[0]
    $max = $sorted[$sorted.Count - 1]
    $avg = ($ok | Measure-Object -Average).Average
    $p95 = $sorted[[int][math]::Floor(($sorted.Count - 1) * 0.95)]
    $j = 0.0
    for ($i = 1; $i -lt $ok.Count; $i++) { $j += [math]::Abs($ok[$i] - $ok[$i - 1]) }
    if ($ok.Count -gt 1) { $j = $j / ($ok.Count - 1) }
    $spk = @($ok | Where-Object { $_ -gt ($min + 30) }).Count
    W ('{0,-16} sent={1} lost={2} ({3:N1}%)  min={4}  avg={5:N1}  p95={6}  max={7}  jitter={8:N1} ms  spikes(>min+30ms)={9}' -f $name, $n, $lost, (100.0 * $lost / $n), $min, $avg, $p95, $max, $j, $spk)
}

Write-Host ''
Write-Host '  Network check is running. Please wait about 4 minutes.' -ForegroundColor Yellow
Write-Host '  Do not close this window. Nothing on your PC will be changed.' -ForegroundColor Yellow
Write-Host ''

try {
    Step 'Reading system and network adapter info...'
    Sec 'SYSTEM'
    W ('Date: ' + (Get-Date).ToString('yyyy-MM-dd HH:mm:ss'))
    try { $os = Get-CimInstance Win32_OperatingSystem; W ('OS: ' + $os.Caption + ' build ' + $os.BuildNumber) } catch {}
    try { W ('Power plan: ' + ((powercfg /getactivescheme) -join ' ')) } catch {}

    Sec 'ALL ADAPTERS'
    try { Tbl (Get-NetAdapter | Sort-Object Status, Name | Format-Table -AutoSize Name, InterfaceDescription, Status, LinkSpeed, MediaType, DriverVersion, DriverDate) } catch { W ('ERR adapters: ' + $_) }

    Sec 'DEFAULT ROUTES (which adapter carries the internet)'
    $routes4 = @(Get-NetRoute -DestinationPrefix '0.0.0.0/0' -ErrorAction SilentlyContinue)
    $routes6 = @(Get-NetRoute -DestinationPrefix '::/0' -ErrorAction SilentlyContinue)
    try {
        Tbl (($routes4 + $routes6) | Format-Table -AutoSize ifIndex, InterfaceAlias, AddressFamily, DestinationPrefix, NextHop, RouteMetric, @{n = 'IfMetric'; e = { (Get-NetIPInterface -InterfaceIndex $_.ifIndex -AddressFamily $_.AddressFamily -ErrorAction SilentlyContinue).InterfaceMetric } })
    } catch { W ('ERR routes: ' + $_) }

    $gw = $null
    $nic = $null
    $best = $routes4 | Sort-Object { $_.RouteMetric + [int](Get-NetIPInterface -InterfaceIndex $_.ifIndex -AddressFamily IPv4 -ErrorAction SilentlyContinue).InterfaceMetric } | Select-Object -First 1
    if ($best) {
        $gw = $best.NextHop
        $nic = Get-NetAdapter -InterfaceIndex $best.ifIndex -ErrorAction SilentlyContinue
    }
    if ($nic) { W ('Primary adapter: ' + $nic.Name + ' | ' + $nic.InterfaceDescription + ' | ' + $nic.LinkSpeed) } else { W 'Primary adapter: UNKNOWN' }
    W ('Gateway (router): ' + $gw)

    if ($nic) {
        Sec 'IP CONFIG (primary adapter)'
        try { Tbl (Get-NetIPConfiguration -InterfaceIndex $nic.ifIndex -Detailed) } catch { W ('ERR ipconfig: ' + $_) }
        try { Tbl (Get-DnsClientServerAddress -InterfaceIndex $nic.ifIndex | Format-Table -AutoSize AddressFamily, ServerAddresses) } catch {}
    }

    Sec 'INTERFACE METRICS / MTU (connected only)'
    try { Tbl (Get-NetIPInterface | Where-Object { $_.ConnectionState -eq 'Connected' } | Sort-Object InterfaceMetric | Format-Table -AutoSize ifIndex, InterfaceAlias, AddressFamily, InterfaceMetric, NlMtu, Dhcp) } catch {}

    Sec 'WIFI STATUS'
    try { W ((netsh wlan show interfaces) -join "`r`n") } catch {}

    if ($nic) {
        Sec ('NIC ADVANCED SETTINGS: ' + $nic.Name)
        try {
            $adv = @(Get-NetAdapterAdvancedProperty -Name $nic.Name -ErrorAction Stop)
            Tbl ($adv | Sort-Object DisplayName | Format-Table -AutoSize DisplayName, DisplayValue, RegistryKeyword, @{n = 'RegistryValue'; e = { $_.RegistryValue -join ',' } })
            $adv | Select-Object Name, DisplayName, DisplayValue, RegistryKeyword, @{n = 'RegistryValue'; e = { $_.RegistryValue -join ',' } } | Export-Csv -Path $backupPath -NoTypeInformation -Encoding UTF8
            W ('Backup of current NIC settings saved: ' + $backupPath)
        } catch { W ('ERR advanced: ' + $_) }

        Sec 'NIC POWER MANAGEMENT'
        try { Tbl (Get-NetAdapterPowerManagement -Name $nic.Name -ErrorAction Stop | Format-List *) } catch { W ('ERR power: ' + $_) }

        Sec 'NIC RSS'
        try { Tbl (Get-NetAdapterRss -Name $nic.Name -ErrorAction Stop | Format-List Enabled, NumberOfReceiveQueues, BaseProcessorNumber, MaxProcessors, Profile) } catch { W ('ERR rss: ' + $_) }

        Sec 'NIC ERROR COUNTERS'
        try { Tbl (Get-NetAdapterStatistics -Name $nic.Name -ErrorAction Stop | Format-List ReceivedBytes, SentBytes, ReceivedUnicastPackets, SentUnicastPackets, ReceivedDiscardedPackets, ReceivedPacketErrors, OutboundDiscardedPackets, OutboundPacketErrors) } catch { W ('ERR stats: ' + $_) }
    }

    Sec 'TCP GLOBAL'
    try { W ((netsh int tcp show global) -join "`r`n") } catch {}
    Save

    Step 'Tracing the route to the internet...'
    Sec 'TRACERT 8.8.8.8 (first 10 hops)'
    try { W ((tracert -d -h 10 -w 800 8.8.8.8) -join "`r`n") } catch { W ('ERR tracert: ' + $_) }
    Save

    Step 'Ping test for 2 minutes (router + internet). Please wait...'
    $pingBlock = {
        param($target, $count, $interval)
        $p = New-Object System.Net.NetworkInformation.Ping
        $out = New-Object System.Collections.Generic.List[int]
        for ($i = 0; $i -lt $count; $i++) {
            $sw = [System.Diagnostics.Stopwatch]::StartNew()
            $v = -1
            try {
                $r = $p.Send($target, 1000)
                if ($r.Status -eq [System.Net.NetworkInformation.IPStatus]::Success) { $v = [int]$r.RoundtripTime }
            } catch {}
            $out.Add($v)
            $rest = $interval - [int]$sw.ElapsedMilliseconds
            if ($rest -gt 0) { Start-Sleep -Milliseconds $rest }
        }
        $out.ToArray()
    }
    $targets = @()
    if ($gw) { $targets += [string]$gw }
    $targets += '1.1.1.1'
    $targets += '8.8.8.8'
    $jobs = @{}
    foreach ($t in $targets) { $jobs[$t] = Start-Job -ScriptBlock $pingBlock -ArgumentList $t, 240, 500 }
    $pp = Start-Job -ScriptBlock { (pathping -n -h 12 -q 40 -p 250 8.8.8.8) -join "`r`n" }

    $allJobs = @($jobs.Values) + @($pp)
    Wait-Job -Job $allJobs -Timeout 420 | Out-Null

    Sec 'PING TEST (240 pings, one every 0.5 s = 2 minutes, line idle)'
    $raw = @{}
    foreach ($t in $targets) {
        $vals = @(Receive-Job -Job $jobs[$t] -ErrorAction SilentlyContinue)
        $raw[$t] = $vals
        PingStats $t $vals
    }
    foreach ($t in $targets) {
        W ''
        W ('Raw sequence ' + $t + ' (ms, -1 = lost):')
        W (($raw[$t]) -join ' ')
    }

    Sec 'PATHPING 8.8.8.8'
    try { W ((Receive-Job -Job $pp -ErrorAction SilentlyContinue) -join "`r`n") } catch {}
    Get-Job -ErrorAction SilentlyContinue | Remove-Job -Force -ErrorAction SilentlyContinue
    Save

    Step 'Comparing DNS servers...'
    Sec 'DNS SPEED (ms, lower is better; 20 lookups each)'
    $dnsList = [ordered]@{}
    if ($nic) {
        try {
            foreach ($s in (Get-DnsClientServerAddress -InterfaceIndex $nic.ifIndex -AddressFamily IPv4).ServerAddresses) { $dnsList[('Current ' + $s)] = $s }
        } catch {}
    }
    $dnsList['Cloudflare 1.1.1.1'] = '1.1.1.1'
    $dnsList['Google 8.8.8.8'] = '8.8.8.8'
    $dnsList['Quad9 9.9.9.9'] = '9.9.9.9'
    $dnsList['OpenDNS 208.67.222.222'] = '208.67.222.222'
    $domains = @('google.com', 'youtube.com', 'twitch.tv', 'discord.com', 'steampowered.com', 'escapefromtarkov.com', 'ubisoft.com', 'tiktok.com', 'microsoft.com', 'amazon.com')
    foreach ($k in @($dnsList.Keys)) {
        $s = $dnsList[$k]
        $times = @()
        $fail = 0
        foreach ($round in 1..2) {
            foreach ($d in $domains) {
                $sw = [System.Diagnostics.Stopwatch]::StartNew()
                try {
                    $null = Resolve-DnsName -Name $d -Type A -Server $s -DnsOnly -NoHostsFile -QuickTimeout -ErrorAction Stop
                    $sw.Stop()
                    $times += [int]$sw.ElapsedMilliseconds
                } catch { $fail++ }
            }
        }
        if ($times.Count -gt 0) {
            $st = @($times | Sort-Object)
            W ('{0,-28} median={1} ms  max={2} ms  failed={3}' -f $k, $st[[int][math]::Floor($st.Count / 2)], $st[$st.Count - 1], $fail)
        } else { W ('{0,-28} ALL FAILED' -f $k) }
    }
    Save

    Step 'Measuring distance to game-server regions...'
    Sec 'TCP CONNECT TIME TO CLOUD REGIONS (about the ping to servers there; 10 tries)'
    $regions = [ordered]@{
        'Bahrain (AWS me-south-1)'     = 'dynamodb.me-south-1.amazonaws.com'
        'UAE (AWS me-central-1)'       = 'dynamodb.me-central-1.amazonaws.com'
        'Frankfurt (AWS eu-central-1)' = 'dynamodb.eu-central-1.amazonaws.com'
    }
    foreach ($k in @($regions.Keys)) {
        try {
            $ip = [System.Net.Dns]::GetHostAddresses($regions[$k]) | Where-Object { $_.AddressFamily -eq [System.Net.Sockets.AddressFamily]::InterNetwork } | Select-Object -First 1
            $ts = @()
            for ($i = 0; $i -lt 10; $i++) {
                $c = New-Object System.Net.Sockets.TcpClient
                try {
                    $sw = [System.Diagnostics.Stopwatch]::StartNew()
                    $task = $c.ConnectAsync($ip, 443)
                    if ($task.Wait(2000) -and $c.Connected) { $sw.Stop(); $ts += [int]$sw.ElapsedMilliseconds }
                } catch {}
                $c.Close()
                Start-Sleep -Milliseconds 200
            }
            if ($ts.Count -gt 0) {
                $st = @($ts | Sort-Object)
                W ('{0,-30} min={1}  median={2}  max={3} ms  ok={4}/10' -f $k, $st[0], $st[[int][math]::Floor($st.Count / 2)], $st[$st.Count - 1], $ts.Count)
            } else { W ($k + ': no answer') }
        } catch { W ($k + ': ERR ' + $_) }
    }

    Sec 'ISP'
    try {
        $info = Invoke-RestMethod -Uri 'https://ipinfo.io/json' -TimeoutSec 10
        W ('ISP: ' + $info.org + ' | City: ' + $info.city + ' | Country: ' + $info.country)
    } catch { W 'ISP lookup failed' }

    W ''
    W 'END OF REPORT'
} catch {
    W ('FATAL: ' + $_)
} finally {
    Save
    Get-Job -ErrorAction SilentlyContinue | Remove-Job -Force -ErrorAction SilentlyContinue
}

Write-Host ''
Write-Host '  DONE. This window will close by itself in 15 seconds.' -ForegroundColor Green
Start-Sleep -Seconds 15
