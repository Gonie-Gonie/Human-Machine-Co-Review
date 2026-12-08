$ErrorActionPreference = 'Stop'
$RepoRoot = Split-Path -Parent $PSScriptRoot
$SourceDir = Join-Path $RepoRoot 'src'
$TempDir = Join-Path $RepoRoot 'temp'
$OutputDir = Join-Path $RepoRoot 'output'
$ToolDir = Join-Path $TempDir 'tools'
$WailsExe = Join-Path $ToolDir 'wails.exe'

# Wails runs Go as a child process. Start both tools in the module directory.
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

function Build-App {
    Assert-Wails
    $config = Get-Content -LiteralPath (Join-Path $SourceDir 'wails.json') -Raw | ConvertFrom-Json
    $exeName = "$($config.outputfilename).exe"
    $arch = (Invoke-InSource go @('env', 'GOARCH')).Trim()
    Invoke-InSource $WailsExe @('build', '-platform', "windows/$arch", '-trimpath', '-nosyncgomod')

    $buildDir = Join-Path $SourceDir $config.'build:dir'
    $builtExe = Join-Path $buildDir "bin\$exeName"
    [IO.Directory]::CreateDirectory($OutputDir) | Out-Null
    Copy-Item -LiteralPath $builtExe -Destination (Join-Path $OutputDir $exeName) -Force
    Write-Host "Built $(Join-Path $OutputDir $exeName)"
}
