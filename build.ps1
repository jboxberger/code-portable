# Baut out\CodePortable.exe als abhängigkeitsfreie Standalone-EXE.
# Alles Gebaute landet im Ordner out\ (steht in .gitignore).
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

$out = Join-Path $PSScriptRoot 'out'
New-Item -ItemType Directory -Force -Path $out | Out-Null

# Die Versionsnummer steht an einer Stelle, in der Datei VERSION, und wird in
# die EXE geschrieben (main.version).
$version = (Get-Content VERSION -Raw).Trim()
if ($version -notmatch '^\d+(\.\d+){1,3}$') { throw "VERSION muss wie 1.2.3 aussehen, nicht '$version'" }

# Icon (icon/codeportable.ico), Manifest und Versionsinfo (versioninfo.json,
# dazu die Version aus VERSION) als Windows-Ressource (.syso): das ist, was der
# Explorer unter Eigenschaften > Details zeigt. "go build" linkt eine
# .syso-Datei nur, wenn sie neben den Quellen liegt - deshalb wird sie für die
# Dauer des Builds dort erzeugt und danach nach out\ verschoben, auch wenn der
# Build fehlschlägt.
$syso = 'rsrc_windows_amd64.syso'
try {
    Write-Host "Erzeuge Windows-Ressourcen ..."
    go run github.com/josephspurrier/goversioninfo/cmd/goversioninfo@v1.5.0 -64 -icon icon/codeportable.ico -manifest app.manifest `
        -file-version $version -product-version $version -propagate-ver-strings -o $syso versioninfo.json
    if ($LASTEXITCODE -ne 0) { throw "Windows-Ressourcen konnten nicht erzeugt werden (Exit-Code $LASTEXITCODE)" }

    # Statisch bauen: kein CGO, GUI-Subsystem (kein Konsolenfenster), Symbole entfernt
    Write-Host "Baue out\CodePortable.exe $version ..."
    $env:CGO_ENABLED = '0'
    go build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=$version" -o (Join-Path $out 'CodePortable.exe') .
    if ($LASTEXITCODE -ne 0) { throw "go build fehlgeschlagen (Exit-Code $LASTEXITCODE)" }
} finally {
    if (Test-Path $syso) { Move-Item -Force -LiteralPath $syso -Destination $out }
}

Write-Host ("Fertig: out\CodePortable.exe, {0:N1} MB" -f ((Get-Item (Join-Path $out 'CodePortable.exe')).Length / 1MB))
