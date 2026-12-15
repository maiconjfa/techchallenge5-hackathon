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

	serviceName := envString("OTEL_SERVICE_NAME", "donation-worker")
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
	queueURL := os.Getenv("AWS_SQS_URL")
	if queueURL == "" {
		log.Fatal("AWS_SQS_URL é obrigatória")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		log.Fatalf("Erro ao abrir conexao com o banco: %v", err)
	}
	db.SetMaxOpenConns(envInt("DB_MAX_OPEN_CONNS", 10))
	db.SetMaxIdleConns(envInt("DB_MAX_IDLE_CONNS", 5))
	db.SetConnMaxLifetime(30 * time.Minute)

	pingCtx, cancelPing := context.WithTimeout(ctx, 5*time.Second)
	defer cancelPing()
	if err := db.PingContext(pingCtx); err != nil {
		log.Fatalf("Erro ao conectar ao banco de dados: %v", err)
	}

	region := envString("AWS_REGION", "us-east-1")
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(region))
	if err != nil {
		log.Fatalf("Erro ao carregar configuracao AWS: %v", err)
	}

	sqsClient := sqs.NewFromConfig(cfg)
	if endpoint := os.Getenv("AWS_ENDPOINT_URL"); endpoint != "" {
		sqsClient = sqs.NewFromConfig(cfg, func(options *sqs.Options) {
			options.BaseEndpoint = aws.String(endpoint)
		})
	}

	processor := NewProcessor(store.New(db), sqsClient, queueURL, os.Getenv("AWS_SQS_DLQ_URL"))
	// Limites da API ReceiveMessage do SQS: 1-10 mensagens e 0-20 s de long polling.
	processor.MaxMessages = envInt32InRange("WORKER_MAX_MESSAGES", 10, 1, 10)
	processor.WaitSeconds = envInt32InRange("WORKER_WAIT_SECONDS", 20, 0, 20)

	go processor.Run(ctx)
	go processor.RunDLQ(ctx)

	port := envString("WORKER_PORT", "8090")
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","service":"donation-worker"}`))
	})
	mux.HandleFunc("/ready", func(w http.ResponseWriter, r *http.Request) {
		checkCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		w.Header().Set("Content-Type", "application/json")
		if err := db.PingContext(checkCtx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"unavailable"}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":"ready","service":"donation-worker"}`))
	})
	mux.HandleFunc("/metrics", obs.MetricsHandler)

	server := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Printf("%s rodando na porta %s", serviceName, port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Erro no servidor de saude: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Encerrando donation-worker...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
	_ = db.Close()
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
		return fallback
	}
	return parsed
}

// envInt32InRange le um inteiro do ambiente e o limita a [minValue, maxValue].
// Valores ausentes ou invalidos usam o fallback; a conversao para int32 so
// ocorre apos a checagem de faixa (evita overflow - gosec G115).
func envInt32InRange(key string, fallback, minValue, maxValue int32) int32 {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		return fallback
	}
	if parsed < int64(minValue) {
		return minValue
	}
	if parsed > int64(maxValue) {
		return maxValue
	}
	return int32(parsed)
}
