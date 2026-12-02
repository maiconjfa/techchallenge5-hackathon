-- Schema do donation-service (hot path).
--
-- O fluxo usa Outbox + idempotencia:
--   donations           -> doacao persistida (idempotency_key unica quando enviada)
--   donation_outbox     -> evento a publicar no SQS (mesma transacao da doacao)
--   processed_events    -> garante que o worker nao processe a mesma mensagem 2x
--   dead_letter_events  -> mensagens invalidas ou vindas da DLQ para analise

CREATE TABLE IF NOT EXISTS donations (
    id SERIAL PRIMARY KEY,
    ngo_id INT NOT NULL,
    amount NUMERIC(10, 2) NOT NULL,
    donor_name VARCHAR(100) NOT NULL,
    status VARCHAR(20) NOT NULL, -- Ex: APPROVED, PENDING
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    idempotency_key VARCHAR(128),
    notified_at TIMESTAMP WITH TIME ZONE
);

-- PostgreSQL permite varios NULLs em indice unico: doacoes sem chave continuam
-- validas, mas a mesma chave nunca cria duas doacoes.
CREATE UNIQUE INDEX IF NOT EXISTS donations_idempotency_key_idx
    ON donations (idempotency_key);

CREATE TABLE IF NOT EXISTS donation_outbox (
    id BIGSERIAL PRIMARY KEY,
    donation_id INT NOT NULL REFERENCES donations(id) ON DELETE CASCADE,
    payload JSONB NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING', -- PENDING, SENDING, SENT, FAILED
    attempts INT NOT NULL DEFAULT 0,
    last_error TEXT,
    next_attempt_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    sent_at TIMESTAMP WITH TIME ZONE
);

CREATE INDEX IF NOT EXISTS donation_outbox_pending_idx
    ON donation_outbox (status, next_attempt_at);

CREATE TABLE IF NOT EXISTS processed_events (
    event_id VARCHAR(128) PRIMARY KEY,
    processed_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS dead_letter_events (
    event_id VARCHAR(128) PRIMARY KEY,
    payload TEXT NOT NULL,
    reason TEXT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP
);
