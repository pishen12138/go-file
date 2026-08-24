[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [ValidateNotNullOrEmpty()]
    [string]$SecretsDirectory,

    [Parameter(Mandatory = $true)]
    [ValidateNotNullOrEmpty()]
    [string]$MySqlTlsDirectory,

    [ValidateRange(1, 4294967294)]
    [uint32]$AppUid = 65532,

    [ValidateRange(1, 4294967294)]
    [uint32]$MySqlUid = 999
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$runningOnWindows = $env:OS -eq 'Windows_NT'
$pathComparison = if ($runningOnWindows) { [StringComparison]::OrdinalIgnoreCase } else { [StringComparison]::Ordinal }
$worktree = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..\..'))
$secrets = [IO.Path]::GetFullPath($ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($SecretsDirectory))
$tls = [IO.Path]::GetFullPath($ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($MySqlTlsDirectory))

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

function New-RandomBase64Url([Security.Cryptography.RandomNumberGenerator]$Generator) {
    $bytes = New-Object byte[] 32
    try {
        $Generator.GetBytes($bytes)
        return [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    }
    finally {
        [Array]::Clear($bytes, 0, $bytes.Length)
    }
}

function Write-Secret([string]$Path, [string]$Value) {
    [IO.File]::WriteAllText($Path, $Value, (New-Object Text.UTF8Encoding($false)))
}

function Protect-WindowsPath([string]$Path, [bool]$Directory) {
    $operator = [Security.Principal.WindowsIdentity]::GetCurrent().User
    $system = New-Object Security.Principal.SecurityIdentifier 'S-1-5-18'
    if ($Directory) {
        $acl = New-Object Security.AccessControl.DirectorySecurity
        $inheritance = [Security.AccessControl.InheritanceFlags]'ContainerInherit, ObjectInherit'
    }
    else {
        $acl = New-Object Security.AccessControl.FileSecurity
        $inheritance = [Security.AccessControl.InheritanceFlags]::None
    }
    $acl.SetAccessRuleProtection($true, $false)
    foreach ($identity in @($operator, $system)) {
        $rule = New-Object Security.AccessControl.FileSystemAccessRule(
            $identity,
            [Security.AccessControl.FileSystemRights]::FullControl,
            $inheritance,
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
        throw "Linux operator root must be a root-owned mode 0700 directory: $Path"
    }
}

Assert-OutsideWorktree $secrets
Assert-OutsideWorktree $tls
Assert-NoLinkComponents $worktree
Assert-NoLinkComponents $secrets
Assert-NoLinkComponents $tls
if ($secrets.Equals($tls, $pathComparison)) {
    throw 'The secrets and MySQL TLS directories must be different.'
}
$operatorRoot = [IO.Path]::GetFullPath((Split-Path -Parent $secrets))
$tlsParent = [IO.Path]::GetFullPath((Split-Path -Parent $tls))
if (-not $operatorRoot.Equals($tlsParent, $pathComparison)) {
    throw 'The secrets and MySQL TLS directories must be siblings under one dedicated operator root.'
}
if (-not (Test-Path -LiteralPath $operatorRoot -PathType Container)) {
    throw "Create the dedicated operator root before provisioning: $operatorRoot"
}
$secretsPrefix = $secrets.TrimEnd([IO.Path]::DirectorySeparatorChar, [IO.Path]::AltDirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
$tlsPrefix = $tls.TrimEnd([IO.Path]::DirectorySeparatorChar, [IO.Path]::AltDirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
if ($secrets.StartsWith($tlsPrefix, $pathComparison) -or $tls.StartsWith($secretsPrefix, $pathComparison)) {
    throw 'The secrets and MySQL TLS directories must not contain one another.'
}
if ((Test-Path -LiteralPath $secrets) -or (Test-Path -LiteralPath $tls)) {
    throw 'Refusing to overwrite an existing secrets or MySQL TLS directory.'
}

$openssl = Get-NativeApplication 'openssl'
if (-not $runningOnWindows) {
    $currentUid = (& id -u).Trim()
    if ($LASTEXITCODE -ne 0 -or $currentUid -ne '0') {
        throw 'Run provisioning as root on Linux so ownership can be set exactly.'
    }
    Assert-LinuxPrivateDirectory $operatorRoot
}
else {
    Protect-WindowsPath $operatorRoot $true
}

[void](New-Item -ItemType Directory -Path $secrets)
[void](New-Item -ItemType Directory -Path $tls)
$privateTls = Join-Path $tls 'private'
[void](New-Item -ItemType Directory -Path $privateTls)
if ($runningOnWindows) {
    Protect-WindowsPath $secrets $true
    Protect-WindowsPath $tls $true
    Protect-WindowsPath $privateTls $true
}
else {
    Invoke-Native 'chmod' @('0700', $secrets)
    Invoke-Native 'chmod' @('0700', $tls)
    Invoke-Native 'chmod' @('0700', $privateTls)
}

$rng = [Security.Cryptography.RandomNumberGenerator]::Create()
try {
    $values = @{}
    $used = New-Object 'Collections.Generic.HashSet[string]'
    foreach ($name in @(
        'mysql_root_password',
        'mysql_app_password',
        'mysql_ca_key_password',
        'session_hmac_key',
        'token_hmac_key',
        'audit_hmac_key',
        'csrf_hmac_key',
        'share_hmac_key',
        'bootstrap_secret'
    )) {
        do {
            $value = New-RandomBase64Url $rng
        } while (-not $used.Add($value))
        $values[$name] = $value
        Write-Secret (Join-Path $secrets $name) $value
    }

    $dsn = 'gfp_app:{0}@tcp(mysql:3306)/gfp?tls=true' -f $values['mysql_app_password']
    Write-Secret (Join-Path $secrets 'mysql_dsn') $dsn
    $healthDefaults = "[client]`nuser=root`npassword=$($values['mysql_root_password'])`nprotocol=socket`nsocket=/var/run/mysqld/mysqld.sock`n"
    Write-Secret (Join-Path $secrets 'mysql_health.cnf') $healthDefaults

    $caPassword = Join-Path $secrets 'mysql_ca_key_password'
    $caKey = Join-Path $privateTls 'ca-key.pem'
    $caCertificate = Join-Path $tls 'ca.pem'
    $serverKey = Join-Path $tls 'server-key.pem'
    $serverRequest = Join-Path $privateTls 'server.csr'
    $serverCertificate = Join-Path $tls 'server-cert.pem'
    $extensions = Join-Path $privateTls 'server.ext'
    $serial = Join-Path $privateTls 'ca.srl'

    Invoke-Native $openssl @('genrsa', '-aes256', '-passout', "file:$caPassword", '-out', $caKey, '4096')
    Invoke-Native $openssl @(
        'req', '-new', '-x509', '-sha256', '-days', '3650', '-key', $caKey,
        '-passin', "file:$caPassword", '-out', $caCertificate,
        '-subj', '/CN=go-file MySQL private CA',
        '-addext', 'basicConstraints=critical,CA:TRUE,pathlen:0',
        '-addext', 'keyUsage=critical,keyCertSign,cRLSign',
        '-addext', 'subjectKeyIdentifier=hash'
    )
    Invoke-Native $openssl @('genpkey', '-algorithm', 'RSA', '-pkeyopt', 'rsa_keygen_bits:3072', '-out', $serverKey)
    Invoke-Native $openssl @('req', '-new', '-sha256', '-key', $serverKey, '-out', $serverRequest, '-subj', '/CN=mysql')
    $extensionText = @(
        'basicConstraints=critical,CA:FALSE',
        'keyUsage=critical,digitalSignature,keyEncipherment',
        'extendedKeyUsage=serverAuth',
        'subjectAltName=DNS:mysql,IP:172.30.20.3',
        'subjectKeyIdentifier=hash',
        'authorityKeyIdentifier=keyid,issuer'
    ) -join "`n"
    Write-Secret $extensions ($extensionText + "`n")
    Invoke-Native $openssl @(
        'x509', '-req', '-sha256', '-days', '397', '-in', $serverRequest,
        '-CA', $caCertificate, '-CAkey', $caKey, '-passin', "file:$caPassword",
        '-CAcreateserial', '-CAserial', $serial, '-extfile', $extensions, '-out', $serverCertificate
    )
    Invoke-Native $openssl @('verify', '-trusted', $caCertificate, '-no-CAfile', '-no-CApath', '-purpose', 'sslserver', '-verify_hostname', 'mysql', $serverCertificate)
    Invoke-Native $openssl @('verify', '-trusted', $caCertificate, '-no-CAfile', '-no-CApath', '-purpose', 'sslserver', '-verify_ip', '172.30.20.3', $serverCertificate)
    Invoke-Native $openssl @('x509', '-in', $serverCertificate, '-noout', '-checkend', '2592000')

    Remove-Item -LiteralPath $serverRequest, $extensions -Force

    if ($runningOnWindows) {
        Protect-WindowsPath $secrets $true
        Protect-WindowsPath $tls $true
        Protect-WindowsPath $privateTls $true
        foreach ($file in Get-ChildItem -LiteralPath $secrets -File) {
            Protect-WindowsPath $file.FullName $false
        }
        foreach ($file in Get-ChildItem -LiteralPath $tls -File -Recurse) {
            Protect-WindowsPath $file.FullName $false
        }
    }
    else {
        $appFiles = @('mysql_dsn', 'session_hmac_key', 'token_hmac_key', 'audit_hmac_key', 'csrf_hmac_key', 'share_hmac_key', 'bootstrap_secret')
        foreach ($name in $appFiles) {
            $path = Join-Path $secrets $name
            Invoke-Native 'chown' @("${AppUid}:${AppUid}", $path)
            Invoke-Native 'chmod' @('0400', $path)
        }
        foreach ($name in @('mysql_root_password', 'mysql_app_password', 'mysql_ca_key_password', 'mysql_health.cnf')) {
            $path = Join-Path $secrets $name
            Invoke-Native 'chown' @('0:0', $path)
            Invoke-Native 'chmod' @('0400', $path)
        }
        Invoke-Native 'chown' @('0:0', $caCertificate, $serverCertificate, $caKey, $serial)
        Invoke-Native 'chmod' @('0444', $caCertificate, $serverCertificate)
        Invoke-Native 'chmod' @('0400', $caKey)
        Invoke-Native 'chmod' @('0600', $serial)
        Invoke-Native 'chown' @("${MySqlUid}:${MySqlUid}", $serverKey)
        Invoke-Native 'chmod' @('0400', $serverKey)
    }

    Invoke-Native $openssl @('x509', '-in', $caCertificate, '-noout', '-fingerprint', '-sha256')
    Invoke-Native $openssl @('x509', '-in', $serverCertificate, '-noout', '-dates', '-fingerprint', '-sha256')
}
finally {
    if ($null -ne $rng) {
        $rng.Dispose()
    }
    if (Get-Variable -Name values -ErrorAction SilentlyContinue) {
        foreach ($name in @($values.Keys)) {
            $values[$name] = $null
        }
    }
    $dsn = $null
    $healthDefaults = $null
}

if ($runningOnWindows) {
    'Assets generated with inheritance-disabled Windows ACLs. Before Linux deployment, transfer them over an authenticated channel and apply the Linux ownership/modes in deploy/README.md.'
}
else {
    'Assets generated with production Linux ownership and modes.'
}
"Secrets directory: $secrets"
"MySQL TLS directory: $tls"
