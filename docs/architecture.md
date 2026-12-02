# Arquitetura — SolidaryTech

> Escopo: visão lógica e operacional do ecossistema entregue no Hackathon POSTECH Fase 5.
> Complementa [README.md](../README.md), [k8s/README.md](../k8s/README.md) e
> [terraform/README.md](../terraform/README.md).

## 1. Visão geral

A SolidaryTech é uma plataforma de doações composta por **três microsserviços independentes**,
cada um com stack própria, comunicando-se com serviços gerenciados da AWS. O caminho crítico de
doações foi separado em **API** e **worker assíncrono** para desacoplar disponibilidade de
processamento.

```mermaid
flowchart LR
    U[Cliente / Doador] -->|HTTPS| ALB[ALB Ingress]
    ALB --> NGO[ngo-service<br/>Flask :8081]
    ALB --> DON[donation-service<br/>Go :8082]
    ALB --> VOL[volunteer-service<br/>Flask :8083]

    NGO --> RDS_NGO[(RDS PostgreSQL<br/>ngo_db)]
    DON --> RDS_DON[(RDS PostgreSQL<br/>donation_db)]
    VOL --> DDB[(DynamoDB<br/>SolidaryTechVolunteers<br/>+ GSI ngo_id-index)]

    DON -->|INSERT + outbox<br/>transação| RDS_DON
    DON -->|publisher: claim<br/>+ SendMessage| SQS[(SQS<br/>solidarytech-donations)]
    SQS -->|consome| WK[donation-worker<br/>:8090]
    WK -->|idempotência| RDS_DON
    SQS -->|falha após N tentativas| DLQ[(SQS DLQ)]
    WK -->|consome| DLQ

    subgraph Observabilidade
      PROM[Prometheus] --> GRAF[Grafana]
      LOKI[Loki] --> GRAF
      TEMPO[Tempo] --> GRAF
      OTEL[OTel Collector] --> PROM
      OTEL --> TEMPO
      OTEL --> LOKI
    end

    NGO -. /metrics .-> PROM
    DON -. /metrics .-> PROM
    VOL -. /metrics .-> PROM
    WK -. /metrics .-> PROM
    NGO -. traces/logs .-> OTEL
    DON -. traces/logs .-> OTEL
    VOL -. traces/logs .-> OTEL
    WK -. traces/logs .-> OTEL
```

## 2. Microsserviços

| Serviço | Stack | Responsabilidade | Persistência | Porta |
|---|---|---|---|---|
| `ngo-service` | Python 3.11 + Flask + gunicorn | CRUD de ONGs (`POST/GET /ngos`) | RDS PostgreSQL `ngo_db` | 8081 |
| `donation-service` | Go 1.26 (stdlib HTTP) | Hot path: registrar doações e publicar eventos | RDS PostgreSQL `donation_db` + SQS | 8082 |
| `donation-worker` | Go 1.26 | Consumir SQS/DLQ e finalizar o processamento de forma idempotente | RDS PostgreSQL `donation_db` | 8090 |
| `volunteer-service` | Python 3.11 + Flask + boto3 | Cadastro e consulta de voluntários por ONG | DynamoDB | 8083 |

Todos os serviços expõem:

- `GET /health` — liveness simples (processo vivo).
- `GET /ready` — readiness com verificação de dependência (DB/fila), usado pelo Kubernetes.
- `GET /metrics` — métricas Prometheus no padrão `solidarytech_http_*`.

## 3. Hot path de doações (padrão Outbox)

O fluxo foi desenhado para **não perder eventos** e **não duplicar efeitos**:

```mermaid
sequenceDiagram
    autonumber
    participant C as Cliente
    participant API as donation-service
    participant DB as PostgreSQL
    participant P as Outbox Publisher
    participant Q as SQS
    participant W as donation-worker

    C->>API: POST /donations (Idempotency-Key)
    API->>DB: BEGIN
    API->>DB: INSERT donation (idempotente por chave)
    API->>DB: INSERT outbox_event (status=pending)
    API->>DB: COMMIT
    API-->>C: 201 Created (mesmo response em retry)

    loop a cada OUTBOX_POLL_INTERVAL
        P->>DB: claim lote pendente (status=processing, locked_until)
        P->>Q: SendMessage(evento)
        alt envio OK
            P->>DB: status=published
        else falha
            P->>DB: attempts++, backoff exponencial
        end
    end

    Q->>W: ReceiveMessage (long polling)
    W->>DB: processa com chave de idempotência
    alt sucesso
        W->>Q: DeleteMessage
    else erro transitório
        W->>Q: ChangeMessageVisibility (backoff)
    else erro permanente / maxReceiveCount
        Q-->>DLQ: redrive
    end
```

Garantias:

| Propriedade | Implementação |
|---|---|
| Atomicidade | Doação e evento de outbox na **mesma transação** (`donation-service/internal/store`). |
| Idempotência da API | Cabeçalho `Idempotency-Key` + unicidade no banco; retry devolve o mesmo resultado. |
| Entrega pelo menos uma vez | Outbox com claim (`processing` + `locked_until`) e reenvio após TTL. |
| Consumo idempotente | Worker registra a chave processada antes de aplicar efeitos. |
| Retry com backoff | `OUTBOX_MAX_ATTEMPTS`, atraso exponencial no publisher e visibility timeout no SQS. |
| Dead-letter | Fila `solidarytech-donations-dlq` após `maxReceiveCount`; worker também a consome. |
| Rastreabilidade | `traceparent` propagado como atributo da mensagem SQS. |

## 4. Observabilidade

Três pilares, com correlação por `trace_id`:

| Pilar | Componente | Onde os dados nascem |
|---|---|---|
| Métricas | Prometheus + kube-prometheus-stack | `/metrics` dos serviços + ServiceMonitors |
| Logs | Loki | logs JSON estruturados (`service`, `level`, `trace_id`) |
| Traces | Tempo | spans OTLP exportados para o OTel Collector |

- **Local:** Docker Compose com profile `observability` (Prometheus, Grafana, Loki, Tempo, OTel).
- **Cluster:** `observability/` (Kustomize) + `kube-prometheus-stack` via ArgoCD.
- **Dashboards:** `observability/dashboards/golden-signals.json` e `slo-error-budget.json`.
- **Alertas:** `observability/cluster/prometheus-rules.yaml` (SLI, burn rate multi-janela, outbox e DLQ).

Detalhes de SLO e error budget estão em [sre.md](sre.md).

## 5. Entrega e operação (GitOps)

```mermaid
flowchart LR
    DEV[git push / PR] --> CI[GitHub Actions<br/>build, testes, DevSecOps]
    CI -->|push main| ECR[(ECR)]
    CI -->|commit images.newTag| GITOPS[gitops/<br/>k8s/overlays/prod]
    GITOPS --> ARGO[ArgoCD<br/>app-of-apps]
    ARGO --> KPS[kube-prometheus-stack<br/>wave 10]
    ARGO --> OBS[observability<br/>wave 20]
    ARGO --> DEVNS[solidarytech-dev<br/>wave 30]
    ARGO --> PRODNS[solidarytech-prod<br/>wave 30]
```

- **App-of-apps:** `gitops/argocd/root-app.yaml` reconcilia `gitops/argocd/apps/`.
- **Sync waves:** 10 (Prometheus Operator) → 20 (observabilidade) → 30 (workloads).
- **Multi-source:** o chart `kube-prometheus-stack` vem do repositório Helm e os values do
  próprio repositório Git (`observability/cluster/kube-prometheus-stack-values.yaml`).
- **Promoção:** CI atualiza `images[].newTag`; ArgoCD converge. Sem `kubectl apply` manual.

## 6. Infraestrutura (Terraform)

| Camada | Recursos |
|---|---|
| Rede | VPC `10.0.0.0/16`, 4 subnets públicas em 2 AZs, IGW, route tables |
| Computação | EKS 1.34, managed node group `t3.medium` (2–4 nós) |
| Dados | 2 RDS PostgreSQL (`db.t3.micro`, 20–100 GiB), DynamoDB + GSI `ngo_id-index` |
| Mensageria | SQS principal + DLQ com redrive policy |
| Imagens | 3 repositórios ECR |
| Identidade | OIDC do EKS (IRSA) + OIDC do GitHub Actions + roles por ServiceAccount |
| Observação | CloudWatch logs do control plane (retenção 30 dias) |

Sem credenciais estáticas: pods usam **IRSA** e o CI usa **OIDC** para assumir a role de deploy.

## 7. Segurança em camadas

- **Rede:** NetworkPolicies default-deny e liberação explícita entre serviços e scrape.
- **Pod:** `runAsNonRoot`, `seccompProfile: RuntimeDefault`, `allowPrivilegeEscalation: false`,
  `readOnlyRootFilesystem` no worker e nas stacks de observabilidade.
- **Dados:** segredos via Kubernetes Secret (`secretGenerator`) e GitHub Secrets; nada no Git.
- **Supply chain:** Trivy (fs + image + config), gosec/bandit, Gitleaks, kubeconform, actionlint.
- **AWS:** bucket/DB privados, IRSA por mínimo privilégio, role do GitHub restrita à `main`.

## 8. Decisões e trade-offs

| Decisão | Motivo | Custo/limitação |
|---|---|---|
| Outbox em vez de publish direto no handler | Evita evento perdido se o SQS falhar após o commit | Latência eventual (poll interval) |
| Worker separado da API | Escala e falha independentes | Mais um Deployment para operar |
| `donation-worker` na mesma imagem da API | Build único, binários distintos | Imagem um pouco maior |
| RDS single-AZ por padrão | Custo do hackathon | RTO maior; Multi-AZ documentado em [dr.md](dr.md) |
| Sem PVC para Prometheus/Loki/Tempo no cluster | Simplicidade e custo | Retenção limitada; produção exige EBS + Velero |
| ArgoCD em vez de `kubectl apply` no CI | Convergência e auditoria | Requer ArgoCD instalado (bootstrap manual) |

## 9. Limites conhecidos

- Placeholders `000000000000` e `REPLACE_*` precisam ser substituídos antes de qualquer deploy real.
- O cluster e o ArgoCD **não** são provisionados por este repositório; o bootstrap do ArgoCD é manual.
- `donation-service` ainda usa `pgx/v4` (manutenção); migração para v5 é evolução planejada.
- Em produção, usar tags imutáveis/SHA de imagem e habilitar `readOnlyRootFilesystem` na API.
