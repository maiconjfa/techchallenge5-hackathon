# Evidências de validação

Este documento lista as evidências **reais** coletadas durante a entrega. Cada seção traz o
comando executado, o arquivo com a saída bruta em [`docs/evidence/`](evidence/) e o critério de
aceite. Nenhuma saída foi editada manualmente.

> Ambiente: Linux, Go 1.26, Python 3.11, Docker Compose v2, Terraform 1.x, kubectl/kustomize.
> As evidências de runtime foram geradas com a stack local (`docker-compose.yml`) — sem AWS real.
> O provisionamento AWS foi validado em ciclo `apply → testes → destroy` e está documentado em
> `HANDOFF.md`; **nada permanece provisionado**.

## Índice

| # | Evidência | Arquivo | Resultado |
|---|---|---|---|
| 1 | [Testes](#1-testes) | [`01-go-test.txt`](evidence/01-go-test.txt), [`02-python-test.txt`](evidence/02-python-test.txt) | ✅ |
| 2 | [Lint e formatação](#2-lint-e-formatação) | [`04-lint.txt`](evidence/04-lint.txt) | ✅ |
| 3 | [Build das imagens](#3-build-das-imagens) | [`03-containers.txt`](evidence/03-containers.txt) | ✅ |
| 4 | [Scans de segurança](#4-scans-de-segurança) | [`10-image-scan.txt`](evidence/10-image-scan.txt), [`04-lint.txt`](evidence/04-lint.txt), `.gitleaks.toml` | ✅ |
| 5 | [Runtime local](#5-runtime-local) | [`07-runtime-health.txt`](evidence/07-runtime-health.txt), [`08-runtime-e2e.txt`](evidence/08-runtime-e2e.txt), [`09-outbox-sqs.txt`](evidence/09-outbox-sqs.txt) | ✅ |
| 6 | [Terraform](#6-terraform) | [`05-terraform.txt`](evidence/05-terraform.txt) | ✅ |
| 7 | [CI e workflows](#7-ci-e-workflows) | [`04-lint.txt`](evidence/04-lint.txt), [`06-kustomize-kubeconform.txt`](evidence/06-kustomize-kubeconform.txt) | ✅ |
| 8 | [Kubernetes e Kustomize](#8-kubernetes-e-kustomize) | [`06-kustomize-kubeconform.txt`](evidence/06-kustomize-kubeconform.txt) | ✅ |

---

## 1. Testes

**Comandos**

```bash
# Go — API e worker (o toolchain local não traz covdata para ./...; rodamos por pacote)
cd donation-service
gofmt -l .
go vet ./...
go test -count=1 -cover .
go test -count=1 -cover ./worker
go test -count=1 ./internal/...

# Python
cd ngo-service       && python -m pytest -q
cd volunteer-service && python -m pytest -q
python -m py_compile ngo-service/app.py ngo-service/observability.py \
                    volunteer-service/app.py volunteer-service/observability.py
```

**Resultado** — [`01-go-test.txt`](evidence/01-go-test.txt) e [`02-python-test.txt`](evidence/02-python-test.txt)

| Suíte | Resultado | Cobertura |
|---|---|---|
| `donation-service` (API) | `ok` | 42,0% |
| `donation-service/worker` | `ok` | 27,7% |
| `ngo-service` | 10 testes passando | — |
| `volunteer-service` | 10 testes passando | — |
| `py_compile` | OK | — |

**Critério de aceite:** nenhuma falha; `gofmt -l` e `go vet` sem saída.

---

## 2. Lint e formatação

**Comandos**

```bash
# Mesmo gate bloqueante do CI (E9/F63/F7/F82 = erros de sintaxe/import)
flake8 ngo-service/app.py ngo-service/observability.py \
       volunteer-service/app.py volunteer-service/observability.py \
       --count --select=E9,F63,F7,F82 --show-source --statistics
pylint --disable=all --enable=E --score=no ngo-service/app.py ngo-service/observability.py \
       volunteer-service/app.py volunteer-service/observability.py
actionlint .github/workflows/*.yml
terraform -chdir=terraform fmt -check -recursive
```

> `flake8` é executado sobre **arquivos explícitos** porque o diretório contém `venv/`.
> O estilo completo (E501/E302/E402 etc.) é **informativo** e não bloqueia o pipeline;
> o gate do CI cobre erros de sintaxe/import.

**Resultado** — [`04-lint.txt`](evidence/04-lint.txt): `flake8_gate_exit=0`,
`pylint_exit=0`, `actionlint_exit=0`. O relatório de estilo completo aponta 51 ocorrências
(linhas longas e imports após `sys.path`), mantidas como débito de estilo não bloqueante.

**Critério de aceite:** todos os gates bloqueantes com código de saída `0`.

---

## 3. Build das imagens

**Comandos**

```bash
docker compose build
docker compose images
docker image inspect solidarytech-donation-service \
  --format 'User={{.Config.User}} Entrypoint={{json .Config.Entrypoint}} Cmd={{json .Config.Cmd}} Size={{.Size}}'
```

**Resultado** — [`03-containers.txt`](evidence/03-containers.txt)

| Imagem | Base | Tamanho | Usuário |
|---|---|---|---|
| `solidarytech-donation-service` | Alpine + binário estático | 54 MB | `app` (non-root) |
| `solidarytech-donation-worker` | mesma imagem, binário `worker` | 54 MB | `app` (non-root) |
| `solidarytech-ngo-service` | `python:3.11-slim` multi-stage | 184 MB | `app` (non-root) |
| `solidarytech-volunteer-service` | `python:3.11-slim` multi-stage | 194 MB | `app` (non-root) |

**Critério de aceite:** multi-stage, usuário não-root e um único Dockerfile servindo API e worker
do `donation-service` (seleção do binário por `command`).

---

## 4. Scans de segurança

**Comandos**

```bash
# Segredos versionados
/tmp/gitleaks detect --source . --no-banner

# Imagens (mesmo gate do CI; executado via imagem oficial do Trivy)
docker run --rm -v /var/run/docker.sock:/var/run/docker.sock aquasec/trivy:0.58.1 \
  image --severity CRITICAL --quiet --no-progress solidarytech-donation-service:latest
# idem para solidarytech-ngo-service:latest e solidarytech-volunteer-service:latest

# Código e dependências (jobs do CI)
gosec ./...                       # donation-service
bandit -r ngo-service volunteer-service
trivy fs --severity HIGH,CRITICAL .
```

**Resultado** — [`10-image-scan.txt`](evidence/10-image-scan.txt)

- `trivy image`: **0 vulnerabilidades `CRITICAL`** nas 3 imagens (donation, ngo e volunteer).
- `gitleaks`: **no leaks found** nos commits escaneados; `.gitleaks.toml` libera apenas
  placeholders, credenciais fictícias do ambiente local e o diretório de evidências.
- `actionlint`: workflows válidos (ver [`04-lint.txt`](evidence/04-lint.txt)).
- Os gates `gosec`, `bandit` e `trivy fs` rodam em `.github/workflows/devsecops.yml` e
  `_ci-reusable.yml` e **bloqueiam** o merge em HIGH/CRITICAL.

**Critério de aceite:** nenhum segredo no repositório e nenhum `CRITICAL` conhecido nas imagens.

> Os scans de imagem e de código são repetidos no CI a cada PR. A saída completa fica no log do
> workflow; localmente não há AWS real envolvida.

---

## 5. Runtime local

**Comandos**

```bash
docker compose up -d --build
docker compose ps
curl -s -o /dev/null -w '%{http_code}\n' localhost:8081/ready
curl -s -o /dev/null -w '%{http_code}\n' localhost:8082/ready
curl -s -o /dev/null -w '%{http_code}\n' localhost:8083/ready
curl -s -o /dev/null -w '%{http_code}\n' localhost:8090/ready
```

**Resultado** — [`07-runtime-health.txt`](evidence/07-runtime-health.txt)

- 11 containers `Up` (3 serviços + worker + Postgres + LocalStack + Prometheus + Grafana + Loki +
  Tempo + OTel Collector); todos os healthchecks `healthy`.
- `/health` e `/ready` = **200** nos 4 componentes.
- 6 targets do Prometheus `up`: `donation-service`, `donation-worker`, `ngo-service`,
  `volunteer-service`, `otel-collector`, `prometheus`.

**Fluxo ponta a ponta** — [`08-runtime-e2e.txt`](evidence/08-runtime-e2e.txt)

| Passo | Resultado |
|---|---|
| `POST /ngos` | `201` + corpo com `id` |
| `POST /donations` (com `Idempotency-Key`) | `201` + doação `APPROVED` |
| Replay da mesma chave | `200` + header `Idempotent-Replay: true` (mesmo `id`) |
| `GET /donations` | `200` + lista |
| `POST /volunteers` | `201` |
| `GET /volunteers/<ngo_id>` (GSI `ngo_id-index`) | `200` + lista do voluntário |

**Hot path assíncrono** — [`09-outbox-sqs.txt`](evidence/09-outbox-sqs.txt)

| Verificação | Resultado |
|---|---|
| `donation_outbox` | 1 linha com `status = SENT` |
| `processed_events` | `donation-1` (idempotência do worker) |
| `dead_letter_events` | 0 |
| SQS principal / DLQ | 0 / 0 mensagens |
| `donation_outbox_pending` | `0` |
| `donation_outbox_published_total{result="success"}` | `1` |
| `donation_worker_messages_total{result="processed"}` | `1` |

**Critério de aceite:** fluxo síncrono responde 2xx, replay é idempotente e a mensagem é
publicada, consumida e marcada como processada sem ir para a DLQ.

---

## 6. Terraform

**Comandos**

```bash
terraform -chdir=terraform fmt -check -recursive
terraform -chdir=terraform init -backend=false
terraform -chdir=terraform validate
tflint --chdir=terraform
```

**Resultado** — [`05-terraform.txt`](evidence/05-terraform.txt): `Success! The configuration is
valid.`, `tflint_exit=0`.

**Critério de aceite:** configuração válida e formatada, sem uso de credenciais no código.
O apply real foi feito **uma vez** para validar a infraestrutura e em seguida `destroy`
(ver `HANDOFF.md` §11); não há recursos AWS ativos nesta entrega.

---

## 7. CI e workflows

**Workflows versionados**

| Workflow | Verificação |
|---|---|
| `.github/workflows/_ci-reusable.yml` | testes, lint, SAST/SCA, build+scan+push ECR, update GitOps |
| `.github/workflows/ngo-ci.yml` | pipeline do `ngo-service` |
| `.github/workflows/donation-ci.yml` | pipeline do `donation-service` |
| `.github/workflows/volunteer-ci.yml` | pipeline do `volunteer-service` |
| `.github/workflows/infra-ci.yml` | Terraform + Kustomize + kubeconform + Trivy |
| `.github/workflows/devsecops.yml` | Gitleaks, `compose config`, JSON dos dashboards, Kustomize, kubeconform, actionlint |

**Validação local**

- `actionlint .github/workflows/*.yml` → exit `0` ([`04-lint.txt`](evidence/04-lint.txt)).
- `docker compose config` → válido (usado no job `devsecops`).
- `kubectl kustomize` e `kubeconform` → ver seção 8.

**Critério de aceite:** YAML sintaticamente válido, ações pinadas por versão e jobs com gates de
qualidade/segurança.

---

## 8. Kubernetes e Kustomize

**Comandos**

```bash
kubectl kustomize k8s/overlays/dev              | grep -c '^kind:'
kubectl kustomize k8s/overlays/prod             | grep -c '^kind:'
kubectl kustomize observability                 | grep -c '^kind:'
kubectl kustomize gitops/argocd/apps            | grep -c '^kind:'
kubectl kustomize k8s/overlays/dev | kubeconform -strict -summary -ignore-missing-schemas
```

**Resultado** — [`06-kustomize-kubeconform.txt`](evidence/06-kustomize-kubeconform.txt)

| Overlay | Recursos |
|---|---|
| `k8s/overlays/dev` | 37 |
| `k8s/overlays/prod` | 37 |
| `observability/` | 14 |
| `gitops/argocd/apps` | 4 |
| **kubeconform** | 92 encontrados · **78 válidos** · 0 inválidos · 14 ignorados (CRDs externos) |

**Critério de aceite:** overlays renderizam e todos os recursos nativos passam no kubeconform
`-strict`.

---

## Reprodução completa

```bash
# 1. Subir a stack local (sem AWS)
cp .env.example .env
docker compose up -d --build

# 2. Validar runtime
curl -s localhost:8081/ready && curl -s localhost:8082/ready && curl -s localhost:8083/ready

# 3. Testes
(cd donation-service && go test ./... ) ; (cd ngo-service && pytest -q) ; (cd volunteer-service && pytest -q)

# 4. Manifestos
kubectl kustomize k8s/overlays/prod | kubeconform -strict -summary -ignore-missing-schemas

# 5. IaC
terraform -chdir=terraform init -backend=false && terraform -chdir=terraform validate

# 6. Encerrar (preserva volumes)
docker compose down
```

Consulte também [compliance-matrix.md](compliance-matrix.md) para o mapeamento requisito →
implementação → evidência.
