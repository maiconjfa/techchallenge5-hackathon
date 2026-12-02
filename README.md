# 🚀 SolidaryTech — Hackathon Fase 5

Bem-vindo ao repositório oficial da **SolidaryTech**.

Este monorepo contém os microsserviços que compõem a plataforma da ONG e servirá como base para os desafios do Hackathon Fase 5.

O objetivo principal deste projeto é aplicar conceitos modernos de:

- SRE (Site Reliability Engineering)
- FinOps
- Multicloud
- ITSM
- Observabilidade
- Resiliência
- Kubernetes & GitOps
- Infraestrutura como Código (IaC)

---

# 🏗️ Arquitetura dos Microsserviços

O ecossistema é composto por **3 microsserviços independentes** e um **worker assíncrono**,
desenvolvidos com tecnologias diferentes para simular um ambiente corporativo distribuído.

> 📚 **Documentação da entrega:** [docs/README.md](docs/README.md) — arquitetura, SRE, FinOps,
> ITSM, DR, segurança, [matriz de conformidade](docs/compliance-matrix.md),
> [evidências](docs/evidence.md) e [roteiro do vídeo](docs/video-script.md).

---

## 1️⃣ NGO Service — Cadastro de ONGs

| Item | Valor |
|---|---|
| Linguagem | Python 3.9+ |
| Framework | Flask |
| Banco de Dados | PostgreSQL |
| Porta Local | `8081` |

### 📌 Descrição
Responsável pelo gerenciamento e cadastro das ONGs parceiras da plataforma.

---

## 2️⃣ Donation Service — Processamento de Doações

| Item | Valor |
|---|---|
| Linguagem | Go 1.26+ |
| Banco de Dados | PostgreSQL |
| Mensageria | AWS SQS + DLQ |
| Porta Local | `8082` (API) · `8090` (worker) |

### 📌 Descrição
Este é o **Hot Path** da aplicação.

Responsável pelo processamento das doações e publicação de eventos assíncronos em filas para processamento posterior.

O fluxo usa **Outbox transacional** (doação e evento na mesma transação), **idempotência**
(`Idempotency-Key` na API e `processed_events` no worker), **retry com backoff** e **DLQ** para
mensagens envenenadas. A API e o worker compartilham a mesma imagem; o Deployment escolhe o
binário por `command`. Detalhes em [docs/architecture.md](docs/architecture.md#3-hot-path-de-doções-padrão-outbox).

---

## 3️⃣ Volunteer Service — Gestão de Voluntários

| Item | Valor |
|---|---|
| Linguagem | Python 3.9+ |
| Framework | Flask |
| Banco de Dados | AWS DynamoDB |
| Porta Local | `8083` |

### 📌 Descrição
Gerencia o cadastro e inscrição de voluntários interessados em apoiar as ONGs parceiras.

Utiliza armazenamento NoSQL nativo da AWS com foco em escalabilidade.

---

# 📁 Estrutura do Repositório

```text
.
├── ngo-service/          # Python/Flask + observabilidade (métricas, logs, tracing)
├── donation-service/     # Go: API (raiz), worker/, internal/ (outbox, store, obs)
├── volunteer-service/    # Python/Flask + DynamoDB (GSI ngo_id-index)
├── k8s/                  # Kustomize: base, overlays dev/prod, worker, monitoring
├── terraform/            # IaC: VPC, EKS, RDS, SQS, DynamoDB, ECR, IAM e cache opcional
├── gitops/               # ArgoCD: AppProject, app-of-apps e Applications
├── observability/        # Dashboards, alertas (SLI/SLO) e stack do cluster
├── local/                # Init do Postgres/LocalStack para o ambiente local
├── dr/                   # Velero: backup/restore (não aplicado por padrão)
├── docs/                 # Arquitetura, SRE, FinOps, ITSM, DR, evidências e relatório
├── docker-compose.yml    # Stack local completa (inclui profile observability)
└── .github/workflows/    # CI/CD e DevSecOps (GitHub Actions)
```

---

# ⚡ Caminho rápido — ambiente local completo (sem AWS)

A forma recomendada de validar a entrega é subir a stack completa com Docker Compose:
3 microsserviços + worker + Postgres + LocalStack (SQS/DynamoDB) e, opcionalmente,
Prometheus/Grafana/Loki/Tempo/OTel.

```bash
cp .env.example .env
docker compose up -d --build

# Serviços
curl -s localhost:8081/ready
curl -s localhost:8082/ready
curl -s localhost:8083/ready
curl -s localhost:8090/ready
```

| Componente | URL |
|---|---|
| NGO Service | http://localhost:8081 |
| Donation Service | http://localhost:8082 |
| Volunteer Service | http://localhost:8083 |
| Donation Worker | http://localhost:8090 |
| Grafana (profile `observability`) | http://localhost:3000 |
| Prometheus (profile `observability`) | http://localhost:9090 |

```bash
# Subir com observabilidade
docker compose --profile observability up -d --build

# Encerrar preservando volumes
docker compose down
```

Os scripts em `local/` criam os bancos e provisionam SQS/DynamoDB no LocalStack automaticamente.
As etapas manuais abaixo continuam válidas para rodar sem containers.


---

# 🚀 Executando Localmente

Antes de realizar deploy em Kubernetes e automatizações CI/CD, recomenda-se validar todo o ambiente localmente.

---

# ✅ Pré-requisitos

Certifique-se de possuir os seguintes itens instalados:

- Python 3.11+
- Go 1.26+
- Docker (opcional, mas recomendado)
- PostgreSQL
- AWS CLI configurado
- Credenciais AWS válidas

---

# 🛠️ Passo 1 — Preparação da Infraestrutura

## PostgreSQL

Crie dois bancos de dados independentes:

### Banco `ngo_db`

Execute:

```sql
ngo-service/db/init.sql
```

### Banco `donation_db`

Execute:

```sql
donation-service/db/init.sql
```

---

## AWS DynamoDB

Crie a tabela:

| Configuração | Valor |
|---|---|
| Nome da Tabela | `SolidaryTechVolunteers` |
| Partition Key | `volunteer_id` |
| Tipo | `String` |

---

## AWS SQS

Crie uma fila do tipo **Standard Queue**.

Exemplo:

```text
https://sqs.us-east-1.amazonaws.com/1234567890/solidary-donations
```

Guarde a URL da fila para utilizar nas variáveis de ambiente.

---

# ⚙️ Passo 2 — Variáveis de Ambiente

Crie um arquivo `.env` dentro de cada microsserviço.

---

## 📄 ngo-service/.env

```env
PORT=8081
DATABASE_URL="postgres://SEU_USUARIO:SUA_SENHA@localhost:5432/ngo_db"
```

---

## 📄 donation-service/.env

```env
PORT=8082
DATABASE_URL="postgres://SEU_USUARIO:SUA_SENHA@localhost:5432/donation_db"

AWS_REGION="us-east-1"
AWS_SQS_URL="SUA_URL_DA_FILA_SQS"
```

---

## 📄 volunteer-service/.env

```env
PORT=8083

AWS_REGION="us-east-1"
AWS_DYNAMODB_TABLE="SolidaryTechVolunteers"
```

---

# ▶️ Passo 3 — Inicializando os Serviços

Abra **3 terminais separados**.

---

## 🟣 Terminal 1 — NGO Service

```bash
cd ngo-service

pip install -r requirements.txt

gunicorn --bind 0.0.0.0:8081 app:app
```

---

## 🟠 Terminal 2 — Donation Service

```bash
cd donation-service

go mod tidy

go run .
```

---

## 🔵 Terminal 3 — Volunteer Service

```bash
cd volunteer-service

pip install -r requirements.txt

gunicorn --bind 0.0.0.0:8083 app:app
```

---

# 🌐 Portas Locais

| Serviço | URL |
|---|---|
| NGO Service | http://localhost:8081 |
| Donation Service | http://localhost:8082 |
| Volunteer Service | http://localhost:8083 |
| Donation Worker | http://localhost:8090 |

---

# 🎯 Objetivos do Hackathon

O código fornecido representa apenas a base do software.

O verdadeiro desafio está na engenharia, operação e resiliência da plataforma.

---

# 📦 Conteinerização

- Criar Dockerfiles
- Otimizar imagens
- Implementar estratégias multi-stage build
- Reduzir vulnerabilidades

---

# ☁️ Infraestrutura como Código (Terraform)

Provisionar:

- Amazon EKS
- Amazon RDS
- Amazon ElastiCache
- Amazon SQS
- Amazon DynamoDB
- VPC, Subnets e Security Groups

## 💰 FinOps

Implementar:

- Tags estruturadas
- Controle de custos
- Rightsizing
- Budgets e alertas financeiros

---

# 🔄 CI/CD & GitOps

Pipelines implementados com **GitHub Actions** em `.github/workflows/`
(detalhes e configuração de secrets em [`.github/workflows/README.md`](.github/workflows/README.md)):

| Workflow | Escopo |
|---|---|
| `_ci-reusable.yml` | Pipeline DevSecOps reutilizável: testes, lint, SAST/SCA, Sonar opcional, build/scan/push da imagem e atualização do Kustomize |
| `ngo-ci.yml` | `ngo-service` (Python/Flask) |
| `donation-ci.yml` | `donation-service` (Go) |
| `volunteer-ci.yml` | `volunteer-service` (Python/Flask) |
| `infra-ci.yml` | Terraform (`fmt`, `validate`, `tflint`, Trivy) e Kubernetes (`kustomize build`, `kubeconform`, Trivy) |
| `devsecops.yml` | Gitleaks, `docker compose config`, JSON dos dashboards, overlays Kustomize, kubeconform e `actionlint` |

O que é automatizado:

- **Testes** unitários (`pytest` e `go test`) em todo Pull Request e push na `main`
- **Lint** (`golangci-lint`, `flake8` e `pylint`)
- **SAST/SCA** com **Trivy**, **gosec** e **bandit** (regras de bloqueio para CRITICAL/HIGH)
- **SonarQube/SonarCloud** opcional via secret `SONAR_TOKEN`
- **Build multi-stage** das 3 imagens Docker, scan da imagem e push no **Amazon ECR** via **OIDC**
- **CD GitOps**: atualização automática de `images.newName/newTag` em `k8s/overlays/prod` e commit

> Nenhuma credencial estática é usada: a role AWS é assumida via OIDC
> (`terraform/github-oidc.tf` → output `github_actions_role_arn` → secret `AWS_ROLE_ARN`).
> O deploy no cluster é feito por **ArgoCD** em modo GitOps: `gitops/argocd/root-app.yaml`
> (app-of-apps com sync waves) aplica `gitops/argocd/apps/`, que por sua vez aponta para
> `k8s/overlays/dev`, `k8s/overlays/prod` e `observability/`. `selfHeal` e `prune` corrigem
> divergências. O pipeline atualiza as imagens no overlay de produção; o ArgoCD sincroniza.

### Executando os testes localmente

```bash
# Python (ngo-service e volunteer-service)
cd ngo-service && python -m venv .venv && source .venv/bin/activate
pip install -r requirements.txt pytest && pytest

# Go (donation-service)
cd donation-service && go test -v -cover ./...
```

---

# 📊 Observabilidade

A stack é **vendor-neutral** (OpenTelemetry) e versionada no repositório:

| Sinal | Implementação |
|---|---|
| Métricas | `/metrics` Prometheus em todos os componentes (`solidarytech_http_*`, outbox, worker, DLQ) |
| Logs | JSON estruturado com `service`, `level` e `trace_id` |
| Traces | OTLP → OTel Collector → Tempo |
| Dashboards | `observability/dashboards/golden-signals.json` e `slo-error-budget.json` |
| Alertas | `observability/cluster/prometheus-rules.yaml` (SLI/SLO, burn rate, outbox, DLQ) |

No cluster, o **kube-prometheus-stack** é instalado via ArgoCD (multi-source) junto com Loki,
Tempo e o OTel Collector. Localmente, use `docker compose --profile observability up`.

Detalhes: [docs/sre.md](docs/sre.md) · [docs/architecture.md](docs/architecture.md).

---

# 🛡️ SRE & Resiliência

- **SLIs:** disponibilidade, latência p95, vazão e saturação.
- **SLOs:** 99,5% no hot path e 99% nos demais, com error budget de 30 dias.
- **Alertas por sintoma:** burn rate multi-janela, latência, backlog de outbox e DLQ — cada um
  com `runbook_url`.
- **Health checks:** `/health` (liveness) e `/ready` (dependência) em todos os serviços.
- **Auto healing:** probes, HPA, PDB, ArgoCD `selfHeal` e retry/backoff no fluxo assíncrono.
- **DR:** Velero + S3 cross-region, RTO ≤ 2 h e RPO ≤ 15 min no hot path.

Detalhes: [docs/sre.md](docs/sre.md) · [docs/dr.md](docs/dr.md) ·
[docs/itsm/runbooks/](docs/itsm/runbooks/).

## 🔥 Foco Principal

O `donation-service` deve ser tratado como componente crítico da plataforma.

---

# 📚 Tecnologias Envolvidas

- Python
- Flask
- Go
- PostgreSQL
- DynamoDB
- AWS SQS
- Docker
- Kubernetes
- Terraform
- GitOps
- OpenTelemetry

---

# 📋 Entregáveis do hackathon

| Frente | Onde está |
|---|---|
| Conteinerização | `*/Dockerfile` · [evidência](docs/evidence.md#3-build-das-imagens) |
| IaC + FinOps | `terraform/` · [docs/finops.md](docs/finops.md) · [evidência](docs/evidence.md#6-terraform) |
| CI/CD + GitOps | `.github/workflows/` · `gitops/` · [evidência](docs/evidence.md#7-ci-e-workflows) |
| Observabilidade + SRE | `observability/` · `k8s/base/monitoring/` · [docs/sre.md](docs/sre.md) |
| ITSM + DR | `docs/itsm.md` · `dr/velero/` · [docs/dr.md](docs/dr.md) |
| Conformidade | [docs/compliance-matrix.md](docs/compliance-matrix.md) (67 ✅ · 8 🟡 · 2 ❌) |
| Evidências | [docs/evidence.md](docs/evidence.md) + `docs/evidence/` |
| Relatório e vídeo | [docs/relatorio-final.md](docs/relatorio-final.md) · [docs/video-script.md](docs/video-script.md) |

---

# 🤝 Contribuição

Este projeto foi criado exclusivamente para fins educacionais e execução do Hackathon Fase 5.

Sinta-se livre para evoluir a arquitetura, melhorar a observabilidade e implementar boas práticas de engenharia de plataforma.

---

# 🏁 Boa sorte!

Bom Hackathon 🚀

Faça a diferença com a **SolidaryTech** 💙