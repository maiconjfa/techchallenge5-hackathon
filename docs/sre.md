# SRE — Confiabilidade da SolidaryTech

> Define SLI/SLO/SLA, política de error budget, alertas, resposta a incidentes e capacidade.
> Regras executáveis em [`observability/cluster/prometheus-rules.yaml`](../observability/cluster/prometheus-rules.yaml)
> e dashboards em [`observability/dashboards/`](../observability/dashboards/).

## 1. Princípios

1. **Confiabilidade é orçamento, não opção.** Toda mudança consome error budget.
2. **SLO guia prioridade.** Se o budget está queimando, correção vence feature.
3. **Sintoma antes de causa.** Alertas disparam por impacto ao usuário (erro, latência), não por CPU isolada.
4. **Automação reduz toil.** Deploy, promoção e validação são pipelines, não passos manuais.
5. **Blameless.** Incidentes geram aprendizado, não culpa (ver [postmortem-template.md](postmortem-template.md)).

## 2. SLI, SLO e SLA

| Serviço | SLI | SLO (30 dias) | SLA externo proposto | Janela |
|---|---|---|---|---|
| `donation-service` | proporção de requisições **não-5xx** | **99,5%** de disponibilidade | 99,0% | 30d rolling |
| `donation-service` | p95 de latência de `POST /donations` | **p95 ≤ 500 ms** | p95 ≤ 800 ms | 30d rolling |
| `donation-worker` | mensagens processadas com sucesso | **≥ 99,0%** | — | 30d rolling |
| `ngo-service` | requisições não-5xx | **99,0%** | 98,5% | 30d rolling |
| `volunteer-service` | requisições não-5xx | **99,0%** | 98,5% | 30d rolling |

Justificativa:

- `donation-service` é o **hot path** financeiro: exige SLO mais alto e alerta mais sensível.
- `donation-worker` é assíncrono; a tolerância é maior, mas perda de mensagem é tratada como
  incidente **crítico** porque afeta conciliação.
- SLO ≠ SLA: o SLA externo é mais folgado para dar margem de ação antes de violar contrato.

### 2.1 Fórmulas (PromQL real)

Disponibilidade observada:

```promql
1 - (
  sum(rate(solidarytech_http_requests_total{service="donation-service",status=~"5.."}[30d]))
  /
  clamp_min(sum(rate(solidarytech_http_requests_total{service="donation-service"}[30d])), 0.001)
)
```

Latência p95:

```promql
histogram_quantile(0.95,
  sum by (le) (
    rate(solidarytech_http_request_duration_seconds_bucket{service="donation-service"}[5m])
  )
)
```

Vazão do worker/outbox/DLQ:

```promql
sum by (result) (rate(donation_worker_messages_total[5m]))
sum by (result) (rate(donation_outbox_published_total[5m]))
sum by (result) (rate(donation_dlq_messages_total[5m]))
donation_outbox_pending
```

## 3. Error budget

Com SLO de 99,5% em 30 dias:

| Métrica | Cálculo | Valor |
|---|---|---|
| Budget de erro | `1 - 0,995` | **0,5%** |
| Tempo de indisponibilidade permitido | `30d × 0,005` | **≈ 3h36min** |
| Erros permitidos (a 100 rps) | `0,005 × 100 × 2.592.000s` | **≈ 1,296M requisições** |

Budget restante:

```promql
clamp_min(
  1 - ( (1 - solidarytech:donation_availability_30d) / 0.005 ),
  0
)
```

### 3.1 Burn rate multi-janela

Burn rate = `taxa_de_erro_observada / taxa_de_erro_do_SLO`.

| Alerta | Janela | Limiar | Severidade | Ação |
|---|---|---|---|---|
| `SolidaryTechSLOFastBurn` | 1h | burn > **14,4** | critical | Página imediata; seguir [runbook hot path](itsm/runbooks/donation-hot-path.md) |
| `SolidaryTechSLOSlowBurn` | 6h | burn > **6** | warning | Ticket + investigação no dia |
| `SolidaryTechErrorBudgetExhausted` | 30d | budget ≤ 0 | critical | **Congelar mudanças de risco** até recuperar |

Referência: 14,4 ≈ 2% do budget mensal em 1h; 6 ≈ 10% do budget em 6h (Google SRE Workbook).

### 3.2 Política de congelamento

Quando o budget chega a zero:

1. Congelar deploys de feature no `donation-service` (hotfix e correção de confiabilidade liberados).
2. Revisar os últimos incidentes e causas-raiz.
3. Só retomar quando o budget voltar acima de 25% **ou** o SLO for formalmente revisto.
4. Registrar a decisão em [itsm.md](itsm.md) (change management).

## 4. Alertas

Alertas por **sintoma** (queimam budget) e por **causa provável** (diagnóstico):

| Alerta | Expressão (resumo) | Severidade |
|---|---|---|
| `SolidaryTechHighErrorRate` | 5xx > 5% por 10m | critical |
| `SolidaryTechHighLatency` | p95 > 500ms por 10m | warning |
| `SolidaryTechDonationOutboxBacklog` | `donation_outbox_pending > 50` por 10m | warning |
| `SolidaryTechWorkerErrors` | erros do worker > 5% por 10m | critical |
| `SolidaryTechDLQMessages` | nova mensagem na DLQ em 10m | warning |
| `SolidaryTechServiceDown` | `up == 0` por 5m | critical |

Todos incluem `runbook_url` apontando para [itsm/runbooks/](itsm/runbooks/).
Notificações externas (Slack/e-mail) estão **desabilitadas** até autorização; o Alertmanager usa
receiver `"null"` (ver [itsm.md](itsm.md)).

## 5. Operação e resposta

| Métrica | Meta | Como medir |
|---|---|---|
| **MTTA** (tempo até reconhecer) | ≤ 5 min (critical) / ≤ 30 min (warning) | timestamp do alerta → ack |
| **MTTR** (tempo até restaurar) | ≤ 30 min (hot path) / ≤ 4h (demais) | ack → serviço saudável |
| **Change failure rate** | ≤ 15% | deploys com rollback / total |
| **Deploy frequency** | ≥ 1/dia por serviço | histórico do ArgoCD/CI |

Ciclo: **detectar → reconhecer → mitigar → comunicar → aprender**.
Detalhes de severidade e SLA interno estão em [itsm.md](itsm.md).

## 6. Capacidade e escalabilidade

| Componente | Escala | Gatilho | Limite |
|---|---|---|---|
| `ngo-service` | HPA 2→N | CPU 70% | cotas do namespace |
| `donation-service` | HPA 2→N | CPU 70% | conexões do RDS |
| `donation-worker` | HPA 1→6 | CPU 70% | paralelismo do SQS |
| Nós EKS | 2→4 `t3.medium` | Cluster Autoscaler | 4 nós |
| RDS | `db.t3.micro` + storage autoscaling 20→100 GiB | storage | classe da instância |
| SQS | gerenciado | — | visibility timeout / DLQ |

Riscos de saturação:

- **Conexões do RDS**: `max_connections` do `db.t3.micro` é baixo; em pico, o worker compete com a API.
  Mitigação: pool limitado, `OUTBOX_BATCH` controlado e, se necessário, RDS Proxy.
- **SQS long polling**: `WORKER_WAIT_SECONDS=20` reduz custo e chamadas vazias.
- **HPA por CPU** é proxy imperfeito para o worker; evolução recomendada é **KEDA** com
  `ApproximateNumberOfMessagesVisible`.

## 7. Testes de confiabilidade

| Teste | Frequência | Procedimento |
|---|---|---|
| Restore de banco (RDS snapshot) | trimestral | [runbook dr-restore](itsm/runbooks/dr-restore.md) |
| Restore de namespace (Velero) | trimestral | [runbook dr-restore](itsm/runbooks/dr-restore.md) |
| Injeção de falha no SQS | mensal (game day) | pausar publisher / simular 5xx e observar outbox |
| Carga do hot path | antes de campanhas | k6/Locust contra `POST /donations` |
| Rollback de deploy | por release de risco | `git revert` da tag no overlay + sync do ArgoCD |

## 8. Toil e automação

| Toil | Automação atual | Próximo passo |
|---|---|---|
| Build/push manual de imagens | GitHub Actions | — |
| Atualização de tag no Kustomize | job `update-gitops` | — |
| Deploy no cluster | ArgoCD (self-heal) | — |
| Criação de secrets do Grafana | manual (1x) | External Secrets Operator |
| Escala do worker por fila | HPA por CPU | KEDA por profundidade de fila |
| Rotação de credenciais | IRSA/OIDC (sem chave estática) | — |

## 9. Referências

- [Google SRE Workbook — Alerting on SLOs](https://sre.google/workbook/alerting-on-slos/)
- [Prometheus — histograms and summaries](https://prometheus.io/docs/practices/histograms/)
- [AWS Well-Architected — Reliability Pillar](https://docs.aws.amazon.com/wellarchitected/latest/reliability-pillar/welcome.html)
