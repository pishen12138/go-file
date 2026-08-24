[CmdletBinding()]
param(
    [string]$EnvironmentFile = (Join-Path $PSScriptRoot '..\.env'),

    [switch]$RecoverCompletedBootstrap
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

if ($PSVersionTable.PSVersion.Major -lt 7) { throw 'Invoke-Bootstrap.ps1 requires PowerShell 7 or newer.' }
if ($IsWindows -or $env:OS -eq 'Windows_NT') { throw 'Production deployment is not supported on Windows.' }
$env:LC_ALL = 'C'

$deployDirectory = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
$environmentPath = [IO.Path]::GetFullPath($ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($EnvironmentFile))
$compose = Join-Path $deployDirectory 'compose.yml'
$bootstrapCompose = Join-Path $deployDirectory 'compose.bootstrap.yml'
$closeFrontends = Join-Path $deployDirectory 'scripts/Restore-CloseFrontends.sh'
$authorityValidator = Join-Path $deployDirectory 'scripts/Validate-Authority.py'
$environmentValues = @{}
$failureClosureArmed = $false
$httpOverride = $null

trap {
    if ($failureClosureArmed) {
        $failureClosureArmed = $false
        & bash $closeFrontends *> $null
        if ($LASTEXITCODE -ne 0) {
            [Console]::Error.WriteLine('CRITICAL: bootstrap failed and unpublished frontend closure could not be proven.')
            exit 2
        }
    }
    [Console]::Error.WriteLine('Bootstrap failed; a stopped app with no project-published frontend was requested.')
    exit 1
}

function Invoke-Native([string]$FilePath, [string[]]$Arguments) {
    & $FilePath @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$FilePath failed with exit code $LASTEXITCODE" }
}

function Get-NativeApplication([string]$Name) {
    $commands = @(Get-Command $Name -CommandType Application -ErrorAction Stop)
    if ($commands.Count -lt 1 -or [string]::IsNullOrEmpty($commands[0].Source)) {
        throw "Native application is unavailable: $Name"
    }
    return [string]$commands[0].Source
}

function Import-EnvironmentFile {
    foreach ($line in [IO.File]::ReadAllLines($environmentPath)) {
        if ($line -match '^\s*#' -or $line -match '^\s*$') { continue }
        $separator = $line.IndexOf('=')
        if ($separator -le 0) { throw "Invalid environment entry in $environmentPath" }
        $name = $line.Substring(0, $separator).Trim()
        $value = $line.Substring($separator + 1).Trim()
        if ($name -notmatch '^[A-Z][A-Z0-9_]*$' -or $value -eq '' -or $environmentValues.ContainsKey($name)) {
            throw "Invalid or duplicate environment entry in $environmentPath"
        }
        $environmentValues[$name] = $value
    }
}

function Get-EnvironmentValue([string]$Name) {
    if (-not $environmentValues.ContainsKey($Name)) { throw "$Name is missing from $environmentPath" }
    return [string]$environmentValues[$Name]
}

function Get-OptionalEnvironmentValue([string]$Name, [string]$Default = '') {
    if (-not $environmentValues.ContainsKey($Name)) { return $Default }
    return [string]$environmentValues[$Name]
}

function Assert-NoLinkComponents([string]$Path) {
    $current = [IO.Path]::GetFullPath($Path)
    while ($null -eq ($item = Get-Item -LiteralPath $current -Force -ErrorAction SilentlyContinue)) {
        $parent = [IO.Path]::GetDirectoryName($current)
        if ([string]::IsNullOrEmpty($parent) -or $parent -eq $current) { throw "Could not resolve protected path: $Path" }
        $current = $parent
    }
    while ($true) {
        if (($item.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) { throw "Protected paths must not contain links: $Path" }
        $parent = [IO.Path]::GetDirectoryName($current)
        if ([string]::IsNullOrEmpty($parent) -or $parent -eq $current) { break }
        $current = $parent
        $item = Get-Item -LiteralPath $current -Force
    }
}

function Assert-Locks([string]$MySqlTlsDirectory) {
    if ($env:GFP_DEPLOYMENT_LOCKS_HELD -ne '1') { throw 'Run bootstrap through With-Deployment-Locks.sh.' }
    $test = Get-NativeApplication 'test'
    $flock = Get-NativeApplication 'flock'
    $trueCommand = Get-NativeApplication 'true'
    foreach ($spec in @(
        [PSCustomObject]@{ Path = '/run/go-file-platform/backup.lock'; Descriptor = 9 },
        [PSCustomObject]@{ Path = (Join-Path $MySqlTlsDirectory 'private/renewal.lock'); Descriptor = 8 }
    )) {
        & $test $spec.Path '-ef' "/proc/$PID/fd/$($spec.Descriptor)"
        if ($LASTEXITCODE -ne 0) { throw "Inherited lock descriptor does not identify $($spec.Path)." }
        & $flock '--nonblock' '--exclusive' '--conflict-exit-code' '75' '--' $spec.Path $trueCommand
        if ($LASTEXITCODE -ne 75) { throw "Could not prove deployment lock is held: $($spec.Path)." }
    }
}

function Invoke-Docker([string[]]$Arguments) {
    & $docker @($dockerPrefix + $Arguments)
    if ($LASTEXITCODE -ne 0) { throw "docker failed with exit code $LASTEXITCODE" }
}

function Get-CurlStatus([string[]]$Prefix, [string[]]$Arguments) {
    return (Get-CurlStatusWithInput $Prefix $Arguments '')
}

function Get-CurlStatusWithInput([string[]]$Prefix, [string[]]$Arguments, [string]$InputText) {
    $startInfo = [Diagnostics.ProcessStartInfo]::new()
    $startInfo.FileName = $curl
    $startInfo.UseShellExecute = $false
    $startInfo.RedirectStandardInput = $true
    $startInfo.RedirectStandardOutput = $true
    $startInfo.RedirectStandardError = $true
    foreach ($argument in @($Prefix + @('--output', '/dev/null', '--write-out', '%{http_code}') + $Arguments)) {
        [void]$startInfo.ArgumentList.Add($argument)
    }
    $process = [Diagnostics.Process]::new()
    $process.StartInfo = $startInfo
    try {
        if (-not $process.Start()) { return 0 }
        $stdout = $process.StandardOutput.ReadToEndAsync()
        $stderr = $process.StandardError.ReadToEndAsync()
        $process.StandardInput.Write($InputText)
        $process.StandardInput.Close()
        $process.WaitForExit()
        $output = $stdout.GetAwaiter().GetResult().Trim()
        [void]$stderr.GetAwaiter().GetResult()
        if ($process.ExitCode -ne 0 -or $output -notmatch '^[0-9]{3}$') { return 0 }
        return [int]$output
    }
    finally {
        $process.Dispose()
    }
}

function Wait-AppReady {
    $deadline = [DateTime]::UtcNow.AddMinutes(5)
    do {
        if ((Get-CurlStatus $readinessCurl @($readinessURL)) -eq 204) { return }
        Start-Sleep -Seconds 3
    } while ([DateTime]::UtcNow -lt $deadline)
    throw 'The selected application transport did not become ready within five minutes.'
}

function Complete-NormalBootstrapTransition {
    Invoke-Native 'bash' @($closeFrontends)
    Invoke-Docker ($baseArguments + @('up', '-d', '--no-deps', '--force-recreate', 'app'))
    Invoke-Native 'bash' @((Join-Path $deployDirectory 'scripts/Assert-Frontend-Network.sh'), 'go-file-platform_frontend', '172.30.10.0/28', '172.30.10.1')
    Invoke-Native 'bash' @((Join-Path $deployDirectory 'scripts/Assert-Managed-Networks.sh'), 'required', 'required')
    Wait-AppReady
    $containerId = (& $docker @($dockerPrefix + $baseArguments + @('ps', '-q', 'app'))).Trim()
    if ($LASTEXITCODE -ne 0 -or $containerId -notmatch '^[0-9a-f]{64}$') { throw 'Could not identify normal app container.' }
    $mounts = @(& $docker @($dockerPrefix + @('inspect', '--format', '{{range .Mounts}}{{println .Destination}}{{end}}', $containerId)))
    $mountInspectStatus = $LASTEXITCODE
    $settings = @(& $docker @($dockerPrefix + @('inspect', '--format', '{{range .Config.Env}}{{println .}}{{end}}', $containerId)))
    $settingsInspectStatus = $LASTEXITCODE
    if ($mountInspectStatus -ne 0 -or $settingsInspectStatus -ne 0 -or $mounts -contains '/run/secrets/gfp/bootstrap_secret' -or $settings -match '^GFP_BOOTSTRAP_SECRET_FILE=') {
        throw 'Normal app still contains bootstrap secret configuration.'
    }
    Assert-NoLinkComponents $bootstrapSecretPath
    if ((& stat '--format=%F' '--' $bootstrapSecretPath).Trim() -ne 'regular file') { throw 'Bootstrap secret changed before removal.' }
    Remove-Item -LiteralPath $bootstrapSecretPath -Force
}

if (-not (Test-Path -LiteralPath $environmentPath -PathType Leaf)) { throw "Environment file not found: $environmentPath" }
if ((& id -u).Trim() -ne '0') { throw 'Run bootstrap as root on Linux.' }
if ((Test-Path Env:DOCKER_HOST) -or (Test-Path Env:DOCKER_CONTEXT)) { throw 'DOCKER_HOST and DOCKER_CONTEXT must be unset.' }
Remove-Item Env:DOCKER_HOST, Env:DOCKER_CONTEXT, Env:DOCKER_TLS_VERIFY, Env:DOCKER_CERT_PATH -ErrorAction SilentlyContinue
Assert-NoLinkComponents '/run/docker.sock'
if ((& stat '--format=%u:%F' '--' '/run/docker.sock').Trim() -ne '0:socket') { throw '/run/docker.sock must be a root-owned Unix socket.' }
$docker = Get-NativeApplication 'docker'
$curl = Get-NativeApplication 'curl'
$python = Get-NativeApplication 'python3'
$dockerPrefix = @('--host', 'unix:///run/docker.sock')
if ((& $docker @($dockerPrefix + @('info', '--format', '{{.OSType}}'))).Trim() -ne 'linux') { throw 'The local Docker daemon must run Linux containers.' }
$composeVersion = (& $docker @($dockerPrefix + @('compose', 'version', '--short'))).Trim()
if ($LASTEXITCODE -ne 0 -or $composeVersion -notmatch '^v?([0-9]+)\.' -or [int]$Matches[1] -lt 5) { throw 'Docker Compose 5 or newer is required.' }

Import-EnvironmentFile
Invoke-Native $python @('-I', (Join-Path $deployDirectory 'scripts/Validate-Environment-Names.py'), $environmentPath)
if ($environmentValues.ContainsKey('GFP_ORIGIN') -or $environmentValues.ContainsKey('GFP_TLS_MODE')) {
    throw 'GFP_ORIGIN and GFP_TLS_MODE are rejected legacy variables.'
}
$appImage = Get-EnvironmentValue 'APP_IMAGE'
$transportMode = Get-EnvironmentValue 'GFP_TRANSPORT_MODE'
$hostPolicy = Get-EnvironmentValue 'GFP_HOST_POLICY'
$probeAuthority = Get-EnvironmentValue 'GFP_PROBE_HOST'
$httpAccess = Get-OptionalEnvironmentValue 'GFP_HTTP_ACCESS' 'disabled'
$secretsDirectory = Get-EnvironmentValue 'SECRETS_DIR'
$mysqlTlsDirectory = Get-EnvironmentValue 'MYSQL_TLS_DIR'
if ($appImage -notmatch '^[^\s]+@sha256:[0-9a-f]{64}$') { throw 'APP_IMAGE must be an immutable reference.' }
$listenerValidation = @'
import ipaddress, sys
listen, bind, expected_port = sys.argv[1:]
try:
    if listen.startswith("["):
        closing = listen.index("]")
        host, port = listen[1:closing], listen[closing + 2:]
        valid_shape = listen[closing + 1:closing + 2] == ":"
    else:
        host, port = listen.rsplit(":", 1)
        valid_shape = True
    valid = valid_shape and str(ipaddress.ip_address(host)) == host and port == expected_port
    valid = valid and str(ipaddress.ip_address(bind)) == bind
except (ValueError, IndexError):
    valid = False
raise SystemExit(0 if valid else 1)
'@
$dualEndpointNames = @('GFP_HTTPS_LISTEN_ADDR', 'GFP_HTTPS_LISTEN_BIND', 'GFP_HTTPS_LISTEN_PORT', 'GFP_HTTP_LISTEN_ADDR', 'GFP_HTTP_LISTEN_BIND', 'GFP_HTTP_LISTEN_PORT')
if ($transportMode -eq 'direct-dual') {
    foreach ($name in @('GFP_LISTEN_ADDR', 'GFP_LISTEN_BIND', 'GFP_LISTEN_PORT')) {
        if ($environmentValues.ContainsKey($name)) { throw "$name must be absent in direct-dual mode." }
    }
    $listenAddress = Get-EnvironmentValue 'GFP_HTTPS_LISTEN_ADDR'
    $listenBind = Get-EnvironmentValue 'GFP_HTTPS_LISTEN_BIND'
    $listenPort = Get-EnvironmentValue 'GFP_HTTPS_LISTEN_PORT'
    $httpListenAddress = Get-EnvironmentValue 'GFP_HTTP_LISTEN_ADDR'
    $httpListenBind = Get-EnvironmentValue 'GFP_HTTP_LISTEN_BIND'
    $httpListenPort = Get-EnvironmentValue 'GFP_HTTP_LISTEN_PORT'
    foreach ($spec in @(
        [PSCustomObject]@{ Address = $listenAddress; Bind = $listenBind; Published = $listenPort; Target = '3443' },
        [PSCustomObject]@{ Address = $httpListenAddress; Bind = $httpListenBind; Published = $httpListenPort; Target = '3000' }
    )) {
        if ($spec.Published -notmatch '^[1-9][0-9]{0,4}$' -or [int]$spec.Published -gt 65535) { throw 'direct-dual publication port is invalid.' }
        & $python '-I' '-c' $listenerValidation $spec.Address $spec.Bind $spec.Target
        if ($LASTEXITCODE -ne 0) { throw 'direct-dual listener addresses must contain canonical IP addresses and fixed ports.' }
    }
    if ($listenPort -eq $httpListenPort) { throw 'direct-dual publication ports must differ.' }
}
else {
    foreach ($name in $dualEndpointNames) {
        if ($environmentValues.ContainsKey($name)) { throw "$name must be absent outside direct-dual mode." }
    }
    $listenAddress = Get-EnvironmentValue 'GFP_LISTEN_ADDR'
    $listenBind = Get-EnvironmentValue 'GFP_LISTEN_BIND'
    $listenPort = Get-EnvironmentValue 'GFP_LISTEN_PORT'
    if ($listenPort -notmatch '^[1-9][0-9]{0,4}$' -or [int]$listenPort -gt 65535) { throw 'GFP_LISTEN_PORT is invalid.' }
    & $python '-I' '-c' $listenerValidation $listenAddress $listenBind '3000'
    if ($LASTEXITCODE -ne 0) { throw 'Listener addresses must contain canonical IP addresses and ports.' }
}
$probeTarget = if ($listenBind -eq '0.0.0.0') { '127.0.0.1' } elseif ($listenBind -eq '::') { '[::1]' } elseif ($listenBind.Contains(':')) { "[$listenBind]" } else { $listenBind }
foreach ($path in @($secretsDirectory, $mysqlTlsDirectory, $environmentPath)) {
    if (-not [IO.Path]::IsPathRooted($path)) { throw "Deployment path must be absolute: $path" }
    Assert-NoLinkComponents $path
}
Assert-Locks $mysqlTlsDirectory
$bootstrapSecretPath = Join-Path $secretsDirectory 'bootstrap_secret'
if (-not (Test-Path -LiteralPath $bootstrapSecretPath -PathType Leaf)) { throw "Bootstrap secret not found: $bootstrapSecretPath" }
Assert-NoLinkComponents $bootstrapSecretPath

$environmentNames = @('APP_IMAGE', 'GFP_TRANSPORT_MODE', 'GFP_HOST_POLICY', 'GFP_PROBE_HOST', 'SECRETS_DIR', 'MYSQL_TLS_DIR', 'BACKUP_DIR')
if ($transportMode -eq 'direct-dual') { $environmentNames += $dualEndpointNames }
else { $environmentNames += @('GFP_LISTEN_ADDR', 'GFP_LISTEN_BIND', 'GFP_LISTEN_PORT') }
$composeFiles = @('-f', $compose)
$commonCurl = @('--disable', '--noproxy', '*', '--silent', '--show-error', '--max-redirs', '0', '--max-time', '30')
switch ($transportMode) {
    'direct-http' {
        foreach ($name in @('GFP_TLS_CERT_FILE', 'GFP_TLS_KEY_FILE', 'GFP_TRUSTED_PROXY_CIDRS')) {
            if ($environmentValues.ContainsKey($name)) { throw "$name is incompatible with direct-http." }
        }
        if ($httpAccess -ne 'full' -or (Get-EnvironmentValue 'GFP_INSECURE_HTTP_ACKNOWLEDGEMENT') -cne 'I ACCEPT INSECURE HTTP') {
            throw 'direct-http requires full HTTP access and the exact acknowledgement.'
        }
        $transportOverride = Join-Path $deployDirectory 'compose.direct-http.yml'
        $probeScheme = 'http'
        $bootstrapScheme = 'http'
        $environmentNames += @('GFP_HTTP_ACCESS', 'GFP_INSECURE_HTTP_ACKNOWLEDGEMENT')
    }
    'direct-https' {
        if ($environmentValues.ContainsKey('GFP_TRUSTED_PROXY_CIDRS')) { throw 'GFP_TRUSTED_PROXY_CIDRS is incompatible with direct-https.' }
        if ($httpAccess -ne 'disabled' -or $environmentValues.ContainsKey('GFP_INSECURE_HTTP_ACKNOWLEDGEMENT')) { throw 'direct-https requires disabled HTTP access.' }
        foreach ($name in @('GFP_TLS_CERT_FILE', 'GFP_TLS_KEY_FILE')) {
            $path = Get-EnvironmentValue $name
            if (-not [IO.Path]::IsPathRooted($path)) { throw "$name must be absolute." }
            Assert-NoLinkComponents $path
            if (-not (Test-Path -LiteralPath $path -PathType Leaf)) { throw "$name must be a regular file." }
        }
        $transportOverride = Join-Path $deployDirectory 'compose.direct-https.yml'
        $probeScheme = 'https'
        $bootstrapScheme = 'https'
        $environmentNames += @('GFP_TLS_CERT_FILE', 'GFP_TLS_KEY_FILE')
    }
    'direct-dual' {
        if ($environmentValues.ContainsKey('GFP_TRUSTED_PROXY_CIDRS')) { throw 'GFP_TRUSTED_PROXY_CIDRS is incompatible with direct-dual.' }
        if ($httpAccess -ne 'full' -or (Get-EnvironmentValue 'GFP_INSECURE_HTTP_ACKNOWLEDGEMENT') -cne 'I ACCEPT INSECURE HTTP') {
            throw 'direct-dual requires full HTTP access and the exact acknowledgement.'
        }
        foreach ($name in @('GFP_TLS_CERT_FILE', 'GFP_TLS_KEY_FILE')) {
            $path = Get-EnvironmentValue $name
            if (-not [IO.Path]::IsPathRooted($path)) { throw "$name must be absolute." }
            Assert-NoLinkComponents $path
            if (-not (Test-Path -LiteralPath $path -PathType Leaf)) { throw "$name must be a regular file." }
        }
        $transportOverride = Join-Path $deployDirectory 'compose.direct-dual.yml'
        $probeScheme = 'https'
        $bootstrapScheme = 'https'
        $environmentNames += @('GFP_HTTP_ACCESS', 'GFP_INSECURE_HTTP_ACKNOWLEDGEMENT', 'GFP_TLS_CERT_FILE', 'GFP_TLS_KEY_FILE')
    }
    'trusted-proxy' {
        foreach ($name in @('GFP_TLS_CERT_FILE', 'GFP_TLS_KEY_FILE')) {
            if ($environmentValues.ContainsKey($name)) { throw "$name is incompatible with trusted-proxy." }
        }
        if ($listenBind -cne '127.0.0.1') { throw 'trusted-proxy backend publication must bind exactly to 127.0.0.1.' }
        if ($httpAccess -eq 'full') {
            if ((Get-EnvironmentValue 'GFP_INSECURE_HTTP_ACKNOWLEDGEMENT') -cne 'I ACCEPT INSECURE HTTP') { throw 'full HTTP access requires the exact acknowledgement.' }
            $httpOverride = Join-Path $deployDirectory 'compose.http-full.yml'
            $environmentNames += 'GFP_INSECURE_HTTP_ACKNOWLEDGEMENT'
        }
        elseif ($httpAccess -ne 'disabled' -or $environmentValues.ContainsKey('GFP_INSECURE_HTTP_ACKNOWLEDGEMENT')) {
            throw 'trusted-proxy HTTP access contract is invalid.'
        }
        $transportOverride = Join-Path $deployDirectory 'compose.trusted-proxy.yml'
        $proxyCIDRs = Get-EnvironmentValue 'GFP_TRUSTED_PROXY_CIDRS'
        if ($proxyCIDRs -cne '172.30.10.1/32') { throw 'GFP_TRUSTED_PROXY_CIDRS must be the fixed managed frontend gateway 172.30.10.1/32.' }
        $probeScheme = 'http'
        $bootstrapScheme = 'https'
        $environmentNames += 'GFP_TRUSTED_PROXY_CIDRS'
    }
    default { throw 'GFP_TRANSPORT_MODE is invalid.' }
}
$probeJSON = (& $python '-I' $authorityValidator $probeScheme $probeAuthority) | Out-String
if ($LASTEXITCODE -ne 0) { throw 'GFP_PROBE_HOST is not canonical for the selected transport.' }
$probe = $probeJSON | ConvertFrom-Json
$internalProbeScheme = $probeScheme
if ($transportMode -eq 'trusted-proxy') {
    $probeJSON = (& $python '-I' $authorityValidator 'http' $probeAuthority) | Out-String
    if ($LASTEXITCODE -ne 0) { throw 'GFP_PROBE_HOST is not canonical for the internal HTTP probe.' }
    $probe = $probeJSON | ConvertFrom-Json
    $internalProbeScheme = 'http'
}
$bootstrapJSON = (& $python '-I' $authorityValidator $bootstrapScheme $probeAuthority) | Out-String
if ($LASTEXITCODE -ne 0) { throw 'GFP_PROBE_HOST is not canonical for bootstrap.' }
$bootstrapAuthority = $bootstrapJSON | ConvertFrom-Json

$composeFiles += @('-f', $transportOverride)
$frontendOverride = Join-Path $deployDirectory 'compose.frontend-managed.yml'
Assert-NoLinkComponents $frontendOverride
if (-not (Test-Path -LiteralPath $frontendOverride -PathType Leaf)) { throw 'Managed frontend network override is unavailable.' }
$composeFiles += @('-f', $frontendOverride)
if ($hostPolicy -eq 'allowlist') {
    $allowedHosts = Get-EnvironmentValue 'GFP_ALLOWED_HOSTS'
    $allowed = @($allowedHosts.Split(','))
    if ($allowed -notcontains $probeAuthority -or $allowed.Count -ne (@($allowed | Sort-Object -Unique)).Count) { throw 'GFP_ALLOWED_HOSTS must uniquely include GFP_PROBE_HOST.' }
    foreach ($authority in $allowed) {
        & $python '-I' $authorityValidator 'none' $authority *> $null
        if ($LASTEXITCODE -ne 0) { throw 'GFP_ALLOWED_HOSTS contains a noncanonical authority.' }
    }
    $composeFiles += @('-f', (Join-Path $deployDirectory 'compose.host-allowlist.yml'))
    $environmentNames += 'GFP_ALLOWED_HOSTS'
}
elseif ($hostPolicy -ne 'any' -or $environmentValues.ContainsKey('GFP_ALLOWED_HOSTS')) {
    throw 'GFP_HOST_POLICY=any requires GFP_ALLOWED_HOSTS to be absent.'
}
if ($null -ne $httpOverride) { $composeFiles += @('-f', $httpOverride) }
if ($environmentValues.ContainsKey('GFP_HTTP_ACCESS')) { $environmentNames += 'GFP_HTTP_ACCESS' }

$caArguments = @()
$probeCA = Get-OptionalEnvironmentValue 'GFP_PROBE_CA_FILE'
if ($probeCA -ne '') {
    if (-not [IO.Path]::IsPathRooted($probeCA)) { throw 'GFP_PROBE_CA_FILE must be absolute.' }
    Assert-NoLinkComponents $probeCA
    if (-not (Test-Path -LiteralPath $probeCA -PathType Leaf)) { throw 'GFP_PROBE_CA_FILE must be a regular file.' }
    $caArguments = @('--cacert', $probeCA)
}
$readinessCurl = $commonCurl + $caArguments + @('--connect-to', "$($probe.connect_host):$($probe.url_port):${probeTarget}:${listenPort}")
$readinessURL = "${internalProbeScheme}://${probeAuthority}/readyz"
$bootstrapCurl = $commonCurl + $caArguments
if ($transportMode -ne 'trusted-proxy') {
    $bootstrapCurl += @('--connect-to', "$($bootstrapAuthority.connect_host):$($bootstrapAuthority.url_port):${probeTarget}:${listenPort}")
}
$bootstrapOrigin = "${bootstrapScheme}://${probeAuthority}"
$bootstrapURL = $bootstrapOrigin + '/bootstrap'

$knownEnvironmentNames = @(
    'APP_IMAGE', 'GFP_TRANSPORT_MODE', 'GFP_HOST_POLICY', 'GFP_PROBE_HOST', 'GFP_LISTEN_ADDR', 'GFP_LISTEN_BIND', 'GFP_LISTEN_PORT',
    'GFP_HTTPS_LISTEN_ADDR', 'GFP_HTTPS_LISTEN_BIND', 'GFP_HTTPS_LISTEN_PORT', 'GFP_HTTP_LISTEN_ADDR', 'GFP_HTTP_LISTEN_BIND', 'GFP_HTTP_LISTEN_PORT',
    'GFP_TLS_CERT_FILE', 'GFP_TLS_KEY_FILE', 'GFP_TRUSTED_PROXY_CIDRS', 'GFP_ALLOWED_HOSTS', 'GFP_HTTP_ACCESS',
    'GFP_INSECURE_HTTP_ACKNOWLEDGEMENT', 'GFP_PROBE_CA_FILE', 'SECRETS_DIR', 'MYSQL_TLS_DIR', 'BACKUP_DIR'
)
foreach ($name in $knownEnvironmentNames) { [Environment]::SetEnvironmentVariable($name, $null, 'Process') }
foreach ($name in $environmentNames | Sort-Object -Unique) {
    [Environment]::SetEnvironmentVariable($name, (Get-EnvironmentValue $name), 'Process')
}
$baseArguments = @('compose', '--project-name', 'go-file-platform', '--env-file', $environmentPath) + $composeFiles
Invoke-Docker ($baseArguments + @('config', '--quiet'))
$failureClosureArmed = $true
Invoke-Native 'bash' @($closeFrontends)
Invoke-Native 'bash' @((Join-Path $deployDirectory 'scripts/Assert-Managed-Networks.sh'), 'optional', 'optional')

if ($RecoverCompletedBootstrap) {
    Complete-NormalBootstrapTransition
    $failureClosureArmed = $false
    'Bootstrap recovery completed. The normal app is ready and the one-time secret was removed.'
    return
}

Invoke-Docker ($baseArguments + @('-f', $bootstrapCompose, 'up', '-d', '--wait', '--wait-timeout', '300'))
Invoke-Native 'bash' @((Join-Path $deployDirectory 'scripts/Assert-Frontend-Network.sh'), 'go-file-platform_frontend', '172.30.10.0/28', '172.30.10.1')
Invoke-Native 'bash' @((Join-Path $deployDirectory 'scripts/Assert-Managed-Networks.sh'), 'required', 'required')
Wait-AppReady

$username = Read-Host 'Initial administrator username'
$securePassword = Read-Host 'Initial administrator password' -AsSecureString
$passwordPointer = [IntPtr]::Zero
try {
    $passwordPointer = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($securePassword)
    $password = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($passwordPointer)
    $secret = [IO.File]::ReadAllText($bootstrapSecretPath).TrimEnd("`n")
    $payload = @{ username = $username; password = $password; bootstrap_secret = $secret } | ConvertTo-Json -Compress
    $status = Get-CurlStatusWithInput $bootstrapCurl @('-X', 'POST', '-H', 'Content-Type: application/json', '-H', "Origin: $bootstrapOrigin",
        '-H', 'Sec-Fetch-Site: same-origin', '--data-binary', '@-', $bootstrapURL) $payload
    if ($status -ne 201) { throw "Bootstrap returned HTTP $status, expected 201." }
}
finally {
    if ($passwordPointer -ne [IntPtr]::Zero) { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($passwordPointer) }
    $password = $null; $secret = $null; $payload = $null; $securePassword = $null
}

Complete-NormalBootstrapTransition
$failureClosureArmed = $false
'Bootstrap completed. The app was recreated without the bootstrap mount and the one-time secret was removed.'
