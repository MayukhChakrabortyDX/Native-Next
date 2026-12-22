$ErrorActionPreference = "Stop"
$repoRoot = (Get-Location).Path
$dst = Join-Path $repoRoot ".tsgo"

$verLine = Select-String -Path (Join-Path $repoRoot "go.mod") -Pattern 'github\.com/microsoft/TypeScript/tsc\s+(v[^\s]+)' | Select-Object -First 1
if (-not $verLine) {
    throw "Could not find github.com/microsoft/TypeScript/tsc version in go.mod"
}
$tsgoVer = $verLine.Matches[0].Groups[1].Value

if (-not (Test-Path (Join-Path $dst "go.mod"))) {
    Write-Host "Downloading github.com/microsoft/TypeScript/tsc@$tsgoVer ..."
    Push-Location $env:TEMP
    try {
        $prevWork = $env:GOWORK
        $env:GOWORK = "off"
        $meta = (go mod download -json "github.com/microsoft/TypeScript/tsc@$tsgoVer") | Out-String | ConvertFrom-Json
        $env:GOWORK = $prevWork
    } finally {
        Pop-Location
    }
    $modDir = $meta.Dir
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
