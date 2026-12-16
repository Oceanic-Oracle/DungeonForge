param([string]$Compiler)
$ErrorActionPreference = 'Stop'
Push-Location (Join-Path $PSScriptRoot '../..')
try {
    if (!$Compiler) {
        $Compiler = @(
            '.tools\inno\ISCC.exe'
            "$env:ProgramFiles\Inno Setup 7\ISCC.exe"
            "$env:LOCALAPPDATA\Programs\Inno Setup 7\ISCC.exe"
            "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe"
            "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe"
        ) | Where-Object { Test-Path $_ } | Select-Object -First 1
    }
    if (!$Compiler) { throw 'Specify the path to ISCC.exe with -Compiler.' }
    $env:CGO_ENABLED = '0'
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $stage = '.tools\release'
    New-Item -ItemType Directory -Force $stage | Out-Null
    go build -buildvcs=false -trimpath -ldflags '-s -w -H=windowsgui' -o "$stage\client.exe" ./cmd/client
    if ($LASTEXITCODE) { throw 'Client build failed' }
    go build -buildvcs=false -trimpath -ldflags '-s -w' -o "$stage\server.exe" ./cmd/server
    if ($LASTEXITCODE) { throw 'Server build failed' }

    $modules = go list -buildvcs=false -deps -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Dir}}{{end}}{{end}}' ./cmd/...
    if ($LASTEXITCODE) { throw 'Cannot list dependencies' }
    $notices = "$stage\ThirdParty.txt"
    Get-Content -Raw -Encoding UTF8 "$(go env GOROOT)\LICENSE" | Set-Content -Encoding UTF8 $notices
    foreach ($module in ($modules | Sort-Object -Unique)) {
        Add-Content -Encoding UTF8 $notices (Split-Path $module -Leaf)
        Get-Content -Raw -Encoding UTF8 "$module\LICENSE" | Add-Content -Encoding UTF8 $notices
    }

    # Single 256 px PNG entry in an ICO container.
    $png = [IO.File]::ReadAllBytes("$PWD\cmd\client\icon.png")
    [byte[]]$header = 0,0,1,0,1,0,0,0,0,0,1,0,32,0
    [IO.File]::WriteAllBytes("$PWD\$stage\game.ico", $header + [BitConverter]::GetBytes($png.Length) + [BitConverter]::GetBytes(22) + $png)
    & $Compiler /Qp "$PSScriptRoot\DungeonForge.iss"
    if ($LASTEXITCODE) { throw 'Installer build failed' }
} finally {
    Pop-Location
}
