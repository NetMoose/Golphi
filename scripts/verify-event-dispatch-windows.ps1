$ErrorActionPreference = 'Stop'
if ([Environment]::OSVersion.Platform -ne 'Win32NT') { throw 'Нужен рабочий стол Windows x64.' }
$exe = Join-Path $PSScriptRoot 'ui.test.exe'
$logs = Join-Path $PSScriptRoot ('logs-' + (Get-Date -Format 'yyyyMMdd-HHmmss-fff'))
New-Item -ItemType Directory -Path $logs | Out-Null
$os = Get-CimInstance Win32_OperatingSystem
@(
    "UTC=$([DateTime]::UtcNow.ToString('o'))"
    "Windows=$($os.Caption) $($os.Version) build $($os.BuildNumber)"
    "OS architecture=$($os.OSArchitecture) $env:PROCESSOR_ARCHITEW6432 $env:PROCESSOR_ARCHITECTURE"
    "PowerShell=$($PSVersionTable.PSVersion)"
    "ui.test.exe windows/amd64 SHA256=$((Get-FileHash -LiteralPath $exe -Algorithm SHA256).Hash)"
) | Set-Content -Encoding UTF8 -LiteralPath (Join-Path $logs 'environment.txt')

$env:GOLPHI_RUN_TEST = $null
$env:GOLPHI_NATIVE_WM_CLOSE = $null
$env:GOLPHI_NATIVE_CORE = '1'
$env:GOLPHI_NATIVE_MODELESS = '1'
$env:GOLPHI_NATIVE_DISPATCH = '1'
$failed = @()
foreach ($name in @(
    'TestNativeCoreIntegration'
    'TestNativeModelessApplication'
    'TestNativeNotificationChainWithoutPost'
    'TestNativeDispatchStress'
)) {
    Write-Host "Запуск $name"
    # Windows PowerShell оборачивает stderr в ErrorRecord. Сохраняем и его.
    try {
        $ErrorActionPreference = 'Continue'
        $output = & $exe '-test.v' "-test.run=^$name`$" '-test.timeout=45s' 2>&1 | Out-String
        $code = $LASTEXITCODE
    } finally {
        $ErrorActionPreference = 'Stop'
    }
    @($output, "EXIT_CODE=$code") | Set-Content -Encoding UTF8 -LiteralPath (Join-Path $logs "$name.log")
    if ($code -ne 0 -or $output -match '--- SKIP:' -or $output -cnotmatch "(?m)^--- PASS: $name\s") {
        $failed += $name
    } else {
        Write-Host "PASS $name"
    }
}
Write-Host "Журналы в $logs"
if ($failed.Count) { throw "Нет подтверждённого PASS для $($failed -join ', ')" }
Write-Host 'PASS 4/4'
