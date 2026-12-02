# Runbook — Dead Letter Queue (DLQ)

> **Sintomas:** `SolidaryTechDLQMessages`, `donation_dlq_messages_total` > 0,
> `ApproximateNumberOfMessages` da DLQ crescendo.
> **Severidade típica:** SEV-1 (perda/duplicidade de evento) ou SEV-2.
> **Regra:** DLQ **não** é descartada sem análise. Cada mensagem representa uma doação não concluída.

## 1. Confirmar

```bash
NS=solidarytech-prod
DLQ_URL=$(aws sqs get-queue-url --queue-name solidarytech-donations-dlq --query QueueUrl --output text)

aws sqs get-queue-attributes --queue-url "$DLQ_URL" \
  --attribute-names ApproximateNumberOfMessages ApproximateNumberOfMessagesNotVisible

kubectl -n "$NS" logs deploy/donation-worker --tail=200 | grep -iE 'dlq|error|dead'
```

No banco:

```sql
SELECT event_id, reason, created_at
FROM dead_letter_events
ORDER BY created_at DESC
LIMIT 50;
```

## 2. Classificar a causa

| `reason` / erro | Causa | Ação |
|---|---|---|
| `invalid payload` / JSON inválido | produtor enviou formato errado ou versão incompatível | corrigir produtor; reprocessar após ajuste |
| `unknown event type` | versão nova sem consumidor | deploy do worker atualizado |
| `duplicate` | reentrega após falha | seguro ignorar (idempotência) |
| `database unavailable` | RDS fora/lento | restaurar DB e reprocessar |
| `constraint violation` | dado inconsistente | corrigir dado e reprocessar |
| timeout/panic | bug no handler | corrigir + reprocessar |

## 3. Analisar uma mensagem (sem apagar)

```bash
# Espiar (não remove) uma mensagem da DLQ
aws sqs receive-message --queue-url "$DLQ_URL" --max-number-of-messages 1 \
  --visibility-timeout 30 --attribute-names All --message-attribute-names All \
  | jq '.Messages[0] | {Body, Attributes}'
```

> O `receive-message` torna a mensagem invisível por 30s, mas **não** a remove.
> A remoção só acontece com `delete-message` — que exige evidência e aprovação do IC.

## 4. Reprocessar com segurança

A estratégia recomendada é **replay controlado** para a fila principal, preservando o corpo:

```bash
# 1. Receber a mensagem (guarde o receipt handle e o body)
MSG=$(aws sqs receive-message --queue-url "$DLQ_URL" --max-number-of-messages 1 \
  --visibility-timeout 60 --output json)
BODY=$(echo "$MSG" | jq -r '.Messages[0].Body')
RH=$(echo "$MSG" | jq -r '.Messages[0].ReceiptHandle')

# 2. Reenviar para a fila principal
MAIN_URL=$(aws sqs get-queue-url --queue-name solidarytech-donations --query QueueUrl --output text)
aws sqs send-message --queue-url "$MAIN_URL" --message-body "$BODY"

# 3. Só após confirmação de processamento, remover da DLQ
# aws sqs delete-message --queue-url "$DLQ_URL" --receipt-handle "$RH"
```

Regras:

- Reprocessar **em lote pequeno** (1–10) e observar `donation_worker_messages_total`.
- Se a causa não foi corrigida, o evento volta para a DLQ — pare e corrija primeiro.
- Nunca use `purge-queue` em produção sem aprovação formal e backup do conteúdo.
- Registre cada mensagem tratada (event_id, causa, ação) no incidente.

## 5. Validar

- [ ] DLQ estável (sem novas mensagens) por 30 min.
- [ ] `processed_events` contém os `event_id` reprocessados.
- [ ] `dead_letter_events` sem novos registros.
- [ ] Doação correspondente com status final correto.

## 6. Prevenção

- `maxReceiveCount` calibrado (evita DLQ por falha transitória).
- Testes de contrato do payload no CI.
- Alerta em qualquer mensagem nova na DLQ (já configurado).
- Runbook de DLQ revisado após cada uso.
