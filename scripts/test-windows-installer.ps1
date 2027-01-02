# Deliberately exercises the real user PATH, Start menu and uninstaller.
# Never run this test in a developer's profile or on a self-hosted runner.
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_ENVIRONMENT -ne 'github-hosted' -or
    $env:RUNNER_OS -ne 'Windows' -or $env:SJTU_MCP_HOME) {
    throw 'A clean, disposable GitHub-hosted Windows runner is required'
}

$version = $env:INSTALLER_VERSION
$setup = Join-Path $env:RUNNER_TEMP "setup-check\sjtu-mcp-setup-$version-amd64.exe"
$raw = Join-Path $env:RUNNER_TEMP 'setup-check\sjtu-mcp.exe'
$key = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\me.changyo.sjtumcp'
$default = Join-Path $env:LOCALAPPDATA 'Programs\SJTU-MCP'
$custom = Join-Path $env:RUNNER_TEMP 'SJTU MCP 测试'
$data = Join-Path $env:USERPROFILE '.sjtu-mcp'
$menu = Join-Path ([Environment]::GetFolderPath('Programs')) 'SJTU-MCP.lnk'
$desktop = Join-Path ([Environment]::GetFolderPath('DesktopDirectory')) 'SJTU-MCP.lnk'

$pe = [System.Reflection.PortableExecutable.PEReader]::new([IO.File]::OpenRead($raw))
try {
    if ($pe.PEHeaders.PEHeader.Subsystem -ne 'WindowsGui') { throw 'Desktop executable allocates a console' }
} finally {
    $pe.Dispose()
}

function Get-UserPath {
    return [string]([Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment').GetValue(
        'Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames))
}

function Invoke-Setup([string]$Folder, [int]$Expected = 0) {
    # NSIS requires /D=... last and unquoted, including when it contains spaces.
    $process = Start-Process -FilePath $setup -WindowStyle Hidden -Wait -PassThru -ArgumentList "/S /D=$Folder"
    if ($process.ExitCode -ne $Expected) { throw "Setup returned $($process.ExitCode), expected $Expected" }
}

function Assert-Installed([string]$Folder) {
    $entry = Get-ItemProperty -LiteralPath $key
    $exe = Join-Path $Folder 'sjtu-mcp.exe'
    if ($entry.InstallLocation -ne $Folder -or $entry.DisplayVersion -ne $version -or
        $entry.UninstallString -ne ('"' + $Folder + '\Uninstall.exe"')) { throw 'Incorrect Windows registration' }
    if (!(Test-Path -LiteralPath $menu)) { throw "Missing shortcut $menu" }
    # Read Unicode target paths through the Windows shell, including CJK.
    $programs = (New-Object -ComObject Shell.Application).Namespace((Split-Path $menu))
    $shortcut = $programs.ParseName((Split-Path $menu -Leaf)).GetLink
    if ($shortcut.Path -ne $exe) { throw "Shortcut opens '$($shortcut.Path)' instead of '$exe'" }
    if (Test-Path -LiteralPath $desktop) { throw "Silent installation unexpectedly created $desktop" }
    $hash = (Get-FileHash -LiteralPath $raw).Hash.ToLowerInvariant()
    if ((Get-FileHash -LiteralPath $exe).Hash -ne $hash -or
        (Get-Content -LiteralPath "$exe.version" -Raw) -cne "v$version $hash") { throw 'Mismatched update receipt' }
    $cli = Join-Path $Folder 'sjtu-mcp.com'
    if ((& $cli --version) -ne $version -or $LASTEXITCODE) { throw 'Installed CLI failed' }
    & $cli mcp --services invalid-service 2>$null
    if ($LASTEXITCODE -ne 1) { throw 'Lost CLI exit code' }
    foreach ($launcher in @($exe, $raw)) {
        $command = (& $launcher config --json | ConvertFrom-Json).mcpServers.sjtu.command
        if ($LASTEXITCODE -or $command -ne $exe) { throw "Agent uses $command instead of $exe" }
    }
    if ((Test-Path -LiteralPath "$data\bin\sjtu-mcp.exe") -or
        ($Folder -ne $default -and (Test-Path -LiteralPath "$default\sjtu-mcp.exe"))) {
        throw 'A second copy was installed'
    }
    if (@((Get-UserPath).Split(';') | Where-Object { $_ -eq $Folder }).Count -ne 1) { throw 'Wrong user PATH' }
}

function Test-Uninstall([string]$Folder) {
    $process = Start-Process -FilePath "$Folder\Uninstall.exe" -WindowStyle Hidden -ArgumentList '/S' -PassThru -Wait
    if ($process.ExitCode) { throw "Uninstaller returned $($process.ExitCode)" }
    foreach ($item in @($key, $menu, "$Folder\Uninstall.exe", "$Folder\sjtu-mcp.exe", "$Folder\sjtu-mcp.com", "$Folder\sjtu-mcp.exe.version", "$Folder\.sjtu-mcp-path")) {
        if (Test-Path -LiteralPath $item) { throw "Left behind $item" }
    }
    if ((Get-UserPath).TrimEnd(';') -cne $originalPath.TrimEnd(';')) { throw 'Uninstall changed unrelated PATH entries' }
    if ((Get-Content -LiteralPath "$data\keep.txt") -ne 'mine') { throw 'Uninstall touched user data' }
}

foreach ($item in @($key, $default, $custom, $data, $menu, $desktop)) {
    if (Test-Path -LiteralPath $item) { throw "Expected a clean machine, found $item" }
}
$originalPath = Get-UserPath
[void](New-Item -ItemType Directory -Path $data)
Set-Content -LiteralPath "$data\keep.txt" -Value 'mine'
Write-Host 'Reject a nonempty directory even in silent mode'
Invoke-Setup $data 3
if ((Test-Path -LiteralPath $key) -or (Test-Path -LiteralPath "$data\sjtu-mcp.exe")) { throw 'Unsafe destination accepted' }

Write-Host 'Custom directory, CLI and Agent routing, reinstall and uninstall'
Invoke-Setup $custom
Assert-Installed $custom
Set-Content -LiteralPath "$custom\keep.txt" -Value 'mine'
Invoke-Setup $default
Assert-Installed $custom
Test-Uninstall $custom
if ((Get-Content -LiteralPath "$custom\keep.txt") -ne 'mine') { throw 'Uninstall removed an unrelated file' }

Write-Host 'Single-file first, then Setup must adopt that exact copy'
if ((& $raw --version | Out-String).Trim() -ne $version -or $LASTEXITCODE -or !(Test-Path -LiteralPath "$default\sjtu-mcp.com")) {
    throw 'Single-file install failed'
}
Invoke-Setup $custom
Assert-Installed $default
Test-Uninstall $default
if (Test-Path -LiteralPath $default) { throw 'Empty installation directory was not removed' }
