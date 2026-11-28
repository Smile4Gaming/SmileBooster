# PCGuard - Restore.ps1 (used by Smile Booster)
# Puts back everything one fix run changed, from the backups listed in its fix_results.json.
# Security settings that the fix turned ON (Defender, firewall) are left on on purpose.
param(
    [Parameter(Mandatory = $true)][string]$Dir,
    [Parameter(Mandatory = $true)][string]$ResultFile
)
. (Join-Path $PSScriptRoot 'Common.ps1')

$res = New-Object System.Collections.Generic.List[object]
function R([string]$what, [bool]$ok, [string]$msg) { $res.Add([ordered]@{ What = $what; Ok = $ok; Message = $msg }) }
function Done($extra) {
    $o = [ordered]@{ Dir = (Split-Path $Dir -Leaf); Time = (Get-Date).ToString('s'); Results = $res }
    if ($extra) { foreach ($k in $extra.Keys) { $o[$k] = $extra[$k] } }
    Write-JsonFile $o $ResultFile
}

$fr = Read-JsonFile (Join-Path $Dir 'fix_results.json')
if (-not $fr) { R 'fix_results.json' $false (T 'ما لقيت سجل هذا الإصلاح' 'Couldn''t find the record of this fix'); Done @{ Missing = $true }; exit }
if (Test-Path -LiteralPath (Join-Path $Dir 'restored.json')) { R '' $true (T 'هذا الإصلاح انرجع من قبل' 'This fix was already undone'); Done @{ Already = $true }; exit }

# cancel a "delete at next restart" that the fix scheduled for a locked file
function Remove-PendingDelete([string]$Path) {
    $k = 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager'
    $v = @((Get-ItemProperty -LiteralPath $k -Name PendingFileRenameOperations -ErrorAction SilentlyContinue).PendingFileRenameOperations)
    if ($v.Count -lt 2) { return }
    $keep = New-Object System.Collections.Generic.List[string]
    for ($i = 0; $i + 1 -lt $v.Count; $i += 2) {
        if (($v[$i] -ieq ('\??\' + $Path)) -and [string]::IsNullOrEmpty($v[$i + 1])) { continue }
        $keep.Add($v[$i]); $keep.Add($v[$i + 1])
    }
    if ($keep.Count -eq $v.Count) { return }
    if ($keep.Count -eq 0) { Remove-ItemProperty -LiteralPath $k -Name PendingFileRenameOperations -ErrorAction SilentlyContinue }
    else { Set-ItemProperty -LiteralPath $k -Name PendingFileRenameOperations -Value ([string[]]$keep) -Type MultiString }
}

$backups = @(DictGet $fr 'Backups')
[array]::Reverse($backups)   # undo in the reverse order of the changes
foreach ($b in $backups) {
    $kind = [string](DictGet $b 'Kind')
    try {
        switch ($kind) {
            'registry' {
                $file = [string](DictGet $b 'Backup')
                if (-not (Test-Path -LiteralPath $file)) { R (DictGet $b 'Key') $false (T 'النسخة الاحتياطية مو موجودة' 'The backup isn''t there'); break }
                $p = Start-Process -FilePath 'reg.exe' -ArgumentList @('import', ('"' + $file + '"')) -Wait -PassThru -WindowStyle Hidden
                R (DictGet $b 'Key') ($p.ExitCode -eq 0) (T 'رجع الريجستري' 'Registry restored')
            }
            { $_ -in 'file', 'folder', 'file-on-reboot' } {
                $orig = [string](DictGet $b 'Original'); $q = [string](DictGet $b 'Quarantine')
                if (-not (Test-Path -LiteralPath $q)) { R $orig $false (T 'الملف مو موجود في الحجر' 'The file isn''t in quarantine'); break }
                $parent = Split-Path -Parent $orig
                if ($parent -and -not (Test-Path -LiteralPath $parent)) { New-Item -ItemType Directory -Path $parent -Force | Out-Null }
                if ($kind -eq 'file-on-reboot') {
                    Remove-PendingDelete $orig
                    if (-not (Test-Path -LiteralPath $orig)) { Copy-Item -LiteralPath $q -Destination $orig -Force }
                    R $orig (Test-Path -LiteralPath $orig) (T 'رجع الملف' 'File restored')
                    break
                }
                if (Test-Path -LiteralPath $orig) { R $orig $true (T 'الملف موجود في مكانه' 'The file is already in its place'); break }
                Move-Item -LiteralPath $q -Destination $orig -Force
                if ($kind -eq 'folder') {
                    foreach ($f in @(Get-ChildItem -LiteralPath $orig -Recurse -File -Force -Filter '*.quarantined' -ErrorAction SilentlyContinue)) {
                        try { Rename-Item -LiteralPath $f.FullName -NewName ($f.Name -replace '\.quarantined$', '') -ErrorAction Stop } catch {}
                    }
                }
                R $orig (Test-Path -LiteralPath $orig) (T 'رجع من الحجر' 'Restored from quarantine')
            }
            { $_ -in 'browser-settings', 'shortcut', 'discord' } {
                $orig = [string](DictGet $b 'Original'); $bk = [string](DictGet $b 'Backup')
                if (-not (Test-Path -LiteralPath $bk)) { R $orig $false (T 'النسخة الاحتياطية مو موجودة' 'The backup isn''t there'); break }
                Copy-Item -LiteralPath $bk -Destination $orig -Force
                R $orig $true (T 'رجع الملف الأصلي' 'The original file is back')
            }
            'certificate' {
                $bk = [string](DictGet $b 'Backup'); $store = [string](DictGet $b 'Store')
                Import-Certificate -FilePath $bk -CertStoreLocation ("Cert:\$store\Root") -ErrorAction Stop | Out-Null
                R (DictGet $b 'Thumbprint') $true (T 'رجعت الشهادة' 'Certificate restored')
            }
            'task' {
                $full = [string](DictGet $b 'Task'); $bk = [string](DictGet $b 'Backup')
                $i = $full.LastIndexOf('\')
                $xml = Get-Content -LiteralPath $bk -Raw -Encoding Unicode
                Register-ScheduledTask -Xml $xml -TaskPath $full.Substring(0, $i + 1) -TaskName $full.Substring($i + 1) -Force -ErrorAction Stop | Out-Null
                R $full $true (T 'رجعت المهمة' 'Task restored')
            }
            default { R $kind $false (T 'نوع ما يرجع تلقائياً' 'This type isn''t restored automatically') }
        }
    } catch { R $kind $false ((T 'خطأ: ' 'Error: ') + $_.Exception.Message) }
}

# changes that were made without a file backup
$skipped = @()
foreach ($r in @(DictGet $fr 'Results')) {
    if ((DictGet $r 'Ok') -ne $true) { continue }
    $fx = DictGet $r 'Fix'; $type = [string](DictGet $fx 'Type')
    try {
        switch ($type) {
            'hosts_lines' {
                $bk = @(Get-ChildItem -LiteralPath (Join-Path $Dir 'hosts') -Filter 'hosts_*.bak' -ErrorAction SilentlyContinue | Sort-Object LastWriteTime) | Select-Object -First 1
                if ($bk) { Copy-Item -LiteralPath $bk.FullName -Destination (Join-Path $env:SystemRoot 'System32\drivers\etc\hosts') -Force; & ipconfig.exe /flushdns | Out-Null; R 'hosts' $true (T 'رجع ملف hosts' 'hosts file restored') }
            }
            'disable_user' { Enable-LocalUser -Name ([string](DictGet $fx 'Name')) -ErrorAction Stop; R (DictGet $fx 'Name') $true (T 'رجع الحساب يشتغل' 'The account works again') }
            'remove_share' {
                $j = Read-JsonFile (Join-Path (Join-Path $Dir 'shares') (((([string](DictGet $fx 'Name')) -replace '^[A-Za-z]:\\', '') -replace '[\\/:*?"<>|]', '_') + '.json'))
                if ($j) { New-SmbShare -Name ([string](DictGet $j 'Name')) -Path ([string](DictGet $j 'Path')) -ErrorAction Stop | Out-Null; R (DictGet $j 'Name') $true (T 'رجعت المشاركة' 'Share restored') }
            }
            { $_ -in 'remove_exclusion', 'defender_threats', 'defender_setting', 'defender_update', 'enable_firewall', 'winhttp_reset', 'remove_wmi', 'uninstall_program', 'disable_smb1', 'winupdate_service' } {
                $skipped += [string](DictGet $r 'Title')
            }
        }
    } catch { R $type $false ((T 'خطأ: ' 'Error: ') + $_.Exception.Message) }
}

Write-JsonFile ([ordered]@{ Time = (Get-Date).ToString('s'); Results = $res; Skipped = $skipped }) (Join-Path $Dir 'restored.json')
Done @{ Skipped = $skipped }
