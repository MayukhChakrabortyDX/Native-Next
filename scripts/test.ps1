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

go test -overlay $overlayPath -v ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
