<#
.SYNOPSIS
Checks the independent SDK source and available language toolchains.

.DESCRIPTION
The check is intentionally honest: an unavailable toolchain is reported as
blocked instead of being treated as a passed SDK implementation.
#>

[CmdletBinding()]
param(
  [switch]$RequireAll
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$repositoryRoot = [System.IO.Path]::GetFullPath(
  (Split-Path -Parent (Split-Path -Parent $PSScriptRoot))
)
$checks = [System.Collections.Generic.List[object]]::new()

function Add-Check {
  param(
    [string]$Id,
    [string]$Toolchain,
    [bool]$Available,
    [bool]$Passed,
    [string]$Summary
  )
  $checks.Add([pscustomobject]@{
    id = $Id
    toolchain = $Toolchain
    available = $Available
    passed = $Passed
    summary = $Summary
  })
}

function Find-CommandPath {
  param([string[]]$Names)
  foreach ($name in $Names) {
    $command = Get-Command $name -ErrorAction SilentlyContinue
    if ($command -and $command.Source) {
      return $command.Source
    }
  }
  if ($Names -contains "dotnet.exe" -or $Names -contains "dotnet") {
    $dotnetRoots = @(
      $env:DOTNET_ROOT,
      [Environment]::GetEnvironmentVariable("DOTNET_ROOT", "User"),
      [Environment]::GetEnvironmentVariable("DOTNET_ROOT", "Machine"),
      "G:\DevTools\dotnet8",
      "C:\Program Files\dotnet",
      "C:\Program Files (x86)\dotnet"
    ) | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
    foreach ($root in $dotnetRoots) {
      if (-not (Test-Path -LiteralPath $root -PathType Container)) {
        continue
      }
      $candidate = Join-Path $root "dotnet.exe"
      if (Test-Path -LiteralPath $candidate -PathType Leaf) {
        return $candidate
      }
    }
  }
  $pathValues = @(
    $env:PATH,
    [Environment]::GetEnvironmentVariable("PATH", "User"),
    [Environment]::GetEnvironmentVariable("PATH", "Machine")
  ) | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
  foreach ($pathValue in $pathValues) {
    foreach ($directory in ($pathValue -split ";")) {
      if ([string]::IsNullOrWhiteSpace($directory)) {
        continue
      }
      foreach ($name in $Names) {
        $candidate = Join-Path $directory $name
        if (Test-Path -LiteralPath $candidate -PathType Leaf) {
          return $candidate
        }
      }
    }
  }
  return ""
}

function Run-ToolCheck {
  param(
    [string]$Id,
    [string]$Toolchain,
    [string[]]$Names,
    [string[]]$Arguments,
    [scriptblock]$Action
  )
  $path = Find-CommandPath $Names
  if ([string]::IsNullOrWhiteSpace($path)) {
    Add-Check $Id $Toolchain $false $false "Toolchain is not installed."
    return
  }
  try {
    $outputText = (& $Action $path 2>&1 | Out-String).Trim()
    if ($LASTEXITCODE -ne 0) {
      throw "exit code $LASTEXITCODE"
    }
    $summary = if ([string]::IsNullOrWhiteSpace($outputText)) {
      "SDK source and example verification passed."
    } else {
      "SDK source and example verification passed."
    }
    Add-Check $Id $Toolchain $true $true $summary
  } catch {
    Add-Check $Id $Toolchain $true $false "Verification failed: $($_.Exception.Message)"
  }
}

function Run-StaticCheck {
  param(
    [string]$Id,
    [string]$Toolchain,
    [scriptblock]$Action
  )
  try {
    & $Action
    Add-Check $Id $Toolchain $true $true "SDK source and example static verification passed."
  } catch {
    Add-Check $Id $Toolchain $true $false "Static verification failed: $($_.Exception.Message)"
  }
}

Run-ToolCheck "sdk-node" "Node.js" @("node.exe", "node") @() {
  param($node)
  $package = Get-Content -LiteralPath (Join-Path $repositoryRoot "sdk\node\package.json") -Raw -Encoding UTF8 | ConvertFrom-Json
  if ($package.version -ne "0.3.0") { throw "Node SDK package version is not 0.3.0." }
  & $node --check (Join-Path $repositoryRoot "sdk\node\kernel-client.mjs")
  if ($LASTEXITCODE -ne 0) { throw "Node SDK syntax check failed." }
  & $node --check (Join-Path $repositoryRoot "examples\sdk-asset-sources\node.mjs")
  if ($LASTEXITCODE -ne 0) { throw "Node SDK example syntax check failed." }
}

Run-ToolCheck "sdk-python" "Python" @("python.exe", "python3.exe", "py.exe") @() {
  param($python)
  $project = Get-Content -LiteralPath (Join-Path $repositoryRoot "sdk\python\pyproject.toml") -Raw -Encoding UTF8
  if (-not $project.Contains('version = "0.3.0"')) { throw "Python SDK package version is not 0.3.0." }
  $files = @(
    (Join-Path $repositoryRoot "sdk\python\kernel_client.py"),
    (Join-Path $repositoryRoot "examples\sdk-asset-sources\python.py")
  )
  $script = @'
import ast
import pathlib
import sys

for filename in sys.argv[1:]:
    ast.parse(pathlib.Path(filename).read_text(encoding="utf-8"), filename=filename)
'@
  $scriptPath = Join-Path ([System.IO.Path]::GetTempPath()) ("kernel-sdk-python-" + [guid]::NewGuid().ToString("N") + ".py")
  if ([System.IO.Path]::GetFileName($python) -eq "py.exe") {
    try {
      [System.IO.File]::WriteAllText($scriptPath, $script, [System.Text.UTF8Encoding]::new($false))
      & $python -3 $scriptPath @files
    } finally {
      if (Test-Path -LiteralPath $scriptPath) {
        Remove-Item -LiteralPath $scriptPath -Force
      }
    }
  } else {
    try {
      [System.IO.File]::WriteAllText($scriptPath, $script, [System.Text.UTF8Encoding]::new($false))
      & $python $scriptPath @files
    } finally {
      if (Test-Path -LiteralPath $scriptPath) {
        Remove-Item -LiteralPath $scriptPath -Force
      }
    }
  }
  if ($LASTEXITCODE -ne 0) { throw "Python SDK syntax check failed." }
}

Run-ToolCheck "sdk-java" "Java" @("javac.exe", "javac") @() {
  param($javac)
  $pom = Get-Content -LiteralPath (Join-Path $repositoryRoot "sdk\java\pom.xml") -Raw -Encoding UTF8
  if (-not $pom.Contains("<version>0.3.0</version>")) { throw "Java SDK package version is not 0.3.0." }
  $output = Join-Path ([System.IO.Path]::GetTempPath()) ("kernel-sdk-java-" + [guid]::NewGuid().ToString("N"))
  try {
    New-Item -ItemType Directory -Path $output -Force | Out-Null
    & $javac -d $output `
      (Join-Path $repositoryRoot "sdk\java\KernelClient.java") `
      (Join-Path $repositoryRoot "examples\sdk-asset-sources\java\AssetSourcesExample.java")
    if ($LASTEXITCODE -ne 0) { throw "Java SDK compile failed." }
  } finally {
    if (Test-Path -LiteralPath $output) {
      Remove-Item -LiteralPath $output -Recurse -Force
    }
  }
}

Run-StaticCheck "sdk-dotnet-source" ".NET" {
  $projectPath = Join-Path $repositoryRoot "sdk\dotnet\AiDevelopmentKernel.Sdk.csproj"
  $clientPath = Join-Path $repositoryRoot "sdk\dotnet\KernelClient.cs"
  $exampleProjectPath = Join-Path $repositoryRoot "examples\sdk-asset-sources\dotnet\AssetSourcesExample.csproj"
  $examplePath = Join-Path $repositoryRoot "examples\sdk-asset-sources\dotnet\Program.cs"
  foreach ($path in @($projectPath, $clientPath, $exampleProjectPath, $examplePath)) {
    if (-not (Test-Path -LiteralPath $path -PathType Leaf)) {
      throw "Required .NET SDK file is missing: $path"
    }
  }
  $project = Get-Content -LiteralPath $projectPath -Raw -Encoding UTF8
  if (-not $project.Contains("<TargetFramework>net8.0</TargetFramework>")) { throw ".NET SDK target framework is not net8.0." }
  if (-not $project.Contains("<Version>0.3.0</Version>")) { throw ".NET SDK package version is not 0.3.0." }
  $exampleProject = Get-Content -LiteralPath $exampleProjectPath -Raw -Encoding UTF8
  if (-not $exampleProject.Contains("../../../sdk/dotnet/AiDevelopmentKernel.Sdk.csproj")) {
    throw ".NET SDK example does not reference the SDK project."
  }
  $client = Get-Content -LiteralPath $clientPath -Raw -Encoding UTF8
  foreach ($method in @(
    "HealthAsync",
    "HostsAsync",
    "AuditChainAsync",
    "AssetSourcesAsync",
    "TaskContextAsync",
    "ExecuteCommandAsync",
    "ExecuteWorkflowAsync"
  )) {
    if (-not $client.Contains($method)) {
      throw ".NET SDK client is missing $method."
    }
  }
  $example = Get-Content -LiteralPath $examplePath -Raw -Encoding UTF8
  if (-not $example.Contains("AssetSourcesAsync()") -or -not $example.Contains("TaskContextAsync")) {
    throw ".NET SDK example does not exercise asset sources and task context."
  }
}

Run-ToolCheck "sdk-dotnet-build" ".NET" @("dotnet.exe", "dotnet") @() {
  param($dotnet)
  $project = Get-Content -LiteralPath (Join-Path $repositoryRoot "sdk\dotnet\AiDevelopmentKernel.Sdk.csproj") -Raw -Encoding UTF8
  if (-not $project.Contains("<Version>0.3.0</Version>")) { throw ".NET SDK package version is not 0.3.0." }
  $output = Join-Path ([System.IO.Path]::GetTempPath()) ("kernel-sdk-dotnet-" + [guid]::NewGuid().ToString("N"))
  try {
    & $dotnet build `
      (Join-Path $repositoryRoot "examples\sdk-asset-sources\dotnet\AssetSourcesExample.csproj") `
      --nologo `
      --output $output `
      "-p:BaseIntermediateOutputPath=$output\obj\"
    if ($LASTEXITCODE -ne 0) { throw ".NET SDK compile failed." }
  } finally {
    if (Test-Path -LiteralPath $output) {
      Remove-Item -LiteralPath $output -Recurse -Force
    }
  }
}

$failed = @($checks | Where-Object { -not $_.passed })
$result = [pscustomobject]@{
  repository = $repositoryRoot
  checkedAt = [DateTime]::UtcNow.ToString("o")
  passed = ($failed.Count -eq 0)
  checks = @($checks)
}
$result | ConvertTo-Json -Depth 6

if ($RequireAll -and $failed.Count -gt 0) {
  throw "SDK compatibility verification has blocking checks: $($failed.id -join ', ')"
}
