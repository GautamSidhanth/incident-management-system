package processor

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/mongo"
	"ims-backend/internal/domain"
)

type WorkerPool struct {
	SignalChan  chan *domain.Signal
	workers     int
	redisClient *redis.Client
	pgPool      *pgxpool.Pool
	mongoColl   *mongo.Collection
	wg          sync.WaitGroup
	processed   atomic.Uint64
}

func NewWorkerPool(workers int, redisClient *redis.Client, pgPool *pgxpool.Pool, mongoColl *mongo.Collection) *WorkerPool {
	return &WorkerPool{
		SignalChan:  make(chan *domain.Signal, 10000), // Buffer for bursts
		workers:     workers,
		redisClient: redisClient,
		pgPool:      pgPool,
		mongoColl:   mongoColl,
	}
}

func (p *WorkerPool) Start(ctx context.Context) {
	// Start metrics reporter
	p.wg.Add(1)
	go p.metricsReporter(ctx)

	for i := 0; i < p.workers; i++ {
		p.wg.Add(1)
		go p.worker(ctx, i)
	}
}

func (p *WorkerPool) Stop() {
	close(p.SignalChan)
	p.wg.Wait()
}

func (p *WorkerPool) metricsReporter(ctx context.Context) {
	defer p.wg.Done()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			count := p.processed.Swap(0)
			log.Printf("[METRICS] Throughput: %d signals/sec (Queue: %d/10000)\n", count/5, len(p.SignalChan))
		}
	}
}

func (p *WorkerPool) worker(ctx context.Context, id int) {
	defer p.wg.Done()
	// Batch processing for MongoDB
	var batch []interface{}
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case sig, ok := <-p.SignalChan:
			if !ok {
				// Flush remaining batch
				p.flushBatch(ctx, batch)
				return
			}
			
			batch = append(batch, sig)
			if len(batch) >= 100 {
				p.flushBatch(ctx, batch)
				batch = batch[:0]
			}

			// Process debounce logic
			err := p.processSignal(ctx, sig)
			if err != nil {
				log.Printf("Worker %d failed to process signal: %v\n", id, err)
			}
		case <-ticker.C:
			if len(batch) > 0 {
				p.flushBatch(ctx, batch)
				batch = batch[:0]
			}
		}
	}
}

func (p *WorkerPool) flushBatch(ctx context.Context, batch []interface{}) {
	if len(batch) == 0 {
		return
	}
	_, err := p.mongoColl.InsertMany(ctx, batch)
	if err != nil {
		log.Printf("Failed to insert batch into MongoDB: %v\n", err)
	}
}

func (p *WorkerPool) executeWithRetry(ctx context.Context, operation func() error) error {
	var err error
	for i := 0; i < 3; i++ {
		err = operation()
		if err == nil {
			return nil
		}
		time.Sleep(time.Duration(100*(i+1)) * time.Millisecond) // Exponential backoff
	}
	return fmt.Errorf("operation failed after 3 retries: %w", err)
}

func (p *WorkerPool) processSignal(ctx context.Context, sig *domain.Signal) error {
	// Increment metrics
	p.processed.Add(1)

	// 1. Debouncing Logic
	debounceKey := fmt.Sprintf("signal:%s", sig.ComponentID)
	val, err := p.redisClient.Get(ctx, debounceKey).Result()

	if err == redis.Nil {
		// No recent signal for this component, create new WorkItem
		
		// Create WorkItem in PostgreSQL with Retries
		var wiID int
		err = p.executeWithRetry(ctx, func() error {
			return p.pgPool.QueryRow(ctx, `
				INSERT INTO work_items (component_id, state, severity) 
				VALUES ($1, $2, $3) RETURNING id
			`, sig.ComponentID, domain.StateOpen, sig.Severity).Scan(&wiID)
		})

		if err != nil {
			return fmt.Errorf("failed to create work item: %w", err)
		}

		log.Printf("Created new WorkItem ID %d for Component %s\n", wiID, sig.ComponentID)

		// Set debounce key in Redis (10 seconds TTL)
		err = p.redisClient.Set(ctx, debounceKey, wiID, 10*time.Second).Err()
		if err != nil {
			log.Printf("Warning: Failed to set debounce key in redis: %v\n", err)
		}

		// Update Live Feed Cache
		p.UpdateDashboardCache(ctx)

		// Send Alert using Strategy Pattern
		alertCtx := domain.NewAlertContext(domain.GetAlertStrategyBySeverity(sig.Severity))
		alertCtx.Execute(sig)

	} else if err != nil {
		return fmt.Errorf("redis error during debounce check: %w", err)
	} else {
		// Signal debounced. Val is the WorkItem ID.
		log.Printf("Debounced signal for Component %s, linked to WorkItem %s\n", sig.ComponentID, val)
	}

	return nil
}

func (p *WorkerPool) UpdateDashboardCache(ctx context.Context) {
	// Fetch active incidents and update Redis cache for fast UI polling
	rows, err := p.pgPool.Query(ctx, "SELECT id, component_id, state, severity, created_at FROM work_items WHERE state != $1 ORDER BY created_at DESC", domain.StateClosed)
	if err != nil {
		return
	}
	defer rows.Close()

	var active []map[string]interface{}
	for rows.Next() {
		var id int
		var comp, state, sev string
		var created time.Time
		if err := rows.Scan(&id, &comp, &state, &sev, &created); err == nil {
			active = append(active, map[string]interface{}{
				"id":           id,
				"component_id": comp,
				"state":        state,
				"severity":     sev,
				"created_at":   created,
			})
		}
	}

	// Serialize and store in Redis Cache
	if data, err := json.Marshal(active); err == nil {
		p.redisClient.Set(ctx, "dashboard:active_incidents", data, 0) // No TTL, updated explicitly
	}
}
