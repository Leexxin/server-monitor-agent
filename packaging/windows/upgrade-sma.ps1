[CmdletBinding()]
param([int]$WaitForProcessId=0,[string]$LogPath,[switch]$CheckOnly)
$ErrorActionPreference='Stop'
Set-StrictMode -Version Latest
$data=Join-Path $env:ProgramData 'SMA'
if (-not $LogPath) { $LogPath=Join-Path $data ('logs/upgrade-'+(Get-Date -Format 'yyyyMMdd-HHmmss')+'.log') }
function Write-Step([string]$Message) { $line='[{0}] {1}' -f (Get-Date -Format 'yyyy-MM-dd HH:mm:ss'),$Message; Write-Host $line; Add-Content -LiteralPath $LogPath -Value $line -Encoding UTF8 }
try {
    if (-not ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) { throw 'Run the upgrade as Administrator.' }
    if ($WaitForProcessId -gt 0) { $parent=Get-Process -Id $WaitForProcessId -ErrorAction SilentlyContinue; if ($parent -and -not $parent.WaitForExit(30000)) { throw 'Close the calling management process before upgrading.' } }
    $current=Get-ItemProperty -LiteralPath 'HKLM:\Software\SMA' -ErrorAction Stop
    try { $config=Get-Content -Raw -LiteralPath (Join-Path $data 'center.json') | ConvertFrom-Json; $center=[Uri]$config.centerUrl } catch { throw 'Invalid center configuration.' }
    if ($center.Scheme -notin @('http','https') -or $center.UserInfo -or $center.Query -or $center.Fragment -or $center.AbsolutePath -ne '/' -or $config.enrollmentToken -notmatch '^[A-Za-z0-9_-]{43}$') { throw 'Invalid center configuration.' }
    Write-Step ('Checking update. Installed version: '+$current.Version)
    $manifest=Invoke-RestMethod -Uri ($center.AbsoluteUri.TrimEnd('/')+'/api/agent-updates/windows') -Headers @{Authorization=('Bearer '+$config.enrollmentToken)} -MaximumRedirection 0 -TimeoutSec 60
    if ($manifest.version -notmatch '^(\d+\.\d+\.\d+)(?:-[A-Za-z0-9.-]+)?$') { throw 'Invalid update version.' }
    $targetVersion=[Version]$Matches[1]
    if ($current.Version -notmatch '^v?(\d+\.\d+\.\d+)(?:-[A-Za-z0-9.-]+)?$') { throw 'Invalid installed version.' }
    if ($targetVersion -le [Version]$Matches[1]) { Write-Step 'The installed version is current; no downgrade or reinstall performed.'; exit 0 }
    if ($manifest.packageName -notmatch '^sma_[A-Za-z0-9.+-]+_windows_amd64\.msi$' -or $manifest.sha256 -notmatch '^[a-f0-9]{64}$' -or $manifest.size -le 0 -or $manifest.size -gt 67108864) { throw 'Invalid update package metadata.' }
    if ($manifest.downloadPath -ne ('/api/agent-updates/windows/package?sha256='+$manifest.sha256)) { throw 'Invalid authenticated package path.' }
    $uri=[Uri]::new($center,[string]$manifest.downloadPath)
    Write-Step ('Available version: '+$manifest.version)
    if ($CheckOnly) { Write-Step 'Check only; installation unchanged.'; exit 0 }
    $stage=Join-Path $data ('updates/'+[Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $stage | Out-Null
    # The inherited data-directory ACL permits only SYSTEM and Administrators.
    $package=Join-Path $stage $manifest.packageName
    Invoke-WebRequest -UseBasicParsing -Uri $uri.AbsoluteUri -Headers @{Authorization=('Bearer '+$config.enrollmentToken)} -MaximumRedirection 0 -OutFile $package -TimeoutSec 600 | Out-Null
    if ((Get-Item -LiteralPath $package).Length -ne $manifest.size -or (Get-FileHash -LiteralPath $package -Algorithm SHA256).Hash.ToLowerInvariant() -ne $manifest.sha256) { throw 'Update checksum or size mismatch; existing installation unchanged.' }
    $installer=$null;$database=$null
    try {
        $installer=New-Object -ComObject WindowsInstaller.Installer
        $database=$installer.OpenDatabase($package,0)
        function Read-Msi([string]$Name) {
            $view=$null;$record=$null
            try { $view=$database.OpenView("SELECT ``Value`` FROM ``Property`` WHERE ``Property``='$Name'");[void]$view.Execute();$record=$view.Fetch();return [string]$record.StringData(1) }
            finally { if ($record) {[void][Runtime.InteropServices.Marshal]::ReleaseComObject($record)};if ($view) {[void][Runtime.InteropServices.Marshal]::ReleaseComObject($view)} }
        }
        if ((Read-Msi 'UpgradeCode') -ne '{48D2A5BA-96F0-4457-98A0-CBE35CE7247C}' -or (Read-Msi 'ProductName') -ne 'SMA' -or [Version](Read-Msi 'ProductVersion') -ne $targetVersion) { throw 'The downloaded MSI identity or version does not match SMA.' }
    } finally { if ($database) {[void][Runtime.InteropServices.Marshal]::ReleaseComObject($database)};if ($installer) {[void][Runtime.InteropServices.Marshal]::ReleaseComObject($installer)} }
    $preserve=@{}
    foreach ($name in @('config.json','center.json','token')) { $path=Join-Path $data $name; if (Test-Path -LiteralPath $path) { $preserve[$path]=(Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash } }
    Write-Step 'Verified update; starting Windows Installer. Configuration and tokens will be retained.'
    $msiLog=$LogPath+'.msi.log'
    $process=Start-Process msiexec.exe -ArgumentList @('/i',('"{0}"' -f $package),'SMA_ENABLE_REMOTE=0','/qn','/norestart','/L*v',('"{0}"' -f $msiLog)) -Wait -PassThru
    if ($process.ExitCode -notin @(0,3010)) { throw ('MSI failed: '+$process.ExitCode+'. See '+$msiLog) }
    foreach ($path in $preserve.Keys) { if ((Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash -ne $preserve[$path]) { throw 'Post-upgrade configuration preservation check failed. See the upgrade log.' } }
    $installed=Get-ItemProperty -LiteralPath 'HKLM:\Software\SMA'
    if ($installed.Version -notmatch '^v?(\d+\.\d+\.\d+)' -or [Version]$Matches[1] -ne $targetVersion) { throw 'Installed version verification failed.' }
    for ($i=0;$i -lt 30 -and (Get-Service SMA).Status -ne 'Running';$i++) { Start-Sleep -Seconds 1 }
    if ((Get-Service SMA).Status -ne 'Running') { throw 'SMA service did not resume after upgrading.' }
    if ($process.ExitCode -eq 3010) { Write-Step 'Upgrade installed; Windows requests a reboot. No automatic reboot was performed.' }
    Write-Step ('Upgrade complete: '+$installed.Version+'. Configuration, report identity and token preserved.')
    Remove-Item -LiteralPath $package -Force
} catch {
    Write-Step ('FAILED at line '+$_.InvocationInfo.ScriptLineNumber+': '+$_.Exception.Message)
    exit 1
}
