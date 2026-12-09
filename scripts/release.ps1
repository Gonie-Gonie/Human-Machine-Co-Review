. "$PSScriptRoot\common.ps1"

Invoke-InSource go @('test', './...')
Build-App

$config = Get-Content -LiteralPath (Join-Path $SourceDir 'wails.json') -Raw | ConvertFrom-Json
$exeName = "$($config.outputfilename).exe"
$arch = (Invoke-InSource go @('env', 'GOARCH')).Trim()
$releaseDir = Join-Path $OutputDir 'release'
[IO.Directory]::CreateDirectory($releaseDir) | Out-Null
$zipName = "$($config.outputfilename)-v$($config.info.productVersion)-windows-$arch.zip"
$destination = Join-Path $releaseDir $zipName

# An explicit list keeps local settings, keys and older builds out of the ZIP.
Add-Type -AssemblyName System.IO.Compression
Add-Type -AssemblyName System.IO.Compression.FileSystem
$tempZip = Join-Path $releaseDir ([IO.Path]::GetRandomFileName())
try {
    $zip = [IO.Compression.ZipFile]::Open($tempZip, 'Create')
    try {
        [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, (Join-Path $OutputDir $exeName), $exeName) | Out-Null
        [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, (Join-Path $SourceDir 'internal\paper\NOTICE.txt'), 'NOTICE.txt') | Out-Null
        $vendor = Join-Path $SourceDir 'frontend\vendor'
        $notices = Get-ChildItem -LiteralPath $vendor -Recurse -File |
            Where-Object { $_.Name -match '^(LICENSE|NOTICE|COPYING)' }
        foreach ($notice in $notices) {
            $relative = $notice.FullName.Substring($vendor.Length + 1).Replace('\', '/')
            [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, $notice.FullName, "licenses/$relative") | Out-Null
        }
    } finally {
        $zip.Dispose()
    }
    if ([IO.File]::Exists($destination)) {
        [IO.File]::Replace($tempZip, $destination, [NullString]::Value)
    } else {
        [IO.File]::Move($tempZip, $destination)
    }
} finally {
    if ([IO.File]::Exists($tempZip)) { [IO.File]::Delete($tempZip) }
}
Write-Host "Packaged $destination"
