[CmdletBinding()]
param([Parameter(Mandatory=$true)][string]$MsiPath)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
if ($env:SMA_RUN_WINDOWS_INSTALL_TESTS -ne '1') { throw 'Requires an authorized disposable Windows runner.' }
$data = Join-Path $env:ProgramData 'SMA'
if ((Test-Path -LiteralPath $data) -or (Get-Service SMA -ErrorAction SilentlyContinue)) { throw 'Push installation test requires a clean machine.' }
$temp = Join-Path $env:TEMP ('sma-push-test-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $temp | Out-Null
$listener = New-Object Net.Sockets.TcpListener([Net.IPAddress]::Loopback,0)
$listener.Start(); $port = $listener.LocalEndpoint.Port; $listener.Stop()
$key = 'p' * 43 # Isolated fixture, never a deployment credential.
$config = Join-Path $temp 'sma-center.json'
@{centerUrl="http://127.0.0.1:$port";enrollmentToken=$key} | ConvertTo-Json | Set-Content -LiteralPath $config -Encoding ASCII
$job = Start-Job -ArgumentList $port,$temp,$key -ScriptBlock {
    param($port,$temp,$key)
    $http = New-Object Net.HttpListener
    $http.Prefixes.Add("http://127.0.0.1:$port/")
    $http.Start()
    Set-Content -LiteralPath (Join-Path $temp 'ready') -Value 'ready'
    try {
        while ($http.IsListening) {
            $context = $http.GetContext()
            if ($context.Request.Url.AbsolutePath -ne '/api/agent-reports' -or $context.Request.Headers['Authorization'] -ne "Bearer $key") { $context.Response.StatusCode=401; $context.Response.Close(); continue }
            $reader = New-Object IO.StreamReader($context.Request.InputStream)
            try { $sample = $reader.ReadToEnd() | ConvertFrom-Json } finally { $reader.Dispose() }
            @{os=$sample.host.os;version=$sample.agentVersion;logicalCount=$sample.cpu.logicalCount;memory=$sample.memory.totalBytes} | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $temp 'received.json') -Encoding ASCII
            $bytes = [Text.Encoding]::UTF8.GetBytes('{"state":"pending","nextReportSeconds":30}')
            $context.Response.StatusCode=200; $context.Response.ContentType='application/json'; $context.Response.ContentLength64=$bytes.Length
            $context.Response.OutputStream.Write($bytes,0,$bytes.Length); $context.Response.Close()
        }
    } finally { $http.Close() }
}
try {
    for ($i=0;$i -lt 50 -and -not (Test-Path -LiteralPath (Join-Path $temp 'ready'));$i++) { Start-Sleep -Milliseconds 100 }
    if (-not (Test-Path -LiteralPath (Join-Path $temp 'ready'))) { throw 'Mock center failed to start.' }
    & "$PSScriptRoot/install-sma.ps1" -MsiPath $MsiPath -CenterConfigPath $config
    for ($i=0;$i -lt 60 -and -not (Test-Path -LiteralPath (Join-Path $temp 'received.json'));$i++) { Start-Sleep -Seconds 1 }
    if (-not (Test-Path -LiteralPath (Join-Path $temp 'received.json'))) { throw 'Installed Windows service did not push a snapshot.' }
    $sample = Get-Content -Raw -LiteralPath (Join-Path $temp 'received.json') | ConvertFrom-Json
    if ($sample.os -ne 'windows' -or $sample.logicalCount -lt 1 -or $sample.memory -le 0 -or -not $sample.version) { throw 'Pushed Windows native metrics are incomplete.' }
    $saved = Join-Path $data 'center.json'
    if (-not (Get-Acl -LiteralPath $saved).AreAccessRulesProtected) { throw 'Center configuration must have protected ACLs.' }
    $local = Get-Content -Raw -LiteralPath (Join-Path $data 'config.json') | ConvertFrom-Json
    if ($local.listenAddress -ne '0.0.0.0:9108') { throw 'Fresh installation must enable authenticated remote access.' }
    Write-Host 'PASS: Windows MSI + protected sidecar + automatic native metrics push; authenticated remote listener enabled.'
} finally {
    Stop-Job $job -ErrorAction SilentlyContinue; Remove-Job $job -Force -ErrorAction SilentlyContinue
    $ctl = Join-Path $env:ProgramFiles 'SMA/sma-ctl.exe'
    if (Test-Path -LiteralPath $ctl) { & "$PSScriptRoot/uninstall-sma.ps1" -Purge -Yes }
    if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp -Recurse -Force }
}
