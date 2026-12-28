# Publishes a new GrowRoute version. Friends get a pop-up the next time they start the app.
#   .\release.ps1 1.4.0 "What is new" "Another change"
# Add -Prepare to build and check everything without sending anything to GitHub.
param(
  [Parameter(Mandatory = $true)][string]$Version,
  [Parameter(ValueFromRemainingArguments = $true)][string[]]$Notes = @(),
  [switch]$Prepare
)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$owner = 'Zetern'
$public = Join-Path $PSScriptRoot 'public'   # the page your friends download from
function Stop-Release($text) { Write-Host "STOPPED: $text" -ForegroundColor Red; exit 1 }
function Invoke-Checked($what, [scriptblock]$run) { & $run; if ($LASTEXITCODE -ne 0) { Stop-Release "$what failed. Nothing after this step was done." } }

if ($Version -notmatch '^\d{1,4}\.\d{1,4}\.\d{1,4}$') { Stop-Release 'The version must look like 1.4.0' }
if ($Notes.Count -eq 0) { Stop-Release 'Add at least one line about what is new, in quotes.' }
if (-not (Test-Path "$public\.git")) { Stop-Release 'The folder "public" is missing.' }
$live = Join-Path $public 'version.json'
if (Test-Path $live) {
  $old = (Get-Content $live -Raw -Encoding UTF8 | ConvertFrom-Json).version
  # The same version may be sent again, for example when the last try lost its connection.
  if ([version]$Version -lt [version]$old) { Stop-Release "Version $Version is older than the current $old." }
}

$go = Join-Path $PSScriptRoot '.go-tool\go\bin\go.exe'
if (-not (Test-Path $go)) {
  $found = Get-Command go -ErrorAction SilentlyContinue
  if (-not $found) { Stop-Release 'Go is missing. Get it from https://go.dev/dl/ and try again.' }
  $go = $found.Source
} else {
  $env:GOCACHE = Join-Path $PSScriptRoot '.go-tool\cache'
  $env:GOPATH = Join-Path $PSScriptRoot '.go-tool\path'
}
$env:GOFLAGS = '-mod=mod'; $env:GOPROXY = 'off'; $env:GOSUMDB = 'off'; $env:GOTOOLCHAIN = 'local'; $env:CGO_ENABLED = '0'

$utf8 = New-Object System.Text.UTF8Encoding($false)
[IO.File]::WriteAllText((Join-Path $PSScriptRoot 'VERSION'), "$Version`n", $utf8)
if (Get-Command python -ErrorAction SilentlyContinue) { Invoke-Checked 'Making the icon' { python assets/make_syso.py $Version } }
Write-Host 'Testing...'
Invoke-Checked 'Testing' { & $go vet . ./core/... }
Invoke-Checked 'Testing' { & $go test . ./core/... }
Write-Host 'Building...'
Invoke-Checked 'Building' { & $go build -trimpath -ldflags "-s -w -H windowsgui -X main.version=$Version" -o build/GrowRoute.exe . }

# The page only keeps the newest version.
Get-ChildItem $public -Filter 'GrowRoute-*.exe' | Remove-Item -Confirm:$false
Copy-Item build\GrowRoute.exe (Join-Path $public "GrowRoute-$Version.exe")
[IO.File]::WriteAllText($live, ((@{ version = $Version; notes = @($Notes) } | ConvertTo-Json) + "`n"), $utf8)
$new = ($Notes | ForEach-Object { "- $_" }) -join "`n"
$page = [IO.File]::ReadAllText((Join-Path $PSScriptRoot 'assets\public-page.md'))
$page = $page.Replace('{VERSION}', $Version).Replace('{NOTES}', $new).Replace('{URL}', "https://github.com/$owner/growroute/raw/main/GrowRoute-$Version.exe")
[IO.File]::WriteAllText((Join-Path $public 'README.md'), $page, $utf8)

if ($Prepare) { Write-Host "Version $Version is ready but NOT sent." -ForegroundColor Yellow; exit 0 }

function Send-Folder($folder, $message) {
  git -C $folder add -A
  if ($LASTEXITCODE -ne 0) { Stop-Release "Saving $folder failed." }
  git -C $folder diff --cached --quiet
  if ($LASTEXITCODE -ne 0) { Invoke-Checked "Saving $folder" { git -C $folder commit -q -m $message } }
  Invoke-Checked "Sending $folder to GitHub" { git -C $folder push -u origin main }
}
Send-Folder $PSScriptRoot "Release $Version"   # your private code first
Send-Folder $public "GrowRoute $Version"       # then what your friends see
Write-Host "Done: version $Version is out. https://github.com/$owner/growroute" -ForegroundColor Green
