$ErrorActionPreference = "Stop"

$srcBin = Join-Path $PSScriptRoot "dirread.exe"
if (-not (Test-Path $srcBin)) {
    Write-Error "dirread.exe not found next to install.ps1."
    exit 1
}

$principal = [Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()
$isAdmin   = $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)

$programFiles = if ($env:ProgramW6432) { $env:ProgramW6432 } else { $env:ProgramFiles }

if ($isAdmin) {
    $scope      = "System"
    $installDir = Join-Path $programFiles "dirread"
    $regHive    = [Microsoft.Win32.Registry]::LocalMachine
    $regSubKey  = "SYSTEM\CurrentControlSet\Control\Session Manager\Environment"
} else {
    $scope      = "User"
    $installDir = Join-Path $env:LOCALAPPDATA "Programs\dirread"
    $regHive    = [Microsoft.Win32.Registry]::CurrentUser
    $regSubKey  = "Environment"
}

$destBin  = Join-Path $installDir "dirread.exe"
$aliasBin = Join-Path $installDir "dls.exe"

New-Item -ItemType Directory -Force -Path $installDir | Out-Null
Copy-Item -Path $srcBin -Destination $destBin -Force

if (Test-Path $aliasBin) { Remove-Item -Force $aliasBin }
try {
    New-Item -ItemType HardLink -Path $aliasBin -Value $destBin | Out-Null
} catch {
    # Fallback for non-NTFS drives
    Copy-Item -Path $destBin -Destination $aliasBin -Force
}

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

$regKey = $regHive.OpenSubKey($regSubKey, $true)
try {
    $rawPath = $regKey.GetValue("Path", "", [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
    $entries = @()
    if ($rawPath) {
        $entries = @($rawPath -split ';' | Where-Object { $_ -ne '' })
    }

    $normalizedTarget = $installDir.TrimEnd('\').ToLowerInvariant()
    $alreadyInPath = $entries | Where-Object { $_.TrimEnd('\').ToLowerInvariant() -eq $normalizedTarget }

    if (-not $alreadyInPath) {
        $newPath = ($entries + $installDir) -join ';'
        $regKey.SetValue("Path", $newPath, [Microsoft.Win32.RegistryValueKind]::ExpandString)
        Broadcast-EnvChange
        Write-Host "Added $installDir to $scope PATH."
    } else {
        Write-Host "$installDir is already in $scope PATH."
    }
} finally {
    $regKey.Close()
}

Write-Host "Installed dirread and dls ($scope) to $installDir"
if (-not $isAdmin) {
    Write-Host "Tip: Run from an Administrator terminal for a system-wide install."
}
Write-Host "Open a new terminal and run 'dirread' or 'dls' to verify."