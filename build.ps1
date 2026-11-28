# Builds dist\SmileBoosterSetup.exe (and dist\SmileBooster.exe) for Windows x64.
# Needs Go 1.24+ only. Every library is in third_party\. The recording engine
# (payload\ffmpeg.exe, 134 MB) is too big for the Git repository: the first build
# downloads it from this project's "build-files" release and checks it.
#   powershell -ExecutionPolicy Bypass -File build.ps1
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$env:GOFLAGS = '-mod=mod'; $env:GOPROXY = 'off'; $env:GOTOOLCHAIN = 'local'; $env:CGO_ENABLED = '0'
$version = (Select-String -Path 'internal/config/config.go' -Pattern '^const Version = "(.*)"').Matches[0].Groups[1].Value
New-Item -ItemType Directory -Force -Path 'build', 'dist', 'cmd/setup/payload' | Out-Null

function Invoke-Go { & go @args; if ($LASTEXITCODE -ne 0) { throw "go $args failed" } }
function Compress-Gzip([string]$From, [string]$To) {
    $in = [IO.File]::OpenRead((Resolve-Path $From))
    $out = [IO.File]::Create((Join-Path (Get-Location) $To))
    $gz = New-Object IO.Compression.GZipStream($out, [IO.Compression.CompressionLevel]::Optimal)
    try { $in.CopyTo($gz) } finally { $gz.Dispose(); $out.Dispose(); $in.Dispose() }
}

Write-Host '== resources'
$mkres = if ($IsLinux -or $IsMacOS) { 'build/mkres' } else { 'build/mkres.exe' }
Invoke-Go build -o $mkres ./tools/mkres
& $mkres -manifest assets/app.manifest -ico assets/icon.ico -name 'Smile Booster' -desc 'Smile Booster' `
    -file SmileBooster.exe -version $version -out cmd/smilebooster/rsrc_windows_amd64.syso
if ($LASTEXITCODE -ne 0) { throw 'mkres failed' }
& $mkres -manifest assets/setup.manifest -ico assets/icon.ico -name 'Smile Booster' -desc 'Smile Booster Setup' `
    -file SmileBoosterSetup.exe -version $version -out cmd/setup/rsrc_windows_amd64.syso
if ($LASTEXITCODE -ne 0) { throw 'mkres failed' }

Write-Host '== SmileBooster.exe'
$env:GOOS = 'windows'; $env:GOARCH = 'amd64'
Invoke-Go build -trimpath -ldflags '-s -w -H windowsgui' -o dist/SmileBooster.exe ./cmd/smilebooster

$ffUrl = 'https://github.com/Smile4Gaming/SmileBooster/releases/download/build-files/ffmpeg.exe'
$ffSha = '9242A6D370C112C33F28E05CA8355AA956AAC3C0458EFDE33DE0C0A15C9D8CE0'
if (-not (Test-Path 'payload/ffmpeg.exe')) {
    Write-Host '== downloading the recording engine (ffmpeg.exe, 134 MB)'
    $part = 'payload/ffmpeg.exe.part'
    $ProgressPreference = 'SilentlyContinue'   # much faster download
    Invoke-WebRequest -Uri $ffUrl -OutFile $part -UseBasicParsing
    if ((Get-FileHash $part -Algorithm SHA256).Hash -ne $ffSha) {
        Remove-Item $part -Force
        throw 'ffmpeg.exe download is damaged (checksum mismatch). Try again.'
    }
    Move-Item $part 'payload/ffmpeg.exe' -Force
}

Write-Host '== payload'
Compress-Gzip 'dist/SmileBooster.exe' 'cmd/setup/payload/SmileBooster.exe.gz'
Compress-Gzip 'payload/PawnIO_setup.exe' 'cmd/setup/payload/PawnIO_setup.exe.gz'
$ff = 'cmd/setup/payload/ffmpeg.exe.gz'
if (-not (Test-Path $ff) -or (Get-Item 'payload/ffmpeg.exe').LastWriteTime -gt (Get-Item $ff).LastWriteTime) {
    Compress-Gzip 'payload/ffmpeg.exe' $ff   # the recording engine is big: only when it changed
}
Copy-Item THIRD-PARTY-NOTICES.txt cmd/setup/payload/THIRD-PARTY-NOTICES.txt -Force

Write-Host '== SmileBoosterSetup.exe'
Invoke-Go build -trimpath -ldflags '-s -w -H windowsgui' -o dist/SmileBoosterSetup.exe ./cmd/setup
Remove-Item Env:GOOS, Env:GOARCH
Get-ChildItem dist | Format-Table Name, Length
