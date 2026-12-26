# Problem reports: keeps the secret link of the private Discord channel on this
# server, for the reviews program only. Run it as administrator.
#Requires -RunAsAdministrator
param([switch]$Change) # ask for the link even when one is saved
$ErrorActionPreference = 'Stop'
$Data = 'C:\S4G-APP\reviews'
$File = Join-Path $Data 'report-webhook.txt'
if (-not (Test-Path $Data)) { throw "$Data was not found: run reviews-setup.bat first" }
if (-not $Change -and (Test-Path $File) -and ((Get-Content $File -Raw).Trim() -match '^https://(discord|discordapp)\.com/api/webhooks/\d+/[\w-]+$')) {
    Write-Host '[ok] the channel link is already saved, so it is kept. All done.' -ForegroundColor Green
    return
}
Write-Host ''
Write-Host '  Paste the channel webhook link and press Enter (once; you see only stars):'
$s = Read-Host -AsSecureString
$p = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($s)
try { $link = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($p).Trim() } finally { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($p) }
if ($link.Length % 2 -eq 0 -and $link.Substring(0, $link.Length / 2) -eq $link.Substring($link.Length / 2)) { $link = $link.Substring(0, $link.Length / 2) } # pasted twice
if ($link -notmatch '^https://(discord|discordapp)\.com/api/webhooks/\d+/[\w-]+$') { throw 'that is not a Discord webhook link; nothing was changed' }
[IO.File]::WriteAllText($File, $link)
# Windows, the administrators, and the reviews program (it only reads it)
$o = & icacls.exe $File /inheritance:r /grant:r '*S-1-5-18:F' '*S-1-5-32-544:F' '*S-1-5-19:R' 2>&1
if ($LASTEXITCODE -ne 0) { Remove-Item $File -Force; throw "could not protect the file: $o" }
Write-Host '[ok] saved. Reports reach the channel within five minutes.' -ForegroundColor Green
