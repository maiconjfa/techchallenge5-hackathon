# Runbook — Hot path de doações (erros/latência)

> **Sintomas:** `SolidaryTechHighErrorRate`, `SolidaryTechHighLatency`, `SolidaryTechSLOFastBurn`,
> `SolidaryTechServiceDown` para `donation-service`.
> **Severidade típica:** SEV-1 / SEV-2. **Impacto:** doações falhando ou lentas.

## 1. Confirmar impacto (2 min)

```bash
# Namespace de produção (ajuste se necessário)
NS=solidarytech-prod

kubectl -n "$NS" get deploy,po -l app.kubernetes.io/name=donation-service
kubectl -n "$NS" describe deploy donation-service | tail -30
kubectl -n "$NS" get events --sort-by=.lastTimestamp | tail -20

# SLI atual (port-forward local para o Prometheus, se necessário)
kubectl -n observability port-forward svc/kube-prometheus-stack-prometheus 9090:9090 &
curl -s 'http://localhost:9090/api/v1/query?query=solidarytech:http_errors:ratio5m' | jq .
```

Perguntas:

- É 5xx generalizado ou um endpoint específico?
- Começou após um deploy? (`kubectl rollout history deploy/donation-service`)
- O `donation-worker` e o outbox estão saudáveis? (`donation_outbox_pending`)

## 2. Triagem rápida

| Sinal | Causa provável | Ir para |
|---|---|---|
| Pods `CrashLoopBackOff` | config/DB/SQS inválido | passo 3 |
| `Readiness probe failed` | DB indisponível / pool esgotado | passo 4 |
| p95 alto sem 5xx | saturação de CPU/RDS ou SQS lento | passo 5 |
| 5xx sobe com outbox crescendo | SQS indisponível | [sqs-outbox.md](sqs-outbox.md) |
| DLQ crescendo | erro permanente no worker | [dlq.md](dlq.md) |

## 3. Pods não iniciam

```bash
NS=solidarytech-prod
POD=$(kubectl -n "$NS" get po -l app.kubernetes.io/name=donation-service -o name | head -1)

kubectl -n "$NS" logs "$POD" --tail=100
kubectl -n "$NS" describe "$POD" | sed -n '/Events/,$p'

# A DATABASE_URL existe e o secret está montado?
kubectl -n "$NS" get secret donation-service-secrets -o jsonpath='{.data.DATABASE_URL}' | base64 -d | sed 's/:[^:@]*@/:****@/'
kubectl -n "$NS" get cm donation-service-config -o yaml | grep -E 'AWS_SQS_URL|AWS_REGION'
```

Ações:

- Corrigir o secret/config (via Git quando possível).
- Se o RDS estiver inacessível, tratar como incidente de banco (Security Group/subnet/status).
- `kubectl rollout restart` **apenas** após corrigir a causa.

## 4. Banco de dados (RDS)

```bash
# Do cluster, testar conectividade e conexões ativas
kubectl -n solidarytech-prod run pgcheck --rm -it --restart=Never \
  --image=postgres:16-alpine -- sh -c 'psql "$DATABASE_URL" -c "select 1"' \
  --env="DATABASE_URL=$(kubectl -n solidarytech-prod get secret donation-service-secrets -o jsonpath='{.data.DATABASE_URL}' | base64 -d)"
```

- Verificar `DatabaseConnections` e `CPUUtilization` do RDS no CloudWatch.
- Se conexões esgotadas: reduzir pool, reiniciar pods gradualmente, avaliar RDS Proxy.
- Se storage cheio: aumentar `db_max_allocated_storage` (autoscaling) / `allocated_storage`.

## 5. Latência / saturação

```bash
kubectl -n solidarytech-prod top pods -l app.kubernetes.io/name=donation-service
kubectl -n solidarytech-prod get hpa donation-service
kubectl -n solidarytech-prod get hpa donation-worker
```

- HPA no máximo? Verificar limites de CPU e cotas do namespace.
- Node group no `max=4`? Avaliar scale-up temporário (após aprovação).
- SQS lento: ver [sqs-outbox.md](sqs-outbox.md).

## 6. Mitigação

Ordem de preferência:

1. **Rollback** se o problema começou após deploy:

   ```bash
   # Reverter a tag no Git (fonte da verdade do ArgoCD)
   git revert <commit-do-bump-de-imagem>
   git push origin main
   # ArgoCD converge automaticamente; acompanhe:
   kubectl -n argocd get app solidarytech-prod
   ```

2. **Escalar** temporariamente (se for saturação):

   ```bash
   kubectl -n solidarytech-prod scale deploy/donation-service --replicas=4
   ```

   > Preferir ajuste de HPA via Git. O scale manual é paliativo e será revertido pelo self-heal.

3. **Drenar** tráfego de um pod suspeito:

   ```bash
   kubectl -n solidarytech-prod cordon <node>   # se o problema for o nó
   kubectl -n solidarytech-prod delete pod <pod> # recria limpo
   ```

4. **Desacoplar**: se apenas o processamento assíncrono falha, a API continua aceitando doações
   (outbox retém os eventos). Não derrube a API por causa do worker.

## 7. Validar recuperação

```bash
# Sintético (ajuste host/URL)
curl -s -o /dev/null -w '%{http_code} %{time_total}s\n' \
  -X POST https://api.solidarytech.example.com/donations \
  -H 'Content-Type: application/json' \
  -H "Idempotency-Key: runbook-$(date +%s)" \
  -d '{"ngo_id":1,"amount":10.0,"donor_name":"Runbook"}'
```

Critérios:

- [ ] 5xx < 1% por 10 min.
- [ ] p95 ≤ 500 ms.
- [ ] `donation_outbox_pending` estável/decrescente.
- [ ] DLQ sem novas mensagens.
- [ ] Alertas resolvidos no Alertmanager.

## 8. Encerrar

- Atualizar o incidente (timeline, impacto, causa).
- Abrir postmortem se SEV-1/2 ([template](../../postmortem-template.md)).
- Registrar ação corretiva e atualizar este runbook.
