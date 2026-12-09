# gavrio installer for Windows PowerShell.
#
#   irm https://raw.githubusercontent.com/ariroffe72/gavrio/main/install.ps1 | iex
#
# Environment:
#   GAVRIO_VERSION      release tag to install (default: latest), e.g. v0.1.0
#   GAVRIO_INSTALL_DIR  where to put gavrio.exe (default: $HOME\.local\bin)
#   GAVRIO_DOWNLOAD_BASE  download from this URL instead of GitHub Releases (mirrors, testing)
#   GAVRIO_NO_MODIFY_PATH set to any value to leave your user PATH alone
#
# Downloads the release zip for this architecture, verifies it against the
# release's checksums.txt, installs gavrio.exe and adds the folder to your
# user PATH. It does not run `gavrio init`.
$ErrorActionPreference = 'Stop'

$repo = 'ariroffe72/gavrio'
$installDir = if ($env:GAVRIO_INSTALL_DIR) { $env:GAVRIO_INSTALL_DIR } else { Join-Path $HOME '.local\bin' }
$version = if ($env:GAVRIO_VERSION) { $env:GAVRIO_VERSION } else { 'latest' }

$arch = switch ($env:PROCESSOR_ARCHITECTURE) {
    'AMD64' { 'amd64' }
    'ARM64' { 'arm64' }
    default { throw "gavrio: unsupported architecture: $env:PROCESSOR_ARCHITECTURE" }
}
$asset = "gavrio_windows_$arch.zip"
$base = if ($env:GAVRIO_DOWNLOAD_BASE) { $env:GAVRIO_DOWNLOAD_BASE.TrimEnd('/') }
        elseif ($version -eq 'latest') { "https://github.com/$repo/releases/latest/download" }
        else { "https://github.com/$repo/releases/download/$version" }

$tmp = Join-Path ([IO.Path]::GetTempPath()) ("gavrio-" + [Guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
    Write-Host "gavrio: downloading $asset ($version)"
    $zip = Join-Path $tmp $asset
    Invoke-WebRequest -UseBasicParsing "$base/$asset" -OutFile $zip
    $sums = Join-Path $tmp 'checksums.txt'
    Invoke-WebRequest -UseBasicParsing "$base/checksums.txt" -OutFile $sums

    $line = Get-Content $sums | Where-Object { $_ -match "\s\*?$([regex]::Escape($asset))\s*$" } | Select-Object -First 1
    if (-not $line) { throw "gavrio: $asset is not listed in checksums.txt" }
    $expected = ($line -split '\s+')[0].ToLower()
    $actual = (Get-FileHash -Algorithm SHA256 $zip).Hash.ToLower()
    if ($expected -ne $actual) { throw "gavrio: checksum mismatch for $asset" }
    Write-Host 'gavrio: checksum ok'

    $x = Join-Path $tmp 'x'
    Expand-Archive -Path $zip -DestinationPath $x
    New-Item -ItemType Directory -Force -Path $installDir | Out-Null
    $dest = Join-Path $installDir 'gavrio.exe'
    if (Test-Path $dest) {
        # A running gavrio.exe (e.g. an agent hook) cannot be overwritten, but it can be renamed.
        Move-Item -Force $dest "$dest.old"
    }
    Move-Item -Force (Join-Path $x 'gavrio.exe') $dest

    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if ($env:GAVRIO_NO_MODIFY_PATH) {
        Write-Host "gavrio: GAVRIO_NO_MODIFY_PATH set; add $installDir to PATH yourself if needed"
    }
    elseif (-not (($userPath -split ';') -contains $installDir)) {
        [Environment]::SetEnvironmentVariable('Path', ((@($userPath, $installDir) | Where-Object { $_ }) -join ';'), 'User')
        $env:Path = "$env:Path;$installDir"
        Write-Host "gavrio: added $installDir to your user PATH (open a new terminal elsewhere)"
    }
    Write-Host "gavrio: installed $(& $dest --version) to $dest"
    Write-Host "gavrio: next: run 'gavrio init'"
}
finally {
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}
