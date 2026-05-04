Write-Host "Starting high-volume signal simulation..."
Write-Host "Target: http://localhost:8080/api/v1/signals"

Write-Host "Simulating RDBMS Outage (150 signals)..."
for ($i=1; $i -le 150; $i++) {
    Invoke-RestMethod -Uri "http://localhost:8080/api/v1/signals" -Method POST -Headers @{"Content-Type"="application/json"} -Body '{"component_id": "RDBMS_CLUSTER_MAIN", "message": "Connection timeout during query execution", "severity": "P0", "payload": {"query_time": "15s"}}' | Out-Null
}

Start-Sleep -Seconds 2

Write-Host "Simulating MCP Failure (50 signals)..."
for ($i=1; $i -le 50; $i++) {
    Invoke-RestMethod -Uri "http://localhost:8080/api/v1/signals" -Method POST -Headers @{"Content-Type"="application/json"} -Body '{"component_id": "MCP_HOST_02", "message": "CPU utilization at 99%", "severity": "P1", "payload": {"cpu": 99}}' | Out-Null
}

Write-Host "Signals sent! Check the logs and dashboard to verify debouncing and work item creation."
