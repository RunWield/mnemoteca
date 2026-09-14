# Exercise the shipped CLI with no compiler DLLs, models, or existing user data.
# This tests packaging, not Smart App Control/enterprise policy acceptance.
param(
    [Parameter(Mandatory = $true)][string]$BinaryPath,
    [Parameter(Mandatory = $true)][string]$ExpectedVersion
)

$ErrorActionPreference = 'Stop'
$source = (Resolve-Path -LiteralPath $BinaryPath).Path
$work = Join-Path ([System.IO.Path]::GetTempPath()) ('mnemoteca-smoke-' + [guid]::NewGuid())
$names = @('PATH', 'USERPROFILE', 'LOCALAPPDATA', 'APPDATA', 'MNEMOTECA_CONFIG',
    'MNEMOTECA_CONFIG_PATH', 'MNEMOTECA_DB_PATH', 'ONNXRUNTIME_SHARED_LIBRARY_PATH')
$saved = @{}
foreach ($name in $names) { $saved[$name] = [Environment]::GetEnvironmentVariable($name, 'Process') }

function Invoke-Mnemoteca {
    param([string[]]$Arguments)
    $output = & "$work\mnemoteca.exe" @Arguments
    if ($LASTEXITCODE -ne 0) { throw "mnemoteca $Arguments exited with $LASTEXITCODE" }
    return $output
}

try {
    New-Item -ItemType Directory -Path $work | Out-Null
    Copy-Item -LiteralPath $source -Destination "$work\mnemoteca.exe"
    # Keep only Windows system DLL locations; no MSYS2/MinGW on PATH or in cwd.
    $env:PATH = "$env:SystemRoot\System32;$env:SystemRoot"
    $env:USERPROFILE = $work
    $env:LOCALAPPDATA = "$work\LocalAppData"
    $env:APPDATA = "$work\AppData"
    $env:MNEMOTECA_CONFIG = "$work\config.yaml"
    $env:MNEMOTECA_CONFIG_PATH = $null
    $env:MNEMOTECA_DB_PATH = "$work\data\mnemoteca.db"
    $env:ONNXRUNTIME_SHARED_LIBRARY_PATH = $null
    Set-Content -LiteralPath $env:MNEMOTECA_CONFIG -Value '{}' -Encoding ascii
    Push-Location $work
    try {
        $welcome = Invoke-Mnemoteca -Arguments @()
        if ($welcome -notcontains 'Welcome to Mnemoteca!') { throw 'Missing welcome output' }
        $version = @(Invoke-Mnemoteca -Arguments @('version'))
        if ($version[0] -ne "mnemoteca $ExpectedVersion (windows/amd64)") { throw "Unexpected version: $version" }
        Invoke-Mnemoteca -Arguments @('--help') | Out-Null
        if (Test-Path -LiteralPath "$work\data") { throw 'Startup unexpectedly created database files' }
        Invoke-Mnemoteca -Arguments @('init', '--name', 'windows-smoke') | Out-Null
        $stats = (Invoke-Mnemoteca -Arguments @('stats', '--format', 'json')) | ConvertFrom-Json
        if ($stats.collection_count -ne 1 -or $stats.document_count -ne 0) { throw 'Unexpected database stats' }
        if ($stats.database_path -ne $env:MNEMOTECA_DB_PATH) { throw 'Database escaped isolated test directory' }
        if (Test-Path -LiteralPath "$env:LOCALAPPDATA\mnemoteca") { throw 'Basic commands unexpectedly installed runtime assets' }
    } finally {
        Pop-Location
    }
    Write-Output 'Windows startup and SQLite smoke test passed without compiler DLLs or models.'
} finally {
    foreach ($name in $names) { [Environment]::SetEnvironmentVariable($name, $saved[$name], 'Process') }
    if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force }
}
