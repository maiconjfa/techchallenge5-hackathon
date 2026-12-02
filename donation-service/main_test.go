package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"donation-service/internal/store"
)

type fakeRepo struct {
	created        bool
	item           store.OutboxItem
	createErr      error
	existing       *store.Donation
	lastKey        string
	donations      []store.Donation
	pingErr        error
	markedSent     []int64
	failures       int
	claimedItems   []store.OutboxItem
	claimErr       error
	pendingCount   int64
	recoveredStale bool
}

func (f *fakeRepo) Ping(context.Context) error { return f.pingErr }

func (f *fakeRepo) CreateDonation(_ context.Context, d *store.Donation, key string) (bool, store.OutboxItem, error) {
	f.lastKey = key
	if f.createErr != nil {
		return false, store.OutboxItem{}, f.createErr
	}
	if !f.created {
		if f.existing != nil {
			*d = *f.existing
		}
		return false, store.OutboxItem{}, nil
	}
	d.ID = 1
	d.CreatedAt = time.Unix(0, 0).UTC()
	return true, f.item, nil
}

func (f *fakeRepo) GetDonationByKey(context.Context, string, *store.Donation) error {
	return nil
}

func (f *fakeRepo) ListDonations(context.Context) ([]store.Donation, error) {
	return f.donations, nil
}

func (f *fakeRepo) ClaimOutbox(context.Context, int, time.Duration) ([]store.OutboxItem, error) {
	return f.claimedItems, f.claimErr
}

func (f *fakeRepo) RecoverStaleOutbox(context.Context) error {
	f.recoveredStale = true
	return nil
}

func (f *fakeRepo) MarkOutboxSent(_ context.Context, id int64) error {
	f.markedSent = append(f.markedSent, id)
	return nil
}

func (f *fakeRepo) MarkOutboxFailure(_ context.Context, _ int64, _ int, _ string, _ time.Time, _ int) error {
	f.failures++
	return nil
}

func (f *fakeRepo) PendingOutboxCount(context.Context) (int64, error) {
	return f.pendingCount, nil
}

type fakePublisher struct {
	err      error
	calls    int
	payloads [][]byte
}

func (f *fakePublisher) Publish(_ context.Context, payload []byte) error {
	f.calls++
	f.payloads = append(f.payloads, payload)
	return f.err
}

const validBody = `{"ngo_id":10,"amount":50.5,"donor_name":"Maria"}`

func newTestApp(repo Repository, publisher *fakePublisher) *App {
	app := NewApp(repo, nil)
	if publisher != nil {
		app.Publisher = publisher
	}
	app.PublishTimeout = 100 * time.Millisecond
	return app
}

func TestHealthHandler(t *testing.T) {
	app := &App{}
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	app.HealthHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status esperado %d, obtido %d", http.StatusOK, rec.Code)
	}
	if contentType := rec.Header().Get("Content-Type"); contentType != "application/json" {
		t.Errorf("Content-Type esperado application/json, obtido %q", contentType)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"service":"donation-service"`) {
		t.Errorf("body inesperado: %s", body)
	}
}

func TestDonationHandlerRejectsInvalidJSON(t *testing.T) {
	app := &App{}
	req := httptest.NewRequest(http.MethodPost, "/donations", strings.NewReader("{invalido"))
	rec := httptest.NewRecorder()

	app.DonationHandler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status esperado %d, obtido %d", http.StatusBadRequest, rec.Code)
	}
}

func TestDonationHandlerRejectsUnsupportedMethod(t *testing.T) {
	app := &App{}
	req := httptest.NewRequest(http.MethodDelete, "/donations", nil)
	rec := httptest.NewRecorder()

	app.DonationHandler(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status esperado %d, obtido %d", http.StatusMethodNotAllowed, rec.Code)
	}
}

func TestCreateDonationReturns201AndPublishes(t *testing.T) {
	repo := &fakeRepo{created: true, item: store.OutboxItem{ID: 7, Payload: []byte(`{"event_id":"donation-1"}`)}}
	publisher := &fakePublisher{}
	app := newTestApp(repo, publisher)

	req := httptest.NewRequest(http.MethodPost, "/donations", strings.NewReader(validBody))
	req.Header.Set("Idempotency-Key", "chave-123")
	rec := httptest.NewRecorder()

	app.DonationHandler(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status esperado %d, obtido %d: %s", http.StatusCreated, rec.Code, rec.Body.String())
	}
	if repo.lastKey != "chave-123" {
		t.Errorf("Idempotency-Key esperada chave-123, obtida %q", repo.lastKey)
	}
	if publisher.calls != 1 {
		t.Errorf("publicacoes esperadas 1, obtidas %d", publisher.calls)
	}
	if len(repo.markedSent) != 1 || repo.markedSent[0] != 7 {
		t.Errorf("outbox 7 deveria ser marcado como enviado: %v", repo.markedSent)
	}
	if !strings.Contains(rec.Body.String(), `"status":"APPROVED"`) {
		t.Errorf("status APPROVED ausente: %s", rec.Body.String())
	}
}

func TestCreateDonationIsIdempotentOnReplay(t *testing.T) {
	existing := &store.Donation{ID: 42, NgoID: 10, Amount: 50.5, DonorName: "Maria", Status: "APPROVED"}
	repo := &fakeRepo{created: false, existing: existing}
	publisher := &fakePublisher{}
	app := newTestApp(repo, publisher)

	req := httptest.NewRequest(http.MethodPost, "/donations", strings.NewReader(validBody))
	req.Header.Set("Idempotency-Key", "chave-repetida")
	rec := httptest.NewRecorder()

	app.DonationHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status esperado %d, obtido %d", http.StatusOK, rec.Code)
	}
	if rec.Header().Get("Idempotent-Replay") != "true" {
		t.Errorf("header Idempotent-Replay ausente")
	}
	if publisher.calls != 0 {
		t.Errorf("replay nao deveria publicar evento, publicou %d", publisher.calls)
	}
	if !strings.Contains(rec.Body.String(), `"id":42`) {
		t.Errorf("doacao original nao retornada: %s", rec.Body.String())
	}
}

func TestCreateDonationKeeps201WhenPublishFails(t *testing.T) {
	repo := &fakeRepo{created: true, item: store.OutboxItem{ID: 9, Payload: []byte(`{}`)}}
	publisher := &fakePublisher{err: errors.New("sqs indisponivel")}
	app := newTestApp(repo, publisher)

	req := httptest.NewRequest(http.MethodPost, "/donations", strings.NewReader(validBody))
	rec := httptest.NewRecorder()

	app.DonationHandler(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status esperado %d, obtido %d", http.StatusCreated, rec.Code)
	}
	if repo.failures != 1 {
		t.Errorf("falha do outbox deveria ser registrada uma vez, obtido %d", repo.failures)
	}
}

func TestCreateDonationValidatesAmount(t *testing.T) {
	app := newTestApp(&fakeRepo{created: true}, nil)
	req := httptest.NewRequest(http.MethodPost, "/donations", strings.NewReader(`{"ngo_id":10,"amount":0,"donor_name":"Maria"}`))
	rec := httptest.NewRecorder()

	app.DonationHandler(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status esperado %d, obtido %d", http.StatusBadRequest, rec.Code)
	}
}

func TestListDonationsReturnsRows(t *testing.T) {
	repo := &fakeRepo{created: false, donations: []store.Donation{{ID: 2}, {ID: 1}}}
	app := newTestApp(repo, nil)
	req := httptest.NewRequest(http.MethodGet, "/donations", nil)
	rec := httptest.NewRecorder()

	app.DonationHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status esperado %d, obtido %d", http.StatusOK, rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"id":2`) {
		t.Errorf("body inesperado: %s", body)
	}
}

func TestReadyHandler(t *testing.T) {
	app := newTestApp(&fakeRepo{}, nil)
	rec := httptest.NewRecorder()
	app.ReadyHandler(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status esperado 200, obtido %d", rec.Code)
	}

	app = newTestApp(&fakeRepo{pingErr: errors.New("db fora")}, nil)
	rec = httptest.NewRecorder()
	app.ReadyHandler(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status esperado 503, obtido %d", rec.Code)
	}
}

func TestPublishPendingClaimsAndSends(t *testing.T) {
	repo := &fakeRepo{
		claimedItems: []store.OutboxItem{
			{ID: 1, Payload: []byte(`{"donation_id":1}`)},
			{ID: 2, Payload: []byte(`{"donation_id":2}`)},
		},
	}
	publisher := &fakePublisher{}
	app := newTestApp(repo, publisher)

	app.PublishPending(context.Background())

	if !repo.recoveredStale {
		t.Error("eventos travados deveriam ser recuperados antes do lote")
	}
	if publisher.calls != 2 {
		t.Errorf("publicacoes esperadas 2, obtidas %d", publisher.calls)
	}
	if len(repo.markedSent) != 2 {
		t.Errorf("eventos enviados esperados 2, obtidos %v", repo.markedSent)
	}
}

func TestBackoffCapsAtFiveMinutes(t *testing.T) {
	if got := backoff(1); got != 5*time.Second {
		t.Errorf("backoff(1) esperado 5s, obtido %s", got)
	}
	if got := backoff(3); got != 20*time.Second {
		t.Errorf("backoff(3) esperado 20s, obtido %s", got)
	}
	if got := backoff(20); got != 5*time.Minute {
		t.Errorf("backoff(20) esperado 5m, obtido %s", got)
	}
}
