param([Parameter(Mandatory=$true)][string]$Artifact)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
Add-Type -AssemblyName System.IO.Compression.FileSystem,UIAutomationClient,UIAutomationTypes
$artifact = (Resolve-Path -LiteralPath $Artifact).Path
$zip = Join-Path $artifact 'NetExplain-Windows-x64.zip'
$manifest = @(Get-Content -LiteralPath (Join-Path $artifact 'SHA256SUMS'))
if ($manifest.Count -ne 1 -or $manifest[0] -notmatch '^([0-9a-f]{64})  NetExplain-Windows-x64\.zip$') { throw 'Invalid archive manifest' }
$expected = $Matches[1]
if ((Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash -ne $expected) { throw 'Package hash mismatch' }
$archive = [IO.Compression.ZipFile]::OpenRead($zip)
try {
    $names = @($archive.Entries | ForEach-Object FullName | Sort-Object)
    if (($names -join ',') -ne 'NetExplain.Engine.exe,NetExplain.exe,SHA256SUMS') { throw 'Unexpected archive contents' }
    if (@($archive.Entries | Where-Object { $_.Length -gt 20MB -or $_.Length -le 0 }).Count -ne 0) { throw 'Unexpected entry size' }
} finally { $archive.Dispose() }
$dir = Join-Path $env:RUNNER_TEMP ('netexplain-native-' + [Guid]::NewGuid().ToString('N'))
[IO.Compression.ZipFile]::ExtractToDirectory($zip,$dir)
$files = @(Get-Content -LiteralPath (Join-Path $dir 'SHA256SUMS'))
if ($files.Count -ne 2) { throw 'Invalid file manifest' }
$seen = @()
foreach ($line in $files) {
    if ($line -notmatch '^([0-9a-f]{64})  (NetExplain\.(?:Engine\.)?exe)$') { throw 'Invalid member' }
    $h = $Matches[1]; $name = $Matches[2]; $seen += $name
    if ((Get-FileHash -LiteralPath (Join-Path $dir $name) -Algorithm SHA256).Hash -ne $h) { throw 'Member digest mismatch' }
}
if ((($seen | Sort-Object -Unique) -join ',') -ne 'NetExplain.Engine.exe,NetExplain.exe') { throw 'Missing member' }
$listener = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback,0)
$listener.Start(100)
$port = ([Net.IPEndPoint]$listener.LocalEndpoint).Port
$p = $null
function Wait-Until([scriptblock]$condition,[int]$seconds=25) {
    $until = [DateTime]::UtcNow.AddSeconds($seconds)
    while ([DateTime]::UtcNow -lt $until) {
        try { $value = & $condition; if ($value) { return $value } } catch {}
        Start-Sleep -Milliseconds 250
    }
    throw 'Timed out waiting for native UI state'
}
function Find([string]$id) {
    $condition = [Windows.Automation.PropertyCondition]::new([Windows.Automation.AutomationElement]::AutomationIdProperty,$id)
    $window.FindFirst([Windows.Automation.TreeScope]::Descendants,$condition)
}
function Click([string]$id) {
    $control = Wait-Until { $x = Find $id; if ($x -and $x.Current.IsEnabled) { $x } }
    $control.GetCurrentPattern([Windows.Automation.InvokePattern]::Pattern).Invoke()
}
function Target([string]$id,[string]$value) {
    $control = Wait-Until { Find $id }
    $control.GetCurrentPattern([Windows.Automation.ValuePattern]::Pattern).SetValue($value)
}
function Authorize {
    $c = Wait-Until { Find 'Consent' }
    $toggle = $c.GetCurrentPattern([Windows.Automation.TogglePattern]::Pattern)
    if ($toggle.Current.ToggleState -ne [Windows.Automation.ToggleState]::On) { $toggle.Toggle() }
}
function Result-Text([string]$name) {
    $items = $window.FindAll([Windows.Automation.TreeScope]::Descendants, [Windows.Automation.PropertyCondition]::new([Windows.Automation.AutomationElement]::ControlTypeProperty,[Windows.Automation.ControlType]::Text))
    foreach ($item in $items) { if ($item.Current.Name -like $name) { return $true } }
    return $false
}
function Status { $x = Find 'Status'; if ($x) { $x.Current.Name } else { '' } }
try {
    $p = Start-Process -FilePath (Join-Path $dir 'NetExplain.exe') -PassThru
    $handle = Wait-Until { $p.Refresh(); if ($p.MainWindowHandle -ne 0) { $p.MainWindowHandle } } 30
    $window = [Windows.Automation.AutomationElement]::FromHandle($handle)
    if ($window.Current.Name -ne 'NetExplain 2.0.1') { throw 'Wrong window title' }
    $guides = [ordered]@{
        'health' = @('Connection health','two authorized website URLs','shared issue')
        'recorder' = @('Incident recorder','Mark incident','temporal association')
        'proof' = @('Verify a network change','Restore the original state only if safe','not causal proof')
        'watch' = @('Live stability','without ports','not proof of packet loss')
        'gaming' = @('Gaming & calls','alongside your game or call','actual protocol RTT')
        'diagnose' = @('Website diagnosis','affected site''s URL','not followed')
        'dns-rank' = @('Compare DNS','without https://','privacy or security ranking')
        'vpn' = @('VPN comparison','Change only your VPN state','observational')
        'load' = @('Manual load comparison','while idle','does not establish saturation')
        'load-test' = @('Bounded download test','direct HTTPS file URL','upload bufferbloat')
        'latency' = @('TCP connect time','numeric IP address and port','not ICMP RTT')
        'monitor' = @('TCP stability','authorized service','not directly measure packet loss')
        'udp-echo' = @('UDP echo','permission to test','not a game protocol')
        'dns-benchmark' = @('Custom DNS resolver','bracket notation','do not rank resolver')
        'inventory' = @('Adapter change evidence','without switching sections','not a complete routing table')
    }
    $observed = @()
    foreach ($key in $guides.Keys) {
        $expectedGuide = $guides[$key]
        Click "Mode_$key"
        Wait-Until {
            $heading = Find 'ModeHeading'; $purpose = Find 'GuidePurpose'
            $steps = Find 'GuideSteps'; $read = Find 'GuideInterpretation'
            if ($heading -and $purpose -and $steps -and $read -and
                $heading.Current.Name -eq $expectedGuide[0] -and
                $purpose.Current.Name.Length -gt 20 -and
                $steps.Current.Name.Contains($expectedGuide[1]) -and
                $read.Current.Name.Contains($expectedGuide[2])) { $true }
        } | Out-Null
        $observed += (Find 'GuidePurpose').Current.Name
    }
    if (@($observed | Sort-Object -Unique).Count -ne 15) { throw 'Missing or repeated mode guide' }
    $idleChildren = @(Get-CimInstance Win32_Process -Filter "ParentProcessId = $($p.Id)" | Where-Object Name -eq 'NetExplain.Engine.exe')
    if ($idleChildren.Count -ne 0) { throw 'Guide navigation unexpectedly started a worker' }
    Write-Host 'PASS: all 15 native mode guides visible, distinct and accessible without starting measurements'
    Click 'Mode_latency'
    Target 'TargetA' "127.0.0.1:$port"
    Authorize
    Click 'Run'
    Wait-Until { (Status) -eq 'Finished' } 60 | Out-Null
    Wait-Until { Result-Text '*summary*succeeded: 10*' } 20 | Out-Null
    Write-Host 'PASS: native WPF window and 10 successful TCP measurements'
    Click 'Mode_recorder'
    Target 'TargetA' "127.0.0.1:$port"
    Target 'TargetB' "127.0.0.2:$port"
    Authorize
    Click 'Run'
    Wait-Until { (Status) -like 'Recording*' } 30 | Out-Null
    Click 'Mark'
    Start-Sleep -Seconds 4
    Click 'Stop'
    Wait-Until { (Status) -like 'Stopped*' } 30 | Out-Null
    Wait-Until { Result-Text 'User marked *' } 20 | Out-Null
    Wait-Until { Result-Text 'Completed observations: *' } 20 | Out-Null
    Write-Host 'PASS: native recorder start, mark and stop with recorded marker'
    Start-Sleep -Seconds 4
    Click 'Mode_proof'
    Target 'TargetA' "127.0.0.1:$port"
    Target 'TargetB' "127.0.0.2:$port"
    for ($i=1; $i -le 3; $i++) {
        Authorize
        Click 'Run'
        if ($i -lt 3) { Wait-Until { (Status) -like 'Wait 3 seconds*' } 110 | Out-Null; Start-Sleep -Seconds 4 }
        else { Wait-Until { (Status) -eq 'Finished' } 110 | Out-Null }
    }
    Wait-Until { Result-Text '*TCP A*Restored*' } 20 | Out-Null
    Write-Host 'PASS: native reversible three-window experiment with measured results'
    $children = @(Get-CimInstance Win32_Process -Filter "ParentProcessId = $($p.Id)" | Where-Object Name -eq 'NetExplain.Engine.exe')
    if ($children.Count -ne 1) { throw 'Expected one native worker' }
    $listeners = @(Get-NetTCPConnection -OwningProcess $children[0].ProcessId -State Listen -ErrorAction SilentlyContinue)
    if ($listeners.Count -gt 0) { throw 'Unexpected listening socket' }
    Write-Host 'PASS: private worker has no listening TCP socket'
    Write-Host "Verified native package SHA256: $expected"
} finally {
    if ($p -and !$p.HasExited) { $p.CloseMainWindow() | Out-Null; if (!$p.WaitForExit(5000)) { Stop-Process -Id $p.Id -Force } }
    if ($p) { $p.Dispose() }
    $listener.Stop()
    Remove-Item -LiteralPath $dir -Recurse -Force -ErrorAction SilentlyContinue
}
