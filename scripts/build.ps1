param(
    [switch]$Extract,
    [switch]$GenTts,
    [switch]$AllTts
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
Set-Location $Root

# 1. Extract legacy assets if needed
if ($Extract -or -not (Test-Path "server\embedded\vocab.json")) {
    Write-Host "==> Extracting legacy assets and cleaning OCR..." -ForegroundColor Cyan
    python scripts\extract_assets.py
    if ($LASTEXITCODE -ne 0) { throw "extract_assets.py failed" }
}

# 2. Build React/TypeScript frontend
Write-Host "==> Building frontend (web/)..." -ForegroundColor Cyan
if (Test-Path "web\dist") { Remove-Item -Recurse -Force "web\dist" }
Push-Location web
if (-not (Test-Path "node_modules")) {
    npm install
    if ($LASTEXITCODE -ne 0) { throw "npm install failed" }
}
npm run build
if ($LASTEXITCODE -ne 0) { throw "npm run build failed" }
Pop-Location

# 3. Sync built frontend into Go embed folder
Write-Host "==> Syncing frontend assets into server/embedded/web/..." -ForegroundColor Cyan
if (Test-Path "server\embedded\web") { Remove-Item -Recurse -Force "server\embedded\web" }
New-Item -ItemType Directory -Force -Path "server\embedded\web" | Out-Null
Copy-Item -Recurse -Force "web\dist\*" "server\embedded\web\"

# 4. Build Go portable executable (with Windows PE VersionInfo/icon/manifest, keeping Go symbols to avoid AV false positives)
Write-Host "==> Building portable Go executable..." -ForegroundColor Cyan
New-Item -ItemType Directory -Force -Path "dist\data\audio\bgm","dist\data\audio\words","dist\data\sfx","dist\data\backups" | Out-Null
Push-Location server
$WinRes = Get-Command go-winres -ErrorAction SilentlyContinue
if (-not $WinRes) {
    $gpBin = Join-Path (go env GOPATH).Trim() "bin\go-winres.exe"
    if (Test-Path $gpBin) { $WinRes = $gpBin }
}
if ($WinRes -and (Test-Path "winres\winres.json")) {
    & $WinRes make --in winres\winres.json --arch amd64
    if ($LASTEXITCODE -ne 0) { throw "go-winres failed" }
}
go test ./...
if ($LASTEXITCODE -ne 0) { throw "go test failed" }
$BuildTime = (Get-Date -Format "yyyy-MM-dd HH:mm")
go build -ldflags "-H=windowsgui -X 'main.BuildTime=$BuildTime'" -o "$Root\dist\日语单词对战.exe" .
if ($LASTEXITCODE -ne 0) { throw "go build failed" }
Pop-Location

# 5. Copy launcher and docs into dist/
if (Test-Path "scripts\launcher\打开游戏.bat") {
    Copy-Item -Force "scripts\launcher\打开游戏.bat" "dist\打开游戏.bat"
}
if (Test-Path "scripts\launcher\使用说明.txt") {
    Copy-Item -Force "scripts\launcher\使用说明.txt" "dist\使用说明.txt"
}

if (Test-Path "private_assets\audio\bgm\*") {
    Copy-Item -Force "private_assets\audio\bgm\*" "dist\data\audio\bgm\"
}
if (Test-Path "private_assets\audio\sfx\hok\*") {
    New-Item -ItemType Directory -Force -Path "dist\data\sfx\hok" | Out-Null
    Copy-Item -Force "private_assets\audio\sfx\hok\*" "dist\data\sfx\hok\"
    @{
        id = "hok"
        name = "王者原声"
        description = "连击击杀播报音效"
    } | ConvertTo-Json | Set-Content -Path "dist\data\sfx\hok\meta.json" -Encoding UTF8
}

# 6. Optional TTS generation
if ($AllTts) {
    Write-Host "==> Generating TTS for ALL words..." -ForegroundColor Cyan
    python scripts\gen_tts.py --all
} elseif ($GenTts) {
    Write-Host "==> Generating TTS for 1412-1471..." -ForegroundColor Cyan
    python scripts\gen_tts.py --range 1412-1471
}

Write-Host "==> Build complete! Portable package is ready in dist\" -ForegroundColor Green
