$Number = 3
. "$PSScriptRoot\..\check-common.ps1"

function New-DemoApplication {
    Send-Json "$orders/api/applications" @{requester=$marker}
}

function Assert-Rollback([scriptblock]$Create) {
    try { & $Create | Out-Null; throw 'Expected an outbox failure' }
    catch { if ([int]$_.Exception.Response.StatusCode -ne 500) { throw } }
}

# Reject only this run's product and requester at the outbox INSERT.
$constraint = "reject_$marker"
$filter = "payload#>>'{payload,requester}'='$marker' OR payload#>>'{payload,items,0,productId}'='$($product.id)'"
Read-Sql orders "ALTER TABLE kafka_outbox ADD CONSTRAINT $constraint CHECK (NOT ($filter)) NOT VALID"
try {
    Assert-Rollback { New-DemoApplication }
    Assert-Rollback { New-DemoOrder }
    $left = Read-Sql orders "SELECT (SELECT count(*) FROM applications WHERE requester='$marker') +
        (SELECT count(*) FROM orders WHERE user_id=$($user.id)) +
        (SELECT count(*) FROM order_items WHERE product_id=$($product.id)) +
        (SELECT count(*) FROM kafka_outbox WHERE $filter)"
    if ($left -ne '0') { throw 'Rollback left data' }
    Write-Host 'Rollback OK: 0 applications, orders, items and events'
} finally { Read-Sql orders "ALTER TABLE kafka_outbox DROP CONSTRAINT $constraint" }

try {
    Set-Publisher false
    $app = New-DemoApplication
    $order = New-DemoOrder
    $a = Get-EventId $app.id
    $o = Get-EventId $order.id
    Start-Sleep -Seconds 2
    Assert-Pending $a
    Assert-Pending $o
    Assert-Stock 10
    Write-Host 'Publisher disabled: both events pending'
} finally { Set-Publisher true }

Wait-Applied $a
Wait-Applied $o
Assert-Stock 8
Repeat-Event $a
Repeat-Event $o
Assert-Stock 8
if ((Read-Sql catalog "SELECT count(*) FROM notifications WHERE application_id='$($app.id)' AND event_id='$a'") -ne '1') {
    throw 'Expected one notification'
}

try {
    Invoke-Demo stop kafka
    $a = Get-EventId (New-DemoApplication).id
    $o = Get-EventId (New-DemoOrder).id
    foreach ($key in $a,$o) {
        Wait-Until "broker failure $key" {
            (Invoke-Demo logs --no-color --tail 100 order-service | Select-String $key | Select-String 'retry').Count -gt 0
        }
        Assert-Pending $key
    }
    Write-Host 'Kafka down: retry logged, both events pending'
} finally { Invoke-Demo start kafka }
Wait-Applied $a
Wait-Applied $o
Assert-Stock 6
Write-Host 'Part 3 OK'
