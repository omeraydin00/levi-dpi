# Windows'ta dist\levi-dpi.exe, dist\levi-dpi-cli.exe ve kurulum programı
# dist\levi-dpi-kur.exe'yi derler. Go ve Inno Setup 6.6+ gerekir:
#
#	winget install JRSoftware.InnoSetup
#	powershell -ExecutionPolicy Bypass -File packaging\windows\derle.ps1

$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..\..')

function Invoke-Step([string]$program, [string[]]$arguments) {
    & $program @arguments
    if ($LASTEXITCODE -ne 0) { throw "$program başarısız oldu ($LASTEXITCODE)" }
}

$iscc = @(
    "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe"
    "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe"
) | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $iscc) { throw 'Inno Setup bulunamadı: winget install JRSoftware.InnoSetup' }

# Sürüm tek yerde, Makefile'da duruyor.
$surum = (Select-String -Path Makefile -Pattern '^VERSION := (\S+)').Matches[0].Groups[1].Value

New-Item -ItemType Directory -Force dist | Out-Null
Invoke-Step go @('run', './packaging/icon', '-windows', $surum)
$env:GOOS = 'windows'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
Invoke-Step go @('build', '-trimpath', '-ldflags', '-s -w', '-o', 'dist/levi-dpi-cli.exe', './cmd/levi-dpi')
Invoke-Step go @('build', '-trimpath', '-ldflags', "-s -w -H=windowsgui -X main.version=$surum", '-o', 'dist/levi-dpi.exe', './cmd/levi-dpi-tray')
Invoke-Step $iscc @('/Qp', "/DSurum=$surum", 'packaging\windows\levi-dpi.iss')
Get-Item dist\levi-dpi-kur.exe, dist\levi-dpi-cli.exe | Select-Object Name, Length
