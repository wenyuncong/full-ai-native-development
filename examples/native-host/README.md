# Native C/C++ Host Example

This CMake C++17 template supports desktop, edge, hardware, and local executor
projects. The sample transport is deterministic; replace it with the existing
HTTPS/TLS client of the adopting project.

```powershell
pwsh ..\..\scripts\ps1\build-native-host.ps1 -Run
```

Before production use, declare only verified commands in `kernel-host.json`.
Writes still use the same Kernel policy, confirmation, idempotency, audit, and
evidence path as every other language.

The build script finds the installed Visual Studio Build Tools through
`vswhere`, initializes MSVC x64, and defaults to an ASCII-only F: build path.
This repository source path contains non-ASCII characters; placing MSVC PDB
output directly beneath it can fail even when the toolchain is valid.
