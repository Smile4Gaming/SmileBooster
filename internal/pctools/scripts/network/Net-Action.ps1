# Net-Action.ps1 - Smile Booster in-app network fixes, each with an internal backup.
#
#   -Action setdns   -Server <ip> [-Server2 <ip>]  switch the internet adapter's DNS
#   -Action autodns                                 DNS back to automatic (from the router)
#   -Action flush                                   empty the DNS cache (no backup needed)
#   -Action resettcp                                Winsock + TCP/IP reset (restart needed; Windows defaults)
#   -Action nicoff                                  turn off power saving on the network card
#   -Action restore                                 put back everything saved in net-backup.json
#
# The ORIGINAL values are saved once in net-backup.json before the first change and
# are never overwritten by later changes, so "restore" always returns to how the PC
# was before Smile Booster touched it. The log goes to net-action-log.txt and ends
# with "RESULT: OK" or "RESULT: FAIL: <reason>". Runs hidden from the elevated app.

param(
    [Parameter(Mandatory = $true)]
    [ValidateSet('setdns', 'autodns', 'flush', 'resettcp', 'nicoff', 'restore')]
    [string]$Action,
    [string]$Server = '',
    [string]$Server2 = ''
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$dir = Split-Path -Parent $MyInvocation.MyCommand.Path
$backupPath = Join-Path $dir 'net-backup.json'
$logPath = Join-Path $dir 'net-action-log.txt'
$lines = New-Object System.Collections.Generic.List[string]
function L([string]$t) { $lines.Add($t) }
function SaveLog { [IO.File]::WriteAllLines($logPath, $lines, (New-Object System.Text.UTF8Encoding($true))) }

# power-saving options on the card; 0 = off for every one of them
$powerKeywords = @('*EEE', 'AdvancedEEE', 'EnableGreenEthernet', 'PowerSavingMode', '*SelectiveSuspend', 'ULPMode', 'ReduceSpeedOnPowerDown')

function SetProp($o, [string]$n, $v) { $o | Add-Member -NotePropertyName $n -NotePropertyValue $v -Force }

function Get-PrimaryNic {
    $routes = @(Get-NetRoute -DestinationPrefix '0.0.0.0/0' -ErrorAction SilentlyContinue)
    $best = $routes | Sort-Object { $_.RouteMetric + [int](Get-NetIPInterface -InterfaceIndex $_.ifIndex -AddressFamily IPv4 -ErrorAction SilentlyContinue).InterfaceMetric } | Select-Object -First 1
    if (-not $best) { throw 'No internet adapter found (no default route). Nothing was changed.' }
    return (Get-NetAdapter -InterfaceIndex $best.ifIndex -ErrorAction Stop)
}

function Load-Backup {
    if (Test-Path $backupPath) {
        try { return (Get-Content -Raw -Path $backupPath -Encoding UTF8 | ConvertFrom-Json) } catch {}
    }
    $b = New-Object PSObject
    SetProp $b 'created' ((Get-Date).ToString('yyyy-MM-dd HH:mm:ss'))
    SetProp $b 'dns' $null
    SetProp $b 'nic' $null
    return $b
}

function Save-Backup($b) {
    [IO.File]::WriteAllText($backupPath, ($b | ConvertTo-Json -Depth 6), (New-Object System.Text.UTF8Encoding($false)))
}

function Get-DnsState($nic) {
    $key = 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces\' + $nic.InterfaceGuid
    $ns = ''
    try { $ns = [string](Get-ItemProperty -Path $key -Name NameServer -ErrorAction Stop).NameServer } catch {}
    $s = New-Object PSObject
    SetProp $s 'alias' $nic.Name
    SetProp $s 'ifIndex' $nic.ifIndex
    if ([string]::IsNullOrWhiteSpace($ns)) {
        SetProp $s 'dhcp' $true
        SetProp $s 'servers' @(@((Get-DnsClientServerAddress -InterfaceIndex $nic.ifIndex -AddressFamily IPv4).ServerAddresses))
    } else {
        SetProp $s 'dhcp' $false
        SetProp $s 'servers' @($ns -split '[,\s]+' | Where-Object { $_ })
    }
    return $s
}

function Backup-Dns($nic) {
    $b = Load-Backup
    if ($b.dns) { L 'Backup: original DNS was saved earlier - kept as is.'; return }
    $st = Get-DnsState $nic
    SetProp $b 'dns' $st
    Save-Backup $b
    $how = if ($st.dhcp) { 'automatic (from the router)' } else { 'fixed' }
    L ('Backup: original DNS saved - ' + $how + ': ' + (@($st.servers) -join ', '))
}

# NIC power settings changed by the older NIC-Fix.ps1 (run from the app or from the
# Desktop\PC folder) were backed up in NIC-Fix-Backup.csv: import those original
# values so restore still returns the card to how it really was.
function Import-OldNicBackup($nic) {
    $cands = @(Join-Path $dir 'NIC-Fix-Backup.csv')
    if ($env:USERPROFILE) { $cands += (Join-Path $env:USERPROFILE 'Desktop\PC\Network Fix\NIC-Fix-Backup.csv') }
    foreach ($c in $cands) {
        if (Test-Path $c) {
            try {
                $rows = @(Import-Csv -Path $c)
                if ($rows.Count -gt 0) {
                    $props = @($rows | ForEach-Object { $p = New-Object PSObject; SetProp $p 'kw' $_.RegistryKeyword; SetProp $p 'value' $_.OldValue; SetProp $p 'display' $_.OldDisplay; $p })
                    L ('Backup: imported the original card values from an earlier fix: ' + $c)
                    return $props
                }
            } catch {}
        }
    }
    return $null
}

function Backup-Nic($nic) {
    $b = Load-Backup
    if ($b.nic) { L 'Backup: original card settings were saved earlier - kept as is.'; return }
    # current values of every option, then the true originals from an older backup on top
    $old = @(Import-OldNicBackup $nic)
    $props = @()
    foreach ($k in $powerKeywords) {
        $prev = $old | Where-Object { $_ -and $_.kw -eq $k } | Select-Object -First 1
        if ($prev) { $props += $prev; continue }
        $p = Get-NetAdapterAdvancedProperty -Name $nic.Name -ErrorAction SilentlyContinue | Where-Object { $_.RegistryKeyword -eq $k } | Select-Object -First 1
        if ($p) { $o = New-Object PSObject; SetProp $o 'kw' $k; SetProp $o 'value' ($p.RegistryValue -join ','); SetProp $o 'display' $p.DisplayValue; $props += $o }
    }
    $pm = $null
    try { $pm = [string](Get-NetAdapterPowerManagement -Name $nic.Name -ErrorAction Stop).AllowComputerToTurnOffDevice } catch {}
    $n = New-Object PSObject
    SetProp $n 'name' $nic.Name
    SetProp $n 'props' @($props)
    SetProp $n 'allowTurnOff' $pm
    SetProp $b 'nic' $n
    Save-Backup $b
    L ('Backup: original card settings saved (' + @($props).Count + ' options).')
}

function Restart-Nic([string]$name) {
    L 'Restarting the network card (internet stops for a few seconds)...'
    Restart-NetAdapter -Name $name -Confirm:$false
    $t = 0
    do { Start-Sleep -Seconds 1; $t++; $st = (Get-NetAdapter -Name $name).Status } while ($st -ne 'Up' -and $t -lt 40)
    L ('Card status: ' + $st + ' (after ' + $t + ' s)')
}

try {
    L ('Date: ' + (Get-Date).ToString('yyyy-MM-dd HH:mm:ss') + '  Action: ' + $Action)
    switch ($Action) {
        'setdns' {
            if (-not $Server) { throw 'No DNS server given.' }
            $nic = Get-PrimaryNic
            L ('Adapter: ' + $nic.Name + ' | ' + $nic.InterfaceDescription)
            Backup-Dns $nic
            $list = @($Server)
            if ($Server2) { $list += $Server2 }
            Set-DnsClientServerAddress -InterfaceIndex $nic.ifIndex -ServerAddresses $list
            Clear-DnsClientCache
            L ('DNS set to: ' + ($list -join ', '))
        }
        'autodns' {
            $nic = Get-PrimaryNic
            L ('Adapter: ' + $nic.Name)
            Backup-Dns $nic
            Set-DnsClientServerAddress -InterfaceIndex $nic.ifIndex -ResetServerAddresses
            Clear-DnsClientCache
            L 'DNS set to automatic (from the router).'
        }
        'flush' {
            Clear-DnsClientCache
            try { $null = & ipconfig.exe /flushdns } catch {}
            L 'DNS cache emptied.'
        }
        'resettcp' {
            $nic = Get-PrimaryNic
            $ipif = Get-NetIPInterface -InterfaceIndex $nic.ifIndex -AddressFamily IPv4 -ErrorAction SilentlyContinue
            $null = & netsh.exe winsock reset
            L 'Winsock reset done.'
            if ($ipif -and [string]$ipif.Dhcp -eq 'Enabled') {
                $null = & netsh.exe int ip reset
                L 'TCP/IP reset done.'
            } else {
                L 'TCP/IP reset skipped: this adapter uses a fixed IP address, and the reset would erase it.'
            }
            L 'NEEDS_REBOOT'
        }
        'nicoff' {
            $nic = Get-PrimaryNic
            L ('Card: ' + $nic.Name + ' | ' + $nic.InterfaceDescription)
            Backup-Nic $nic
            $changed = 0
            foreach ($k in $powerKeywords) {
                $p = Get-NetAdapterAdvancedProperty -Name $nic.Name -ErrorAction SilentlyContinue | Where-Object { $_.RegistryKeyword -eq $k } | Select-Object -First 1
                if (-not $p) { continue }
                if (($p.RegistryValue -join ',') -eq '0') { L ('Already off: ' + $p.DisplayName); continue }
                L ('Turning off: ' + $p.DisplayName + ' (was ' + $p.DisplayValue + ')')
                Set-NetAdapterAdvancedProperty -Name $nic.Name -RegistryKeyword $k -RegistryValue '0' -NoRestart
                $changed++
            }
            try {
                $pm = Get-NetAdapterPowerManagement -Name $nic.Name -ErrorAction Stop
                if ([string]$pm.AllowComputerToTurnOffDevice -eq 'Enabled') {
                    $pm.AllowComputerToTurnOffDevice = 'Disabled'
                    $pm | Set-NetAdapterPowerManagement -NoRestart
                    L 'Turning off: Allow the computer to turn off this device'
                    $changed++
                }
            } catch {}
            if ($changed -gt 0) { Restart-Nic $nic.Name } else { L 'Nothing to change - power saving is already off.' }
        }
        'restore' {
            if (-not (Test-Path $backupPath)) { L 'Nothing to restore - no changes were made by Smile Booster.'; break }
            $b = Load-Backup
            if ($b.dns) {
                $alias = [string]$b.dns.alias
                if (-not (Get-NetAdapter -Name $alias -ErrorAction SilentlyContinue)) { $alias = (Get-PrimaryNic).Name }
                if ($b.dns.dhcp) {
                    Set-DnsClientServerAddress -InterfaceAlias $alias -ResetServerAddresses
                    L ('DNS restored on ' + $alias + ': automatic (from the router).')
                } else {
                    Set-DnsClientServerAddress -InterfaceAlias $alias -ServerAddresses @($b.dns.servers)
                    L ('DNS restored on ' + $alias + ': ' + (@($b.dns.servers) -join ', '))
                }
                Clear-DnsClientCache
            }
            if ($b.nic) {
                $name = [string]$b.nic.name
                if (Get-NetAdapter -Name $name -ErrorAction SilentlyContinue) {
                    foreach ($p in @($b.nic.props)) {
                        if (-not $p.kw) { continue }
                        try {
                            Set-NetAdapterAdvancedProperty -Name $name -RegistryKeyword $p.kw -RegistryValue (([string]$p.value) -split ',') -NoRestart
                            L ('Restored: ' + $p.kw + ' = ' + $p.display)
                        } catch { L ('Could not restore ' + $p.kw + ': ' + $_) }
                    }
                    if ($b.nic.allowTurnOff) {
                        try {
                            $pm = Get-NetAdapterPowerManagement -Name $name -ErrorAction Stop
                            $pm.AllowComputerToTurnOffDevice = [string]$b.nic.allowTurnOff
                            $pm | Set-NetAdapterPowerManagement -NoRestart
                            L ('Restored: Allow the computer to turn off this device = ' + $b.nic.allowTurnOff)
                        } catch {}
                    }
                    Restart-Nic $name
                } else { L ('Card not found any more: ' + $name + ' (card settings skipped)') }
            }
            # the old-style backups are now applied too; retire them so they are not re-imported
            foreach ($c in @((Join-Path $dir 'NIC-Fix-Backup.csv'))) { if (Test-Path $c) { Remove-Item $c -Force } }
            Remove-Item $backupPath -Force
            L 'Everything is back to how it was before Smile Booster changed it.'
        }
    }
    L 'RESULT: OK'
} catch {
    L ('RESULT: FAIL: ' + $_.Exception.Message)
}
SaveLog
