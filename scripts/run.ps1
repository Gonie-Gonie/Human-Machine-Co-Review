param([string]$Command = 'help')

. "$PSScriptRoot\common.ps1"
try {
    if ($args.Count) { throw "Unexpected arguments: $($args -join ' ')" }
    switch ($Command) {
        'setup'   { & "$PSScriptRoot\setup.ps1" }
        'dev'     {
            Assert-Wails
            Invoke-InSource go @('test', './internal/prompts')
            Prepare-AppIcon
            Invoke-InSource $WailsExe @('dev', '-nosyncgomod')
        }
        'test'    { Invoke-InSource go @('test', './...') }
        'build'   { Build-App }
        'release' { & "$PSScriptRoot\release.ps1" }
        { $_ -in 'help', '--help', '-h' } {
            Write-Host @'
human-machine-co-review

  run.cmd setup     Download Go dependencies and the project-local Wails CLI
  run.cmd dev       Launch the desktop app with live reload
  run.cmd test      Run Go tests
  run.cmd build     Build output\human-machine-co-review.exe
  run.cmd release   Test, build and package a versioned ZIP in output\release
'@
        }
        default { throw "Unknown command '$Command'. Run run.cmd help for available commands." }
    }
} catch {
    [Console]::Error.WriteLine($_.Exception.Message)
    exit 1
}
