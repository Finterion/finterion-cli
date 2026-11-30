# Finterion CLI installer for Windows (PowerShell 5.1+ / 7+).
# Download this script from https://github.com/Finterion/finterion-cli/releases.
#
# Honoured environment variables:
#   FINTERION_VERSION   pin a version (default: latest)
#   FINTERION_PREFIX    install prefix (default: $env:LOCALAPPDATA\Finterion)
#   FINTERION_DOWNLOADS optional mirror serving /cli/<version>/<asset>

$ErrorActionPreference = 'Stop'

$Version   = if ($env:FINTERION_VERSION)  { $env:FINTERION_VERSION }  else { 'latest' }
$Prefix    = if ($env:FINTERION_PREFIX)   { $env:FINTERION_PREFIX }   else { Join-Path $env:LOCALAPPDATA 'Finterion' }
$Releases  = 'https://github.com/Finterion/finterion-cli/releases'
$Base      = if ($env:FINTERION_DOWNLOADS) {
  "$env:FINTERION_DOWNLOADS/cli/$Version"
} elseif ($Version -eq 'latest') {
  "$Releases/latest/download"
} else {
  "$Releases/download/$Version"
}

# ---- detect arch ----
switch ($env:PROCESSOR_ARCHITECTURE) {
  'AMD64' { $arch = 'amd64' }
  'ARM64' { $arch = 'arm64' }
  default { throw "Unsupported arch: $($env:PROCESSOR_ARCHITECTURE)" }
}

$asset    = "finterion_windows_${arch}.zip"
$url      = "$Base/$asset"
$sumsUrl  = "$Base/checksums.txt"
$tmp      = Join-Path ([System.IO.Path]::GetTempPath()) ([System.Guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null

try {
  Write-Host "Downloading $url"
  Invoke-WebRequest -Uri $url     -OutFile (Join-Path $tmp $asset)         -UseBasicParsing
  Invoke-WebRequest -Uri $sumsUrl -OutFile (Join-Path $tmp 'checksums.txt') -UseBasicParsing

  $expected = (Get-Content (Join-Path $tmp 'checksums.txt') |
                Where-Object { $_ -match " $([regex]::Escape($asset))$" } |
                ForEach-Object { ($_ -split '\s+')[0] }) | Select-Object -First 1
  if (-not $expected) { throw "Could not find $asset in checksums.txt" }

  $actual = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $asset)).Hash.ToLower()
  if ($expected.ToLower() -ne $actual) {
    throw "Checksum mismatch! expected=$expected actual=$actual"
  }

  $binDir = Join-Path $Prefix 'bin'
  New-Item -ItemType Directory -Force -Path $binDir | Out-Null
  Expand-Archive -Path (Join-Path $tmp $asset) -DestinationPath $tmp -Force
  Move-Item -Force (Join-Path $tmp 'finterion.exe') (Join-Path $binDir 'finterion.exe')

  Write-Host ""
  Write-Host "Installed finterion to $binDir\finterion.exe"

  $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
  if (-not ($userPath -split ';' | Where-Object { $_ -ieq $binDir })) {
    [Environment]::SetEnvironmentVariable('Path', "$userPath;$binDir", 'User')
    Write-Host "Added $binDir to your User PATH (open a new shell to use it)."
  }

  Write-Host ""
  Write-Host "Run 'finterion login' to get started."
} finally {
  Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
