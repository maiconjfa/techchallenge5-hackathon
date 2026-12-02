package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"donation-service/internal/event"
	"donation-service/internal/obs"
	"donation-service/internal/store"
)

// Repository abstrai a persistencia para permitir testes sem PostgreSQL.
type Repository interface {
	Ping(ctx context.Context) error
	CreateDonation(ctx context.Context, d *store.Donation, idempotencyKey string) (bool, store.OutboxItem, error)
	GetDonationByKey(ctx context.Context, key string, d *store.Donation) error
	ListDonations(ctx context.Context) ([]store.Donation, error)
	ClaimOutbox(ctx context.Context, limit int, ttl time.Duration) ([]store.OutboxItem, error)
	RecoverStaleOutbox(ctx context.Context) error
	MarkOutboxSent(ctx context.Context, id int64) error
	MarkOutboxFailure(ctx context.Context, id int64, attempts int, lastErr string, next time.Time, maxAttempts int) error
	PendingOutboxCount(ctx context.Context) (int64, error)
}

// App agrega as dependencias dos handlers HTTP.
type App struct {
	Repo           Repository
	Publisher      event.Publisher
	ServiceName    string
	MaxAttempts    int
	PublishTimeout time.Duration
	OutboxClaimTTL time.Duration
	OutboxBatch    int
	Now            func() time.Time
}

// NewApp monta a aplicacao com defaults seguros.
func NewApp(repo Repository, publisher event.Publisher) *App {
	return &App{
		Repo:           repo,
		Publisher:      publisher,
		ServiceName:    "donation-service",
		MaxAttempts:    10,
		PublishTimeout: 3 * time.Second,
		OutboxClaimTTL: 2 * time.Minute,
		OutboxBatch:    20,
		Now:            time.Now,
	}
}

// HealthHandler responde a liveness probe (processo vivo).
func (a *App) HealthHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": a.serviceName()})
}

// ReadyHandler responde a readiness probe (dependencias essenciais).
func (a *App) ReadyHandler(w http.ResponseWriter, r *http.Request) {
	if a.Repo == nil {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready", "service": a.serviceName()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.Repo.Ping(ctx); err != nil {
		log.Printf("readiness falhou: %v", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready", "service": a.serviceName()})
}

// DonationHandler atende GET/POST /donations.
func (a *App) DonationHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		a.createDonation(w, r)
	case http.MethodGet:
		a.listDonations(w, r)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Método não permitido"})
	}
}

func (a *App) createDonation(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)

	var d store.Donation
	if err := decoder.Decode(&d); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Payload inválido"})
		return
	}
	if err := validateDonation(d); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" {
		key = strings.TrimSpace(d.IdempotencyKey)
	}
	if len(key) > 128 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Idempotency-Key deve ter no máximo 128 caracteres"})
		return
	}

	d.Status = "APPROVED" // Simulação de gateway de pagamento

	if a.Repo == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Persistência indisponível"})
		return
	}

	created, item, err := a.Repo.CreateDonation(r.Context(), &d, key)
	if err != nil {
		log.Printf("Erro ao salvar doação: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Erro interno"})
		return
	}

	if !created {
		// Replay idempotente: a mesma Idempotency-Key já gerou esta doação.
		w.Header().Set("Idempotent-Replay", "true")
		writeJSON(w, http.StatusOK, d)
		return
	}

	// Tentativa imediata de publicacao. Se falhar, o outbox garante o reenvio
	// com backoff pelo publicador em background; a resposta continua 201.
	if a.Publisher != nil && item.ID > 0 {
		if err := a.publishOne(r.Context(), item); err != nil {
			log.Printf("Publicacao imediata falhou (outbox %d sera reenviado): %v", item.ID, err)
		}
	}

	writeJSON(w, http.StatusCreated, d)
}

func (a *App) listDonations(w http.ResponseWriter, r *http.Request) {
	if a.Repo == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Persistência indisponível"})
		return
	}
	donations, err := a.Repo.ListDonations(r.Context())
	if err != nil {
		log.Printf("Erro ao listar doações: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Erro interno"})
		return
	}
	writeJSON(w, http.StatusOK, donations)
}

// RunOutboxPublisher publica eventos pendentes periodicamente ate o contexto
// ser cancelado (SIGTERM).
func (a *App) RunOutboxPublisher(ctx context.Context, interval time.Duration) {
	if a.Publisher == nil || a.Repo == nil {
		return
	}
	if interval <= 0 {
		interval = 5 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.PublishPending(ctx)
		}
	}
}

// PublishPending processa um lote de eventos pendentes.
func (a *App) PublishPending(ctx context.Context) {
	if a.Publisher == nil || a.Repo == nil {
		return
	}
	if err := a.Repo.RecoverStaleOutbox(ctx); err != nil {
		log.Printf("Falha ao recuperar outbox travado: %v", err)
	}

	batch := a.OutboxBatch
	if batch <= 0 {
		batch = 20
	}
	ttl := a.OutboxClaimTTL
	if ttl <= 0 {
		ttl = 2 * time.Minute
	}

	items, err := a.Repo.ClaimOutbox(ctx, batch, ttl)
	if err != nil {
		log.Printf("Falha ao reservar eventos do outbox: %v", err)
		return
	}
	for _, item := range items {
		if err := a.publishOne(ctx, item); err != nil {
			log.Printf("Falha ao publicar outbox %d: %v", item.ID, err)
		}
	}

	if count, err := a.Repo.PendingOutboxCount(ctx); err == nil {
		obs.OutboxPending.Set(float64(count))
	}
}

func (a *App) publishOne(ctx context.Context, item store.OutboxItem) error {
	timeout := a.PublishTimeout
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	pubCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if err := a.Publisher.Publish(pubCtx, item.Payload); err != nil {
		obs.OutboxPublished.WithLabelValues("error").Inc()
		attempts := item.Attempts + 1
		maxAttempts := a.MaxAttempts
		if maxAttempts <= 0 {
			maxAttempts = 10
		}
		next := time.Now().Add(backoff(attempts))
		if markErr := a.Repo.MarkOutboxFailure(ctx, item.ID, attempts, err.Error(), next, maxAttempts); markErr != nil {
			log.Printf("Falha ao registrar erro do outbox %d: %v", item.ID, markErr)
		}
		return err
	}

	obs.OutboxPublished.WithLabelValues("success").Inc()
	return a.Repo.MarkOutboxSent(ctx, item.ID)
}

func (a *App) serviceName() string {
	if a.ServiceName == "" {
		return "donation-service"
	}
	return a.ServiceName
}

func validateDonation(d store.Donation) error {
	if d.NgoID <= 0 {
		return errors.New("ngo_id deve ser maior que zero")
	}
	if d.Amount <= 0 {
		return errors.New("amount deve ser maior que zero")
	}
	if strings.TrimSpace(d.DonorName) == "" {
		return errors.New("donor_name é obrigatório")
	}
	return nil
}

// backoff retorna 5s, 10s, 20s, ... limitado a 5 minutos.
func backoff(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	if attempt > 7 {
		attempt = 7
	}
	d := 5 * time.Second * time.Duration(1<<uint(attempt-1))
	if d > 5*time.Minute {
		d = 5 * time.Minute
	}
	return d
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil && !errors.Is(err, io.ErrClosedPipe) {
		log.Printf("Falha ao escrever resposta: %v", err)
	}
}
