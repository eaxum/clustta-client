param(
    [string]$PackagePath,
    [ValidateSet("Validate", "Draft", "Commit")]
    [string]$Mode = "Commit",
    [switch]$CleanupDraft
)

$ErrorActionPreference = "Stop"
$requiredVariables = @(
    "MICROSOFT_TENANT_ID",
    "MICROSOFT_CLIENT_ID",
    "MICROSOFT_CLIENT_SECRET",
    "MICROSOFT_STORE_ID"
)
foreach ($variableName in $requiredVariables) {
    if ([string]::IsNullOrWhiteSpace([Environment]::GetEnvironmentVariable($variableName))) {
        throw "$variableName is required"
    }
}

$tokenResponse = Invoke-RestMethod `
    -Method Post `
    -Uri "https://login.microsoftonline.com/$env:MICROSOFT_TENANT_ID/oauth2/token" `
    -ContentType "application/x-www-form-urlencoded" `
    -Body @{
        grant_type = "client_credentials"
        client_id = $env:MICROSOFT_CLIENT_ID
        client_secret = $env:MICROSOFT_CLIENT_SECRET
        resource = "https://manage.devcenter.microsoft.com"
    }

$headers = @{
    Authorization = "Bearer $($tokenResponse.access_token)"
}
$applicationUrl = "https://manage.devcenter.microsoft.com/v1.0/my/applications/$env:MICROSOFT_STORE_ID"
if ($Mode -eq "Validate") {
    $application = Invoke-RestMethod -Method Get -Uri $applicationUrl -Headers $headers
    Write-Output "Validated Microsoft Store access for $($application.primaryName)."
    exit 0
}

if ([string]::IsNullOrWhiteSpace($PackagePath)) {
    throw "PackagePath is required for $Mode mode"
}

$resolvedPackagePath = (Resolve-Path -LiteralPath $PackagePath).Path
$packageName = Split-Path -Leaf $resolvedPackagePath
$submissionBaseUrl = "https://manage.devcenter.microsoft.com/v1.0/my/applications/$env:MICROSOFT_STORE_ID/submissions"
$submission = $null
$submissionUrl = $null
try {
    $submission = Invoke-RestMethod -Method Post -Uri $submissionBaseUrl -Headers $headers
    $submission.applicationPackages = @(
        @{
            fileName = $packageName
            fileStatus = "PendingUpload"
        }
    )

    $submissionUrl = "$submissionBaseUrl/$($submission.id)"
    $submissionBody = $submission | ConvertTo-Json -Depth 100
    Invoke-RestMethod -Method Put -Uri $submissionUrl -Headers $headers -ContentType "application/json" -Body $submissionBody | Out-Null

    $uploadArchive = Join-Path $env:RUNNER_TEMP "microsoft-store-$($submission.id).zip"
    Compress-Archive -LiteralPath $resolvedPackagePath -DestinationPath $uploadArchive -Force
    Invoke-WebRequest `
        -Method Put `
        -Uri $submission.fileUploadUrl `
        -Headers @{ "x-ms-blob-type" = "BlockBlob" } `
        -ContentType "application/octet-stream" `
        -InFile $uploadArchive | Out-Null

    if ($Mode -eq "Draft") {
        Write-Output "Created Microsoft Store draft submission $($submission.id) without committing it."
        return
    }

    $commit = Invoke-RestMethod -Method Post -Uri "$submissionUrl/commit" -Headers $headers
    Write-Output "Microsoft Store submission $($submission.id) was committed with status $($commit.status)."
}
finally {
    if ($Mode -eq "Draft" -and $CleanupDraft -and $null -ne $submissionUrl) {
        Invoke-RestMethod -Method Delete -Uri $submissionUrl -Headers $headers | Out-Null
        Write-Output "Deleted Microsoft Store rehearsal submission $($submission.id)."
    }
}
