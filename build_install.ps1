# build_install.ps1 - build the gitall CLI and install it to C:\Programs\Util
$ErrorActionPreference = "Stop"

$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
Push-Location $scriptDir
try {
    Write-Host "Building gitall.exe ..."
    New-Item -ItemType Directory -Path "bin" -Force | Out-Null
    go build -trimpath -ldflags "-s -w" -o bin/gitall.exe ./cmd/gitall
    if ($LASTEXITCODE -ne 0) {
        throw "go build failed"
    }

    $dest = "C:\Programs\Util"
    if (-not (Test-Path $dest)) {
        New-Item -ItemType Directory -Path $dest | Out-Null
    }
    Copy-Item -Path "bin/gitall.exe" -Destination (Join-Path $dest "gitall.exe") -Force
    Write-Host "Installed gitall.exe to $dest"
}
finally {
    Pop-Location
}