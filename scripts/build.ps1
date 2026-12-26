$ErrorActionPreference = "Stop"
$modDir = (go list -m -f '{{.Dir}}' github.com/microsoft/TypeScript/tsc).Trim()
$shimSrc = (Resolve-Path "shim\tsshim.go").Path
$shimDst = Join-Path $modDir "shim\tsshim.go"

$overlayPath = Join-Path $env:TEMP "nat-tsgo-overlay.json"
$overlay = @{
    Replace = @{
        $shimDst = $shimSrc
    }
} | ConvertTo-Json -Depth 4
[System.IO.File]::WriteAllText($overlayPath, $overlay, (New-Object System.Text.UTF8Encoding($false)))

Write-Host "Using overlay: $overlayPath"
Write-Host "  $shimDst -> $shimSrc"
go build -overlay $overlayPath -o nat.exe ./cmd/nat
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
