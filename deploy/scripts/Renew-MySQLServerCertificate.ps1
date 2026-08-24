[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [ValidateNotNullOrEmpty()]
    [string]$SecretsDirectory,

    [Parameter(Mandatory = $true)]
    [ValidateNotNullOrEmpty()]
    [string]$MySqlTlsDirectory,

    [ValidateRange(1, 4294967294)]
    [uint32]$MySqlUid = 999
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$runningOnWindows = $env:OS -eq 'Windows_NT'
if (-not $runningOnWindows) {
    $env:LC_ALL = 'C'
}
$pathComparison = if ($runningOnWindows) { [StringComparison]::OrdinalIgnoreCase } else { [StringComparison]::Ordinal }
$worktree = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..\..'))
$secrets = [IO.Path]::GetFullPath($ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($SecretsDirectory))
$tls = [IO.Path]::GetFullPath($ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($MySqlTlsDirectory))
$privateTls = Join-Path $tls 'private'
$renewalLock = Join-Path $privateTls 'renewal.lock'

function Assert-OutsideWorktree([string]$Path) {
    $root = $worktree.TrimEnd([IO.Path]::DirectorySeparatorChar, [IO.Path]::AltDirectorySeparatorChar)
    $prefix = $root + [IO.Path]::DirectorySeparatorChar
    if ($Path.Equals($root, $pathComparison) -or $Path.StartsWith($prefix, $pathComparison)) {
        throw "Operator assets must be outside the source worktree: $Path"
    }
}

function Invoke-Native([string]$FilePath, [string[]]$Arguments) {
    & $FilePath @Arguments
    if ($LASTEXITCODE -ne 0) {
        throw "$FilePath failed with exit code $LASTEXITCODE"
    }
}

function Get-NativeApplication([string]$Name) {
    $commands = @(Get-Command $Name -CommandType Application -ErrorAction Stop)
    if ($commands.Count -lt 1 -or [string]::IsNullOrEmpty($commands[0].Source)) {
        throw "Native application is unavailable: $Name"
    }
    return [string]$commands[0].Source
}

function Sync-LinuxPath([string]$Path) {
    if (-not $runningOnWindows) {
        Invoke-Native 'sync' @($Path)
    }
}

function Assert-NoLinkComponents([string]$Path) {
    $current = [IO.Path]::GetFullPath($Path)
    while ($null -eq ($item = Get-Item -LiteralPath $current -Force -ErrorAction SilentlyContinue)) {
        $parent = [IO.Path]::GetDirectoryName($current)
        if ([string]::IsNullOrEmpty($parent) -or $parent -eq $current) {
            throw "Could not resolve a protected path ancestor: $Path"
        }
        $current = $parent
    }
    while ($true) {
        if (($item.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) {
            throw "Protected paths must not contain links or reparse points: $Path"
        }
        $parent = [IO.Path]::GetDirectoryName($current)
        if ([string]::IsNullOrEmpty($parent) -or $parent -eq $current) {
            break
        }
        $current = $parent
        $item = Get-Item -LiteralPath $current -Force
    }
}

function Test-KeyPair([string]$Key, [string]$Certificate) {
    if (-not (Test-Path -LiteralPath $Key -PathType Leaf) -or -not (Test-Path -LiteralPath $Certificate -PathType Leaf)) {
        return $false
    }
    $keyPublic = @(& $openssl 'pkey' '-in' $Key '-pubout' 2>$null)
    if ($LASTEXITCODE -ne 0) {
        return $false
    }
    $certificatePublic = @(& $openssl 'x509' '-in' $Certificate '-pubkey' '-noout' 2>$null)
    return $LASTEXITCODE -eq 0 -and (($keyPublic -join "`n") -ceq ($certificatePublic -join "`n"))
}

function Test-ServerCertificate([string]$Key, [string]$Certificate) {
    if (-not (Test-KeyPair $Key $Certificate)) {
        return $false
    }
    & $openssl 'verify' '-trusted' $caCertificate '-no-CAfile' '-no-CApath' '-purpose' 'sslserver' '-verify_hostname' 'mysql' $Certificate *> $null
    if ($LASTEXITCODE -ne 0) {
        return $false
    }
    & $openssl 'verify' '-trusted' $caCertificate '-no-CAfile' '-no-CApath' '-purpose' 'sslserver' '-verify_ip' '172.30.20.3' $Certificate *> $null
    return $LASTEXITCODE -eq 0
}

function Protect-WindowsFile([string]$Path) {
    $operator = [Security.Principal.WindowsIdentity]::GetCurrent().User
    $system = New-Object Security.Principal.SecurityIdentifier 'S-1-5-18'
    $acl = New-Object Security.AccessControl.FileSecurity
    $acl.SetAccessRuleProtection($true, $false)
    foreach ($identity in @($operator, $system)) {
        $rule = New-Object Security.AccessControl.FileSystemAccessRule(
            $identity,
            [Security.AccessControl.FileSystemRights]::FullControl,
            [Security.AccessControl.InheritanceFlags]::None,
            [Security.AccessControl.PropagationFlags]::None,
            [Security.AccessControl.AccessControlType]::Allow
        )
        [void]$acl.AddAccessRule($rule)
    }
    Set-Acl -LiteralPath $Path -AclObject $acl
}

function Assert-LinuxPrivateDirectory([string]$Path) {
    $state = (& stat '--format=%u:%a:%F' '--' $Path).Trim()
    if ($LASTEXITCODE -ne 0 -or $state -ne '0:700:directory') {
        throw "Linux PKI directory must be root-owned with mode 0700: $Path"
    }
}

function Assert-LinuxBackupLock {
    if ($env:GFP_BACKUP_LOCK_HELD -ne '1') {
        throw 'Run Linux renewal through Renew-MySQLTLS.sh.'
    }
    $backupLock = '/run/go-file-platform/backup.lock'
    $descriptor = "/proc/$PID/fd/9"
    $test = Get-NativeApplication 'test'
    $flock = Get-NativeApplication 'flock'
    $trueCommand = Get-NativeApplication 'true'
    & $test $backupLock '-ef' $descriptor
    if ($LASTEXITCODE -ne 0) {
        throw 'Inherited descriptor 9 does not identify the backup lock.'
    }
    & $flock '--nonblock' '--exclusive' '--conflict-exit-code' '75' '--' $backupLock $trueCommand
    if ($LASTEXITCODE -ne 75) {
        throw 'Could not prove that the backup lock is held.'
    }
}

Assert-OutsideWorktree $secrets
Assert-OutsideWorktree $tls
Assert-NoLinkComponents $worktree
Assert-NoLinkComponents $secrets
Assert-NoLinkComponents $tls
foreach ($path in @(
    $secrets,
    $tls,
    $privateTls,
    (Join-Path $secrets 'mysql_ca_key_password'),
    (Join-Path $privateTls 'ca-key.pem'),
    (Join-Path $privateTls 'ca.srl'),
    (Join-Path $tls 'ca.pem')
)) {
    if (-not (Test-Path -LiteralPath $path)) {
        throw "Required PKI asset is missing: $path"
    }
    Assert-NoLinkComponents $path
}

foreach ($path in @($renewalLock, (Join-Path $privateTls 'renewal.pending'), (Join-Path $tls 'server-key.pem'), (Join-Path $tls 'server-cert.pem'))) {
    Assert-NoLinkComponents $path
}

$openssl = Get-NativeApplication 'openssl'
$currentKey = Join-Path $tls 'server-key.pem'
$currentCertificate = Join-Path $tls 'server-cert.pem'
$transactionMarker = Join-Path $privateTls 'renewal.pending'
if (-not $runningOnWindows) {
    $currentUid = (& id -u).Trim()
    if ($LASTEXITCODE -ne 0 -or $currentUid -ne '0') {
        throw 'Run renewal as root on Linux so ownership can be set exactly.'
    }
    Assert-LinuxPrivateDirectory $secrets
    Assert-LinuxPrivateDirectory $tls
    Assert-LinuxPrivateDirectory $privateTls
    Assert-LinuxBackupLock
}

$caPassword = Join-Path $secrets 'mysql_ca_key_password'
$caKey = Join-Path $privateTls 'ca-key.pem'
$serial = Join-Path $privateTls 'ca.srl'
$caCertificate = Join-Path $tls 'ca.pem'
$token = [Guid]::NewGuid().ToString('N')
$nextKey = Join-Path $privateTls "server-key-$token.pem"
$nextRequest = Join-Path $privateTls "server-$token.csr"
$nextCertificate = Join-Path $privateTls "server-cert-$token.pem"
$extensions = Join-Path $privateTls "server-$token.ext"
$stamp = [DateTime]::UtcNow.ToString('yyyyMMddTHHmmssZ')
$previousKey = Join-Path $privateTls "server-key-$stamp-$token.pem"
$previousCertificate = Join-Path $privateTls "server-cert-$stamp-$token.pem"
$markerTemporary = Join-Path $privateTls "renewal-$token.pending"
$newKeyInstalled = $false
$newCertificateInstalled = $false
$rollbackRestored = $false
$lockStream = $null

try {
    try {
        $lockStream = [IO.File]::Open($renewalLock, [IO.FileMode]::OpenOrCreate, [IO.FileAccess]::ReadWrite, [IO.FileShare]::None)
    }
    catch {
        throw 'Another MySQL certificate renewal is already running.'
    }
    if (-not $runningOnWindows) {
        Invoke-Native 'chown' @('0:0', $renewalLock)
        Invoke-Native 'chmod' @('0600', $renewalLock)
        $lockState = (& stat '--format=%u:%a:%F' '--' $renewalLock).Trim()
        if ($LASTEXITCODE -ne 0 -or $lockState -notin @('0:600:regular file', '0:600:regular empty file')) {
            throw "The renewal lock must be a root-owned mode 0600 regular file: $renewalLock"
        }
        $flock = Get-NativeApplication 'flock'
        $flockVersion = (@(& $flock '--version') -join "`n").Trim()
        if ($LASTEXITCODE -ne 0 -or $flockVersion -notmatch '^flock from util-linux ') {
            throw 'util-linux flock is required to coordinate renewal with Backup.sh.'
        }
        $trueCommand = Get-NativeApplication 'true'
        $flockProbe = New-Object Diagnostics.Process
        try {
            $flockProbe.StartInfo.FileName = $flock
            $flockProbe.StartInfo.UseShellExecute = $false
            foreach ($argument in @('--nonblock', '--exclusive', '--conflict-exit-code', '75', '--', $renewalLock, $trueCommand)) {
                [void]$flockProbe.StartInfo.ArgumentList.Add($argument)
            }
            [void]$flockProbe.Start()
            $flockProbe.WaitForExit()
            $flockProbeResult = $flockProbe.ExitCode
        }
        finally {
            $flockProbe.Dispose()
        }
        if ($flockProbeResult -eq 0) {
            throw 'PowerShell did not establish a whole-file flock compatible with Backup.sh.'
        }
        if ($flockProbeResult -ne 75) {
            throw "Could not verify the renewal lock with util-linux flock (exit $flockProbeResult)."
        }
        $syncVersion = (@(& sync '--version') -join "`n").Trim()
        if ($LASTEXITCODE -ne 0 -or $syncVersion -notmatch '^sync \(GNU coreutils\) ') {
            throw 'GNU coreutils sync with file-argument fsync semantics is required on Linux.'
        }
    }
    foreach ($path in @($renewalLock, $transactionMarker, $currentKey, $currentCertificate)) {
        Assert-NoLinkComponents $path
    }
    if (Test-ServerCertificate $currentKey $currentCertificate) {
        if (Test-Path -LiteralPath $transactionMarker) {
            Sync-LinuxPath $currentKey
            Sync-LinuxPath $currentCertificate
            Sync-LinuxPath $tls
            Remove-Item -LiteralPath $transactionMarker -Force
            Sync-LinuxPath $privateTls
        }
    }
    elseif (Test-Path -LiteralPath $transactionMarker -PathType Leaf) {
        $marker = [IO.File]::ReadAllLines($transactionMarker)
        if ($marker.Count -ne 2 -or $marker[0] -notmatch '^server-key-[0-9]{8}T[0-9]{6}Z-[0-9a-f]{32}\.pem$' -or
            $marker[1] -notmatch '^server-cert-[0-9]{8}T[0-9]{6}Z-[0-9a-f]{32}\.pem$') {
            throw 'The interrupted renewal marker is invalid; recover the PKI manually.'
        }
        $recoveryKey = Join-Path $privateTls $marker[0]
        $recoveryCertificate = Join-Path $privateTls $marker[1]
        Assert-NoLinkComponents $recoveryKey
        Assert-NoLinkComponents $recoveryCertificate
        if (-not (Test-ServerCertificate $recoveryKey $recoveryCertificate)) {
            throw 'An interrupted renewal left no verified keypair; recover the PKI manually.'
        }
        Copy-Item -LiteralPath $recoveryKey -Destination $currentKey -Force
        Copy-Item -LiteralPath $recoveryCertificate -Destination $currentCertificate -Force
        if ($runningOnWindows) {
            Protect-WindowsFile $currentKey
            Protect-WindowsFile $currentCertificate
        }
        else {
            Invoke-Native 'chown' @("${MySqlUid}:${MySqlUid}", $currentKey)
            Invoke-Native 'chmod' @('0400', $currentKey)
            Invoke-Native 'chown' @('0:0', $currentCertificate)
            Invoke-Native 'chmod' @('0444', $currentCertificate)
            Sync-LinuxPath $currentKey
            Sync-LinuxPath $currentCertificate
            Sync-LinuxPath $tls
        }
        Remove-Item -LiteralPath $transactionMarker -Force
        Sync-LinuxPath $privateTls
    }
    else {
        throw 'The installed MySQL server key and certificate do not match.'
    }
    # Refuse to issue a nominal 397-day leaf that the CA cannot outlive.
    Invoke-Native $openssl @('x509', '-in', $caCertificate, '-noout', '-checkend', '34300800')
    Invoke-Native $openssl @('genpkey', '-algorithm', 'RSA', '-pkeyopt', 'rsa_keygen_bits:3072', '-out', $nextKey)
    Invoke-Native $openssl @('req', '-new', '-sha256', '-key', $nextKey, '-out', $nextRequest, '-subj', '/CN=mysql')
    $extensionText = @(
        'basicConstraints=critical,CA:FALSE',
        'keyUsage=critical,digitalSignature,keyEncipherment',
        'extendedKeyUsage=serverAuth',
        'subjectAltName=DNS:mysql,IP:172.30.20.3',
        'subjectKeyIdentifier=hash',
        'authorityKeyIdentifier=keyid,issuer'
    ) -join "`n"
    [IO.File]::WriteAllText($extensions, $extensionText + "`n", (New-Object Text.UTF8Encoding($false)))
    Invoke-Native $openssl @(
        'x509', '-req', '-sha256', '-days', '397', '-in', $nextRequest,
        '-CA', $caCertificate, '-CAkey', $caKey, '-passin', "file:$caPassword",
        '-CAserial', $serial, '-extfile', $extensions, '-out', $nextCertificate
    )
    Sync-LinuxPath $serial
    Sync-LinuxPath $privateTls
    Invoke-Native $openssl @('verify', '-trusted', $caCertificate, '-no-CAfile', '-no-CApath', '-purpose', 'sslserver', '-verify_hostname', 'mysql', $nextCertificate)
    Invoke-Native $openssl @('verify', '-trusted', $caCertificate, '-no-CAfile', '-no-CApath', '-purpose', 'sslserver', '-verify_ip', '172.30.20.3', $nextCertificate)
    Invoke-Native $openssl @('x509', '-in', $nextCertificate, '-noout', '-checkend', '2592000')

    if ($runningOnWindows) {
        Protect-WindowsFile $nextKey
        Protect-WindowsFile $nextCertificate
    }
    else {
        Invoke-Native 'chown' @("${MySqlUid}:${MySqlUid}", $nextKey)
        Invoke-Native 'chmod' @('0400', $nextKey)
        Invoke-Native 'chown' @('0:0', $nextCertificate)
        Invoke-Native 'chmod' @('0444', $nextCertificate)
        Sync-LinuxPath $nextKey
        Sync-LinuxPath $nextCertificate
        Sync-LinuxPath $privateTls
    }

    Copy-Item -LiteralPath $currentKey -Destination $previousKey
    Copy-Item -LiteralPath $currentCertificate -Destination $previousCertificate
    if (-not (Test-ServerCertificate $previousKey $previousCertificate)) {
        throw 'Could not preserve a verified copy of the current keypair.'
    }
    if (-not $runningOnWindows) {
        Invoke-Native 'chown' @('0:0', $previousKey, $previousCertificate)
        Invoke-Native 'chmod' @('0400', $previousKey, $previousCertificate)
        Sync-LinuxPath $previousKey
        Sync-LinuxPath $previousCertificate
        Sync-LinuxPath $privateTls
    }
    $markerText = [IO.Path]::GetFileName($previousKey) + "`n" + [IO.Path]::GetFileName($previousCertificate) + "`n"
    [IO.File]::WriteAllText($markerTemporary, $markerText, (New-Object Text.UTF8Encoding($false)))
    if (-not $runningOnWindows) {
        Invoke-Native 'chown' @('0:0', $markerTemporary)
        Invoke-Native 'chmod' @('0400', $markerTemporary)
        Sync-LinuxPath $markerTemporary
    }
    Move-Item -LiteralPath $markerTemporary -Destination $transactionMarker
    if (-not $runningOnWindows) {
        Sync-LinuxPath $privateTls
    }
    Move-Item -LiteralPath $nextKey -Destination $currentKey -Force
    $newKeyInstalled = $true
    Sync-LinuxPath $currentKey
    Sync-LinuxPath $tls
    Sync-LinuxPath $privateTls
    Move-Item -LiteralPath $nextCertificate -Destination $currentCertificate -Force
    $newCertificateInstalled = $true
    Sync-LinuxPath $currentCertificate
    Sync-LinuxPath $tls
    Sync-LinuxPath $privateTls

    if (-not (Test-ServerCertificate $currentKey $currentCertificate)) {
        throw 'The installed renewed MySQL keypair does not match.'
    }
    Remove-Item -LiteralPath $transactionMarker -Force
    Sync-LinuxPath $privateTls
    Invoke-Native $openssl @('x509', '-in', $currentCertificate, '-noout', '-dates', '-fingerprint', '-sha256')
}
catch {
    if ($newKeyInstalled -and (Test-Path -LiteralPath $currentKey)) {
        Remove-Item -LiteralPath $currentKey -Force
    }
    if ($newCertificateInstalled -and (Test-Path -LiteralPath $currentCertificate)) {
        Remove-Item -LiteralPath $currentCertificate -Force
    }
    if ((Test-ServerCertificate $previousKey $previousCertificate)) {
        Copy-Item -LiteralPath $previousKey -Destination $currentKey -Force
        Copy-Item -LiteralPath $previousCertificate -Destination $currentCertificate -Force
        $rollbackRestored = $true
        if ($runningOnWindows -and (Test-Path -LiteralPath $transactionMarker)) {
            Remove-Item -LiteralPath $transactionMarker -Force
        }
    }
    if (-not $runningOnWindows) {
        if (Test-Path -LiteralPath $currentKey) {
            Invoke-Native 'chown' @("${MySqlUid}:${MySqlUid}", $currentKey)
            Invoke-Native 'chmod' @('0400', $currentKey)
        }
        if (Test-Path -LiteralPath $currentCertificate) {
            Invoke-Native 'chown' @('0:0', $currentCertificate)
            Invoke-Native 'chmod' @('0444', $currentCertificate)
        }
        if (Test-Path -LiteralPath $currentKey) {
            Sync-LinuxPath $currentKey
        }
        if (Test-Path -LiteralPath $currentCertificate) {
            Sync-LinuxPath $currentCertificate
        }
        Sync-LinuxPath $tls
        Sync-LinuxPath $privateTls
        if ($rollbackRestored -and (Test-Path -LiteralPath $transactionMarker)) {
            Remove-Item -LiteralPath $transactionMarker -Force
            Sync-LinuxPath $privateTls
        }
    }
    throw
}
finally {
    $removedTemporary = $false
    foreach ($path in @($nextRequest, $extensions, $nextKey, $nextCertificate, $markerTemporary)) {
        if (Test-Path -LiteralPath $path) {
            Remove-Item -LiteralPath $path -Force
            $removedTemporary = $true
        }
    }
    if ($removedTemporary) {
        Sync-LinuxPath $privateTls
    }
    if ($null -ne $lockStream) {
        $lockStream.Dispose()
    }
}

'The renewed files are installed. Recreate MySQL and then the app as documented; a container restart alone does not remount replaced bind files.'
"Previous certificate and key retained in: $privateTls"
