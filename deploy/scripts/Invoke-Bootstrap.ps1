[CmdletBinding()]
param(
    [string]$EnvironmentFile = (Join-Path $PSScriptRoot '..\.env'),

    [switch]$RecoverCompletedBootstrap
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$deployDirectory = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
$environmentPath = [IO.Path]::GetFullPath($ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($EnvironmentFile))
$compose = Join-Path $deployDirectory 'compose.yml'
$bootstrapCompose = Join-Path $deployDirectory 'compose.bootstrap.yml'
$docker = (Get-Command 'docker' -ErrorAction Stop).Source
$runningOnWindows = $env:OS -eq 'Windows_NT'
$dockerPrefix = if ($runningOnWindows) { @('--host', 'npipe:////./pipe/docker_engine') } else { @('--host', 'unix:///var/run/docker.sock') }
$environmentValues = @{}

function Import-EnvironmentFile {
    foreach ($line in [IO.File]::ReadAllLines($environmentPath)) {
        if ($line -match '^\s*#' -or $line -match '^\s*$') {
            continue
        }
        $separator = $line.IndexOf('=')
        if ($separator -le 0) {
            throw "Invalid environment entry in $environmentPath"
        }
        $name = $line.Substring(0, $separator).Trim()
        $value = $line.Substring($separator + 1).Trim()
        if ($name -notmatch '^[A-Z][A-Z0-9_]*$' -or $value -eq '') {
            throw "Invalid environment entry in $environmentPath"
        }
        if ($environmentValues.ContainsKey($name)) {
            throw "Duplicate $name entry in $environmentPath"
        }
        $environmentValues[$name] = $value
    }
}

function Get-EnvironmentValue([string]$Name) {
    if ($environmentValues.ContainsKey($Name)) {
        return [string]$environmentValues[$Name]
    }
    throw "$Name is missing from $environmentPath"
}

function Invoke-Docker([string[]]$Arguments) {
    & $docker @($dockerPrefix + $Arguments)
    if ($LASTEXITCODE -ne 0) {
        throw "docker failed with exit code $LASTEXITCODE"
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

function Assert-ImmutableImage([string]$Name, [string]$Value) {
    if ($Value -notmatch '^[^\s]+@sha256:[0-9a-f]{64}$') {
        throw "$Name must be an immutable image reference ending in @sha256:<64 lowercase hex digits>."
    }
}

function Assert-ComposeVersion {
    $output = (& $docker @($dockerPrefix + @('compose', 'version', '--short'))).Trim()
    if ($LASTEXITCODE -ne 0 -or $output -notmatch '^v?(\d+)\.(\d+)\.(\d+)(?:[-+].*)?$') {
        throw 'Could not determine the Docker Compose version.'
    }
    $version = New-Object Version ([int]$Matches[1], [int]$Matches[2], [int]$Matches[3])
    if ($version -lt (New-Object Version 5, 0, 0)) {
        throw "Docker Compose 5.0.0 or newer is required; found $output."
    }
}

function Assert-LinuxDeploymentLocks {
    if ($env:GFP_DEPLOYMENT_LOCKS_HELD -ne '1') {
        throw 'Run Linux bootstrap through With-Deployment-Locks.sh.'
    }
    $mysqlTls = [string]$environmentValues['MYSQL_TLS_DIR']
    $backupLock = '/run/go-file-platform/backup.lock'
    $renewalLock = Join-Path $mysqlTls 'private/renewal.lock'
    $test = (Get-Command 'test' -CommandType Application -ErrorAction Stop).Source
    $flock = (Get-Command 'flock' -CommandType Application -ErrorAction Stop).Source
    $trueCommand = (Get-Command 'true' -CommandType Application -ErrorAction Stop).Source
    foreach ($spec in @(
        [PSCustomObject]@{ Path = $backupLock; Descriptor = 9 },
        [PSCustomObject]@{ Path = $renewalLock; Descriptor = 8 }
    )) {
        $descriptor = "/proc/$PID/fd/$($spec.Descriptor)"
        & $test $spec.Path '-ef' $descriptor
        if ($LASTEXITCODE -ne 0) {
            throw "Inherited deployment lock descriptor $($spec.Descriptor) does not identify $($spec.Path)."
        }
        & $flock '--nonblock' '--exclusive' '--conflict-exit-code' '75' '--' $spec.Path $trueCommand
        if ($LASTEXITCODE -ne 75) {
            throw "Could not prove that the deployment lock is held: $($spec.Path)."
        }
    }
}

function Wait-PublicReady([string]$Origin) {
    $deadline = [DateTime]::UtcNow.AddMinutes(5)
    do {
        try {
            $response = Invoke-WebRequest -UseBasicParsing -Uri ($Origin + '/readyz') -Method Get -MaximumRedirection 0 -TimeoutSec 10
            if ($response.StatusCode -eq 204) {
                return
            }
        }
        catch {
            # Caddy may still be obtaining its first public certificate.
        }
        Start-Sleep -Seconds 3
    } while ([DateTime]::UtcNow -lt $deadline)
    throw 'The public HTTPS readiness endpoint did not become ready within five minutes.'
}

function Complete-NormalBootstrapTransition {
    Invoke-Docker ($baseArguments + @('up', '-d', '--no-deps', '--force-recreate', 'app'))
    Invoke-Docker ($baseArguments + @('up', '-d', '--wait', '--wait-timeout', '300'))

    $containerId = (& $docker @($dockerPrefix + $baseArguments + @('ps', '-q', 'app'))).Trim()
    if ($LASTEXITCODE -ne 0 -or $containerId -notmatch '^[0-9a-f]{64}$') {
        throw 'Could not identify the exact normal app container; the bootstrap secret was not removed.'
    }
    $mountDestinations = & $docker @($dockerPrefix + @('inspect', '--format', '{{range .Mounts}}{{println .Destination}}{{end}}', $containerId))
    if ($LASTEXITCODE -ne 0 -or $mountDestinations -contains '/run/secrets/gfp/bootstrap_secret') {
        throw 'The app still has the bootstrap mount; the bootstrap secret was not removed.'
    }
    $containerEnvironment = & $docker @($dockerPrefix + @('inspect', '--format', '{{range .Config.Env}}{{println .}}{{end}}', $containerId))
    if ($LASTEXITCODE -ne 0 -or $containerEnvironment -match '^GFP_BOOTSTRAP_SECRET_FILE=') {
        throw 'The app still has the bootstrap environment setting; the bootstrap secret was not removed.'
    }

    Assert-NoLinkComponents $bootstrapSecretPath
    $bootstrapSecretItem = Get-Item -LiteralPath $bootstrapSecretPath -Force
    if ($bootstrapSecretItem.PSIsContainer -or ($bootstrapSecretItem.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) {
        throw 'Bootstrap secret changed before removal.'
    }
    if (-not $runningOnWindows) {
        $bootstrapType = (& stat '--format=%F' '--' $bootstrapSecretPath).Trim()
        if ($LASTEXITCODE -ne 0 -or $bootstrapType -ne 'regular file') {
            throw 'Bootstrap secret changed before removal.'
        }
    }
    Remove-Item -LiteralPath $bootstrapSecretPath -Force
}

if (-not (Test-Path -LiteralPath $environmentPath -PathType Leaf)) {
    throw "Environment file not found: $environmentPath"
}
Import-EnvironmentFile
if ((Test-Path Env:DOCKER_HOST) -or (Test-Path Env:DOCKER_CONTEXT)) {
    throw 'DOCKER_HOST and DOCKER_CONTEXT must be unset; bootstrap pins the local Docker endpoint.'
}
Remove-Item Env:DOCKER_HOST, Env:DOCKER_CONTEXT, Env:DOCKER_TLS_VERIFY, Env:DOCKER_CERT_PATH -ErrorAction SilentlyContinue
if (-not $runningOnWindows) {
    $currentUid = (& id -u).Trim()
    if ($LASTEXITCODE -ne 0 -or $currentUid -ne '0') {
        throw 'Run bootstrap as root on Linux so the UID 65532 one-time secret remains private.'
    }
    Assert-NoLinkComponents '/var/run/docker.sock'
    $socketState = (& stat '--format=%u:%F' '--' '/var/run/docker.sock').Trim()
    if ($LASTEXITCODE -ne 0 -or $socketState -ne '0:socket') {
        throw '/var/run/docker.sock must be a root-owned Unix socket, not a link.'
    }
}
Invoke-Docker @('info', '--format', '{{.OSType}}') | ForEach-Object {
    if ($_.Trim() -ne 'linux') { throw 'The pinned local Docker daemon must run Linux containers.' }
}
$origin = Get-EnvironmentValue 'GFP_ORIGIN'
$appImage = Get-EnvironmentValue 'APP_IMAGE'
$caddyImage = Get-EnvironmentValue 'CADDY_IMAGE'
$secretsDirectory = Get-EnvironmentValue 'SECRETS_DIR'
$mysqlTlsDirectory = Get-EnvironmentValue 'MYSQL_TLS_DIR'
if (-not [IO.Path]::IsPathRooted($secretsDirectory) -or -not [IO.Path]::IsPathRooted($mysqlTlsDirectory)) {
    throw 'SECRETS_DIR and MYSQL_TLS_DIR must be absolute paths.'
}
$secretsDirectory = [IO.Path]::GetFullPath($ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($secretsDirectory))
$mysqlTlsDirectory = [IO.Path]::GetFullPath($ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($mysqlTlsDirectory))
$environmentValues['SECRETS_DIR'] = $secretsDirectory
$environmentValues['MYSQL_TLS_DIR'] = $mysqlTlsDirectory
if (-not $runningOnWindows) {
    Assert-LinuxDeploymentLocks
}
$bootstrapSecretPath = Join-Path $secretsDirectory 'bootstrap_secret'
if (-not (Test-Path -LiteralPath $bootstrapSecretPath -PathType Leaf)) {
    throw "Bootstrap secret not found: $bootstrapSecretPath"
}
Assert-NoLinkComponents $environmentPath
Assert-NoLinkComponents $secretsDirectory
Assert-NoLinkComponents $mysqlTlsDirectory
Assert-NoLinkComponents $bootstrapSecretPath
$bootstrapSecretItem = Get-Item -LiteralPath $bootstrapSecretPath -Force
if ($bootstrapSecretItem.PSIsContainer -or ($bootstrapSecretItem.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) {
    throw 'Bootstrap secret must be a regular non-link file.'
}
if (-not $runningOnWindows) {
    $bootstrapType = (& stat '--format=%F' '--' $bootstrapSecretPath).Trim()
    if ($LASTEXITCODE -ne 0 -or $bootstrapType -ne 'regular file') {
        throw 'Bootstrap secret must be a regular non-link file.'
    }
}
$originUri = $null
if (-not [Uri]::TryCreate($origin, [UriKind]::Absolute, [ref]$originUri)) {
    throw 'GFP_ORIGIN is not an absolute URI.'
}
$originHost = $originUri.IdnHost.ToLowerInvariant()
if ($originUri.HostNameType -eq [UriHostNameType]::IPv6) {
    $originHost = "[$originHost]"
}
$canonicalOrigin = 'https://' + $originHost
if ($originUri.Scheme -ne 'https' -or $originUri.Port -ne 443 -or $originUri.UserInfo -ne '' -or
    $originUri.AbsolutePath -ne '/' -or $originUri.Query -ne '' -or $originUri.Fragment -ne '' -or
    $origin -cne $canonicalOrigin) {
    throw 'GFP_ORIGIN must be an exact canonical HTTPS origin on port 443 without a trailing slash, path, query, or fragment.'
}
Assert-ImmutableImage 'APP_IMAGE' $appImage
Assert-ImmutableImage 'CADDY_IMAGE' $caddyImage
Assert-ComposeVersion

# Compose gives the caller's environment precedence over --env-file. Pin every
# interpolated deployment value to the copy that was validated above.
foreach ($name in @('APP_IMAGE', 'CADDY_IMAGE', 'GFP_ORIGIN', 'SECRETS_DIR', 'MYSQL_TLS_DIR')) {
    [Environment]::SetEnvironmentVariable($name, [string]$environmentValues[$name], 'Process')
}

$baseArguments = @('compose', '--project-name', 'go-file-platform', '--env-file', $environmentPath, '-f', $compose)
Invoke-Docker ($baseArguments + @('config', '--quiet'))
if ($RecoverCompletedBootstrap) {
    Complete-NormalBootstrapTransition
    'Bootstrap recovery completed. The normal app is healthy without the bootstrap mount and the one-time secret file was removed.'
    return
}
Invoke-Docker ($baseArguments + @('-f', $bootstrapCompose, 'up', '-d', '--wait', '--wait-timeout', '300'))
Wait-PublicReady $origin

$username = Read-Host 'Initial administrator username'
$securePassword = Read-Host 'Initial administrator password' -AsSecureString
$passwordPointer = [IntPtr]::Zero
$plainPassword = $null
$bootstrapSecret = $null
$payload = $null
try {
    $passwordPointer = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($securePassword)
    $plainPassword = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($passwordPointer)
    $bootstrapSecret = [IO.File]::ReadAllText($bootstrapSecretPath).TrimEnd("`n")
    $payload = @{
        username = $username
        password = $plainPassword
        bootstrap_secret = $bootstrapSecret
    } | ConvertTo-Json -Compress
    $response = Invoke-WebRequest `
        -UseBasicParsing `
        -Uri ($origin + '/bootstrap') `
        -Method Post `
        -ContentType 'application/json' `
        -Headers @{ Origin = $origin; 'Sec-Fetch-Site' = 'same-origin' } `
        -MaximumRedirection 0 `
        -TimeoutSec 30 `
        -Body $payload
    if ($response.StatusCode -ne 201) {
        throw "Bootstrap returned HTTP $($response.StatusCode), expected 201."
    }
}
finally {
    if ($passwordPointer -ne [IntPtr]::Zero) {
        [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($passwordPointer)
    }
    $plainPassword = $null
    $bootstrapSecret = $null
    $payload = $null
    $securePassword = $null
}

Complete-NormalBootstrapTransition
'Bootstrap completed. The app was recreated without the bootstrap mount and the one-time secret file was removed.'
