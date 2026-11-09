# AI Skill Compiler end-to-end smoke test (offline, no LLM required).
# Usage:
#   powershell -File scripts/smoke-test.ps1
# Optional LLM stage:
#   powershell -File scripts/smoke-test.ps1 -Config "C:\path\to\TeleAgent.json" [-Model glm-5.3]
param(
    [string]$Config = "",
    [string]$Model = ""
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
$env:GOCACHE = Join-Path $root ".gocache"

$script:Failed = 0
function Run-Capture($exe, $params) {
    $old = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    try { (& $exe @params 2>&1) | Out-String }
    finally { $ErrorActionPreference = $old }
}
function Step($name) { Write-Host "`n==> $name" -ForegroundColor Cyan }
function Check($cond, $msg) {
    if ($cond) { Write-Host "  [PASS] $msg" -ForegroundColor Green }
    else { Write-Host "  [FAIL] $msg" -ForegroundColor Red; $script:Failed++ }
}

Step "Build compiler"
go build -o asc.exe ./cmd/asc
Check ($LASTEXITCODE -eq 0) "go build"

Step "Unit tests"
go test ./...
Check ($LASTEXITCODE -eq 0) "go test ./..."

Step "Prepare sample skill"
$tmp = Join-Path ([System.IO.Path]::GetTempPath()) ("asc-smoke-" + [guid]::NewGuid().ToString("N").Substring(0,8))
$skill = Join-Path $tmp "demo-skill"
New-Item -ItemType Directory -Path (Join-Path $skill "scripts") -Force | Out-Null
@'
---
name: demo-skill
version: "1.0"
---

# Demo Skill

If the input is incomplete, ask the user for missing information before continuing.

You must always verify the account before processing.

Never promise a refund before approval.

You should check the knowledge base first; search the web only if the knowledge base is insufficient.
'@ | Set-Content -Path (Join-Path $skill "SKILL.md") -Encoding UTF8
"print('scan')" | Set-Content -Path (Join-Path $skill "scripts\scan.py") -Encoding UTF8

Step "Compile (offline heuristic engine, stdout mode)"
$out = Run-Capture .\asc.exe @("compile", $skill, "--engine", "heuristic", "--force", "--stdout", "--no-metadata", "--no-cache")
Check ($out -match "## GOAL") "output contains GOAL section"
Check ($out -match "## POLICY") "output contains POLICY section"
Check ($out -match "MUST_NOT") "output contains MUST_NOT pseudocode"
Check ($out -match "```\s*asc") "output uses fenced asc pseudocode blocks"
Check ($out -match "Validation:\s+PASS") "validation PASS"

Step "Compile in place + metadata artifacts"
.\asc.exe compile $skill --engine heuristic --force | Out-Null
Check (Test-Path (Join-Path $skill ".skill-compiler\skill.ir.json")) "skill.ir.json emitted"
Check (Test-Path (Join-Path $skill ".skill-compiler\manifest.json")) "manifest.json (skill index) emitted"
Check (Test-Path (Join-Path $skill ".skill-compiler\compile-report.json")) "compile-report.json emitted"
Check (Test-Path (Join-Path $skill ".skill-compiler\cache.json")) "cache.json emitted"
$compiled = Get-Content (Join-Path $skill "SKILL.md") -Raw
Check ($compiled -match "scripts/scan.py") "script tool path preserved in compiled SKILL.md"
Check ($compiled -match "compiled by ai-skill-compiler") "compiled marker present"

Step "Idempotent recompile hits cache"
$out2 = Run-Capture .\asc.exe @("compile", $skill, "--engine", "heuristic", "--force")
Check ($out2 -match "Cache:\s+HIT") "second compile served from cache"

Step "Check-only mode writes nothing"
$tmp2 = Join-Path ([System.IO.Path]::GetTempPath()) ("asc-smoke-" + [guid]::NewGuid().ToString("N").Substring(0,8))
$skill2 = Join-Path $tmp2 "demo-skill"
New-Item -ItemType Directory -Path $skill2 -Force | Out-Null
"# Solo`n`nYou must verify identity first." | Set-Content -Path (Join-Path $skill2 "SKILL.md") -Encoding UTF8
$before = Get-Content (Join-Path $skill2 "SKILL.md") -Raw
.\asc.exe compile $skill2 --engine heuristic --force --check --no-cache | Out-Null
$after = Get-Content (Join-Path $skill2 "SKILL.md") -Raw
Check ($before -eq $after) "SKILL.md untouched by --check"
Check (-not (Test-Path (Join-Path $skill2 ".skill-compiler"))) "--check writes no metadata"

Step "LLM engine requires provider (negative test)"
$envBackup = @{ ASC_CONFIG = $env:ASC_CONFIG; ASC_LLM_API_KEY = $env:ASC_LLM_API_KEY; ASC_LLM_BASE_URL = $env:ASC_LLM_BASE_URL }
Remove-Item Env:ASC_CONFIG -ErrorAction SilentlyContinue
Remove-Item Env:ASC_LLM_API_KEY -ErrorAction SilentlyContinue
Remove-Item Env:ASC_LLM_BASE_URL -ErrorAction SilentlyContinue
$err = Run-Capture .\asc.exe @("compile", $skill2, "--engine", "llm", "--force", "--config", "C:\nonexistent\asc.json")
Check ($err -match "no provider is configured") "--engine llm without provider fails loudly"
foreach ($k in $envBackup.Keys) { if ($envBackup[$k]) { Set-Item ("Env:" + $k) $envBackup[$k] } }

if ($Config -ne "") {
    Step "Compile with LLM engine ($Config)"
    $llmArgs = @("compile", $skill2, "--engine", "llm", "--force", "--config", $Config, "--stdout", "--no-metadata", "--no-cache", "--retry", "1")
    if ($Model -ne "") { $llmArgs += @("--model", $Model) }
    $env:ASC_LLM_TIMEOUT = "300s"
    $llmOut = Run-Capture .\asc.exe $llmArgs
    Check ($llmOut -match "Engine:\s+llm") "LLM engine used"
    Check ($llmOut -match "Validation PASS \[L2/llm\]") "L2 LLM semantic validation ran"
}

Step "Cleanup"
Remove-Item -Recurse -Force $tmp, $tmp2 -ErrorAction SilentlyContinue
Remove-Item .\asc.exe -ErrorAction SilentlyContinue

Write-Host ""
if ($script:Failed -eq 0) {
    Write-Host "SMOKE TEST: ALL PASSED" -ForegroundColor Green
    exit 0
} else {
    Write-Host "SMOKE TEST: $script:Failed FAILED" -ForegroundColor Red
    exit 1
}


