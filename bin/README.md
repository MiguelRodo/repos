# Windows binary

Follow the [standalone installer instructions](https://miguelrodo.github.io/repos/install.html#standalone-installation)
to install a verified `repos.exe` for amd64 or arm64. The installer writes
to `$HOME\.local\bin`. Add that directory to PATH for future PowerShell sessions.

```powershell
$env:Path = "$HOME\.local\bin;$env:Path"
Get-Command repos -All
repos --version
repos --help
```

Install Git for Windows for Git operations. For standalone releases with
self-update support, see [updates and rollback](https://miguelrodo.github.io/repos/install.html#updating).
Use `scoop update repos` for Scoop installations.
