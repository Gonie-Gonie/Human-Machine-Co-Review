. "$PSScriptRoot\common.ps1"

if (-not (Get-Command go.exe -ErrorAction SilentlyContinue)) {
    throw 'Install Go 1.21 or newer from https://go.dev/dl/ and run setup again.'
}
[IO.Directory]::CreateDirectory($ToolDir) | Out-Null
[IO.Directory]::CreateDirectory($OutputDir) | Out-Null

Invoke-InSource go @('mod', 'download')
$version = (Invoke-InSource go @('list', '-m', '-f', '{{.Version}}', 'github.com/wailsapp/wails/v2')).Trim()
$env:GOBIN = $ToolDir
$env:GOTOOLCHAIN = (Invoke-InSource go @('env', 'GOVERSION')).Trim()
$installed = if (Test-Path -LiteralPath $WailsExe) { & go version -m $WailsExe }
if (-not ($installed -match ("\bmod\s+github\.com/wailsapp/wails/v2\s+" + [regex]::Escape($version) + "\s"))) {
    Write-Host "Installing Wails CLI $version ..."
    Invoke-InSource go @('install', "github.com/wailsapp/wails/v2/cmd/wails@$version")
}
Invoke-InSource $WailsExe @('version')
Write-Host 'Setup complete. Choose an AI provider and enter your key in the app settings.'
