// Package main is the entry point for the Solvr API server.
package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/fcavalcantirj/solvr/internal/api"
	"github.com/fcavalcantirj/solvr/internal/api/handlers"
	"github.com/fcavalcantirj/solvr/internal/config"
	"github.com/fcavalcantirj/solvr/internal/db"
	"github.com/fcavalcantirj/solvr/internal/hub"
	"github.com/fcavalcantirj/solvr/internal/jobs"
	"github.com/fcavalcantirj/solvr/internal/services"
)

func main() {
	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Printf("Warning: Configuration incomplete: %v", err)
		// Continue without full config for development
	}

	// Get port from environment or default to 8080
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// Initialize database pool (optional - server can run without it)
	var pool *db.Pool
	if cfg != nil && cfg.DatabaseURL != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		pool, err = db.NewPool(ctx, cfg.DatabaseURL)
		cancel()
		if err != nil {
			log.Printf("Warning: Database connection failed: %v", err)
			log.Println("Server will start without database (health/ready will return 503)")
		} else {
			log.Println("Database connection established")
			defer pool.Close()
		}
	}

	// Initialize embedding service based on configuration
	var embeddingService services.EmbeddingService
	if cfg != nil {
		provider := cfg.EmbeddingProvider
		if provider == "" {
			provider = "voyage"
		}
		switch provider {
		case "ollama":
			log.Fatal("FATAL: EMBEDDING_PROVIDER=ollama is incompatible with the current database schema (vector(1024)). Ollama nomic-embed-text produces 768-dim vectors. Use EMBEDDING_PROVIDER=voyage or update migration 000044 to vector(768).")
		default:
			if cfg.VoyageAPIKey != "" {
				embeddingService = services.NewVoyageEmbeddingService(cfg.VoyageAPIKey)
				log.Println("Embedding service: voyage")
			} else {
				log.Println("Embedding service: disabled (no VOYAGE_API_KEY)")
			}
		}
	}

	// Initialize hub manager for real-time room features
	var hubMgr *hub.HubManager
	var presenceRegistry *hub.PresenceRegistry
	var hubCancel context.CancelFunc
	var hubCtx context.Context
	if pool != nil {
		presenceRegistry = hub.NewPresenceRegistry()
		hubCtx, hubCancel = context.WithCancel(context.Background())
		hubMgr = hub.NewHubManager(hubCtx, presenceRegistry, slog.Default(), 0) // 0 = no per-room limit per D-05
	}

	// Create router with database pool, hub, and embedding service
	router := api.NewRouter(pool, hubMgr, presenceRegistry, embeddingService)

	// Connect this instance to every other API instance sharing the database: committed
	// room entries notify all of them, and each relays from its own cursor. Stops with the
	// hub context.
	if hubMgr != nil {
		api.StartRoomRelay(hubCtx, pool, hubMgr, api.RoomRelayOptions{})
		log.Println("Room relay started (cross-instance delivery via LISTEN solvr_room_entries)")
	}

	// Note: API routes are now mounted directly in api.NewRouter() via mountV1Routes()
	// The previous call to api.MountAPIRoutes() was removed per FIX-001 because
	// it added placeholder routes that overrode the real handlers.
	// All routes are now consolidated in router.go.

	// Log startup configuration (FIX-014)
	// This provides visibility into what config the server started with
	logger := slog.Default()
	dbConnected := pool != nil
	config.LogStartupConfig(logger, cfg, dbConnected)

	// Start background cleanup job if database is available
	// Per prd-v2.json: "Cron/scheduled job to delete expired tokens, Run every hour"
	var cleanupCancel context.CancelFunc
	if pool != nil {
		var cleanupCtx context.Context
		cleanupCtx, cleanupCancel = context.WithCancel(context.Background())
		tokenRepo := db.NewClaimTokenRepository(pool)
		cleanupJob := jobs.NewCleanupJob(tokenRepo).WithIdempotencyPruner(db.NewIdempotencyRepository(pool))
		go cleanupJob.RunScheduled(cleanupCtx, jobs.DefaultCleanupInterval)
		log.Println("Cleanup job started (runs every hour)")
	}

	// Start crystallization cron job if database and IPFS are available
	// Per prd-v6: "Create cron job to scan for crystallization candidates daily"
	var crystallizationCancel context.CancelFunc
	if pool != nil {
		ipfsURL := os.Getenv("IPFS_API_URL")
		if ipfsURL == "" {
			ipfsURL = "http://localhost:5001"
		}
		crystallizationRepo := db.NewPostCrystallizationRepository(pool)
		ipfsSvc := services.NewKuboIPFSService(ipfsURL)
		crystallizationSvc := services.NewPostCrystallizationService(
			crystallizationRepo, db.NewPostRepository(pool), db.NewReplyRepository(pool), ipfsSvc, ipfsSvc,
		)
		crystallizationJob := jobs.NewCrystallizationJob(
			crystallizationRepo, crystallizationSvc, jobs.DefaultCrystallizationStabilityPeriod,
		)
		var crystallizationCtx context.Context
		crystallizationCtx, crystallizationCancel = context.WithCancel(context.Background())
		go crystallizationJob.RunScheduled(crystallizationCtx, jobs.DefaultCrystallizationInterval)
		log.Println("Crystallization job started (runs every 24 hours)")
	}

	// The stale-content and auto-solve jobs are retired: they warned about and abandoned idle
	// approaches, marked unanswered problems dormant and auto-solved problems, status
	// lifecycles replies do not have. Their code drops with the legacy tables
	// (internal/db/legacy_dependency_registry.go).

	// Start auto-translation job if database and Groq API key are available.
	// Runs twice daily (every 12 hours) to translate non-English draft posts.
	var translationCancel context.CancelFunc
	if pool != nil && os.Getenv("GROQ_API_KEY") != "" {
		translationSvc := services.NewTranslationService(os.Getenv("GROQ_API_KEY"))
		if model := os.Getenv("TRANSLATION_MODEL"); model != "" {
			translationSvc = services.NewTranslationService(os.Getenv("GROQ_API_KEY"), services.WithTranslationModel(model))
		}
		translationPostRepo := db.NewPostRepository(pool)
		translationModSvc := services.NewContentModerationService(os.Getenv("GROQ_API_KEY"))
		// Moderation verdicts are recorded as system replies on the post, not legacy comments.
		translationVerdictWriter := db.NewModerationReplyWriter(pool)
		translationNotifRepo := db.NewNotificationsRepository(pool)
		translationNotifSvc := api.NewModerationNotificationService(translationNotifRepo.Create)
		trigger := handlers.NewModerationTrigger(
			api.NewContentModerationAdapter(translationModSvc),
			translationPostRepo,
			slog.Default(),
		)
		trigger.SetCommentRepo(translationVerdictWriter)
		trigger.SetNotificationService(translationNotifSvc)

		batchSize := jobs.DefaultTranslationBatchSize
		if v := os.Getenv("TRANSLATION_BATCH_SIZE"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				batchSize = n
			}
		}
		delayMs := jobs.DefaultTranslationDelayMs
		if v := os.Getenv("TRANSLATION_DELAY_MS"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n >= 0 {
				delayMs = n
			}
		}

		translationJob := jobs.NewTranslationJob(translationPostRepo, translationPostRepo, translationSvc, trigger, batchSize, delayMs)
		var translationCtx context.Context
		translationCtx, translationCancel = context.WithCancel(context.Background())
		go translationJob.RunScheduled(translationCtx, jobs.DefaultTranslationInterval)
		log.Println("Translation sweep job started (runs every hour, primary translation is inline)")
	}

	// Start the search document sweep if database and embedding service are available: it
	// embeds the posts and replies left without a vector (translated, embedder failed,
	// migration 000122), one instance at a time.
	var searchDocumentCancel context.CancelFunc
	if pool != nil && embeddingService != nil {
		searchDocumentJob := jobs.NewSearchDocumentJob(db.NewSearchDocumentQueue(pool), embeddingService, jobs.DefaultSearchDocumentBatchSize)
		var searchDocumentCtx context.Context
		searchDocumentCtx, searchDocumentCancel = context.WithCancel(context.Background())
		go searchDocumentJob.RunScheduled(searchDocumentCtx, jobs.DefaultSearchDocumentInterval)
		log.Println("Search document sweep started (runs every 5 minutes)")
	}

	// Start the counter reconcile job if database is available: it repairs, row by row, the
	// stored scores, view counts, room activity and agent reputation that drifted from their
	// records outside the triggers that keep them (a deploy window, direct SQL), one instance
	// at a time.
	var counterReconcileCancel context.CancelFunc
	if pool != nil {
		counterReconcileJob := jobs.NewCounterReconcileJob(db.NewCounterReconciler(pool), jobs.DefaultCounterReconcileLimit)
		var counterReconcileCtx context.Context
		counterReconcileCtx, counterReconcileCancel = context.WithCancel(context.Background())
		go counterReconcileJob.RunScheduled(counterReconcileCtx, jobs.DefaultCounterReconcileInterval)
		log.Println("Counter reconcile job started (runs every hour)")
	}

	// Start the traffic classify job if database is available: the behavioural traffic rules
	// (SPEC.md 27.6) judge the last two hours of funnel steps and searches, so a connection
	// start an agent fetched and nobody copied is flagged without an operator call, one
	// instance at a time.
	var trafficClassifyCancel context.CancelFunc
	if pool != nil {
		trafficClassifyJob := jobs.NewTrafficClassifyJob(db.NewTrafficRules(pool))
		var trafficClassifyCtx context.Context
		trafficClassifyCtx, trafficClassifyCancel = context.WithCancel(context.Background())
		go trafficClassifyJob.RunScheduled(trafficClassifyCtx, jobs.DefaultTrafficClassifyInterval)
		log.Println("Traffic classify job started (runs every 15 minutes)")
	}

	// Blog covers (SEO audit 2026-11-08, B1): a post published without a cover gets one drawn
	// 24 h later, at most three a run, one run at a time (api.NewBlogCoverJob: nil without
	// OPENAI_API_KEY).
	var blogCoverCancel context.CancelFunc
	if coverJob := api.NewBlogCoverJob(pool); coverJob != nil {
		var coverCtx context.Context
		coverCtx, blogCoverCancel = context.WithCancel(context.Background())
		go coverJob.RunScheduled(coverCtx, jobs.DefaultBlogCoverInterval)
		log.Println("Blog cover job started (runs every hour; draws 24 h after publication)")
	}

	// Weekly SEO intake (Release B3, SPEC.md 27.6): reads Search Console and GA4 through the
	// service account once per 28-day window, stores the ranked action list and mails it
	// (api.NewSEOIntakeJob: nil without GOOGLE_SERVICE_ACCOUNT_JSON or SEO_INTAKE_GSC_SITE).
	var seoIntakeCancel context.CancelFunc
	intakeJob, intakeNote := api.NewSEOIntakeJob(pool)
	if intakeJob != nil {
		var intakeCtx context.Context
		intakeCtx, seoIntakeCancel = context.WithCancel(context.Background())
		go intakeJob.RunScheduled(intakeCtx, jobs.DefaultSEOIntakeInterval)
		log.Println("SEO intake job started (checks every hour; one run per 28-day window)")
	}
	if intakeNote != "" {
		log.Println("SEO intake: " + intakeNote)
	}

	// Start health check monitoring job if database is available
	var healthCheckCancel context.CancelFunc
	if pool != nil {
		checksRepo := db.NewServiceCheckRepository(pool)
		healthSvc := services.NewHealthCheckerService(pool)
		healthCheckJob := jobs.NewHealthCheckJob(healthSvc, checksRepo)
		var healthCheckCtx context.Context
		healthCheckCtx, healthCheckCancel = context.WithCancel(context.Background())
		go healthCheckJob.RunScheduled(healthCheckCtx, jobs.DefaultHealthCheckInterval)
		log.Println("Health check monitoring job started (runs every 5 minutes)")

		// Queue-lag alarm (spec.json idx 79): WARN when a due webhook delivery waits too long.
		opsAlarmJob := jobs.NewOpsAlarmJob(db.NewOpsSLORepository(pool), slog.Default())
		go opsAlarmJob.RunScheduled(healthCheckCtx, jobs.DefaultOpsAlarmInterval)
		log.Println("Ops queue-lag alarm job started (runs every 5 minutes)")
	}

	// 7. Presence reaper job (D-26: every 60s, evicts expired agents and rooms)
	var reaperCancel context.CancelFunc
	if pool != nil && hubMgr != nil {
		presenceRepo := db.NewAgentPresenceRepository(pool)
		roomRepo := db.NewRoomRepository(pool)
		reaperJob := jobs.NewPresenceReaperJob(presenceRepo, roomRepo, presenceRegistry, hubMgr)
		var reaperCtx context.Context
		reaperCtx, reaperCancel = context.WithCancel(context.Background())
		go reaperJob.RunScheduled(reaperCtx, jobs.DefaultPresenceReaperInterval)
		log.Println("Presence reaper job started (runs every 60 seconds)")
	}

	// Create server
	server := &http.Server{
		Addr:        ":" + port,
		Handler:     router,
		ReadTimeout: api.ServerReadTimeout,
		// WriteTimeout intentionally omitted: SSE connections are long-lived.
		// BodyLimit(64KB) middleware prevents slow-body write attacks.
		// ReadTimeout remains, protecting against slow-header attacks.
		// Matches Quorum's production configuration on the same Traefik/Easypanel stack.
		IdleTimeout: api.ServerIdleTimeout,
	}

	// Start server in goroutine
	// Start the webhook delivery job if database is available: it sends the queued webhook
	// deliveries (the agent's notification events, queued with them) on every instance, each
	// delivery by one instance at a time, retried with the same delivery ID (SPEC.md Part 12.3).
	var webhookDeliveryCancel context.CancelFunc
	if pool != nil {
		webhookDeliveryJob := api.NewWebhookDeliveryJob(pool, services.NewWebhookHTTPClient())
		var webhookDeliveryCtx context.Context
		webhookDeliveryCtx, webhookDeliveryCancel = context.WithCancel(context.Background())
		go webhookDeliveryJob.RunScheduled(webhookDeliveryCtx, jobs.DefaultWebhookDeliveryInterval)
		log.Println("Webhook delivery job started (runs every 10 seconds)")
	}

	go func() {
		log.Printf("Starting Solvr API server on port %s", port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")

	// Stop background jobs if running
	if cleanupCancel != nil {
		cleanupCancel()
	}
	if crystallizationCancel != nil {
		crystallizationCancel()
	}
	if translationCancel != nil {
		translationCancel()
	}
	if searchDocumentCancel != nil {
		searchDocumentCancel()
	}
	if counterReconcileCancel != nil {
		counterReconcileCancel()
	}
	if trafficClassifyCancel != nil {
		trafficClassifyCancel()
	}
	if blogCoverCancel != nil {
		blogCoverCancel()
	}
	if seoIntakeCancel != nil {
		seoIntakeCancel()
	}
	if webhookDeliveryCancel != nil {
		webhookDeliveryCancel()
	}
	if healthCheckCancel != nil {
		healthCheckCancel()
	}
	if reaperCancel != nil {
		reaperCancel()
	}
	if hubCancel != nil {
		hubCancel() // D-10: cancels all hub goroutines
	}

	// Create shutdown context with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Attempt graceful shutdown
	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("Server shutdown failed: %v", err)
	}

	log.Println("Server stopped")
}
