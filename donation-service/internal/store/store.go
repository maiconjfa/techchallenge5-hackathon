// Package store concentra o acesso ao PostgreSQL do donation-service.
//
// O fluxo de escrita usa o padrao Outbox: a doacao e o evento a ser publicado
// na fila sao gravados na mesma transacao. Assim, se o SQS estiver indisponivel
// no momento da requisicao, o evento nao se perde: ele fica pendente na tabela
// donation_outbox e e reenviado com backoff por um publicador em background.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Donation e o modelo publico retornado pela API.
type Donation struct {
	ID             int        `json:"id"`
	NgoID          int        `json:"ngo_id"`
	Amount         float64    `json:"amount"`
	DonorName      string     `json:"donor_name"`
	Status         string     `json:"status"`
	IdempotencyKey string     `json:"-"`
	CreatedAt      time.Time  `json:"created_at"`
	NotifiedAt     *time.Time `json:"notified_at,omitempty"`
}

// Event e o payload publicado no SQS e consumido pelo worker.
type Event struct {
	EventID    string    `json:"event_id"`
	DonationID int       `json:"donation_id"`
	NgoID      int       `json:"ngo_id"`
	Amount     float64   `json:"amount"`
	DonorName  string    `json:"donor_name"`
	Status     string    `json:"status"`
	OccurredAt time.Time `json:"occurred_at"`
}

// OutboxItem representa um evento pendente de publicacao.
type OutboxItem struct {
	ID         int64
	DonationID int
	Payload    []byte
	Attempts   int
}

// Store implementa as operacoes de persistencia do servico.
type Store struct {
	db *sql.DB
}

// New cria um Store a partir de uma conexao sql.DB.
func New(db *sql.DB) *Store {
	return &Store{db: db}
}

// Ping verifica a saude da conexao com o banco (usado pelo /ready).
func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// CreateDonation grava a doacao e o evento de outbox na mesma transacao.
//
// Quando idempotencyKey ja existe, nenhuma doacao nova e criada: a doacao
// original e carregada em d e a funcao retorna created=false. O chamador deve
// responder 200 (replay idempotente) em vez de 201.
func (s *Store) CreateDonation(ctx context.Context, d *Donation, idempotencyKey string) (created bool, item OutboxItem, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, OutboxItem{}, fmt.Errorf("iniciar transacao: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRowContext(ctx, `
		INSERT INTO donations (ngo_id, amount, donor_name, status, idempotency_key)
		VALUES ($1, $2, $3, $4, NULLIF($5, ''))
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING id, created_at`,
		d.NgoID, d.Amount, d.DonorName, d.Status, idempotencyKey,
	)

	if scanErr := row.Scan(&d.ID, &d.CreatedAt); scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			// Chave ja processada: devolve a doacao original.
			if idempotencyKey == "" {
				return false, OutboxItem{}, fmt.Errorf("conflito sem chave de idempotencia")
			}
			if getErr := s.getByKey(ctx, idempotencyKey, d); getErr != nil {
				return false, OutboxItem{}, getErr
			}
			return false, OutboxItem{}, nil
		}
		return false, OutboxItem{}, fmt.Errorf("inserir doacao: %w", scanErr)
	}

	event := Event{
		EventID:    fmt.Sprintf("donation-%d", d.ID),
		DonationID: d.ID,
		NgoID:      d.NgoID,
		Amount:     d.Amount,
		DonorName:  d.DonorName,
		Status:     d.Status,
		OccurredAt: d.CreatedAt,
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return false, OutboxItem{}, fmt.Errorf("serializar evento: %w", err)
	}

	if err = tx.QueryRowContext(ctx, `
		INSERT INTO donation_outbox (donation_id, payload)
		VALUES ($1, $2)
		RETURNING id`, d.ID, payload).Scan(&item.ID); err != nil {
		return false, OutboxItem{}, fmt.Errorf("inserir outbox: %w", err)
	}

	if err = tx.Commit(); err != nil {
		return false, OutboxItem{}, fmt.Errorf("commit: %w", err)
	}
	item.DonationID = d.ID
	item.Payload = payload
	return true, item, nil
}

func (s *Store) getByKey(ctx context.Context, key string, d *Donation) error {
	return s.db.QueryRowContext(ctx, `
		SELECT id, ngo_id, amount, donor_name, status, created_at, notified_at
		FROM donations WHERE idempotency_key = $1`, key,
	).Scan(&d.ID, &d.NgoID, &d.Amount, &d.DonorName, &d.Status, &d.CreatedAt, &d.NotifiedAt)
}

// GetDonationByKey carrega uma doacao pela chave de idempotencia.
func (s *Store) GetDonationByKey(ctx context.Context, key string, d *Donation) error {
	return s.getByKey(ctx, key, d)
}

// ListDonations retorna as doacoes mais recentes primeiro.
func (s *Store) ListDonations(ctx context.Context) ([]Donation, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, ngo_id, amount, donor_name, status, created_at, notified_at
		FROM donations ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	donations := []Donation{}
	for rows.Next() {
		var d Donation
		if err := rows.Scan(&d.ID, &d.NgoID, &d.Amount, &d.DonorName, &d.Status, &d.CreatedAt, &d.NotifiedAt); err != nil {
			return nil, err
		}
		donations = append(donations, d)
	}
	return donations, rows.Err()
}

// ClaimOutbox reserva ate limit eventos pendentes para publicacao.
//
// O UPDATE ... FOR UPDATE SKIP LOCKED permite que varias replicas da API
// publiquem em paralelo sem duplicar o mesmo evento. A reserva expira em
// outboxClaimTTL para recuperar eventos de processos que morreram no meio.
func (s *Store) ClaimOutbox(ctx context.Context, limit int, outboxClaimTTL time.Duration) ([]OutboxItem, error) {
	if limit <= 0 {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		UPDATE donation_outbox
		SET status = 'SENDING', next_attempt_at = now() + $2::interval
		WHERE id IN (
			SELECT id FROM donation_outbox
			WHERE status = 'PENDING' AND next_attempt_at <= now()
			ORDER BY id
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING id, donation_id, payload, attempts`,
		limit, fmt.Sprintf("%d seconds", int(outboxClaimTTL.Seconds())),
	)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	items := []OutboxItem{}
	for rows.Next() {
		var item OutboxItem
		if err := rows.Scan(&item.ID, &item.DonationID, &item.Payload, &item.Attempts); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// RecoverStaleOutbox devolve para PENDING reservas expiradas.
func (s *Store) RecoverStaleOutbox(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE donation_outbox
		SET status = 'PENDING'
		WHERE status = 'SENDING' AND next_attempt_at <= now()`)
	return err
}

// MarkOutboxSent marca um evento como publicado.
func (s *Store) MarkOutboxSent(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE donation_outbox
		SET status = 'SENT', sent_at = now(), last_error = NULL
		WHERE id = $1`, id)
	return err
}

// MarkOutboxFailure incrementa a tentativa e agenda o proximo envio.
// Quando attempts atingem maxAttempts o evento vira FAILED (visivel em metricas
// e no dashboard) e deixa de ser reenviado automaticamente.
func (s *Store) MarkOutboxFailure(ctx context.Context, id int64, attempts int, lastErr string, next time.Time, maxAttempts int) error {
	status := "PENDING"
	if attempts >= maxAttempts {
		status = "FAILED"
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE donation_outbox
		SET status = $2, attempts = $3, last_error = $4, next_attempt_at = $5
		WHERE id = $1`, id, status, attempts, lastErr, next)
	return err
}

// PendingOutboxCount retorna quantos eventos ainda nao foram publicados.
func (s *Store) PendingOutboxCount(ctx context.Context) (int64, error) {
	var count int64
	err := s.db.QueryRowContext(ctx, `
		SELECT count(*) FROM donation_outbox WHERE status IN ('PENDING', 'SENDING')`).Scan(&count)
	return count, err
}

// ProcessEvent aplica o evento de doacao de forma idempotente.
//
// O INSERT ... ON CONFLICT DO NOTHING em processed_events garante que uma
// mensagem reentregue pelo SQS nao seja processada duas vezes. A atualizacao da
// doacao ocorre na mesma transacao.
func (s *Store) ProcessEvent(ctx context.Context, eventID string, donationID int) (processed bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var inserted string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO processed_events (event_id)
		VALUES ($1)
		ON CONFLICT (event_id) DO NOTHING
		RETURNING event_id`, eventID).Scan(&inserted)
	if errors.Is(err, sql.ErrNoRows) {
		// Ja processado anteriormente: sucesso idempotente.
		return false, tx.Commit()
	}
	if err != nil {
		return false, fmt.Errorf("registrar evento processado: %w", err)
	}

	if _, err = tx.ExecContext(ctx, `
		UPDATE donations SET notified_at = now() WHERE id = $1`, donationID); err != nil {
		return false, fmt.Errorf("atualizar doacao notificada: %w", err)
	}

	if err = tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// RecordDeadLetter persiste uma mensagem que chegou a DLQ para analise.
func (s *Store) RecordDeadLetter(ctx context.Context, eventID, payload, reason string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO dead_letter_events (event_id, payload, reason)
		VALUES ($1, $2, $3)
		ON CONFLICT (event_id) DO NOTHING`, eventID, payload, reason)
	return err
}
