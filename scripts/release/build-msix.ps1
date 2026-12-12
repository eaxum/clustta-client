param(
    [Parameter(Mandatory = $true)]
    [string]$Version,
    [Parameter(Mandatory = $true)]
    [int]$BuildNumber,
    [Parameter(Mandatory = $true)]
    [string]$OutputPath
)

$ErrorActionPreference = "Stop"
$packageRoot = Join-Path $env:RUNNER_TEMP "clustta-msix"
$assetsPath = Join-Path $packageRoot "Assets"
$manifestTemplate = Join-Path $env:GITHUB_WORKSPACE "build\windows\AppxManifest.xml"
$executablePath = Join-Path $env:GITHUB_WORKSPACE "bin\clustta.exe"
$iconPath = Join-Path $env:GITHUB_WORKSPACE "build\windows\icon.ico"

if (-not (Test-Path -LiteralPath $executablePath)) {
    throw "Windows executable was not found at $executablePath"
}

$versionParts = $Version.Split("-")[0].Split(".")
if ($versionParts.Count -ne 3) {
    throw "Version must contain three numeric components"
}
$maximumVersionPart = 65535
if ($BuildNumber -lt 0 -or $BuildNumber -gt $maximumVersionPart) {
    throw "BuildNumber must be between 0 and $maximumVersionPart"
}
$packageVersion = "$($versionParts[0]).$($versionParts[1]).$($versionParts[2]).$BuildNumber"

Remove-Item -LiteralPath $packageRoot -Recurse -Force -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force -Path $assetsPath | Out-Null
Copy-Item -LiteralPath $executablePath -Destination (Join-Path $packageRoot "clustta.exe")

Add-Type -AssemblyName System.Drawing
$icon = New-Object System.Drawing.Icon($iconPath)
$sourceIcon = $icon.ToBitmap()
$assetSizes = @{
    "StoreLogo.png" = @(50, 50)
    "Square44x44Logo.png" = @(44, 44)
    "Square150x150Logo.png" = @(150, 150)
    "Wide310x150Logo.png" = @(310, 150)
    "Square310x310Logo.png" = @(310, 310)
}
foreach ($asset in $assetSizes.GetEnumerator()) {
    $bitmap = New-Object System.Drawing.Bitmap($asset.Value[0], $asset.Value[1])
    $graphics = [System.Drawing.Graphics]::FromImage($bitmap)
    $graphics.Clear([System.Drawing.Color]::Transparent)
    $graphics.DrawImage($sourceIcon, 0, 0, $asset.Value[0], $asset.Value[1])
    $bitmap.Save((Join-Path $assetsPath $asset.Key), [System.Drawing.Imaging.ImageFormat]::Png)
    $graphics.Dispose()
    $bitmap.Dispose()
}
$sourceIcon.Dispose()
$icon.Dispose()

$manifest = (Get-Content -LiteralPath $manifestTemplate -Raw).Replace("__PACKAGE_VERSION__", $packageVersion)
Set-Content -LiteralPath (Join-Path $packageRoot "AppxManifest.xml") -Value $manifest -Encoding utf8

$makeAppx = Get-ChildItem "C:\Program Files (x86)\Windows Kits\10\bin" -Recurse -Filter makeappx.exe |
    Where-Object { $_.FullName -like "*\x64\*" } |
    Sort-Object FullName -Descending |
    Select-Object -First 1 -ExpandProperty FullName
if (-not $makeAppx) {
    throw "makeappx.exe was not found"
}

$resolvedOutput = [System.IO.Path]::GetFullPath($OutputPath)
New-Item -ItemType Directory -Force -Path (Split-Path $resolvedOutput) | Out-Null
& $makeAppx pack /d $packageRoot /p $resolvedOutput /o
if ($LASTEXITCODE -ne 0) {
    throw "makeappx failed with exit code $LASTEXITCODE"
}
