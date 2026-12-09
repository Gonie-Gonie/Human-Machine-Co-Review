$ErrorActionPreference = 'Stop'
$RepoRoot = Split-Path -Parent $PSScriptRoot
$SourceDir = Join-Path $RepoRoot 'src'
$TempDir = Join-Path $RepoRoot 'temp'
$OutputDir = Join-Path $RepoRoot 'output'
$ToolDir = Join-Path $TempDir 'tools'
$WailsExe = Join-Path $ToolDir 'wails.exe'

# Wails and its Go child process run in the application directory.
function Invoke-InSource {
    param([string]$Program, [string[]]$Arguments)
    Push-Location -LiteralPath $SourceDir
    try {
        & $Program @Arguments
        if ($LASTEXITCODE -ne 0) {
            throw "$Program $($Arguments -join ' ') failed (exit $LASTEXITCODE)."
        }
    } finally {
        Pop-Location
    }
}

function Assert-Wails {
    if (-not (Test-Path -LiteralPath $WailsExe -PathType Leaf)) {
        throw 'Wails CLI is missing. Run run.cmd setup first.'
    }
}

function Prepare-AppIcon {
    $config = Get-Content -LiteralPath (Join-Path $SourceDir 'wails.json') -Raw | ConvertFrom-Json
    $buildDir = Join-Path $SourceDir $config.'build:dir'
    $windowsDir = Join-Path $buildDir 'windows'
    $icons = Join-Path $SourceDir 'assets\icon'
    [IO.Directory]::CreateDirectory($windowsDir) | Out-Null
    [IO.File]::Copy((Join-Path $icons 'appicon.png'), (Join-Path $buildDir 'appicon.png'), $true)
    # Wails reuses an existing ICO, so replace its cached icon with the tracked one.
    [IO.File]::Copy((Join-Path $icons 'icon.ico'), (Join-Path $windowsDir 'icon.ico'), $true)
}

function Build-App {
    Assert-Wails
    Invoke-InSource go @('test', './internal/prompts')
    $config = Get-Content -LiteralPath (Join-Path $SourceDir 'wails.json') -Raw | ConvertFrom-Json
    $exeName = "$($config.outputfilename).exe"
    $arch = (Invoke-InSource go @('env', 'GOARCH')).Trim()
    Prepare-AppIcon
    Invoke-InSource $WailsExe @('build', '-platform', "windows/$arch", '-trimpath', '-nosyncgomod')

    $buildDir = Join-Path $SourceDir $config.'build:dir'
    $builtExe = Join-Path $buildDir "bin\$exeName"
    [IO.Directory]::CreateDirectory($OutputDir) | Out-Null
    $destination = Join-Path $OutputDir $exeName
    $staged = Join-Path $OutputDir ([IO.Path]::GetRandomFileName())
    [IO.File]::Copy($builtExe, $staged)
    try {
        if ([IO.File]::Exists($destination)) {
            # Publish by replacement so a running copy can keep its original image.
            [IO.File]::Replace($staged, $destination, [NullString]::Value)
        } else {
            [IO.File]::Move($staged, $destination)
        }
    } finally {
        if ([IO.File]::Exists($staged)) { [IO.File]::Delete($staged) }
    }
    Write-Host "Built $destination"
}
