param([int]$Port = 8080)
$proj = (Resolve-Path (Join-Path "$PSScriptRoot" '..')).Path
Push-Location "$proj"
try {
  $env:PORT = "$Port"
  $env:SERVER_ADDRESS = "http://localhost:$Port"
  go run .
} finally {
  Pop-Location
}
