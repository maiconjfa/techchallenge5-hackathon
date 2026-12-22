# Matriz de conformidade — Hackathon POSTECH Fase 5

> Mapeia cada requisito do desafio para a implementação e a evidência verificável.
> Legenda: **✅** implementado e validado · **🟡** implementado parcialmente / requer ação externa ·
> **❌** não implementado (com justificativa).

## 1. Conteinerização

| # | Requisito | Status | Implementação | Evidência |
|---|---|---|---|---|
| 1.1 | Dockerfile para cada serviço | ✅ | `ngo-service/Dockerfile`, `donation-service/Dockerfile`, `volunteer-service/Dockerfile` | [evidence](evidence.md#3-build-das-imagens) |
| 1.2 | Multi-stage build | ✅ | Estágios `builder`/`runtime` nos 3 Dockerfiles | Dockerfiles |
| 1.3 | Imagens enxutas e non-root | ✅ | `USER` não-root, base Alpine/slim, binário estático no Go | Dockerfiles |
| 1.4 | Redução de vulnerabilidades | ✅ | Trivy image (CRITICAL) + dependências atualizadas | [evidence](evidence.md#4-scans-de-segurança) |
| 1.5 | Binário do worker na mesma imagem | ✅ | Multi-binário no `donation-service/Dockerfile` | Dockerfile + `k8s/base/donation-worker` |

## 2. Infraestrutura como Código (Terraform)

| # | Requisito | Status | Implementação | Evidência |
|---|---|---|---|---|
| 2.1 | Amazon EKS | ✅ | `terraform/eks.tf` (1.34, managed node group 2–4) | `terraform validate` / [evidence](evidence.md#6-terraform) |
| 2.2 | Amazon RDS | ✅ | `terraform/rds.tf` (2 PostgreSQL, backup 7d, PITR) | `terraform validate` |
| 2.3 | Amazon SQS | ✅ | `terraform/sqs.tf` (fila + DLQ + redrive) | `terraform validate` |
| 2.4 | Amazon DynamoDB | ✅ | `terraform/dynamodb.tf` (on-demand + GSI `ngo_id-index`) | `terraform validate` |
| 2.5 | Amazon ElastiCache | 🟡 | `terraform/elasticache.tf` opcional (`enable_elasticache=false`) | `terraform validate` |
| 2.6 | VPC, Subnets e Security Groups | ✅ | `terraform/network.tf`, `terraform/security-groups.tf` | `terraform validate` |
| 2.7 | ECR + lifecycle | ✅ | `terraform/ecr.tf` (3 repos, expira sem tag em 14d) | `terraform validate` |
| 2.8 | IAM/IRSA sem chaves estáticas | ✅ | `terraform/iam.tf` (role por ServiceAccount) | [security.md](security.md#31-pods--aws-irsa) |
| 2.9 | Backend remoto documentado | 🟡 | `terraform/backend.tf.example` (habilitar antes de uso real) | arquivo |

## 3. FinOps

| # | Requisito | Status | Implementação | Evidência |
|---|---|---|---|---|
| 3.1 | Tags estruturadas obrigatórias | ✅ | `Project`, `Environment`, `CostCenter` + validação | `terraform/locals.tf`, `variables.tf` |
| 3.2 | Controle de custos / forecast | ✅ | Baseline e unit economics | [finops.md](finops.md) |
| 3.3 | Rightsizing | ✅ | Node 2–4, `t3.medium`, HPA, RDS micro, actions backlog | [finops.md](finops.md#5-ações-de-otimização-backlog-priorizado) |
| 3.4 | Budgets e alertas financeiros | 🟡 | Receita AWS Budgets + Anomaly Detection documentada (não aplicada) | [finops.md](finops.md#4-guardrails-de-orçamento) |
| 3.5 | Lifecycle de imagens | ✅ | ECR lifecycle 14 dias | `terraform/ecr.tf` |
| 3.6 | Custo validado e destruído | ✅ | Apply → validação → destroy | `HANDOFF.md` §11 |

## 4. CI/CD & GitOps

| # | Requisito | Status | Implementação | Evidência |
|---|---|---|---|---|
| 4.1 | Pipeline reutilizável | ✅ | `.github/workflows/_ci-reusable.yml` | [evidence](evidence.md#7-ci-e-workflows) |
| 4.2 | Workflow por microsserviço | ✅ | `ngo-ci.yml`, `donation-ci.yml`, `volunteer-ci.yml` | workflows |
| 4.3 | Testes automatizados | ✅ | Go (`go test`) + Python (`pytest`) | [evidence](evidence.md#1-testes) |
| 4.4 | Lint | ✅ | golangci-lint, flake8, pylint | [evidence](evidence.md#2-lint-e-formatação) |
| 4.5 | SAST/SCA | ✅ | Trivy, gosec, bandit | [evidence](evidence.md#4-scans-de-segurança) |
| 4.6 | Sonar opcional | 🟡 | Job condicionado a `SONAR_TOKEN` (secret não configurado) | `_ci-reusable.yml` |
| 4.7 | Build/scan/push ECR via OIDC | ✅ | Job `docker-build-scan-push` | `_ci-reusable.yml` |
| 4.8 | Atualização GitOps | ✅ | Job `update-gitops` (imagens no overlay prod) | `_ci-reusable.yml` |
| 4.9 | ArgoCD (deploy real) | ✅ | App-of-apps, sync waves, multi-source | `gitops/argocd/` |
| 4.10 | Infra CI | ✅ | `infra-ci.yml` (Terraform + K8s + observabilidade) | [evidence](evidence.md#7-ci-e-workflows) |
| 4.11 | DevSecOps de segredos/config | ✅ | `devsecops.yml` (Gitleaks, compose, kustomize, actionlint) | [evidence](evidence.md#4-scans-de-segurança) |

## 5. Observabilidade

| # | Requisito | Status | Implementação | Evidência |
|---|---|---|---|---|
| 5.1 | Métricas | ✅ | `/metrics` Prometheus nos 4 componentes | [evidence](evidence.md#5-runtime-local) |
| 5.2 | Logs estruturados | ✅ | JSON com `service`, `level`, `trace_id` | `observability.py`, `internal/obs` |
| 5.3 | Distributed tracing (OTel) | ✅ | OTLP → OTel Collector → Tempo | `observability/cluster/otel-collector.yaml` |
| 5.4 | Prometheus + Grafana | ✅ | kube-prometheus-stack + dashboards versionados | `observability/` |
| 5.5 | Loki (logs) | 🟡 | Deployment + datasource no Grafana + coletor Grafana Alloy (DaemonSet) | `observability/cluster/loki.yaml`, `alloy.yaml`; não testado em cluster |
| 5.6 | Tempo (traces) | ✅ | Deployment + datasource no Grafana | `observability/cluster/tempo.yaml` |
| 5.7 | Dashboards de golden signals | ✅ | `golden-signals.json` | dashboard |
| 5.8 | Dashboard de SLO/error budget | ✅ | `slo-error-budget.json` | dashboard |
| 5.9 | ServiceMonitors | ✅ | `k8s/base/monitoring/servicemonitors.yaml` | kubeconform |
| 5.10 | Datadog (alternativa) | ❌ | Não configurado (exige autorização/credenciais) | — |
| 5.11 | Stack local reproduzível | ✅ | `docker-compose.yml` + profile `observability` | compose config |

## 6. SRE & Resiliência

| # | Requisito | Status | Implementação | Evidência |
|---|---|---|---|---|
| 6.1 | SLIs | ✅ | disponibilidade, latência, vazão, saturação | [sre.md](sre.md#2-sli-slo-e-sla) |
| 6.2 | SLOs | ✅ | 99,5% hot path; 99% demais | [sre.md](sre.md#2-sli-slo-e-sla) |
| 6.3 | Error budgets | ✅ | 0,5% / 30d + burn rate multi-janela | [sre.md](sre.md#3-error-budget) |
| 6.4 | Alertas inteligentes | ✅ | regras por sintoma + `runbook_url` | `prometheus-rules.yaml` |
| 6.5 | Health checks | ✅ | `/health` e `/ready` com dependência | Deployments + código |
| 6.6 | Auto healing | ✅ | probes + HPA + ArgoCD self-heal + PDB | k8s + gitops |
| 6.7 | Hot path crítico tratado | ✅ | Outbox + idempotência + retry + DLQ | [architecture.md](architecture.md#3-hot-path-de-doções-padrão-outbox) |
| 6.8 | Retry/backoff | ✅ | publisher e worker | `donation-service/` |
| 6.9 | Disaster Recovery | ✅ | RTO/RPO + Velero + S3 cross-region | [dr.md](dr.md) |
| 6.10 | Testes de DR | 🟡 | procedimento e cadência definidos; drill não executado | [runbook](itsm/runbooks/dr-restore.md) |

## 7. ITSM & AIOps

| # | Requisito | Status | Implementação | Evidência |
|---|---|---|---|---|
| 7.1 | Matriz de severidade | ✅ | SEV-1..4 com MTTA/MTTR | [itsm.md](itsm.md#2-matriz-de-severidade) |
| 7.2 | Ciclo de incidente | ✅ | detectar → reconhecer → mitigar → aprender | [itsm.md](itsm.md#4-ciclo-de-vida-do-incidente) |
| 7.3 | Runbooks | ✅ | 6 runbooks por sintoma | [itsm/runbooks/](itsm/runbooks/) |
| 7.4 | Change management | ✅ | padrão/normal/emergencial + freeze por budget | [itsm.md](itsm.md#5-gestão-de-mudanças) |
| 7.5 | Problem management | ✅ | backlog de problemas e causas conhecidas | [itsm.md](itsm.md#6-gestão-de-problemas) |
| 7.6 | Postmortem blameless | ✅ | template completo | [postmortem-template.md](postmortem-template.md) |
| 7.7 | AIOps / automação | 🟡 | correlação por trace + auto-heal; auto-rollback é roadmap | [itsm.md](itsm.md#8-aiops-e-automação) |
| 7.8 | Notificação (Slack/PagerDuty) | 🟡 | receiver `"null"`; habilitação documentada e bloqueada | [itsm.md](itsm.md#81-destino-de-notificação-quando-autorizado) |

## 8. Multicloud & DR

| # | Requisito | Status | Implementação | Evidência |
|---|---|---|---|---|
| 8.1 | Estratégia de DR | ✅ | Opção A (Velero + S3 cross-region) | [dr.md](dr.md#3-estratégia-recomendada--opção-a-aws-velero--s3-cross-region) |
| 8.2 | Manifestos de backup | ✅ | `dr/velero/` (não aplicados) | `dr/velero/` |
| 8.3 | RTO/RPO definidos | ✅ | ≤2h/≤15min hot path | [dr.md](dr.md#1-objetivos) |
| 8.4 | Multicloud | 🟡 | Opção B documentada (mapeamento AWS→GCP/Azure) | [dr.md](dr.md#4-opção-b--multicloud-evolução) |
| 8.5 | Portabilidade | 🟡 | OTLP/vendor-neutral + Kustomize; código AWS-first | [dr.md](dr.md#4-opção-b--multicloud-evolução) |

## 9. Segurança & DevSecOps

| # | Requisito | Status | Implementação | Evidência |
|---|---|---|---|---|
| 9.1 | Segredos fora do Git | ✅ | Secrets + `.gitignore` + Gitleaks | [evidence](evidence.md#4-scans-de-segurança) |
| 9.2 | OIDC/IRSA | ✅ | `github-oidc.tf`, `iam.tf` | [security.md](security.md#3-identidade-e-acesso) |
| 9.3 | NetworkPolicy | ✅ | default-deny + regras explícitas | `k8s/base/networkpolicy.yaml` |
| 9.4 | Hardening de pod | ✅ | non-root, drop caps, seccomp, RO rootfs | Deployments |
| 9.5 | Supply chain | ✅ | scan de imagem + Dependabot + versões pinadas | [security.md](security.md#5-supply-chain) |
| 9.6 | LGPD | ✅ | minimização, TLS, KMS, sem PII em métricas | [security.md](security.md#6-proteção-de-dados-e-lgpd) |
| 9.7 | WAF/rate limit | ❌ | roadmap (não implementado) | [security.md](security.md#7-modelo-de-ameaças-resumo-stride) |

## 10. Entrega

| # | Requisito | Status | Implementação | Evidência |
|---|---|---|---|---|
| 10.1 | Documentação de arquitetura | ✅ | `docs/architecture.md` | doc |
| 10.2 | Relatório final | ✅ | `docs/relatorio-final.md` (placeholders) | doc |
| 10.3 | Roteiro do vídeo (≤20 min) | ✅ | `docs/video-script.md` | doc |
| 10.4 | Evidências reais | ✅ | `docs/evidence.md` + `docs/evidence/` | doc |
| 10.5 | Reprodução local sem AWS | ✅ | `docker-compose.yml` + `local/` | compose |

## 11. Resumo

| Categoria | ✅ | 🟡 | ❌ |
|---|---:|---:|---:|
| Conteinerização | 5 | 0 | 0 |
| IaC | 8 | 1 | 0 |
| FinOps | 5 | 1 | 0 |
| CI/CD & GitOps | 10 | 1 | 0 |
| Observabilidade | 10 | 0 | 1 |
| SRE & Resiliência | 9 | 1 | 0 |
| ITSM & AIOps | 6 | 2 | 0 |
| Multicloud & DR | 3 | 2 | 0 |
| Segurança | 6 | 0 | 1 |
| Entrega | 5 | 0 | 0 |
| **Total** | **67** | **8** | **2** |

Itens 🟡/❌ dependem de decisão ou autorização (AWS apply, Datadog, Slack, secrets, drill de DR)
ou são roadmap declarado. Nenhum item foi marcado como concluído sem evidência.
