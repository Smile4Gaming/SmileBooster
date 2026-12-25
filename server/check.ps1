# S4G-APP check: looks at how the site is set up on the server and writes what
# it finds to a text file. It changes nothing.
#Requires -RunAsAdministrator
$ErrorActionPreference = 'SilentlyContinue'
$out = Join-Path (Split-Path -Parent $MyInvocation.MyCommand.Path) 'Server-Report.txt'
$L = New-Object Collections.Generic.List[string]
function Say($t) { $L.Add("$t"); Write-Host "$t" }
function Head($t) { Say ''; Say "== $t" }
# nothing secret goes into the report
function Hide([string]$t) { $t -replace '(?i)(--token[ =]+)\S+', '$1***' -replace '(?i)((token|password|secret|key|basic_?auth|hash)\S*\s+)\S+.*', '$1***' -replace '[A-Za-z0-9_\-+/=.$]{40,}', '***' }

Say "S4G-APP server check  $(Get-Date -Format 'yyyy-MM-dd HH:mm')"
Head 'Windows'
$os = Get-CimInstance Win32_OperatingSystem
Say "$($os.Caption) build $($os.BuildNumber)"
$hf = Get-HotFix | Where-Object InstalledOn | Sort-Object InstalledOn | Select-Object -Last 1
Say "last update: $($hf.HotFixID) $('{0:yyyy-MM-dd}' -f $hf.InstalledOn)"
$d = Get-MpComputerStatus
Say "Defender: on=$($d.AntivirusEnabled) live=$($d.RealTimeProtectionEnabled) signatures=$('{0:yyyy-MM-dd}' -f $d.AntivirusSignatureLastUpdated)"
Get-NetFirewallProfile | ForEach-Object { Say "firewall $($_.Name): on=$($_.Enabled) inbound=$($_.DefaultInboundAction)" }

Head 'Programs that listen, and from where they can be reached'
Get-NetTCPConnection -State Listen | Sort-Object LocalPort, LocalAddress -Unique | ForEach-Object {
    $p = Get-Process -Id $_.OwningProcess
    $who = if ($_.LocalAddress -in '127.0.0.1', '::1') { 'this PC only' } else { 'the network' }
    Say ('{0,-6} {1,-14} {2,-28} {3}' -f $_.LocalPort, $who, $_.LocalAddress, $p.ProcessName)
}
Head 'Firewall rules that let others in (for the programs of the site)'
Get-NetFirewallRule -Direction Inbound -Enabled True -Action Allow | Where-Object { $_.DisplayName -match 'caddy|cloudflared|s4g|remote|RDP|SMB|File and Printer|uptime|immich|docker|ollama|crafty|java' } |
    ForEach-Object { Say "$($_.DisplayName) [$($_.Profile)]" }

Head 'Scheduled tasks'
Get-ScheduledTask | Where-Object { $_.TaskName -like 'S4G*' } | ForEach-Object { Say "$($_.TaskName): runs as $($_.Principal.UserId) ($($_.Principal.RunLevel)), state $($_.State), does: $(Hide "$($_.Actions.Execute) $($_.Actions.Arguments)")" }
foreach ($n in 'caddy', 'cloudflared', 's4g-reviews') {
    Get-CimInstance Win32_Process -Filter "Name='$n.exe'" | ForEach-Object {
        $o = $_ | Invoke-CimMethod -MethodName GetOwner
        Say "$n runs as $($o.Domain)\$($o.User): $(Hide $_.CommandLine)"
        $v = (Get-Item $_.ExecutablePath).VersionInfo.ProductVersion
        if ($n -eq 'caddy') { $v = & $_.ExecutablePath version }
        if ($n -eq 'cloudflared') { $v = & $_.ExecutablePath --version }
        Say "   version: $(($v -split ' h1:')[0])"
    }
}

Head 'Who can change the folders'
foreach ($p in 'C:\S4G-APP', 'C:\S4G-APP\tools', 'C:\S4G-APP\site', 'C:\S4G-APP\reviews', 'D:\Backup\S4G-APP') {
    if (Test-Path $p) { Say $p; (Get-Acl $p).Access | ForEach-Object { Say "   $($_.IdentityReference): $($_.FileSystemRights) $($_.AccessControlType)" } }
}
Get-SmbShare | Where-Object { -not $_.Special } | ForEach-Object { $s = $_; Say "share $($s.Name) -> $($s.Path): $((Get-SmbShareAccess $s.Name | ForEach-Object { "$($_.AccountName)=$($_.AccessRight)" }) -join ', ')" }

Head 'Caddyfile'
$cp = Get-CimInstance Win32_Process -Filter "Name='caddy.exe'" | Select-Object -First 1
$cfg = if ($cp.CommandLine -match '--config[ =]+"?([^"]+?)"?(\s--|\s*$)') { $Matches[1] }
foreach ($c in @($cfg, $(if ($cp.ExecutablePath) { Join-Path (Split-Path $cp.ExecutablePath) 'Caddyfile' }), 'C:\caddy\Caddyfile', 'C:\Server\caddy\Caddyfile') | Where-Object { $_ }) {
    if (Test-Path $c) { Say $c; Get-Content $c | ForEach-Object { Say ('   ' + (Hide $_)) }; break }
}
Head 'What the site answers'
try {
    $r = Invoke-WebRequest 'https://app.smileserver.uk/' -UseBasicParsing -TimeoutSec 20
    $r.Headers.GetEnumerator() | Sort-Object Key | ForEach-Object { Say "$($_.Key): $($_.Value)" }
} catch { Say $_.Exception.Message }
foreach ($u in '/reviews.json', '/admin-key.txt', '/.git/config', '/../reviews/admin-key.txt', '/api/admin/list') {
    try { $c = (Invoke-WebRequest "https://app.smileserver.uk$u" -UseBasicParsing -TimeoutSec 20).StatusCode } catch { $c = [int]$_.Exception.Response.StatusCode }
    Say "$u -> $c"
}
[IO.File]::WriteAllLines($out, $L, (New-Object Text.UTF8Encoding $true))
Write-Host ''
Write-Host "The report: $out"
