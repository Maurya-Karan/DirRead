$ErrorActionPreference = "Stop"

$principal    = [Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()
$isAdmin      = $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
$programFiles = if ($env:ProgramW6432) { $env:ProgramW6432 } else { $env:ProgramFiles }

$systemDir = Join-Path $programFiles "dirread"
$userDir   = Join-Path $env:LOCALAPPDATA "Programs\dirread"

function Broadcast-EnvChange {
    if (-not ("Win32.NativeMethods" -as [type])) {
        Add-Type -Namespace Win32 -Name NativeMethods -MemberDefinition @'
        [DllImport("user32.dll", SetLastError = true, CharSet = CharSet.Auto)]
        public static extern IntPtr SendMessageTimeout(
            IntPtr hWnd, uint Msg, UIntPtr wParam, string lParam,
            uint fuFlags, uint uTimeout, out UIntPtr lpdwResult);
'@
    }
    $result = [UIntPtr]::Zero
    [Win32.NativeMethods]::SendMessageTimeout(
        [IntPtr]0xffff, 0x001A, [UIntPtr]::Zero, "Environment", 0x0002, 5000, [ref]$result
    ) | Out-Null
}

function Remove-FromPath {
    param(
        [Microsoft.Win32.RegistryKey]$Hive,
        [string]$SubKey,
        [string]$TargetDir,
        [string]$Scope
    )
    $regKey = $Hive.OpenSubKey($SubKey, $true)
    if (-not $regKey) { return }
    try {
        $rawPath = $regKey.GetValue("Path", "", [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
        if (-not $rawPath) { return }

        $normalizedTarget = $TargetDir.TrimEnd('\').ToLowerInvariant()
        $entries  = @($rawPath -split ';' | Where-Object { $_ -ne '' })
        $filtered = @($entries | Where-Object { $_.TrimEnd('\').ToLowerInvariant() -ne $normalizedTarget })

        if ($filtered.Count -ne $entries.Count) {
            $regKey.SetValue("Path", ($filtered -join ';'), [Microsoft.Win32.RegistryValueKind]::ExpandString)
            Broadcast-EnvChange
            Write-Host "Removed $TargetDir from $Scope PATH."
        }
    } finally {
        $regKey.Close()
    }
}

$removedAny = $false

# 1. System-wide installation
if (Test-Path $systemDir) {
    if ($isAdmin) {
        Remove-Item -Recurse -Force $systemDir
        Write-Host "Removed $systemDir"
        Remove-FromPath -Hive ([Microsoft.Win32.Registry]::LocalMachine) `
                        -SubKey "SYSTEM\CurrentControlSet\Control\Session Manager\Environment" `
                        -TargetDir $systemDir -Scope "System"
        $removedAny = $true
    } else {
        Write-Warning "System-wide installation found at $systemDir. Re-run uninstall.ps1 as Administrator to remove it."
    }
} elseif ($isAdmin) {
    Remove-FromPath -Hive ([Microsoft.Win32.Registry]::LocalMachine) `
                    -SubKey "SYSTEM\CurrentControlSet\Control\Session Manager\Environment" `
                    -TargetDir $systemDir -Scope "System"
}

# 2. Per-user installation
if (Test-Path $userDir) {
    Remove-Item -Recurse -Force $userDir
    Write-Host "Removed $userDir"
    $removedAny = $true
}
Remove-FromPath -Hive ([Microsoft.Win32.Registry]::CurrentUser) `
                -SubKey "Environment" `
                -TargetDir $userDir -Scope "User"

if ($removedAny) {
    Write-Host "Uninstalled dirread."
} else {
    Write-Host "No removable dirread installation found."
}