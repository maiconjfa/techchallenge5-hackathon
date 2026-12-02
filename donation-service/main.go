package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"donation-service/internal/event"
	"donation-service/internal/obs"
	"donation-service/internal/store"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	_ "github.com/jackc/pgx/v4/stdlib"
	"github.com/joho/godotenv"
)

func main() {
	_ = godotenv.Load()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	port := envString("PORT", "8082")
	serviceName := envString("OTEL_SERVICE_NAME", "donation-service")

	shutdownTracing, err := obs.InitTracing(ctx, serviceName)
	if err != nil {
		log.Printf("Tracing desativado: %v", err)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdownTracing(shutdownCtx)
	}()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("DATABASE_URL é obrigatória")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		log.Fatalf("Erro ao abrir conexao com o banco: %v", err)
	}
	db.SetMaxOpenConns(envInt("DB_MAX_OPEN_CONNS", 20))
	db.SetMaxIdleConns(envInt("DB_MAX_IDLE_CONNS", 10))
	db.SetConnMaxLifetime(30 * time.Minute)

	pingCtx, cancelPing := context.WithTimeout(ctx, 5*time.Second)
	defer cancelPing()
	if err := db.PingContext(pingCtx); err != nil {
		log.Fatalf("Erro ao conectar ao banco de dados: %v", err)
	}
	log.Println("Conectado ao PostgreSQL (donation-service).")

	var publisher event.Publisher
	queueURL := os.Getenv("AWS_SQS_URL")
	region := envString("AWS_REGION", "us-east-1")
	if queueURL != "" {
		cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(region))
		if err != nil {
			log.Printf("Falha ao carregar a configuracao da AWS (SQS desativado): %v", err)
		} else {
			sqsClient := sqs.NewFromConfig(cfg, endpointOption(os.Getenv("AWS_ENDPOINT_URL")))
			publisher = event.NewSQSPublisher(sqsClient, queueURL)
			log.Println("Integração com AWS SQS ativada (outbox).")
		}
	}

	app := NewApp(store.New(db), publisher)
	app.MaxAttempts = envInt("OUTBOX_MAX_ATTEMPTS", 10)
	app.OutboxBatch = envInt("OUTBOX_BATCH", 20)
	app.PublishTimeout = envDuration("OUTBOX_PUBLISH_TIMEOUT", 3*time.Second)
	app.OutboxClaimTTL = envDuration("OUTBOX_CLAIM_TTL", 2*time.Minute)

	go app.RunOutboxPublisher(ctx, envDuration("OUTBOX_POLL_INTERVAL", 5*time.Second))

	mux := http.NewServeMux()
	mux.HandleFunc("/health", app.HealthHandler)
	mux.HandleFunc("/ready", app.ReadyHandler)
	mux.HandleFunc("/metrics", obs.MetricsHandler)
	mux.HandleFunc("/donations", app.DonationHandler)

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           obs.Wrap(mux, serviceName),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("%s rodando na porta %s", serviceName, port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Erro no servidor HTTP: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Encerrando donation-service...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("Falha no shutdown: %v", err)
	}
	if err := db.Close(); err != nil {
		log.Printf("Falha ao fechar o banco: %v", err)
	}
}

func envString(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		log.Printf("Valor invalido para %s (%q); usando %d", key, value, fallback)
		return fallback
	}
	return parsed
}

func envDuration(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		log.Printf("Valor invalido para %s (%q); usando %s", key, value, fallback)
		return fallback
	}
	return parsed
}

// endpointOption permite apontar o SDK para LocalStack/emulador local.
func endpointOption(endpoint string) func(*sqs.Options) {
	return func(options *sqs.Options) {
		if endpoint != "" {
			options.BaseEndpoint = aws.String(endpoint)
		}
	}
}
