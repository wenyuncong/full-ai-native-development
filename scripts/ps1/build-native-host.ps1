<#
.SYNOPSIS
Builds the C/C++ Native Host example with the installed Visual Studio Build Tools.

.DESCRIPTION
Finds MSVC and Visual Studio bundled CMake through vswhere, initializes the
x64 developer environment, and uses an ASCII build directory by default.
This avoids MSVC PDB path failures in workspaces whose source path contains
non-ASCII characters.
#>

[CmdletBinding()]
param(
    [string]$BuildDirectory = "F:\DevCache\kernel-native-host-build",
    [switch]$Run,
    [switch]$Check
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$repositoryRoot = [System.IO.Path]::GetFullPath(
    (Split-Path -Parent (Split-Path -Parent $PSScriptRoot))
)
$sourceDirectory = Join-Path $repositoryRoot "examples\native-host"
$vswhere = Join-Path ${env:ProgramFiles(x86)} "Microsoft Visual Studio\Installer\vswhere.exe"
if (-not (Test-Path -LiteralPath $vswhere -PathType Leaf)) {
    throw "Visual Studio Installer locator was not found: $vswhere"
}

$installationPath = (& $vswhere -latest -products * `
    -requires Microsoft.VisualStudio.Component.VC.Tools.x86.x64 `
    -property installationPath).Trim()
if ([string]::IsNullOrWhiteSpace($installationPath)) {
    throw "MSVC x64 tools are not installed. Add Microsoft.VisualStudio.Component.VC.Tools.x86.x64 to Visual Studio Build Tools."
}
$vcvars = Join-Path $installationPath "VC\Auxiliary\Build\vcvars64.bat"
$cmake = Join-Path $installationPath "Common7\IDE\CommonExtensions\Microsoft\CMake\CMake\bin\cmake.exe"
if (-not (Test-Path -LiteralPath $vcvars -PathType Leaf) -or -not (Test-Path -LiteralPath $cmake -PathType Leaf)) {
    throw "The selected Build Tools installation is missing vcvars64.bat or bundled CMake: $installationPath"
}

$resolvedBuild = [System.IO.Path]::GetFullPath($BuildDirectory)
if ($resolvedBuild -match '[^\u0000-\u007F]') {
    throw "BuildDirectory must use an ASCII-only path for MSVC PDB reliability: $resolvedBuild"
}

[pscustomobject]@{
    installationPath = $installationPath
    vcvars64 = $vcvars
    cmake = $cmake
    sourceDirectory = $sourceDirectory
    buildDirectory = $resolvedBuild
} | Format-List

if ($Check) {
    Write-Host "Native host build prerequisites passed." -ForegroundColor Green
    exit 0
}

New-Item -ItemType Directory -Force -Path $resolvedBuild | Out-Null
$command = 'call "{0}" >nul && "{1}" -S "{2}" -B "{3}" -G "NMake Makefiles" && "{1}" --build "{3}"' -f `
    $vcvars, $cmake, $sourceDirectory, $resolvedBuild
cmd /c $command
if ($LASTEXITCODE -ne 0) {
    throw "Native Host CMake build failed."
}

if ($Run) {
    $executable = Join-Path $resolvedBuild "native_host.exe"
    if (-not (Test-Path -LiteralPath $executable -PathType Leaf)) {
        throw "Native Host executable was not produced: $executable"
    }
    & $executable
    if ($LASTEXITCODE -ne 0) {
        throw "Native Host execution failed."
    }
}

Write-Host "Native Host build passed: $resolvedBuild" -ForegroundColor Green
