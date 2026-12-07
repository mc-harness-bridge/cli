param(
    [Parameter(Mandatory)][ValidatePattern('^v[0-9][A-Za-z0-9._-]*$')][string]$Version,
    [string]$ReleaseDirectory = 'dist',
    [switch]$Online,
    [string]$Destination = (Join-Path ([Environment]::GetFolderPath('LocalApplicationData')) 'mc-harness-bridge/bin')
)
$ErrorActionPreference = 'Stop'
if (-not [Environment]::Is64BitOperatingSystem) {
    throw 'Bridge requires 64-bit Windows (x64 or ARM64).'
}
$nativeArchitecture = Get-CimInstance -ClassName Win32_Processor -ErrorAction SilentlyContinue |
    Select-Object -First 1 -ExpandProperty Architecture
if ($null -eq $nativeArchitecture) {
    $reportedArchitecture = $env:PROCESSOR_ARCHITEW6432
    if (-not $reportedArchitecture) { $reportedArchitecture = $env:PROCESSOR_ARCHITECTURE }
    $arch = switch ($reportedArchitecture) {
        'AMD64' { 'amd64' }
        'ARM64' { 'arm64' }
    }
} else {
    $arch = switch ($nativeArchitecture) {
        9 { 'amd64' }
        12 { 'arm64' }
    }
}
if (-not $arch) {
    throw 'Could not detect a supported Windows architecture (x64 or ARM64).'
}
$name = "bridge-$Version-windows-$arch.exe"
$temporary = $null
try {
    if ($Online) {
        $temporary = New-Item -ItemType Directory -Path (Join-Path ([IO.Path]::GetTempPath()) ("bridge-" + [guid]::NewGuid()))
        $ReleaseDirectory = $temporary.FullName
        $base = "https://github.com/mc-harness-bridge/cli/releases/download/$Version"
        Invoke-WebRequest -UseBasicParsing -Uri "$base/SHA256SUMS" -OutFile (Join-Path $ReleaseDirectory 'SHA256SUMS')
        Invoke-WebRequest -UseBasicParsing -Uri "$base/$name" -OutFile (Join-Path $ReleaseDirectory $name)
    }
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
} finally {
    if ($temporary) {
        foreach ($filename in 'SHA256SUMS', $name) {
            $download = Join-Path $temporary.FullName $filename
            if (Test-Path -LiteralPath $download) { Remove-Item -LiteralPath $download }
        }
        Remove-Item -LiteralPath $temporary.FullName
    }
}
