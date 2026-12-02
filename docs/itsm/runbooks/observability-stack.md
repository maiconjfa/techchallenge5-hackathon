# Runbook — Stack de observabilidade

> **Sintomas:** dashboards vazios, `SolidaryTechServiceDown` sem causa nos serviços,
> Grafana/Loki/Tempo/OTel indisponíveis.
> **Severidade típica:** SEV-2 (cegueira operacional) — sobe para SEV-1 se houver incidente ativo.

## 1. Componentes

| Componente | Namespace | Como verificar |
|---|---|---|
| Prometheus + Alertmanager + Grafana | `observability` | pods e `/-/ready` |
| Loki | `observability` | `/ready` |
| Tempo | `observability` | `/ready` |
| OTel Collector | `observability` | `/metrics` (porta 8888) |

## 2. Diagnóstico rápido

```bash
NS=observability

kubectl -n "$NS" get po,svc,deploy
kubectl -n "$NS" get events --sort-by=.lastTimestamp | tail -20

# Prometheus
kubectl -n "$NS" port-forward svc/kube-prometheus-stack-prometheus 9090:9090 &
curl -s localhost:9090/-/ready
curl -s localhost:9090/api/v1/targets | jq '.data.activeTargets[] | select(.health!="up") | {job:.labels.job, health, lastError}'

# Loki / Tempo / OTel
kubectl -n "$NS" port-forward svc/loki 3100:3100 &
curl -s localhost:3100/ready
kubectl -n "$NS" port-forward svc/tempo 3200:3200 &
curl -s localhost:3200/ready
kubectl -n "$NS" port-forward svc/otel-collector 8888:8888 &
curl -s localhost:8888/metrics | grep -E 'otelcol_exporter_send_failed|otelcol_receiver_refused'
```

## 3. Causas comuns

| Sintoma | Causa | Ação |
|---|---|---|
| Targets `down` | ServiceMonitor com label errado / porta divergente | conferir `release: kube-prometheus-stack` e `port: http` |
| Grafana sem dados | datasource UID diferente de `prometheus` | validar `sidecar.datasources.uid` no values |
| Dashboards ausentes | ConfigMap sem label `grafana_dashboard: "1"` | conferir `observability/kustomization.yaml` |
| Loki `ready` falha | config inválida / disco cheio | `kubectl logs` e revisar `loki-config` |
| Tempo sem traces | endpoint OTLP errado nos serviços | conferir `OTEL_EXPORTER_OTLP_ENDPOINT` |
| OTel exportando erro | Prometheus sem remote-write receiver | `enableRemoteWriteReceiver: true` no values |
| Alertmanager não notifica | receiver `"null"` (esperado) | habilitar após autorização (ver [itsm.md](../../itsm.md)) |

## 4. Recuperação

```bash
NS=observability

# Pods em CrashLoop: ver o motivo antes de reiniciar
kubectl -n "$NS" logs deploy/loki --tail=100
kubectl -n "$NS" describe po -l app.kubernetes.io/name=loki | sed -n '/Events/,$p'

# Recriar um componente (o ArgoCD reconcilia)
kubectl -n "$NS" rollout restart deploy/loki
kubectl -n "$NS" rollout status deploy/loki --timeout=120s

# Forçar sync do ArgoCD (se o drift for a causa)
kubectl -n argocd get app solidarytech-observability
kubectl -n argocd patch app solidarytech-observability --type merge \
  -p '{"operation":{"sync":{"revision":"HEAD","prune":false}}}'
```

> Em cluster gerenciado pelo ArgoCD, **não** edite recursos manualmente: o self-heal reverte.
> Corrija no Git (`observability/`) e deixe o ArgoCD aplicar.

## 5. Validar

- [ ] Todos os pods `Running` e `Ready`.
- [ ] `/-/ready` OK em Prometheus/Loki/Tempo.
- [ ] Targets dos 4 serviços (`ngo`, `donation`, `volunteer`, `donation-worker`) `up`.
- [ ] Dashboard "Golden Signals" com séries.
- [ ] Alerta de teste enviado ao Alertmanager (sem notificação externa).
- [ ] Traces aparecendo no Tempo (se OTLP habilitado).

## 6. Prevenção

- Recursos (requests/limits) definidos para todos os componentes.
- Sem PVC no hackathon: em produção, usar EBS + backup (ver [dr.md](../../dr.md)).
- Monitorar o monitor: alerta `up{job="prometheus"} == 0` e watchdog do Alertmanager.
- Revisar retenção (30d/20 GB) antes de aumentar cardinalidade.
