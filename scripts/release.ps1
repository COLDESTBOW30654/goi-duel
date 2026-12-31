param(
    [string]$Version = "2.2.4",
    [switch]$UpdateManifest,
    [switch]$IncludeGithubDirect
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
Set-Location $Root

# 1. Build portable package
pwsh -ExecutionPolicy Bypass -File scripts\build.ps1
if ($LASTEXITCODE -ne 0) { throw "build.ps1 failed" }

# 2. Package release zip (strictly excluding data/ and private_assets/)
$ReleaseDir = Join-Path $Root "dist\releases"
New-Item -ItemType Directory -Force -Path $ReleaseDir | Out-Null
$ZipName = "goi-duel-$Version-win-x64.zip"
$ZipPath = Join-Path $ReleaseDir $ZipName
$StageDir = Join-Path $ReleaseDir "_pkg"
if (Test-Path $StageDir) { Remove-Item -Recurse -Force $StageDir }
if (Test-Path $ZipPath) { Remove-Item -Force $ZipPath }
New-Item -ItemType Directory -Force -Path (Join-Path $StageDir "goi-duel") | Out-Null

foreach ($f in @("日语单词对战.exe", "打开游戏.bat", "使用说明.txt")) {
    $src = Join-Path $Root "dist\$f"
    if (Test-Path $src) { Copy-Item -Force $src (Join-Path $StageDir "goi-duel\$f") }
}

Compress-Archive -Path (Join-Path $StageDir "goi-duel") -DestinationPath $ZipPath -Force
Remove-Item -Recurse -Force $StageDir

$ZipSha = (Get-FileHash -Algorithm SHA256 -Path $ZipPath).Hash.ToLower()
$ExeSha = (Get-FileHash -Algorithm SHA256 -Path (Join-Path $Root "dist\日语单词对战.exe")).Hash.ToLower()

Write-Host "==> Release package ready: $ZipPath" -ForegroundColor Green
Write-Host "ZIP SHA256: $ZipSha" -ForegroundColor Cyan
Write-Host "EXE SHA256: $ExeSha" -ForegroundColor Cyan

if ($UpdateManifest) {
    $mPath = Join-Path $Root "manifests\app.json"
    $m = Get-Content $mPath -Raw -Encoding UTF8 | ConvertFrom-Json
    $tag = "v$Version"
    $m.version = $Version
    $m.releaseDate = Get-Date -Format "yyyy-MM-dd"
    $m.sha256 = $ZipSha
    $downloads = @(
        [ordered]@{
            label  = "Gitee 直链更新 (ZIP)"
            source = "gitee"
            kind   = "zip"
            url    = "https://gitee.com/coldestbow30654/goi-duel/releases/download/$tag/$ZipName"
            sha256 = $ZipSha
        },
        [ordered]@{
            label  = "自建 Gitea 直链更新 (ZIP)"
            source = "gitea"
            kind   = "zip"
            url    = "https://git.blym.top/COLDESTBOW30654/goi-duel/releases/download/$tag/$ZipName"
            sha256 = $ZipSha
        }
    )
    if ($IncludeGithubDirect) {
        $downloads += [ordered]@{
            label  = "GitHub 直链更新 (ZIP)"
            source = "github"
            kind   = "zip"
            url    = "https://github.com/COLDESTBOW30654/goi-duel/releases/download/$tag/$ZipName"
            sha256 = $ZipSha
        }
    }
    $downloads += @(
        [ordered]@{
            label  = "Gitee 最新发行"
            source = "gitee"
            kind   = "page"
            url    = "https://gitee.com/coldestbow30654/goi-duel/releases/tag/$tag"
        },
        [ordered]@{
            label  = "自建 Gitea 发行"
            source = "gitea"
            kind   = "page"
            url    = "https://git.blym.top/COLDESTBOW30654/goi-duel/releases/tag/$tag"
        },
        [ordered]@{
            label  = "GitHub 全量发行"
            source = "github"
            kind   = "page"
            url    = "https://github.com/COLDESTBOW30654/goi-duel/releases"
        }
    )
    $m.downloads = $downloads
    $m | ConvertTo-Json -Depth 10 | Set-Content -Path $mPath -Encoding UTF8
    Write-Host "==> Updated $mPath with version $Version, downloads, and ZIP SHA256" -ForegroundColor Green
}
