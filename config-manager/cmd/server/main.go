package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"config-manager/internal/cleanup"
	"config-manager/internal/config"
	"config-manager/internal/middleware"
	"config-manager/pkg/response"
)

const (
	serverPort      = ":8080"
	adminKey        = "secret"
	snapshotFile    = "config_snapshot.json"
	shutdownTimeout = 5 * time.Second
	serverVersion   = "1.0.0"
)

func main() {
	logger := log.New(os.Stdout, "[config-manager] ", log.LstdFlags|log.Lshortfile)
	logger.Println("Starting Config Manager Service...")

	store := config.NewStore(adminKey)

	loadSnapshot(store, logger)

	snapshotMgr := config.NewSnapshotManager(store, snapshotFile)

	versionCleaner := cleanup.NewVersionCleaner(store)
	versionCleaner.SetOnCleanup(func(trimmed, totalConfigs int) {
		logger.Printf("Cleanup completed: trimmed=%d versions, configs=%d", trimmed, totalConfigs)
		if err := snapshotMgr.Save(); err != nil {
			logger.Printf("Failed to save snapshot after cleanup: %v", err)
		}
	})
	versionCleaner.Start()

	snapshotMgr.Start()

	handler := config.NewHandler(store, snapshotMgr)

	requestLogger := middleware.NewRequestLoggerMiddleware()
	corsMiddleware := middleware.NewCORSMiddleware("*")

	router := config.NewRouterWithMiddleware(
		handler,
		requestLogger.LogRequest,
		corsMiddleware.CORS,
	)

	server := &http.Server{
		Addr:         serverPort,
		Handler:      router,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		logger.Printf("Server listening on %s", serverPort)
		logger.Printf("Admin key required for destructive operations")
		logger.Println("Press Ctrl+C to stop the server")

		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatalf("Server failed: %v", err)
		}
	}()

	<-stop

	logger.Println("Shutting down server...")
	logger.Println("Stopping version cleaner...")
	versionCleaner.Stop()

	logger.Println("Stopping snapshot manager...")
	snapshotMgr.Stop()

	logger.Println("Saving final snapshot...")
	if err := snapshotMgr.Save(); err != nil {
		logger.Printf("Failed to save final snapshot: %v", err)
	} else {
		logger.Println("Final snapshot saved successfully")
	}

	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	logger.Println("Shutting down HTTP server...")
	if err := server.Shutdown(ctx); err != nil {
		logger.Printf("Server forced shutdown: %v", err)
	}

	logger.Println("Server stopped gracefully")
	logger.Printf("Final config count: %d", store.Count())
}

func loadSnapshot(store *config.Store, logger *log.Logger) {
	if _, err := os.Stat(snapshotFile); os.IsNotExist(err) {
		logger.Println("No snapshot file found, starting with empty store")
		seedDemoData(store)
		return
	}

	logger.Println("Loading snapshot from file...")
	data, err := os.ReadFile(snapshotFile)
	if err != nil {
		logger.Printf("Failed to read snapshot file: %v", err)
		seedDemoData(store)
		return
	}

	var snapshot config.SnapshotData
	if err := json.Unmarshal(data, &snapshot); err != nil {
		logger.Printf("Failed to parse snapshot file: %v", err)
		seedDemoData(store)
		return
	}

	store.ImportSnapshot(&snapshot)
	logger.Printf("Loaded %d configs from snapshot", len(snapshot.Configs))
}

func seedDemoData(store *config.Store) {
	logger := log.New(os.Stdout, "[seed] ", log.LstdFlags)

	demoConfigs := []struct {
		Key         string
		Value       string
		Tag         string
		Description string
	}{
		{"db.host", "localhost", "prod", "Database host"},
		{"db.port", "5432", "prod", "Database port"},
		{"db.user", "admin", "prod", "Database user"},
		{"db.timeout", "30s", "prod", "Database connection timeout"},
		{"db.max_connections", "100", "prod", "Max database connections"},
		{"redis.host", "localhost", "prod", "Redis host"},
		{"redis.port", "6379", "prod", "Redis port"},
		{"cache.ttl", "3600", "prod", "Cache TTL in seconds"},
		{"feature.new_ui", "true", "prod", "Enable new UI"},
		{"feature.analytics", "true", "prod", "Enable analytics"},
		{"rate_limit.max", "1000", "prod", "Rate limit max requests"},
		{"rate_limit.window", "60", "prod", "Rate limit window seconds"},
	}

	for _, cfg := range demoConfigs {
		entry, err := store.Set(cfg.Key, cfg.Tag, cfg.Value, cfg.Description)
		if err != nil {
			logger.Printf("Failed to seed %s: %v", cfg.Key, err)
			continue
		}
		logger.Printf("Seeded: %s (version %d)", entry.Key, entry.Version)
	}

	logger.Printf("Seeded %d demo configs", len(demoConfigs))
}

func init() {
	http.HandleFunc("/version", func(w http.ResponseWriter, r *http.Request) {
		response.WriteSuccess(w, map[string]string{
			"version": serverVersion,
		})
	})
}
