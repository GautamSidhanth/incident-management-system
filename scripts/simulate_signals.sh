#!/bin/bash

echo "Starting high-volume signal simulation..."
echo "Target: http://localhost:8080/api/v1/signals"

# Simulate RDBMS Outage (Burst of 150 signals for the same component in 2 seconds)
echo "Simulating RDBMS Outage (150 signals)..."
for i in {1..150}
do
   curl -s -X POST http://localhost:8080/api/v1/signals \
     -H "Content-Type: application/json" \
     -d '{"component_id": "RDBMS_CLUSTER_MAIN", "message": "Connection timeout during query execution", "severity": "P0", "payload": {"query_time": "15s"}}' > /dev/null &
done

# Wait a bit
sleep 2

# Simulate MCP Failure (50 signals)
echo "Simulating MCP Failure (50 signals)..."
for i in {1..50}
do
   curl -s -X POST http://localhost:8080/api/v1/signals \
     -H "Content-Type: application/json" \
     -d '{"component_id": "MCP_HOST_02", "message": "CPU utilization at 99%", "severity": "P1", "payload": {"cpu": 99}}' > /dev/null &
done

echo "Signals sent! Check the logs and dashboard to verify debouncing and work item creation."
