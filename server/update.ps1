# S4G-APP nightly job (runs at 3:30 AM as "S4G-APP nightly" in Task Scheduler).
# 1. Refreshes the site in C:\S4G-APP\site from the "site" folder on GitHub.
# 2. Keeps a copy of every Smile Booster installer in C:\S4G-APP\downloads\<version>.
# 3. Backs C:\S4G-APP up to D:\Backup\S4G-APP (old files are kept, nothing is deleted there).
# What happened is written to C:\S4G-APP\logs\update.log.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$Root    = 'C:\S4G-APP'
$Site    = "$Root\site"
$Dl      = "$Root\downloads"
$Tools   = "$Root\tools"
$Logs    = "$Root\logs"
$Backup  = 'D:\Backup\S4G-APP'
$Repo    = 'Smile4Gaming/SmileBooster'
$Branch  = 'main'
$Headers = @{ 'User-Agent' = 'S4G-APP-server' }
$Log     = "$Logs\update.log"
New-Item -ItemType Directory -Force -Path $Logs, $Dl, $Tools | Out-Null

function Log($msg) {
    $line = '{0:yyyy-MM-dd HH:mm}  {1}' -f (Get-Date), $msg
    Add-Content -Path $Log -Value $line -Encoding UTF8
    Write-Host "     $line"
}

# ---------------------------------------------------------------- 1. site from GitHub
try {
    $tree  = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/git/trees/$($Branch)?recursive=1" -Headers $Headers -TimeoutSec 60
    $files = @($tree.tree | Where-Object { $_.type -eq 'blob' -and $_.path -like 'site/*' })
    if (-not ($files | Where-Object { $_.path -eq 'site/index.html' })) { throw 'GitHub has no site/index.html yet' }

    $stateFile = "$Tools\site-state.json"
    $old = @{}
    if (Test-Path $stateFile) { (Get-Content $stateFile -Raw | ConvertFrom-Json).psobject.Properties | ForEach-Object { $old[$_.Name] = $_.Value } }

    # Work on a copy, so the live site never shows half an update.
    $tmp = "$Tools\site-new"
    if (Test-Path $tmp) { Remove-Item $tmp -Recurse -Force }
    robocopy $Site $tmp /MIR /R:1 /W:1 /NJH /NJS /NFL /NDL /NP | Out-Null

    $got = 0; $state = @{}; $keep = @{}
    foreach ($f in $files) {
        $rel = $f.path.Substring(5)
        $dst = Join-Path $tmp ($rel -replace '/', '\')
        $keep[$dst.ToLower()] = $true
        $state[$f.path] = $f.sha
        if ($old[$f.path] -eq $f.sha -and (Test-Path $dst)) { continue }
        New-Item -ItemType Directory -Force -Path (Split-Path $dst) | Out-Null
        $parts = $f.path -split '/' | ForEach-Object { [uri]::EscapeDataString($_) }
        $url = "https://raw.githubusercontent.com/$Repo/$Branch/" + ($parts -join '/')
        Invoke-WebRequest -Uri $url -OutFile $dst -Headers $Headers -UseBasicParsing -TimeoutSec 300
        $got++
    }
    $gone = @(Get-ChildItem $tmp -Recurse -File | Where-Object { -not $keep[$_.FullName.ToLower()] })
    $gone | Remove-Item -Force
    if (-not (Test-Path "$tmp\index.html")) { throw 'the new copy has no index.html' }
    robocopy $tmp $Site /MIR /R:1 /W:1 /NJH /NJS /NFL /NDL /NP | Out-Null
    if ($LASTEXITCODE -ge 8) { throw "robocopy $LASTEXITCODE" }
    $state | ConvertTo-Json | Set-Content $stateFile -Encoding UTF8
    Remove-Item $tmp -Recurse -Force
    if ($got -or $gone.Count) { Log "site: $got file(s) updated, $($gone.Count) removed" } else { Log 'site: no changes' }
} catch {
    Log "site: not updated, the current site stays ($($_.Exception.Message))"
}

# ---------------------------------------------------------------- 2. installer copy
try {
    $rel   = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/latest" -Headers $Headers -TimeoutSec 60
    $ver   = $rel.tag_name -replace '^v', ''
    $asset = $rel.assets | Where-Object { $_.name -eq 'SmileBoosterSetup.exe' } | Select-Object -First 1
    if (-not $asset) { throw 'no SmileBoosterSetup.exe in the latest release' }
    $dir = Join-Path $Dl $ver
    $exe = Join-Path $dir 'SmileBoosterSetup.exe'
    if (-not (Test-Path $exe)) {
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        $part = "$exe.part"
        Invoke-WebRequest -Uri $asset.browser_download_url -OutFile $part -Headers $Headers -UseBasicParsing -TimeoutSec 3600
        $want = ''
        if ($asset.digest -match '^sha256:([0-9a-fA-F]{64})$') { $want = $Matches[1].ToLower() }
        elseif ($rel.body -match 'SmileBoosterSetup\.exe[^`\r\n]*`([0-9a-fA-F]{64})`') { $want = $Matches[1].ToLower() }
        $have = (Get-FileHash $part -Algorithm SHA256).Hash.ToLower()
        if ($want -and $have -ne $want) { Remove-Item $part -Force; throw "the download of $ver doesn't match its checksum" }
        Move-Item $part $exe -Force
        Set-Content (Join-Path $dir 'SHA256.txt') $have -Encoding ASCII
        Log "installer: saved version $ver"
    } else {
        Log "installer: version $ver already saved"
    }
    New-Item -ItemType Directory -Force -Path "$Dl\latest" | Out-Null
    Copy-Item $exe "$Dl\latest\SmileBoosterSetup.exe" -Force
    Set-Content "$Dl\latest\version.txt" $ver -Encoding ASCII
} catch {
    Log "installer: not saved ($($_.Exception.Message))"
}

# ---------------------------------------------------------------- 3. backup
try {
    if (-not (Test-Path 'D:\')) { throw 'drive D: not found' }
    robocopy $Root $Backup /E /R:1 /W:2 /XD "$Tools\site-new" /NJH /NJS /NFL /NDL /NP | Out-Null
    if ($LASTEXITCODE -ge 8) { throw "robocopy $LASTEXITCODE" }
    Log "backup: copied to $Backup"
} catch {
    Log "backup: not made ($($_.Exception.Message))"
}

# keep the log short
try { $all = Get-Content $Log; if ($all.Count -gt 1000) { $all | Select-Object -Last 1000 | Set-Content $Log -Encoding UTF8 } } catch {}
