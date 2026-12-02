# Relatório Final — SolidaryTech · Hackathon POSTECH Fase 5

| Campo | Valor |
|---|---|
| **Aluno** | {{NOME}} |
| **RM** | {{RM}} |
| **Turma / Fase** | POSTECH — Fase 5 (Hackathon) |
| **Repositório** | {{LINK_REPO}} |
| **Vídeo de demonstração** | {{LINK_VIDEO}} |
| **Data de entrega** | {{DATA_ENTREGA}} |

> **Como preencher:** substitua todos os placeholders `{{...}}` antes de exportar o PDF.
> A matriz completa de requisitos está em [compliance-matrix.md](compliance-matrix.md); as saídas
> reais dos comandos estão em [evidence.md](evidence.md) e em `docs/evidence/`.

---

## 1. Resumo executivo

O desafio entregou o SolidaryTech como uma **plataforma operável**, não apenas como código
funcional. Partindo de três microsserviços (ONGs, doações e voluntários), a entrega cobre as cinco
frentes pedidas:

1. **Conteinerização** — imagens multi-stage, non-root e enxutas (54–194 MB), com API e worker do
   hot path compartilhando o mesmo artefato.
2. **Infraestrutura como Código e FinOps** — Terraform para VPC, EKS, RDS, SQS, DynamoDB, ECR e
   IAM/IRSA, com tags obrigatórias, forecast, rightsizing e um módulo de cache opcional e desligado.
3. **CI/CD e GitOps** — pipeline DevSecOps reutilizável, publicação no ECR via OIDC e ArgoCD
   app-of-apps com sync waves, self-heal e prune.
4. **Observabilidade e SRE** — métricas Prometheus, logs JSON com `trace_id`, tracing OTLP,
   dashboards versionados, SLI/SLO com error budget, alertas por sintoma e runbooks.
5. **ITSM, resiliência e DR** — severidade com MTTA/MTTR, ciclo de incidente, change/problem
   management, postmortem blameless, Velero + S3 cross-region e plano multicloud documentado.

O caminho crítico de doações foi redesenhado com **outbox transacional, idempotência, retry com
backoff e DLQ**, e isso é demonstrado ponta a ponta em ambiente local sem depender de AWS.

**Resultado da conformidade:** 77 requisitos avaliados — **67 atendidos e validados**, **8
parciais** (dependentes de autorização externa ou roadmap declarado) e **2 não implementados**
(Datadog e WAF/rate limit). Nenhum item foi marcado como concluído sem evidência.

---

## 2. Contexto e problema

A base recebida tinha três serviços funcionais, mas sem:

- Dockerfiles nem padronização de execução;
- infraestrutura reproduzível (ambiente criado manualmente);
- pipeline de qualidade/segurança e nenhum fluxo de entrega contínua;
- métricas, logs correlacionáveis ou tracing;
- SLOs, alertas acionáveis, runbooks ou processo de incidente;
- estratégia de backup/restore e continuidade;
- tratamento explícito de falha no caminho crítico de doações.

O risco central era o **hot path**: publicar no SQS logo após gravar a doação cria uma janela em
que a doação existe e o evento não. Em um sistema de doações isso significa dinheiro registrado sem
processamento — ou o inverso, evento duplicado.

---

## 3. Solução por frente

### 3.1 Conteinerização

| Serviço | Estratégia | Tamanho | Usuário |
|---|---|---|---|
| `donation-service` + `donation-worker` | builder Go → Alpine com binário estático | 54 MB | `app` |
| `ngo-service` | multi-stage `python:3.11-slim` + gunicorn | 184 MB | `app` |
| `volunteer-service` | multi-stage `python:3.11-slim` + gunicorn | 194 MB | `app` |

A API e o worker do `donation-service` usam **a mesma imagem**; o Deployment escolhe o binário por
`command`. Isso reduz artefatos, acelera o pipeline e elimina divergência de dependências entre os
dois papéis. Todos os containers rodam non-root, com root filesystem somente leitura, capabilities
removidas e `seccomp: RuntimeDefault` no Kubernetes.

**Evidência:** `docs/evidence/03-containers.txt`.

### 3.2 Infraestrutura como Código

| Recurso | Decisão | Justificativa |
|---|---|---|
| VPC | 2 AZs, subnets públicas/privadas, NAT | isolamento de dados e nós |
| EKS | 1.34, node group gerenciado 2–4 × `t3.medium` | HA com custo controlado |
| RDS | 2 × PostgreSQL `db.t3.micro`, backup 7d + PITR | RPO de 15 min no hot path |
| SQS | fila + DLQ + redrive policy | desacoplamento e retenção de falhas |
| DynamoDB | on-demand + GSI `ngo_id-index` | consulta de voluntários por ONG sem Scan |
| ECR | 3 repositórios + lifecycle 14 dias | higiene de imagens e custo |
| IAM | role por ServiceAccount (IRSA) | nenhuma chave estática |
| ElastiCache | módulo **opcional**, `enable_elasticache=false` | não provisionar o que não se usa |

**FinOps:** tags `Project`, `Environment` e `CostCenter` validadas em `variables.tf`; baseline de
custo em `docs/finops.md`; backlog de otimização priorizado por impacto; ECR lifecycle; HPA e PDB
para rightsizing elástico. O ambiente AWS foi provisionado apenas para validação e **destruído em
seguida** — custo recorrente zero após a entrega.

**Evidência:** `docs/evidence/05-terraform.txt` (`fmt`, `validate`, `tflint`).

### 3.3 CI/CD e GitOps

- **`_ci-reusable.yml`** centraliza: testes, lint, SAST/SCA (Trivy, gosec, bandit), Sonar opcional,
  build + scan da imagem, push no ECR via **OIDC** e atualização da tag no overlay de produção.
- **Um workflow por serviço** (`ngo-ci.yml`, `donation-ci.yml`, `volunteer-ci.yml`) chama o
  reutilizável com seus parâmetros.
- **`infra-ci.yml`** valida Terraform e Kubernetes (Kustomize + kubeconform + Trivy).
- **`devsecops.yml`** complementa com Gitleaks, validação do Compose, JSON dos dashboards,
  renderização dos overlays e `actionlint`.
- **ArgoCD** com `AppProject`, app-of-apps e sync waves: infraestrutura de observabilidade antes
  das aplicações; `selfHeal` e `prune` habilitados.

**Evidência:** `docs/evidence/06-kustomize-kubeconform.txt` e `04-lint.txt`.

### 3.4 Observabilidade e SRE

**Telemetria**

- `/metrics` em todos os componentes com o padrão `solidarytech_http_*` (requisições, duração,
  status) além de métricas de domínio: `donation_outbox_pending`,
  `donation_outbox_published_total`, `donation_worker_messages_total`,
  `donation_dlq_messages_total`.
- Logs estruturados em JSON com `service`, `level` e `trace_id`.
- Tracing OTLP → OTel Collector → Tempo; logs no Loki; Prometheus via ServiceMonitor.

**SLOs**

| Serviço | SLI | SLO (30d) | Error budget |
|---|---|---|---|
| `donation-service` | disponibilidade (2xx/3xx) | 99,5% | 0,5% (~3h36m) |
| `donation-service` | latência p95 < 500 ms | 99,0% | 1,0% |
| `ngo-service` / `volunteer-service` | disponibilidade | 99,0% | 1,0% |

Alertas são **por sintoma** (burn rate multi-janela, latência, backlog de outbox, DLQ) e cada um
carrega `runbook_url`. A escolha é deliberada: CPU alta sem impacto no usuário não abre incidente.

**Evidência:** `docs/evidence/07-runtime-health.txt` (6 targets `up`, 4 `/ready` em 200) e
`docs/evidence/08-runtime-e2e.txt`.

### 3.5 Hot path: outbox, idempotência, retry e DLQ

```text
POST /donations
  └─ transação: INSERT donation + INSERT donation_outbox (PENDING)
       └─ publisher: claim do evento (SKIP LOCKED) → SQS → status SENT
            └─ worker: INSERT processed_events (idempotência)
                 ├─ sucesso → marca doação como notificada
                 └─ falha → retry com backoff → DLQ após N tentativas
```

Propriedades garantidas e verificadas:

| Propriedade | Como é garantida | Evidência |
|---|---|---|
| Não perde evento | outbox na mesma transação da doação | `09-outbox-sqs.txt` |
| Não duplica efeito | `processed_events` + header de replay | `08-runtime-e2e.txt` |
| Tolera indisponibilidade do SQS | publisher com retry/backoff e pending métrico | `09-outbox-sqs.txt` |
| Isola envenenamento | DLQ + `dead_letter_events` + runbook | `dlq.md` |

**Demonstração real:** doação `201`, replay da mesma `Idempotency-Key` retorna `200` com
`Idempotent-Replay: true` e o mesmo `id`; outbox em `SENT`, `processed_events` com `donation-1`,
DLQ e fila vazias, métricas `published{success}=1` e `worker{processed}=1`.

### 3.6 ITSM e AIOps

- Matriz **SEV-1..SEV-4** com MTTA/MTTR e critérios de escalonamento.
- Ciclo de incidente: detectar → reconhecer → mitigar → aprender.
- **6 runbooks** por sintoma em `docs/itsm/runbooks/` (hot path, outbox/SQS, DLQ,
  observabilidade, restore de DR, pico de custo).
- Change management (padrão/normal/emergencial) com freeze automático por error budget.
- Problem management com backlog de causas conhecidas.
- Postmortem **blameless** em template versionado.
- AIOps atual: correlação por `trace_id` e auto-heal do ArgoCD; auto-rollback por SLO é roadmap
  declarado, não foi implementado.

### 3.7 DR e multicloud

| Item | Definição |
|---|---|
| RTO hot path | ≤ 2 h |
| RPO hot path | ≤ 15 min (RDS PITR) |
| Estratégia recomendada | Opção A — Velero + S3 cross-region (`us-east-1` → `us-west-2`) |
| Perda de região | RTO 4–8 h documentado |
| Multicloud | Opção B documentada (mapeamento AWS → GCP/Azure) |

Os manifests de `BackupStorageLocation` e `Schedule` estão em `dr/velero/` e **não foram
aplicados** — aplicar exigiria provisionar AWS. O drill de restore tem procedimento e cadência
definidos no runbook `dr-restore.md`, mas não foi executado (item marcado 🟡 na matriz).

---

## 4. Decisões e trade-offs

| Decisão | Alternativa descartada | Motivo |
|---|---|---|
| Outbox transacional | publicar direto no SQS | elimina janela de evento perdido; custo de latência aceitável |
| API e worker na mesma imagem | duas imagens separadas | menos artefatos e paridade de dependências |
| kube-prometheus-stack | Prometheus standalone | operadores e CRDs prontos, ServiceMonitor nativo |
| Alertas por sintoma | alertas por causa (CPU/memória) | reduz ruído e fadiga de alerta |
| ElastiCache opcional e desligado | provisionar Redis por requisito | a aplicação não usa cache; custo sem benefício |
| ArgoCD app-of-apps | aplicar manifests direto no CI | estado declarativo, self-heal e auditoria |
| Datadog não configurado | integrar agora | exigiria credenciais e autorização; Prometheus/Grafana cobrem o requisito |
| WAF/rate limit como roadmap | implementar parcialmente | sem tráfego real e sem ALB provisionado, seria entrega fictícia |

---

## 5. Validação e evidências

| Item | Comando | Resultado |
|---|---|---|
| Testes Go | `go test -cover .` / `./worker` | OK — 42,0% / 27,7% |
| Testes Python | `pytest` (2 serviços) | 10 + 10 passando |
| Lint | `flake8`, `pylint -E`, `actionlint` | exit 0 |
| Terraform | `fmt -check`, `validate`, `tflint` | válido |
| Manifestos | `kustomize build` + `kubeconform -strict` | 78 válidos, 0 inválidos |
| Runtime | 11 containers, `/ready` 200 ×4 | healthy |
| E2E | ONG → doação → replay → voluntário → GSI | 201/200/201/200 |
| Hot path | outbox, `processed_events`, SQS, DLQ | SENT / 1 / 0 / 0 |
| Segredos | `gitleaks detect` | nenhum achado |
| Imagens | `trivy image --severity CRITICAL` | 0 CRITICAL nas 3 imagens |

Arquivos brutos em `docs/evidence/`; comandos de reprodução em [evidence.md](evidence.md).
Reprodução local completa: `cp .env.example .env && docker compose up -d --build`.

---

## 6. Limitações e riscos residuais

| Item | Status | Mitigação |
|---|---|---|
| Datadog não integrado | ❌ | Prometheus/Grafana/Loki/Tempo cobrem observabilidade; integração documentada |
| WAF / rate limit | ❌ | roadmap; NetworkPolicy e limites de recurso existem |
| Drill de DR não executado | 🟡 | procedimento e cadência definidos; executar antes de produção |
| AWS Budgets não aplicado | 🟡 | receita e alertas documentados em `finops.md` |
| Notificação Slack/PagerDuty | 🟡 | receiver `null`; habilitação depende de credenciais |
| Sonar | 🟡 | job condicionado a `SONAR_TOKEN` |
| Cobertura Go do worker (27,7%) | 🟡 | caminho crítico coberto; ampliar testes de retry/DLQ |
| Branch protection / secrets | 🟡 | requer permissão administrativa do repositório |

Nenhum recurso AWS permanece provisionado. Nenhuma credencial foi versionada.

---

## 7. Próximos passos

1. Executar o drill de restore com Velero em ambiente de staging e registrar o tempo real.
2. Aplicar AWS Budgets e Anomaly Detection; revisar forecast com 30 dias de uso real.
3. Habilitar notificação Slack/PagerDuty e testar o caminho de escalonamento.
4. Ativar Sonar e elevar o gate de cobertura do worker.
5. Implementar auto-rollback por SLO (Argo Rollouts + análise de métricas).
6. Avaliar WAF/rate limit no ALB Ingress quando houver tráfego de produção.
7. Evoluir a Opção B (multicloud) apenas se houver requisito regulatório ou de custo.

---

## 8. Conclusão

A entrega transforma uma base funcional em uma plataforma com engenharia de operação: o hot path
não perde eventos nem duplica efeitos; a infraestrutura é reproduzível e etiquetada; a entrega é
automatizada e declarativa; a operação tem SLOs, alertas acionáveis e runbooks; e há um plano de
recuperação com RTO/RPO explícitos. Os itens não concluídos estão declarados com justificativa e
caminho de evolução — a matriz de conformidade reflete exatamente o que foi validado, sem
inflação de resultados.

---

## Anexos

- [architecture.md](architecture.md) — arquitetura e fluxos
- [sre.md](sre.md) — SLI/SLO/SLA e error budget
- [finops.md](finops.md) — custos, forecast e otimização
- [itsm.md](itsm.md) — incidentes, mudanças e problemas
- [dr.md](dr.md) — continuidade e DR
- [security.md](security.md) — DevSecOps e LGPD
- [compliance-matrix.md](compliance-matrix.md) — requisito → implementação → evidência
- [evidence.md](evidence.md) — evidências e reprodução
- [video-script.md](video-script.md) — roteiro da demonstração
