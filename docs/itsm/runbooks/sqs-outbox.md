# Runbook — Outbox e SQS

> **Sintomas:** `SolidaryTechDonationOutboxBacklog` (`donation_outbox_pending > 50`),
> erros do publisher, mensagens não chegam ao worker.
> **Severidade típica:** SEV-2 (SEV-1 se houver risco de perda).

## 1. Entender o fluxo

`donation-service` grava a doação **e** o evento de outbox na mesma transação. Um publisher em
background faz `claim` dos pendentes e envia ao SQS. Se o SQS falhar, o evento **fica no banco**
e é reenviado com backoff — não há perda, mas há atraso.

## 2. Diagnóstico

```bash
NS=solidarytech-prod

# Backlog e tentativas
kubectl -n "$NS" exec deploy/donation-service -- \
  sh -c 'echo "consulte donation_outbox_pending em /metrics"'

kubectl -n "$NS" port-forward svc/donation-service 8082:8082 &
curl -s localhost:8082/metrics | grep -E 'donation_outbox|donation_worker|donation_dlq'
```

No banco (somente leitura):

```sql
SELECT status, count(*) AS total, max(attempts) AS max_attempts
FROM donation_outbox
GROUP BY status
ORDER BY total DESC;

SELECT id, donation_id, attempts, last_error, next_attempt_at, created_at, sent_at
FROM donation_outbox
WHERE status <> 'SENT'
ORDER BY created_at
LIMIT 20;
```

Status do outbox: `PENDING` → `SENDING` (claim) → `SENT`; após `OUTBOX_MAX_ATTEMPTS`,
`FAILED` (visível em `donation_outbox_pending`, pois a métrica soma `PENDING` + `SENDING`).

Verificar a fila:

```bash
aws sqs get-queue-attributes \
  --queue-url "$(aws sqs get-queue-url --queue-name solidarytech-donations --query QueueUrl --output text)" \
  --attribute-names ApproximateNumberOfMessages ApproximateNumberOfMessagesNotVisible ApproximateNumberOfMessagesDelayed
```

## 3. Causas e ações

| Causa | Evidência | Ação |
|---|---|---|
| SQS indisponível/throttling | `last_error` com 5xx/throttle | aguardar backoff; validar quota e status do SQS |
| Credencial IRSA inválida | `AccessDenied` | validar annotation `eks.amazonaws.com/role-arn` e trust policy |
| URL da fila errada | `NonExistentQueue` | corrigir `AWS_SQS_URL` no ConfigMap (via Git) |
| Mensagem grande (>256 KB) | `InvalidParameterValue` | reduzir payload / usar S3 pointer (evolução) |
| Publisher parado | `donation_outbox_pending` cresce e não há logs de publish | verificar logs e reiniciar o pod |
| Claim preso (`next_attempt_at` no futuro) | eventos em `SENDING` | aguardar `OUTBOX_CLAIM_TTL` (2m) ou liberar com cautela |

Comandos úteis:

```bash
kubectl -n "$NS" logs deploy/donation-service --tail=200 | grep -iE 'outbox|sqs|error'
kubectl -n "$NS" get sa donation-service -o yaml | grep -A2 'eks.amazonaws.com/role-arn'
```

## 4. Mitigação

1. **Não apague eventos** do outbox. O reprocessamento é automático.
2. Se a fila foi recriada com outra URL, atualize `AWS_SQS_URL` no ConfigMap e faça rollout.
3. Se o backlog for grande e o SQS estiver saudável, aumente a vazão com cautela:

   ```bash
   # Variáveis já suportadas pelo serviço (ConfigMap)
   # OUTBOX_BATCH=50 e OUTBOX_POLL_INTERVAL=2s reduzem o tempo de drenagem
   kubectl -n "$NS" edit cm donation-service-config   # ou via Git (preferível)
   kubectl -n "$NS" rollout restart deploy/donation-service
   ```

4. Após normalizar, **reverta** os valores para evitar custo/rajada.

## 5. Validar

- [ ] `donation_outbox_pending` decrescente até próximo de 0.
- [ ] `donation_outbox_published_total{result="success"}` crescendo.
- [ ] `ApproximateNumberOfMessages` do SQS drenando.
- [ ] Worker processando (`donation_worker_messages_total`).
- [ ] Nenhuma mensagem nova na DLQ.

## 6. Prevenção

- Alarme em `donation_outbox_pending > 50` por 10 min (já configurado).
- Alarme de idade do evento mais antigo (evolução: `donation_outbox_oldest_age_seconds`).
- Teste de game day: pausar o publisher e confirmar que a API continua aceitando doações.
- Revisar quotas do SQS antes de campanhas.
