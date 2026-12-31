$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
Set-Location $root
if ((& go env GOVERSION) -ne 'go1.26.12') { throw 'Unreviewed release compiler' }
$base = Join-Path $root '.local\native-desktop'
$package = Join-Path $base 'package'
$release = Join-Path $base 'release'
foreach ($dir in @($base,$package,$release)) {
    if (Test-Path -LiteralPath $dir) {
        if ((Get-Item -LiteralPath $dir -Force).Attributes -band [IO.FileAttributes]::ReparsePoint) { throw 'Unsafe directory' }
    } else { New-Item -ItemType Directory -Path $dir | Out-Null }
}
$engine = Join-Path $package 'NetExplain.Engine.exe'
$env:CGO_ENABLED = '0'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:GOTOOLCHAIN = 'local'
$env:GOPROXY = 'off'
$env:GOVCS = '*:off'
& go build -mod=readonly -buildvcs=false -trimpath '-ldflags=-s -w' -o $engine ./cmd/netexplain-engine
if ($LASTEXITCODE -ne 0) { throw 'Go engine build failed' }
if ((& $engine --version) -ne 'NetExplain 2.0.0') { throw 'Wrong engine version' }
$hash = (Get-FileHash -LiteralPath $engine -Algorithm SHA256).Hash
$identity = Join-Path $base 'EngineIdentity.cs'
[IO.File]::WriteAllText($identity, "namespace NetExplain.Desktop { internal static class BuildIdentity { internal const string EngineSha256 = `"$hash`"; } }", [Text.UTF8Encoding]::new($false))
$vswhere = Join-Path ${env:ProgramFiles(x86)} 'Microsoft Visual Studio\Installer\vswhere.exe'
$msbuild = & $vswhere -latest -products '*' -requires Microsoft.Component.MSBuild -find 'MSBuild\**\Bin\MSBuild.exe' | Select-Object -First 1
if (-not $msbuild) { throw 'MSBuild / .NET Framework 4.8 developer pack required' }
& $msbuild desktop/NetExplain.csproj /t:Rebuild /p:Configuration=Release /p:Platform=x64 "/p:EngineHashSource=$identity" "/p:OutputPath=$package\" /p:RestorePackages=false /nologo
if ($LASTEXITCODE -ne 0) { throw 'Native WPF compilation failed' }
$testOut = Join-Path $base 'tests'
& $msbuild desktop/Tests.csproj /t:Rebuild /p:Configuration=Release /p:Platform=x64 "/p:OutputPath=$testOut\\" /p:RestorePackages=false /nologo
if ($LASTEXITCODE -ne 0) { throw 'Desktop unit-test compilation failed' }
& (Join-Path $testOut 'NetExplain.Desktop.Tests.exe')
if ($LASTEXITCODE -ne 0) { throw 'Desktop evidence tests failed' }
$exe = Join-Path $package 'NetExplain.exe'
if (!(Test-Path -LiteralPath $exe -PathType Leaf)) { throw 'Native executable absent' }
# Only signed-by-checksum, fixed expected files are packaged; no build logs.
$names = @('NetExplain.exe','NetExplain.Engine.exe')
$lines = foreach ($name in $names) { "$((Get-FileHash -LiteralPath (Join-Path $package $name) -Algorithm SHA256).Hash.ToLowerInvariant())  $name" }
[IO.File]::WriteAllLines((Join-Path $package 'SHA256SUMS'), [string[]]$lines, [Text.UTF8Encoding]::new($false))
$zip = Join-Path $release 'NetExplain-Windows-x64.zip'
if (Test-Path -LiteralPath $zip) { Remove-Item -LiteralPath $zip }
Compress-Archive -LiteralPath @((Join-Path $package 'NetExplain.exe'), $engine, (Join-Path $package 'SHA256SUMS')) -DestinationPath $zip -CompressionLevel Optimal
$zipHash = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash.ToLowerInvariant()
[IO.File]::WriteAllText((Join-Path $release 'SHA256SUMS'), "$zipHash  NetExplain-Windows-x64.zip`n", [Text.UTF8Encoding]::new($false))
Write-Host "Engine SHA256: $hash"
Write-Host "Package SHA256: $zipHash"
