param(
    [Parameter(Mandatory)][ValidatePattern('^v[0-9][A-Za-z0-9._-]*$')][string]$Version,
    [string]$ReleaseDirectory = 'dist',
    [string]$Destination = (Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'mc-harness-bridge/bin')
)
$ErrorActionPreference = 'Stop'
$arch = switch ([System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()) {
    'X64' { 'amd64' }
    'Arm64' { 'arm64' }
    default { throw 'Unsupported CPU architecture' }
}
$name = "bridge-$Version-windows-$arch.exe"
$file = Join-Path $ReleaseDirectory $name
$entry = Get-Content (Join-Path $ReleaseDirectory 'SHA256SUMS') |
    Where-Object { $_ -match ('^[a-f0-9]{64}  ' + [regex]::Escape($name) + '$') }
if (@($entry).Count -ne 1 -or (Get-FileHash $file -Algorithm SHA256).Hash -ne $entry.Substring(0,64)) {
    throw "Missing or invalid SHA-256 for $name"
}
New-Item -ItemType Directory -Path $Destination -Force | Out-Null
$target = Join-Path $Destination 'bridge.exe'
Copy-Item -LiteralPath $file -Destination $target -Force
Write-Output $target
