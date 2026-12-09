. "$PSScriptRoot\common.ps1"

Invoke-InSource go @('test', './...')
Build-App

$config = Get-Content -LiteralPath (Join-Path $SourceDir 'wails.json') -Raw | ConvertFrom-Json
$exeName = "$($config.outputfilename).exe"
$exePath = Join-Path $OutputDir $exeName
$version = $config.info.productVersion
$arch = (Invoke-InSource go @('env', 'GOARCH')).Trim()
$releaseDir = Join-Path $OutputDir 'release'
[IO.Directory]::CreateDirectory($releaseDir) | Out-Null
$zipName = "$($config.outputfilename)-v$version-windows-$arch.zip"
$destination = Join-Path $releaseDir $zipName
$checksumDestination = Join-Path $releaseDir "$zipName.sha256"

# Collect notices from the modules actually linked into the executable.
$dependencies = Invoke-InSource go @('version', '-m', $exePath) | ForEach-Object {
    if ($_ -match '^\s*dep\s+(\S+)\s+(\S+)') {
        [pscustomobject]@{ Path = $Matches[1]; Version = $Matches[2] }
    }
}
$legalName = '^(LICENSE|NOTICE|COPYING|COPYRIGHT|PATENTS)(?:$|[._-])'

# An explicit list keeps local settings, keys and older builds out of the ZIP.
Add-Type -AssemblyName System.IO.Compression
Add-Type -AssemblyName System.IO.Compression.FileSystem
$tempZip = Join-Path $releaseDir ([IO.Path]::GetRandomFileName())
$tempChecksum = Join-Path $releaseDir ([IO.Path]::GetRandomFileName())
try {
    $zip = [IO.Compression.ZipFile]::Open($tempZip, 'Create')
    try {
        [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, $exePath, $exeName) | Out-Null
        [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, (Join-Path $SourceDir 'internal\paper\NOTICE.txt'), 'NOTICE.txt') | Out-Null
        $releaseNotes = Join-Path $RepoRoot "docs\releases\v$version.md"
        if (Test-Path -LiteralPath $releaseNotes -PathType Leaf) {
            [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, $releaseNotes, 'RELEASE_NOTES.md') | Out-Null
        }
        $vendor = Join-Path $SourceDir 'frontend\vendor'
        $notices = Get-ChildItem -LiteralPath $vendor -Recurse -File |
            Where-Object { $_.Name -match $legalName }
        foreach ($notice in $notices) {
            $relative = $notice.FullName.Substring($vendor.Length + 1).Replace('\', '/')
            [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, $notice.FullName, "licenses/$relative") | Out-Null
        }
        foreach ($dependency in $dependencies) {
            # Go resolves the actual directory, including the module cache's escaped names.
            $module = Invoke-InSource go @('list', '-m', '-json', $dependency.Path) |
                Out-String | ConvertFrom-Json
            if ($module.Version -ne $dependency.Version -or -not $module.Dir) {
                throw "Could not resolve the built dependency $($dependency.Path)@$($dependency.Version)."
            }
            $notices = Get-ChildItem -LiteralPath $module.Dir -File |
                Where-Object { $_.Name -match $legalName }
            foreach ($notice in $notices) {
                $entry = "licenses/go/$($dependency.Path)@$($dependency.Version)/$($notice.Name)"
                [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, $notice.FullName, $entry) | Out-Null
            }
        }
        $goRoot = (Invoke-InSource go @('env', 'GOROOT')).Trim()
        foreach ($name in @('LICENSE', 'PATENTS')) {
            $notice = Join-Path $goRoot $name
            [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, $notice, "licenses/go/stdlib/$name") | Out-Null
        }
    } finally {
        $zip.Dispose()
    }

    # Hash the completed archive, then publish both artifacts by replacement.
    $hash = (Get-FileHash -LiteralPath $tempZip -Algorithm SHA256).Hash.ToLowerInvariant()
    [IO.File]::WriteAllText($tempChecksum, "$hash  $zipName`n", [Text.Encoding]::ASCII)
    if ([IO.File]::Exists($destination)) {
        [IO.File]::Replace($tempZip, $destination, [NullString]::Value)
    } else {
        [IO.File]::Move($tempZip, $destination)
    }
    if ([IO.File]::Exists($checksumDestination)) {
        [IO.File]::Replace($tempChecksum, $checksumDestination, [NullString]::Value)
    } else {
        [IO.File]::Move($tempChecksum, $checksumDestination)
    }
} finally {
    if ([IO.File]::Exists($tempZip)) { [IO.File]::Delete($tempZip) }
    if ([IO.File]::Exists($tempChecksum)) { [IO.File]::Delete($tempChecksum) }
}
Write-Host "Packaged $destination"
Write-Host "SHA-256 checksum $checksumDestination"
