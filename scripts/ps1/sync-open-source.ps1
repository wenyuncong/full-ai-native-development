<#
.SYNOPSIS
  Sync an Open-Core snapshot of ai-development-kernel into a destination
  directory, physically excluding proprietary paths listed in
  open-source-boundary.yaml. Runs a leak scan before reporting success.

.PARAMETER Source
  Worktree root containing the full (private) source. Defaults to the
  repository root resolved relative to this script.

.PARAMETER Destination
  Where the OSS snapshot is written. Defaults to E:\wt\kernel-oss.
  The destination is wiped first to guarantee no stale proprietary files
  survive.

.PARAMETER Boundary
  Path to open-source-boundary.yaml. Defaults to <Source>/open-source-boundary.yaml.

.EXAMPLE
  pwsh scripts/ps1/sync-open-source.ps1 -Destination E:\wt\kernel-oss
#>
[CmdletBinding()]
param(
  [string]$Source = "",
  [string]$Destination = "E:\wt\kernel-oss",
  [string]$Boundary = ""
)

$ErrorActionPreference = 'Stop'

# Resolve source root (parent of scripts/).
if (-not $Source) {
  $Source = (Resolve-Path (Join-Path $PSScriptRoot "..\..")).Path
}
if (-not $Boundary) {
  $Boundary = Join-Path $Source "open-source-boundary.yaml"
}

Write-Host "sync-open-source"
Write-Host "  source      = $Source"
Write-Host "  destination = $Destination"
Write-Host "  boundary    = $Boundary"

if (-not (Test-Path -LiteralPath $Boundary)) {
  throw "boundary yaml not found: $Boundary"
}

# ---- Minimal YAML reader (we only need scalar lists and simple mappings). ----
# The boundary file uses a fixed shape; we parse it line-by-line to avoid
# pulling in a YAML module dependency.
function Get-ProprietaryList([string]$path, [string]$subSection) {
  # subSection is "go" or "frontend" under "proprietary:".
  $lines = Get-Content -LiteralPath $path
  $inProprietary = $false
  $inSub = $false
  $list = @()
  foreach ($raw in $lines) {
    # Top-level key (no leading whitespace).
    if ($raw -match '^(\w[\w-]*):\s*$') {
      $key = $Matches[1]
      if ($inProprietary -and $inSub -and $key -ne $subSection) { break }
      if ($key -eq 'proprietary') { $inProprietary = $true; $inSub = $false; continue }
      if ($inProprietary -and $key -eq $subSection) { $inSub = $true; continue }
      if ($inProprietary -and $inSub) { break }
      continue
    }
    # Sub-section under proprietary: (2-space indent, colon).
    if ($inProprietary -and -not $inSub -and $raw -match '^\s{2}(\w[\w-]*):\s*$') {
      if ($Matches[1] -eq $subSection) { $inSub = $true }
      continue
    }
    if ($inSub -and $raw -match '^\s*-\s+path:\s*(.+?)\s*$') {
      $list += $Matches[1].Trim('"').Trim("'")
    }
  }
  return $list
}

# proprietary.go.path entries (we don't need kind/optional for the sync).
$proprietaryGo = Get-ProprietaryList $Boundary "go"
$proprietaryFe = Get-ProprietaryList $Boundary "frontend"

# Always-exclude entries are bare strings under the YAML key. Re-parse for
# the always_exclude section (its items are "- foo:" style with no 'path:').
$lines = Get-Content -LiteralPath $Boundary
$inAlways = $false
$always = @()
foreach ($raw in $lines) {
  $line = $raw.TrimEnd()
  if ($line -match '^(\w[\w-]*):\s*$') {
    if ($inAlways) { break }
    if ($Matches[1] -eq 'always_exclude') { $inAlways = $true }
    continue
  }
  if ($inAlways -and $line -match '^\s*-\s+"?([^"]+?)"?\s*$') {
    $always += $Matches[1]
  }
}

Write-Host ""
Write-Host "Boundary summary:"
Write-Host ("  proprietary (go): " + ($proprietaryGo -join ', '))
Write-Host ("  always_exclude  : " + ($always -join ', '))

# ---- Wipe destination. ----
if (Test-Path -LiteralPath $Destination) {
  Write-Host "Wiping existing destination..."
  Remove-Item -LiteralPath $Destination -Recurse -Force
}
New-Item -ItemType Directory -Path $Destination | Out-Null

# ---- Robocopy the whole tree, excluding proprietary + always-exclude. ----
$robocopyExcludes = @()
foreach ($p in ($proprietaryGo + $proprietaryFe)) {
  # Path may be a directory (saas/) or a file (auth/saas.go). Robocopy
  # handles both via /XD for dirs and /XF for files; we resolve below.
}

# Build exclude file list and directory list. Robocopy /XD and /XF accept
# BOTH absolute paths AND leaf directory/file names. We use absolute paths
# for specific proprietary paths (saas/, auth/saas.go, etc.) so we don't
# accidentally exclude a same-named open directory elsewhere; for the
# always_exclude set (dist/, node_modules/, .gocache/, ...) we use LEAF
# NAMES so they are stripped at ANY depth (e.g. console-spa/dist,
# console-spa/node_modules), not only at the repo root.
$excludeFiles = @()
$excludeDirsAbs  = @()  # proprietary absolute paths (exact match)
$excludeDirsLeaf = @()  # always-exclude leaf names (any depth)

foreach ($p in ($proprietaryGo + $proprietaryFe)) {
  if ($p -match '/$') {
    $dir = Join-Path $Source ($p.TrimEnd('/'))
    if (Test-Path -LiteralPath $dir) { $excludeDirsAbs += (Resolve-Path -LiteralPath $dir).Path }
  } else {
    $file = Join-Path $Source $p
    if (Test-Path -LiteralPath $file) { $excludeFiles += (Resolve-Path -LiteralPath $file).Path }
  }
}
foreach ($p in $always) {
  if ($p -match '/$') {
    # Directory entry like "dist/" -> strip trailing slash, use as leaf name
    # so it matches at any depth.
    $leaf = $p.TrimEnd('/')
    if ($leaf -notmatch '[\\/\*]') {
      $excludeDirsLeaf += $leaf
    } else {
      # Path with separators; resolve absolute if present at root.
      $dir = Join-Path $Source $leaf
      if (Test-Path -LiteralPath $dir) { $excludeDirsAbs += (Resolve-Path -LiteralPath $dir).Path }
    }
  } elseif ($p -match '\*' -or $p -notmatch '[\\/]') {
    # Glob (*.exe, *.db) or bare filename (bin, data without trailing slash):
    # treat as robocopy /XF wildcard or leaf dir name.
    if ($p -match '\*' -or $p -match '\.') {
      $excludeFiles += $p
    } else {
      # "bin" / "data" without trailing slash -> leaf dir name at any depth.
      $excludeDirsLeaf += $p
    }
  } else {
    # Path with separators (e.g. config/sources.local.json, evidence/federation/)
    # -> absolute path; route to /XD or /XF according to the real object type.
    $resolved = Join-Path $Source ($p.TrimEnd('/'))
    if (Test-Path -LiteralPath $resolved) {
      $full = (Resolve-Path -LiteralPath $resolved).Path
      if (Test-Path -LiteralPath $full -PathType Container) {
        $excludeDirsAbs += $full
      } else {
        $excludeFiles += $full
      }
    }
  }
}

# Deduplicate leaf names.
$excludeDirsLeaf = $excludeDirsLeaf | Select-Object -Unique

# VCS metadata must never be exported. A linked worktree exposes `.git` as a
# FILE (gitfile pointing at the private worktree path), while a normal checkout
# has a `.git` directory; exclude both forms so no internal pointer leaks.
$excludeDirsLeaf += '.git'
$excludeFiles += '.git'

Write-Host ""
Write-Host "Robocopy exclusions:"
Write-Host ("  /XD (absolute proprietary): " + ($excludeDirsAbs -join '; '))
Write-Host ("  /XD (leaf, any depth)     : " + ($excludeDirsLeaf -join '; '))
Write-Host ("  /XF                        : " + ($excludeFiles -join '; '))

# Robocopy flags: /E copy subdirs incl empty, /NFL/NDL minimal log, /NP no progress,
# /R:1 /W:1 short retry, /XJ skip junctions/reparse points, /XD dirs, /XF files.
$robocopyArgs = @($Source, $Destination, '/E', '/NFL', '/NDL', '/NP', '/R:1', '/W:1', '/XJ')
$allXd = @()
if ($excludeDirsAbs.Count -gt 0)  { $allXd += $excludeDirsAbs }
if ($excludeDirsLeaf.Count -gt 0) { $allXd += $excludeDirsLeaf }
if ($allXd.Count -gt 0)           { $robocopyArgs += @('/XD'); $robocopyArgs += $allXd }
if ($excludeFiles.Count -gt 0)    { $robocopyArgs += @('/XF'); $robocopyArgs += $excludeFiles }

& robocopy @robocopyArgs | Out-Null
$rc = $LASTEXITCODE
# Robocopy exit codes < 8 are success; >= 8 is failure.
if ($rc -ge 8) {
  throw "robocopy failed with exit code $rc"
}
Write-Host "robocopy OK (exit=$rc)"

# ---- Leak scan. ----
Write-Host ""
Write-Host "=== Leak scan ==="
$errors = @()

# 1) No proprietary file paths in destination.
foreach ($p in ($proprietaryGo + $proprietaryFe)) {
  $target = Join-Path $Destination $p.TrimEnd('/')
  if (Test-Path -LiteralPath $target) {
    $errors += "LEAK: proprietary path present in OSS snapshot: $p"
  }
}

# 2) No Go file imports commercial packages.
$commercialImports = @(
  'ai-development-kernel/saas',
  'ai-development-kernel/bridges/standalone-saas'
)
$goFiles = Get-ChildItem -LiteralPath $Destination -Recurse -Filter '*.go' -File
foreach ($f in $goFiles) {
  $content = [IO.File]::ReadAllText($f.FullName)
  foreach ($imp in $commercialImports) {
    if ($content -match [regex]::Escape($imp)) {
      $errors += "LEAK: $($f.FullName.Substring($Destination.Length+1)) imports $imp"
    }
  }
}

# 3) Build tag check: any file under saas/ must not exist (already covered by 1),
#    and no file in destination may carry `//go:build saas` as its only tag
#    (OSS snapshot should not compile commercial-only files).
foreach ($f in $goFiles) {
  $head = Get-Content -LiteralPath $f.FullName -TotalCount 3
  foreach ($line in $head) {
    if ($line -match '^//go:build\s+saas\s*$') {
      $errors += "LEAK: $($f.FullName.Substring($Destination.Length+1)) carries //go:build saas tag"
    }
  }
}

# 4) Build artifacts must not appear in OSS snapshot (robocopy leaf exclusion
#    can miss edge cases; fail-closed here).
foreach ($leaf in @('node_modules', 'dist', '.gocache', '.gopath')) {
  $hits = Get-ChildItem -LiteralPath $Destination -Recurse -Directory -Filter $leaf -ErrorAction SilentlyContinue
  foreach ($h in $hits) {
    $errors += "LEAK: build artifact directory present: $($h.FullName.Substring($Destination.Length+1))"
  }
}

# 5) Private frontend chunk names must not appear anywhere (they carry
#    proprietary platform/billing logic).
$privateChunkPatterns = @(
  'PlatformLayout-*.js', 'platform-*.js', 'platformClient-*.js', 'platformAuth-*.js',
  'BillingView-*.js', 'SubscriptionView-*.js', 'TenantsView-*.js',
  'UsersView-*.js', 'QuotaView-*.js'
)
# Note: routes.commercial.oss.js is the OSS trim table (open); only the
# proprietary routes.commercial.js (no suffix) is excluded. We check it
# explicitly below rather than via the wildcard list.
foreach ($pat in $privateChunkPatterns) {
  $hits = Get-ChildItem -LiteralPath $Destination -Recurse -File -Filter $pat -ErrorAction SilentlyContinue
  foreach ($h in $hits) {
    $errors += "LEAK: private frontend chunk present: $($h.FullName.Substring($Destination.Length+1))"
  }
}
# Exact-match the proprietary routes.commercial.js (must not appear in OSS).
$routesCommercial = Join-Path $Destination 'console-spa\src\router\routes.commercial.js'
if (Test-Path -LiteralPath $routesCommercial) {
  $errors += "LEAK: proprietary routes.commercial.js present in OSS snapshot"
}

# 6) No VCS metadata (worktree gitfile or nested .git directory) may survive.
$gitMeta = Join-Path $Destination '.git'
if (Test-Path -LiteralPath $gitMeta) {
  $errors += "LEAK: .git metadata present in OSS snapshot (worktree gitfile or nested repo)"
}
$nestedGit = Get-ChildItem -LiteralPath $Destination -Recurse -Force -ErrorAction SilentlyContinue |
  Where-Object { $_.Name -eq '.git' -and $_.FullName -ne $gitMeta }
foreach ($n in $nestedGit) {
  $errors += "LEAK: nested .git present: $($n.FullName.Substring($Destination.Length+1))"
}

if ($errors.Count -gt 0) {
  Write-Host "LEAK SCAN FAILED:"
  foreach ($e in $errors) { Write-Host "  - $e" }
  exit 1
}

Write-Host "Leak scan passed: 0 errors"
Write-Host ""
Write-Host "=== Sync complete ==="
Write-Host "OSS snapshot at: $Destination"
$fileCount = (Get-ChildItem -LiteralPath $Destination -Recurse -File).Count
Write-Host "Total files: $fileCount"
exit 0
