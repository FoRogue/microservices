$ErrorActionPreference = 'Stop'
$project = "microservices-demo-part$Number"
$cache = Join-Path $env:TEMP $project
$revision = (Get-Content (Join-Path $cache 'active.txt') -Raw).Trim()
if ($revision -notmatch '^[a-f0-9]{40,64}$') { throw 'Start the demo first' }
$base = Join-Path $cache "$revision\docker-compose.yml"
$ports = Join-Path $PSScriptRoot "part$Number\compose.ports.yml"
$auth = "http://127.0.0.1:$($Number)8081"
$catalog = "http://127.0.0.1:$($Number)8082"
$payment = "http://127.0.0.1:$($Number)8083"
$orders = "http://127.0.0.1:$($Number)8084"

function Invoke-Demo {
    docker compose -p $project -f $base -f $ports @args
    if ($LASTEXITCODE) { throw "Compose failed: $args" }
}

function Read-Sql($Database, $Query) {
    $container = if ($Database -eq 'orders') { 'order-db' } else { 'catalog-db' }
    Invoke-Demo exec -T $container psql -qAt -v ON_ERROR_STOP=1 -U $Database -d $Database -c $Query
}

function Wait-Until($Description, [scriptblock]$Test) {
    $until = (Get-Date).AddSeconds(90)
    do {
        if (& $Test) { return }
        Start-Sleep -Milliseconds 800
    } while ((Get-Date) -lt $until)
    throw "Timeout: $Description"
}

function Test-Up($Url) {
    try { return (Invoke-RestMethod $Url -TimeoutSec 3).status -in 'ok','UP' }
    catch { return $false }
}

function Send-Json($Url, $Body, $Headers = @{}) {
    Invoke-RestMethod -Uri $Url -Method Post -Headers $Headers -ContentType application/json `
        -Body (ConvertTo-Json -InputObject $Body -Depth 6 -Compress) -TimeoutSec 15
}

function Set-Publisher([string]$Enabled) {
    $old = $env:OUTBOX_ENABLED
    try {
        $env:OUTBOX_ENABLED = $Enabled
        Invoke-Demo up -d --no-deps --no-build order-service | Out-Host
        Wait-Until 'order API' { Test-Up "$orders/health" }
    } finally { $env:OUTBOX_ENABLED = $old }
}

function New-DemoOrder {
    Send-Json "$orders/api/orders" @{items=@(@{product_id=$product.id; quantity=2})} $headers
}

function Get-EventId([guid]$Id) {
    $key = Read-Sql orders "SELECT event_id FROM outbox WHERE aggregate_id='$Id' AND event_type IN ('OrderCreated','ApplicationCreated')"
    if ($key -notmatch '^[a-zA-Z0-9]+$') { throw "Missing outbox for $Id" }
    return $key
}

function Assert-Pending($Key) {
    if ((Read-Sql orders "SELECT published_at IS NULL FROM outbox WHERE event_id='$Key'") -ne 't') {
        throw "Expected pending event $Key"
    }
}

function Wait-Published($Key) {
    Wait-Until "Kafka ack $Key" { (Read-Sql orders "SELECT published_at IS NOT NULL FROM outbox WHERE event_id='$Key'") -eq 't' }
}

function Wait-Applied($Key) {
    Wait-Published $Key
    Wait-Until "consumer $Key" { (Read-Sql catalog "SELECT result FROM processed_events WHERE event_id='$Key'") -eq 'APPLIED' }
    Write-Host "APPLIED event_id=$Key"
}

function Repeat-Event($Key) {
    Read-Sql orders "UPDATE kafka_outbox SET published_at=NULL WHERE event_id='$Key'"
    Wait-Published $Key
    Wait-Until "duplicate $Key" {
        (Invoke-Demo logs --no-color --tail 200 catalog-service | Select-String $Key | Select-String 'DUPLICATE').Count -gt 0
    }
    Write-Host "DUPLICATE event_id=$Key"
}

function Assert-Stock($Expected) {
    $stock = (Invoke-RestMethod "$catalog/api/products/$($product.id)" -TimeoutSec 5).stock
    if ($stock -ne $Expected) { throw "Expected stock $Expected, got $stock" }
    Write-Host "Stock = $stock"
}

foreach ($url in $auth,$catalog,$payment,$orders) {
    Wait-Until $url { Test-Up "$url/health" }
}
$marker = [guid]::NewGuid().ToString('N')
$credentials = @{username="demo-$marker"; password='demo-password'}
$user = Send-Json "$auth/api/register" $credentials
$token = Send-Json "$auth/api/login" $credentials
$headers = @{ Authorization="Bearer $($token.token)" }
$product = Send-Json "$catalog/api/products" @{name="Demo $marker"; price=7; stock=10}
Assert-Stock 10
