param(
    [Parameter(Mandatory)][ValidatePattern('^v[0-9][A-Za-z0-9._-]*$')][string]$Version,
    [string]$Output = 'dist'
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Push-Location $root
$originalOS = $env:GOOS
$originalArch = $env:GOARCH
$originalCGO = $env:CGO_ENABLED
try {
    New-Item -ItemType Directory -Path $Output -Force | Out-Null
    $hashes = foreach ($target in 'windows-amd64','windows-arm64','linux-amd64','linux-arm64','darwin-amd64','darwin-arm64') {
        $env:GOOS, $env:GOARCH = $target.Split('-')
        $env:CGO_ENABLED = '0'
        $suffix = if ($env:GOOS -eq 'windows') { '.exe' } else { '' }
        $name = "bridge-$Version-$target$suffix"
        $path = Join-Path $Output $name
        go build -trimpath -ldflags "-s -w -X main.version=$Version" -o $path ./cmd/bridge
        if ($LASTEXITCODE -ne 0) { throw "Build failed for $target" }
        "$((Get-FileHash $path -Algorithm SHA256).Hash.ToLowerInvariant())  $name"
    }
    $manifest = ($hashes -join "`n") + "`n"
    $manifest | Set-Content -NoNewline -Encoding ascii (Join-Path $Output 'SHA256SUMS')
} finally {
    $env:GOOS = $originalOS
    $env:GOARCH = $originalArch
    $env:CGO_ENABLED = $originalCGO
    Pop-Location
}
