[CmdletBinding()]
param([Parameter(Mandatory=$true)][string]$BaselineMsi,[Parameter(Mandatory=$true)][string]$NewMsi)
$ErrorActionPreference='Stop'
Set-StrictMode -Version Latest
if ($env:SMA_RUN_WINDOWS_INSTALL_TESTS -ne '1') { throw 'Requires an authorized disposable Windows runner.' }
$data=Join-Path $env:ProgramData 'SMA'
if ((Test-Path -LiteralPath $data) -or (Get-Service SMA -ErrorAction SilentlyContinue)) { throw 'Managed install test requires a clean machine.' }
$temp=Join-Path $env:TEMP ('sma-managed-test-'+[Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $temp | Out-Null
$tcp=New-Object Net.Sockets.TcpListener([Net.IPAddress]::Loopback,0);$tcp.Start();$port=$tcp.LocalEndpoint.Port;$tcp.Stop()
$job=$null
try {
    & "$PSScriptRoot/install-sma.ps1" -MsiPath $BaselineMsi
    $local=Get-Content -Raw -LiteralPath (Join-Path $data 'config.json') | ConvertFrom-Json
    $centerPath=Join-Path $data 'center.json'
    $center=Get-Content -Raw -LiteralPath $centerPath | ConvertFrom-Json
    if ($local.listenAddress -ne '0.0.0.0:9108' -or -not $center.autoEnroll -or $center.centerUrl -ne 'http://192.168.33.124:8080' -or $center.enrollmentToken.Length -ne 43) { throw 'Fresh install defaults are incomplete.' }
    if (-not (Get-Acl -LiteralPath $centerPath).AreAccessRulesProtected) { throw 'New report identity ACL is not protected.' }
    $rule=Get-NetFirewallRule -Name 'SMA-Agent-Inbound'
    if ($rule.Enabled -ne 'True' -or 'LocalSubnet' -notin @((Get-NetFirewallAddressFilter -AssociatedNetFirewallRule $rule).RemoteAddress)) { throw 'Fresh install LAN firewall is missing.' }
    $ip=(Get-NetIPAddress -AddressFamily IPv4 | Where-Object {$_.IPAddress -ne '127.0.0.1' -and $_.IPAddress -notlike '169.254.*' -and $_.AddressState -eq 'Preferred'} | Select-Object -First 1).IPAddress
    if (-not $ip) { throw 'No non-loopback test address.' }
    $uri='http://'+$ip+':9108/v1/snapshot'
    try { $null=Invoke-WebRequest -UseBasicParsing -Uri $uri -TimeoutSec 10; throw 'Remote snapshot allowed without token.' } catch { if (-not $_.Exception.Response -or [int]$_.Exception.Response.StatusCode -ne 401) {throw} }
    $token=(Get-Content -Raw -LiteralPath $local.authTokenFile).Trim()
    $response=Invoke-WebRequest -UseBasicParsing -Uri $uri -Headers @{Authorization=('Bearer '+$token)} -TimeoutSec 10
    if ($response.StatusCode -ne 200) { throw 'Authenticated non-loopback access failed.' }
    $center.centerUrl="http://127.0.0.1:$port"
    [IO.File]::WriteAllText($centerPath,($center|ConvertTo-Json),(New-Object Text.UTF8Encoding($false)))
    $key=$center.enrollmentToken
    $hash=(Get-FileHash -LiteralPath $NewMsi -Algorithm SHA256).Hash.ToLowerInvariant()
    $size=(Get-Item -LiteralPath $NewMsi).Length
    Set-Content -LiteralPath (Join-Path $temp 'mode') -Value 'badHash'
    $job=Start-Job -ArgumentList $port,$temp,$key,$hash,$size,$NewMsi -ScriptBlock {
        param($port,$temp,$key,$hash,$size,$msi)
        $http=New-Object Net.HttpListener;$http.Prefixes.Add("http://127.0.0.1:$port/");$http.Start();Set-Content (Join-Path $temp 'ready') 'ready'
        try {
            while ($http.IsListening) {
                $c=$http.GetContext();$path=$c.Request.Url.AbsolutePath
                $c.Response.ContentType='application/json'
                if ($path -eq '/api/agent-updates/windows/package') {
                    if ($c.Request.Headers['Authorization'] -ne "Bearer $key") {$c.Response.StatusCode=401;$c.Response.Close();continue}
                    $bytes=[IO.File]::ReadAllBytes($msi);$c.Response.ContentType='application/octet-stream'
                } elseif ($c.Request.Headers['Authorization'] -ne "Bearer $key") {$c.Response.StatusCode=401;$c.Response.Close();continue}
                elseif ($path -eq '/api/agent-discovery') {
                    $reader=New-Object IO.StreamReader($c.Request.InputStream)
                    try {$snapshot=$reader.ReadToEnd()|ConvertFrom-Json}finally{$reader.Dispose()}
                    if ($snapshot.host.os -ne 'windows') {throw 'Not a native Windows push.'}
                    Set-Content (Join-Path $temp 'push-received') 'received'
                    $bytes=[Text.Encoding]::UTF8.GetBytes('{"state":"pending","nextReportSeconds":30}')
                } elseif ($path -eq '/api/agent-updates/windows') {
                    $mode=(Get-Content -Raw (Join-Path $temp 'mode')).Trim()
                    $sum=if($mode -eq 'badHash'){'0'*64}else{$hash}
                    $version=if($mode -eq 'old'){'0.3.1-rc.1'}else{'0.3.3-rc.1'}
                    $json=@{version=$version;packageName='sma_0.3.3-rc.1_windows_amd64.msi';sha256=$sum;size=$size;downloadPath=('/api/agent-updates/windows/package?sha256='+$sum)}|ConvertTo-Json
                    $bytes=[Text.Encoding]::UTF8.GetBytes($json)
                } else {$c.Response.StatusCode=404;$c.Response.Close();continue}
                $c.Response.StatusCode=200;$c.Response.ContentLength64=$bytes.Length;$c.Response.OutputStream.Write($bytes,0,$bytes.Length);$c.Response.Close()
            }
        }finally{$http.Close()}
    }
    for($i=0;$i -lt 60 -and -not(Test-Path (Join-Path $temp 'push-received'));$i++){Start-Sleep -Seconds 1}
    if(-not(Test-Path (Join-Path $temp 'push-received'))){throw 'New MSI identity did not automatically report.'}
    $ctl=Join-Path $env:ProgramFiles 'SMA/sma-ctl.exe'
    & $ctl config listen '127.0.0.1:9108'
    if ($LASTEXITCODE -ne 0) {throw 'Could not prepare preserved local-only policy.'}
    $original=@{}
    foreach($name in @('config.json','center.json','token')){$path=Join-Path $data $name;$original[$path]=(Get-FileHash -LiteralPath $path).Hash}
    $upgrade=Join-Path $env:ProgramFiles 'SMA/upgrade-sma.ps1'
    & powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File $upgrade -LogPath (Join-Path $temp 'bad.log')
    if($LASTEXITCODE -eq 0 -or (Get-ItemProperty 'HKLM:\Software\SMA').Version -ne '0.3.2-rc.2'){throw 'Bad hash was not rejected before installation.'}
    Set-Content (Join-Path $temp 'mode') 'old'
    & powershell.exe -NoProfile -NonInteractive -ExecutionPolicy Bypass -File $upgrade -LogPath (Join-Path $temp 'old.log')
    if($LASTEXITCODE -ne 0 -or (Get-ItemProperty 'HKLM:\Software\SMA').Version -ne '0.3.2-rc.2'){throw 'No-downgrade check failed.'}
    Set-Content (Join-Path $temp 'mode') 'good'
    $ctl=Join-Path $env:ProgramFiles 'SMA/sma-ctl.exe'
    $started=(& $ctl upgrade | Out-String)
    if($LASTEXITCODE -ne 0 -or $started -notmatch 'Result log: ([^\r\n]+)'){throw 'CLI upgrade worker did not start.'}
    $log=$Matches[1].Trim()
    for($i=0;$i -lt 180;$i++){
        if((Test-Path -LiteralPath $log) -and (Get-Content -Raw -LiteralPath $log) -match 'Upgrade complete:|FAILED'){break}
        Start-Sleep -Seconds 1
    }
    if((Get-ItemProperty 'HKLM:\Software\SMA').Version -ne '0.3.3-rc.1' -or (Get-Service SMA).Status -ne 'Running'){if(Test-Path $log){Get-Content $log};throw 'Online MSI upgrade did not complete.'}
    foreach($path in $original.Keys){if((Get-FileHash -LiteralPath $path).Hash -ne $original[$path]){throw 'Upgrade changed a protected configuration or token.'}}
    if((Get-Content -Raw $log).Contains($key) -or (Get-Content -Raw $log).Contains($token)){throw 'Upgrade log leaked a credential.'}
    & $ctl config listen '127.0.0.1:9108'
    Remove-NetFirewallRule -Name 'SMA-Agent-Inbound'
    & $ctl remote enable
    if ($LASTEXITCODE -ne 0 -or (Get-Content -Raw (Join-Path $data 'config.json')|ConvertFrom-Json).listenAddress -ne '0.0.0.0:9108') {throw 'Explicit remote enable failed.'}
    & $ctl config listen '127.0.0.1:9108'
    Remove-NetFirewallRule -Name 'SMA-Agent-Inbound'
    $reinstall=Start-Process msiexec.exe -ArgumentList @('/i',('"{0}"' -f $NewMsi),'SMA_ENABLE_REMOTE=1','/qn','/norestart') -Wait -PassThru
    if ($reinstall.ExitCode -notin @(0,3010) -or (Get-Content -Raw (Join-Path $data 'config.json')|ConvertFrom-Json).listenAddress -ne '0.0.0.0:9108' -or -not (Get-NetFirewallRule -Name 'SMA-Agent-Inbound')) {throw 'Managed MSI remote enable failed.'}
    foreach($path in $original.Keys | Where-Object {$_ -notlike '*config.json'}){if((Get-FileHash -LiteralPath $path).Hash -ne $original[$path]){throw 'Managed reinstall changed identity or token.'}}
    Write-Host 'PASS: fresh remote access with 401/token checks, scoped firewall, automatic identity/push, rejected hash/downgrade, detached CLI online upgrade, configuration and identity preservation.'
} finally {
    if($job){Stop-Job $job -ErrorAction SilentlyContinue;Remove-Job $job -Force -ErrorAction SilentlyContinue}
    if(Test-Path (Join-Path $env:ProgramFiles 'SMA/uninstall-sma.ps1')){& (Join-Path $env:ProgramFiles 'SMA/uninstall-sma.ps1') -Purge -Yes}
    Remove-Item -LiteralPath $temp -Recurse -Force -ErrorAction SilentlyContinue
}
