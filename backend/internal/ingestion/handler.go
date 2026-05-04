package ingestion

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"ims-backend/internal/domain"
	"ims-backend/internal/processor"
)

type Handler struct {
	workerPool  *processor.WorkerPool
	pgPool      *pgxpool.Pool
	mongoDB     *mongo.Database
	redisClient *redis.Client
}

func NewHandler(wp *processor.WorkerPool, pg *pgxpool.Pool, mdb *mongo.Database, rdb *redis.Client) *Handler {
	return &Handler{
		workerPool:  wp,
		pgPool:      pg,
		mongoDB:     mdb,
		redisClient: rdb,
	}
}

// Simple IP-based rate limiter
var rateLimiter = sync.Map{}

func (h *Handler) RateLimitMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := r.RemoteAddr
		now := time.Now().Unix()

		val, _ := rateLimiter.LoadOrStore(ip, []int64{})
		timestamps := val.([]int64)

		// Filter timestamps older than 1 second
		var recent []int64
		for _, t := range timestamps {
			if now-t < 1 {
				recent = append(recent, t)
			}
		}

		if len(recent) > 10000 { // 10k requests/sec per IP max
			http.Error(w, "Rate Limit Exceeded", http.StatusTooManyRequests)
			return
		}

		recent = append(recent, now)
		rateLimiter.Store(ip, recent)

		next.ServeHTTP(w, r)
	})
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Get("/health", h.HealthCheck)
	
	// Apply rate limiter to ingestion API
	r.With(h.RateLimitMiddleware).Post("/api/v1/signals", h.IngestSignal)
	
	// Dashboard APIs
	r.Get("/api/v1/incidents", h.GetActiveIncidents)
	r.Get("/api/v1/incidents/{id}", h.GetIncidentDetails)
	r.Post("/api/v1/incidents/{id}/transition", h.TransitionIncident)
}

func (h *Handler) HealthCheck(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

func (h *Handler) IngestSignal(w http.ResponseWriter, r *http.Request) {
	var sig domain.Signal
	if err := json.NewDecoder(r.Body).Decode(&sig); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	sig.Timestamp = time.Now()

	// Push to async channel
	select {
	case h.workerPool.SignalChan <- &sig:
		w.WriteHeader(http.StatusAccepted)
		w.Write([]byte(`{"status":"accepted"}`))
	default:
		// Channel is full, return 429 Too Many Requests or 503
		http.Error(w, "Service Unavailable: Ingestion Queue Full", http.StatusServiceUnavailable)
	}
}

func (h *Handler) GetActiveIncidents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	
	// 1. Try to fetch from Redis Hot-Path Cache
	val, err := h.redisClient.Get(ctx, "dashboard:active_incidents").Result()
	if err == nil {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(val))
		return
	}

	// 2. Fallback to PostgreSQL
	rows, err := h.pgPool.Query(ctx, "SELECT id, component_id, state, severity, created_at FROM work_items WHERE state != $1 ORDER BY created_at DESC", domain.StateClosed)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	var incidents []domain.WorkItem
	for rows.Next() {
		var wi domain.WorkItem
		if err := rows.Scan(&wi.ID, &wi.ComponentID, &wi.State, &wi.Severity, &wi.CreatedAt); err == nil {
			incidents = append(incidents, wi)
		}
	}
	
	if incidents == nil {
		incidents = []domain.WorkItem{}
	}
	json.NewEncoder(w).Encode(incidents)
}

func (h *Handler) GetIncidentDetails(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	ctx := r.Context()

	var wi domain.WorkItem
	err := h.pgPool.QueryRow(ctx, "SELECT id, component_id, state, severity, created_at FROM work_items WHERE id=$1", id).
		Scan(&wi.ID, &wi.ComponentID, &wi.State, &wi.Severity, &wi.CreatedAt)
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}

	if wi.State == domain.StateClosed {
		var rca domain.RCA
		err := h.pgPool.QueryRow(ctx, "SELECT id, work_item_id, category, fix_applied, prevention_steps, incident_start, incident_end, mttr_minutes FROM rcas WHERE work_item_id=$1", wi.ID).
			Scan(&rca.ID, &rca.WorkItemID, &rca.Category, &rca.FixApplied, &rca.PreventionSteps, &rca.IncidentStart, &rca.IncidentEnd, &rca.MTTRMinutes)
		if err == nil {
			wi.RCA = &rca
		}
	}

	// Fetch raw signals from Mongo
	coll := h.mongoDB.Collection("signals")
	opts := options.Find().SetSort(bson.D{{Key: "timestamp", Value: -1}}).SetLimit(100)
	cursor, err := coll.Find(ctx, bson.M{"component_id": wi.ComponentID}, opts)
	
	var signals []domain.Signal
	if err == nil {
		cursor.All(ctx, &signals)
	}
	if signals == nil {
		signals = []domain.Signal{}
	}

	// For simplicity, returning a combined object
	resp := map[string]interface{}{
		"work_item": wi,
		"signals":   signals,
	}
	json.NewEncoder(w).Encode(resp)
}

type TransitionRequest struct {
	State string      `json:"state"`
	RCA   *domain.RCA `json:"rca"`
}

func (h *Handler) TransitionIncident(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	ctx := r.Context()

	var req TransitionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// 1. Get current state
	var wi domain.WorkItem
	err := h.pgPool.QueryRow(ctx, "SELECT id, component_id, state FROM work_items WHERE id=$1", id).
		Scan(&wi.ID, &wi.ComponentID, &wi.State)
	if err != nil {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}

	// 2. State transition validation
	err = domain.TransitionWorkItem(&wi, req.State, req.RCA)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}

	// 3. Update DB
	tx, err := h.pgPool.Begin(ctx)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, "UPDATE work_items SET state=$1, updated_at=NOW() WHERE id=$2", wi.State, wi.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if wi.State == domain.StateClosed && wi.RCA != nil {
		_, err = tx.Exec(ctx, `
			INSERT INTO rcas (work_item_id, category, fix_applied, prevention_steps, incident_start, incident_end, mttr_minutes)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, wi.ID, wi.RCA.Category, wi.RCA.FixApplied, wi.RCA.PreventionSteps, wi.RCA.IncidentStart, wi.RCA.IncidentEnd, wi.RCA.MTTRMinutes)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}

	tx.Commit(ctx)

	// Trigger async cache update
	go h.workerPool.UpdateDashboardCache(context.Background())

	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"success"}`))
}
