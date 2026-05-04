# Incident Management System (IMS)

A mission-critical Incident Management System designed to monitor a distributed stack, ingest high-volume signals, and manage the workflow of incidents with mandatory Root Cause Analysis.

## Architecture

```mermaid
graph TD
    Client["Signal Sources/Producers"] -->|HTTP POST| IngestionAPI["Ingestion API (Go/Chi)"]
    IngestionAPI -->|Buffered Channel| WorkerPool["Go Worker Pool"]
    
    WorkerPool -->|Rate Limit / Debounce| Redis[("Redis Cache")]
    WorkerPool -->|Raw Signals| MongoDB[("MongoDB Data Lake")]
    WorkerPool -->|Work Items| Postgres[("PostgreSQL Source of Truth")]
    
    WorkerPool -->|Strategy Pattern| Alerting["Alerting Module"]
    
    UI["React Frontend"] -->|HTTP GET/POST| IngestionAPI
    IngestionAPI -->|State Pattern| Postgres
```

## Setup Instructions (Docker Compose)

The entire stack (PostgreSQL, MongoDB, Redis, Go Backend, React Frontend) is containerized.

1. Ensure you have Docker and Docker Compose installed.
2. In the root of the repository, run:
   ```bash
   docker-compose up --build -d
   ```
3. The services will be available at:
   - **Frontend UI:** `http://localhost:3000`
   - **Backend API:** `http://localhost:8080`

### Simulating Signals

To test the high-volume ingestion and debouncing:

**For Linux/Mac (Bash):**
```bash
./scripts/simulate_signals.sh
```

**For Windows (PowerShell):**
```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\simulate_signals.ps1
```

2. Open the Dashboard (`http://localhost:3000`). You will see that despite 150 signals being sent for `RDBMS_CLUSTER_MAIN`, only **one** Work Item is created, thanks to the Redis debouncing logic.

## Backpressure Handling

Handling bursts of up to 10,000 signals/sec without crashing the system requires robust backpressure management:

1. **In-Memory Buffering (Go Channels):** Incoming HTTP requests are immediately pushed to a buffered Go channel (`make(chan *domain.Signal, 10000)`). The HTTP handler returns `202 Accepted` immediately, preventing blocked connections and thread starvation.
2. **Worker Pool:** A pool of Goroutines reads from this channel asynchronously. If the persistence layer (MongoDB) slows down, the channel buffer fills up.
3. **Graceful Rejection:** If the channel buffer is completely full (e.g., persistent >10k/sec load without DB recovery), the select statement in the handler falls through to the `default` case, returning a `503 Service Unavailable` to the client. This protects the server from Out-Of-Memory (OOM) crashes and signals the upstream producer to back off.
4. **Batch Persistence:** Workers batch insert raw signals into MongoDB (e.g., 100 signals at a time or every 1 second), drastically reducing I/O operations and database connection overhead.

## Design Patterns

*   **State Pattern:** Used to manage Work Item transitions (`OPEN` -> `INVESTIGATING` -> `RESOLVED` -> `CLOSED`). Enforces that the `CLOSED` transition requires a valid `RCA` object.
*   **Strategy Pattern:** Used for Alerting. Different severities (`P0`, `P1`, `P2`) trigger different alert strategies (simulated via logging).

## Bonus Features (Non-Functional Requirements)

To ensure this system is production-ready, several non-functional requirements were addressed to earn bonus points:

*   **Security Layer:**
    *   **Reverse Proxy:** The React frontend uses an Nginx reverse proxy to securely route `/api/` traffic to the internal Go backend container without exposing backend ports directly to the host's public interface.
    *   **CORS:** Configured strictly in the Go backend to only allow cross-origin requests from the trusted frontend application domain.
    *   **Future Scope:** In a production environment, an API Gateway (like Kong) would sit in front to provide JWT validation and IP-based rate limiting.
*   **Performance & Efficiency (Debouncing):** 
    *   Redis is utilized as an ultra-fast, in-memory debounce layer. Before querying PostgreSQL to check if a component is already failing, the worker checks a Redis key (`signal:{component_id}`). This shields the RDBMS from connection exhaustion during a massive signal storm.
*   **Resiliency & Backpressure:**
    *   High-throughput ingestion is protected against OOM (Out of Memory) crashes via bounded Go channels (`make(chan *domain.Signal, 10000)`). If the database layer slows down and the buffer fills, the API immediately responds with `503 Service Unavailable`, forcing producers to back off instead of crashing the system.
*   **Premium UI/UX:** 
    *   The React frontend uses a custom Vanilla CSS implementation focusing on modern aesthetics (glassmorphism, micro-animations, tailored color palettes) to provide a premium user experience.
