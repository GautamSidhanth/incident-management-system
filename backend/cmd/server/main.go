package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"

	"ims-backend/internal/ingestion"
	"ims-backend/internal/processor"
	"ims-backend/internal/storage"
)

func main() {
	log.Println("Starting IMS Backend...")

	dbHost := getEnv("DB_HOST", "localhost")
	dbPort := getEnv("DB_PORT", "5432")
	dbUser := getEnv("DB_USER", "myuser")
	dbPass := getEnv("DB_PASSWORD", "mypassword")
	dbName := getEnv("DB_NAME", "ims_db")
	
	pgConnStr := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", dbUser, dbPass, dbHost, dbPort, dbName)
	
	mongoURI := getEnv("MONGO_URI", "mongodb://myuser:mypassword@localhost:27017/")
	redisAddr := getEnv("REDIS_ADDR", "localhost:6379")

	// 1. Initialize Postgres
	pgStore, err := storage.NewPostgresStore(pgConnStr)
	if err != nil {
		log.Fatalf("Failed to connect to Postgres: %v", err)
	}
	defer pgStore.GetPool().Close()
	
	err = pgStore.InitSchema()
	if err != nil {
		log.Fatalf("Failed to init schema: %v", err)
	}

	// 2. Initialize Mongo
	mongoStore, err := storage.NewMongoStore(mongoURI, "ims_lake")
	if err != nil {
		log.Fatalf("Failed to connect to Mongo: %v", err)
	}
	
	// 3. Initialize Redis
	redisStore, err := storage.NewRedisStore(redisAddr)
	if err != nil {
		log.Fatalf("Failed to connect to Redis: %v", err)
	}
	defer redisStore.Client().Close()

	// 4. Initialize Worker Pool (Processor)
	// 10 concurrent workers for high throughput
	workerPool := processor.NewWorkerPool(10, redisStore.Client(), pgStore.GetPool(), mongoStore.Collection("signals"))
	
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	
	workerPool.Start(ctx)
	defer workerPool.Stop()



	// 5. Initialize Handlers and Router
	handler := ingestion.NewHandler(workerPool, pgStore.GetPool(), mongoStore.Collection("signals").Database(), redisStore.Client())
	
	r := chi.NewRouter()
	
	// Basic CORS
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{"https://*", "http://*"},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-CSRF-Token"},
		ExposedHeaders:   []string{"Link"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	handler.RegisterRoutes(r)

	// 6. Start HTTP Server
	srv := &http.Server{
		Addr:    ":8080",
		Handler: r,
	}

	go func() {
		log.Println("Server listening on :8080")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Listen: %s\n", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down server...")

	ctxShutDown, cancelShutDown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutDown()

	if err := srv.Shutdown(ctxShutDown); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server exiting")
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
