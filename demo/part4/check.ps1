$Number = 4
. "$PSScriptRoot\..\check-common.ps1"

function Read-Metric($Url, $Name) {
    $text = (Invoke-WebRequest "$Url/metrics" -TimeoutSec 5 -UseBasicParsing).Content
    if ($text -notmatch "(?m)^$Name (\d+)\s*$") { throw "Missing $Name at $Url" }
    Write-Host "$Name $($Matches[1])"
    return [int64]$Matches[1]
}

function Read-Logs($Service) {
    Invoke-Demo logs --no-log-prefix --no-color --tail 200 $Service |
        Where-Object { $_ -like '{*' } | ForEach-Object { ConvertFrom-Json $_ }
}

function Test-Dashboard {
    try {
        $board = Invoke-RestMethod 'http://127.0.0.1:43000/api/dashboards/uid/shop-lab4' -TimeoutSec 5
        return $board.dashboard.panels.Count -gt 0
    } catch { return $false }
}

# Query Prometheus through the same Grafana datasource used by the panels.
function Test-Prometheus($Expression, $Expected) {
    $query = [uri]::EscapeDataString($Expression)
    try {
        $result = Invoke-RestMethod "http://127.0.0.1:43000/api/datasources/proxy/uid/shop-prom/api/v1/query?query=$query" -TimeoutSec 5
        return $result.data.result.Count -eq 1 -and $result.data.result[0].value[1] -eq "$Expected"
    } catch { return $false }
}

function Assert-Unavailable {
    try { New-DemoOrder | Out-Null; throw 'Expected 503 for unavailable catalog' }
    catch { if ([int]$_.Exception.Response.StatusCode -ne 503) { throw } }
}

foreach ($url in $auth,$catalog,$payment,$orders) {
    foreach ($probe in 'live','ready') {
        Wait-Until "$url $probe" { Test-Up "$url/health/$probe" }
        Write-Host "$url $probe UP"
    }
}
Wait-Until 'Grafana dashboard' { Test-Dashboard }
Wait-Until 'Prometheus readiness for all services' { Test-Prometheus 'sum(service_ready{job="shop"})' 4 }
Write-Host 'Grafana dashboard OK, 4 services ready'
Read-Metric $auth registered_users | Out-Null
Read-Metric $payment outbox_pending | Out-Null
$initial = Read-Metric $catalog processed_events
$first = Get-EventId (New-DemoOrder).id
Wait-Applied $first
Assert-Stock 8
Repeat-Event $first
Assert-Stock 8
if ((Read-Metric $catalog processed_events) -ne ($initial + 1)) { throw 'Duplicate changed processed count' }

foreach ($service in 'order-service','catalog-service') {
    $trace = Read-Logs $service | Where-Object { $_.event_id -eq $first -and $_.service -eq $service -and $_.message }
    if (!$trace) { throw "Missing event trace for $service" }
    $trace | ForEach-Object { Write-Host ($_ | ConvertTo-Json -Compress) }
}

# Leave the HTTP process alive to see DOWN. Preserve the order in outbox
# before taking the whole catalog offline, since creation reads current prices.
try {
    Invoke-Demo stop kafka
    Wait-Until 'readiness DOWN' {
        $response = curl.exe -sS --max-time 4 -w '%{http_code}' "$catalog/health/ready"
        ($response -join '') -eq '{"status":"DOWN"}503'
    }
    if (!(Test-Up "$catalog/health/live")) { throw 'Catalog should be live' }
    Write-Host 'Catalog live UP, ready DOWN (503)'
    $pending = Get-EventId (New-DemoOrder).id
    Assert-Pending $pending
    if ((Read-Metric $orders outbox_pending) -lt 1) { throw 'Expected pending outbox' }
    Wait-Until 'Grafana shows catalog not ready' { Test-Prometheus 'service_ready{service="catalog"}' 0 }
    Wait-Until 'Grafana shows pending order' { Test-Prometheus 'outbox_pending{service="order"} > bool 0' 1 }
    Write-Host 'Prometheus detected pending outbox and unavailable Kafka'
    Invoke-Demo stop catalog-service
    Invoke-Demo start kafka
    Wait-Published $pending
    Assert-Unavailable
    Assert-Unavailable
    $attempts = @(Read-Logs order-service | Where-Object { $_.url -like "*/api/products/$($product.id)" })
    if ($attempts.Count -ne 4 -or !$attempts[2].opened -or $attempts[3].message -ne 'circuit open') {
        throw 'Expected 3 failed calls and one short circuit'
    }
    Write-Host '3 failed catalog GETs, next request short-circuited with 503'
} finally {
    Invoke-Demo start kafka
    Invoke-Demo start catalog-service
}

Wait-Until 'catalog recovery' { Test-Up "$catalog/health/ready" }
Wait-Applied $pending
Assert-Stock 6
Start-Sleep -Seconds 3
$probe = Get-EventId (New-DemoOrder).id
Wait-Applied $probe
Assert-Stock 4
Wait-Until 'Grafana shows recovery' { Test-Prometheus 'sum(service_ready{job="shop"})' 4 }
Wait-Until 'Grafana shows empty outbox' { Test-Prometheus 'outbox_pending{service="order"}' 0 }
Read-Metric $orders outbox_pending | Out-Null
Read-Metric $catalog processed_events | Out-Null
Write-Host 'Part 4 OK'
