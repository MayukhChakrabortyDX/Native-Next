$ErrorActionPreference = "Stop"
$modDir = (go list -m -f '{{.Dir}}' github.com/microsoft/TypeScript/tsc).Trim()
$dst = Join-Path (Get-Location) ".tsgo"

if (-not (Test-Path (Join-Path $dst "go.mod"))) {
    Write-Host "Staging official TypeScript/tsc module into .tsgo/ (gitignored)..."
    New-Item -ItemType Directory -Force -Path $dst | Out-Null
    Copy-Item -Path (Join-Path $modDir "go.mod") -Destination $dst -Force
    Copy-Item -Path (Join-Path $modDir "go.sum") -Destination $dst -Force
    Copy-Item -Path (Join-Path $modDir "internal") -Destination $dst -Recurse -Force
}

$shimDir = Join-Path $dst "shim"
New-Item -ItemType Directory -Force -Path $shimDir | Out-Null
Copy-Item -Path (Resolve-Path "scripts\tsshim.go.tmpl").Path -Destination (Join-Path $shimDir "tsshim.go") -Force

Write-Host "Official TypeScript/tsc shim ready at .tsgo\shim\tsshim.go"
