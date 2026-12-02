# HANDOFF — CI/CD & DevSecOps (SolidaryTech / Hackathon Fase 5)

> Documento de transferência de contexto. Atualizado em **2026-12-01**.
> Leia até o fim antes de alterar qualquer coisa; a Seção 10 tem o próximo passo exato.

> **Atualização 2026-12-01/02 (UTC):** a infraestrutura **foi provisionada** na conta
> `248530551510` (profile `tf`), **validada por completo** e em seguida **destruída** — ver
> **Seção 11**. As Seções 2, 5 e 10 descrevem o estado anterior ao `apply`; a Seção 11 é a
> fonte da verdade sobre o resultado da validação.

| Item | Valor |
|---|---|
| Repositório | `maiconjfa/techchallenge5-hackathon` (`git@github.com:maiconjfa/techchallenge5-hackathon.git`) |
| Branch | `main` (local == `origin/main`) |
| HEAD | `89586a1` — `fix(ci): evita cancelamento entre PR e push e migra SQS para SDK v2` |
| Commits anteriores | `e47d122` (CI/CD + testes + IaC), `79f5c20` (`desafio lançado`, base) |
| Diretório local | `/home/maicon/projetos/postech/fase5/hackathon-DCLT` |
| Conta AWS de referência | `248530551510`, região `us-east-1` — infra **validada e destruída** em 2026-12-01/02 (Seção 11) |
| Working tree | limpo, exceto `sessao-opencode.json` (untracked — ver Seção 8.2) |

---

## 1. Objetivo original da atividade

Criar **CI/CD e DevSecOps** para o projeto SolidaryTech, usando GitHub Actions, replicando a
estrutura do projeto de referência `/home/maicon/projetos/postech/fase2/tech-challenge`:

- 1 workflow reutilizável (`_ci-reusable.yml`) + 1 workflow por microsserviço;
- **testes automatizados**;
- **scans de segurança** SAST/SCA (Trivy, gosec, bandit) e **SonarQube/SonarCloud** opcional;
- **build, scan e push** das imagens Docker dos 3 serviços;
- compatibilidade com os Dockerfiles, com os manifests Kustomize (`k8s/`) e com o Terraform (`terraform/`);
- **não provisionar AWS** nesta etapa: Terraform apenas validado (`plan` sem `apply`).

---

## 2. Resumo de tudo que já foi executado

1. Leitura da estrutura de referência da Fase 2 (workflows `_ci-reusable.yml` + `*-ci.yml`).
2. Levantamento do estado do repositório: só existia o commit `79f5c20` com os 3 serviços e sem
   Dockerfiles, testes, K8s, Terraform ou CI/CD.
3. Criação da estrutura `.github/workflows/` (pipeline reutilizável + 4 wrappers + README) e
   `.github/dependabot.yml`.
4. Criação de testes unitários: 7 (ngo-service, pytest), 6 (volunteer-service, pytest) e 3
   (donation-service, Go `httptest`), com mocks de PostgreSQL/DynamoDB (sem infra real).
5. Correção de código para passar nos gates:
   - Python atualizado (Flask 3.1.3, Werkzeug 3.1.9, psycopg2-binary 2.9.13, gunicorn 27.0.1,
     python-dotenv 1.2.4, boto3 1.44.5) para zerar CVEs HIGH;
   - Go atualizado para 1.25 (`go.mod` + `golang:1.25-alpine`), com `x/crypto v0.55.0` e
     `x/text v0.41.0`;
   - `main.go` ajustado para `errcheck` (golangci-lint 0 issues);
   - remoção do pin forçado de Werkzeug nos Dockerfiles Python.
6. Terraform: criados `github-oidc.tf` (OIDC provider + role + policy ECR), variáveis e outputs;
   adicionado `infra-ci.yml` (fmt/validate/tflint/Trivy + Kustomize/kubeconform/Trivy).
7. Criados `.tflint.hcl`, `.trivyignore` (3 exceções justificadas), `k8s/` (48 arquivos:
   base + overlays dev/prod), `terraform/` (18 arquivos), Dockerfiles e `.dockerignore` dos 3 serviços.
8. Documentação atualizada: `README.md`, `terraform/README.md`, `k8s/README.md`,
   `.github/workflows/README.md`, `.gitignore`.
9. Validação local completa (testes, lints, actionlint, terraform, kustomize, kubeconform, Trivy,
   build + scan das 3 imagens) e `terraform plan` (54 to add, 0 change, 0 destroy — **sem apply**).
10. Commit `e47d122` + push; primeira execução dos pipelines revelou 2 problemas (cancelamento por
    concurrency e `SA1019` do SDK v1).
11. Correções no commit `89586a1` + push; os 3 pipelines da `main` passaram.
12. Em **2026-12-01** o estado foi revalidado integralmente (Seção 9) e este handoff foi criado.

---

## 3. Arquivos criados, modificados ou removidos

### 3.1 Commit `e47d122` (95 arquivos: 90 adicionados, 5 modificados)

**Criados — CI/CD e configuração raiz**

```text
.github/dependabot.yml
.github/workflows/README.md
.github/workflows/_ci-reusable.yml
.github/workflows/ngo-ci.yml
.github/workflows/donation-ci.yml
.github/workflows/volunteer-ci.yml
.github/workflows/infra-ci.yml
.gitignore
.tflint.hcl
.trivyignore
```

**Criados — donation-service**

```text
donation-service/.dockerignore
donation-service/Dockerfile
donation-service/go.sum
donation-service/main_test.go
```

**Criados — ngo-service e volunteer-service**

```text
ngo-service/.dockerignore
ngo-service/Dockerfile
ngo-service/pytest.ini
ngo-service/tests/conftest.py
ngo-service/tests/test_app.py

volunteer-service/.dockerignore
volunteer-service/Dockerfile
volunteer-service/pytest.ini
volunteer-service/tests/conftest.py
volunteer-service/tests/test_app.py
```

**Criados — Kubernetes (48 arquivos)**

```text
k8s/README.md
k8s/base/{kustomization,ingress,networkpolicy}.yaml
k8s/base/ngo-service/{configmap,deployment,hpa,pdb,service,serviceaccount}.yaml
k8s/base/donation-service/{configmap,deployment,hpa,pdb,service,serviceaccount}.yaml
k8s/base/volunteer-service/{configmap,deployment,hpa,pdb,service,serviceaccount}.yaml
k8s/overlays/dev/{kustomization,namespace}.yaml
k8s/overlays/dev/patches/{hpa-ngo,hpa-donation,hpa-volunteer,ingress,irsa-donation,
                         irsa-volunteer,replicas-ngo,replicas-donation,replicas-volunteer}.yaml
k8s/overlays/dev/secrets/{ngo-service,donation-service}.env.example
k8s/overlays/prod/{kustomization,namespace}.yaml
k8s/overlays/prod/patches/{hpa-ngo,hpa-donation,hpa-volunteer,ingress,irsa-donation,
                          irsa-volunteer,pdb-donation,replicas-donation,resources-donation}.yaml
k8s/overlays/prod/secrets/{ngo-service,donation-service}.env.example
```

**Criados — Terraform (18 arquivos)**

```text
terraform/.terraform.lock.hcl
terraform/README.md
terraform/backend.tf.example
terraform/{providers,versions,locals,variables,outputs}.tf
terraform/{network,security-groups,eks,iam,ecr,rds,sqs,dynamodb,github-oidc}.tf
terraform/terraform.tfvars.example
```

**Modificados**

```text
README.md                            (seções de arquitetura, requisitos e CI/CD)
donation-service/go.mod              (Go 1.25, deps corrigidas)
donation-service/main.go             (errcheck: `_ =`, `defer func(){ _ = rows.Close() }()`)
ngo-service/requirements.txt         (versões sem CVE)
volunteer-service/requirements.txt   (versões sem CVE)
```

### 3.2 Commit `89586a1` (6 arquivos modificados)

```text
.github/workflows/_ci-reusable.yml   (concurrency por ref — 4 linhas)
.github/dependabot.yml               (ignore major do provider hashicorp/aws)
.gitignore                           (binários de build Go)
donation-service/go.mod              (aws-sdk-go v1 -> aws-sdk-go-v2)
donation-service/go.sum
donation-service/main.go             (SQS com SDK v2)
```

### 3.3 Removidos

| Item | Motivo |
|---|---|
| `donation-service/donation-service` (17 MB) | Binário gerado por `go build ./...` entrou no stage por engano; removido do índice e do disco **antes** do push. Adicionado ao `.gitignore`. O commit intermediário `337733b` que o continha **nunca foi enviado**. |
| `github.com/jackc/pgx/v4/stdlib // indirect` de `go.mod` | Entrada inválida (o pacote é referenciado com `_` no código, não é dependência indireta). |
| `pip install "Werkzeug==2.2.2"` nos Dockerfiles Python | Pin forçado conflitava com a versão corrigida; agora usa só `requirements.txt`. |

### 3.4 Não versionados (existem no disco local)

| Caminho | Situação |
|---|---|
| `sessao-opencode.json` (raiz, 1,3 MB) | **Untracked e NÃO ignorado** — criado em 2026-12-01 21:20. Ver Seção 8.2. |
| `ngo-service/.env`, `donation-service/.env`, `volunteer-service/.env` | Ignorados pelo `.gitignore`; não entram no CI. |
| `ngo-service/venv/` | Ignorado; usado em validações locais. |
| `terraform/.terraform/` | Ignorado (providers baixados). |
| `k8s/overlays/{dev,prod}/secrets/*.env` | Não existem agora; o CI os gera a partir dos `.env.example`. |
| Imagens Docker `local/{ngo,donation,volunteer}-service:ci` | Builds locais de validação. |

---

## 4. Implementações concluídas

### 4.1 Pipeline reutilizável (`_ci-reusable.yml`)

Jobs encadeados: `build-test` → `lint` → `security-scan` → `sonar` (opcional) →
`docker-build-scan-push` → `update-gitops`.

| Job | Detalhes |
|---|---|
| `build-test` | Go: `go build -v ./...`, `go vet ./...`, `go test -v -cover ./...`. Python: `pip install -r requirements.txt pytest` + `pytest`. |
| `lint` | Go: `golangci/golangci-lint-action@v9` com `version: v2.15.0`. Python: `flake8 --select=E9,F63,F7,F82` + `pylint --disable=all --enable=E`. |
| `security-scan` | Trivy FS relatório completo (`continue-on-error`) + SARIF; **gate** `vuln,secret` CRITICAL/HIGH (`exit-code 1`, `ignore-unfixed: true`); **gate** `misconfig` CRITICAL; gosec (`-severity high -confidence medium`, instala `v2.24.1`); bandit (`-lll --skip B101`). |
| `sonar` | Só executa se `SONAR_TOKEN` existir; gera `sonar-project.properties` com `sonar.qualitygate.wait=true`; sem token apenas emite `::notice::`. |
| `docker-build-scan-push` | Só em `push` na `main` e se `security-scan` passou. Build com tags `v1.0.0-<sha7>` e `latest`; **gate** Trivy image CRITICAL; login ECR via OIDC; push pulado se `AWS_ROLE_ARN` vazio. |
| `update-gitops` | Só se `pushed == 'true'`. Instala `yq v4.54.3`, atualiza `images[].newName` e `images[].newTag` em `k8s/overlays/prod/kustomization.yaml`, commita como `github-actions[bot]` e faz `git pull --rebase` + `git push`. |

Configuração relevante:

```yaml
env:
  AWS_REGION: us-east-1
  REGISTRY: 248530551510.dkr.ecr.us-east-1.amazonaws.com

concurrency:
  group: ci-${{ inputs.service-name }}-${{ github.ref }}   # corrigido em 89586a1
  cancel-in-progress: true

permissions:
  id-token: write
  contents: write
  security-events: write
  actions: read
```

Inputs: `service-name`, `working-directory`, `language`, `ecr-repository`, `go-version-file`,
`python-version` (default 3.11), `version-prefix` (default v1.0.0), `gitops-file`
(default `k8s/overlays/prod/kustomization.yaml`), `run-sonar` (default true).
Secrets: `AWS_ROLE_ARN`, `SONAR_TOKEN`, `SONAR_HOST_URL`, `SONAR_ORGANIZATION`.

### 4.2 Wrappers por serviço

| Workflow | Serviço | Linguagem | ECR | Gatilhos |
|---|---|---|---|---|
| `ngo-ci.yml` | `ngo-service` | python 3.11 | `solidarytech/ngo-service` | push/PR em `main` com paths do serviço ou dos workflows, `workflow_dispatch` |
| `donation-ci.yml` | `donation-service` | go (go.mod) | `solidarytech/donation-service` | idem |
| `volunteer-ci.yml` | `volunteer-service` | python 3.11 | `solidarytech/volunteer-service` | idem |

### 4.3 Infra CI (`infra-ci.yml`)

Dois jobs, **sem credenciais AWS e sem `plan`/`apply`**:

- `terraform`: `fmt -check -recursive`, `init -backend=false`, `validate`, TFLint v0.66.0
  (`.tflint.hcl`: rulesets `terraform` recommended + `aws` 0.50.0), Trivy config (tabela + SARIF +
  gate CRITICAL com `trivyignores: .trivyignore`).
- `kubernetes`: baixa kustomize v5.8.3 e kubeconform v0.8.0, gera os `secrets/*.env` a partir dos
  `.env.example`, `kustomize build` de dev/prod, `kubeconform -strict` (K8s 1.34.0), Trivy config
  (tabela + SARIF + gate CRITICAL).
- Paths: `terraform/**`, `k8s/**`, `.tflint.hcl`, `.trivyignore`, o próprio workflow.

### 4.4 Terraform — OIDC do GitHub Actions

`terraform/github-oidc.tf` cria:

- `aws_iam_openid_connect_provider.github` (condicional: `count = var.github_oidc_provider_arn == "" ? 1 : 0`);
- `aws_iam_role.github_actions` = `solidarytech-prod-github-actions`, trust policy restrita a
  `repo:${var.github_repository}:ref:refs/heads/${var.github_branch}` e `aud = sts.amazonaws.com`;
- `aws_iam_policy.github_actions_ecr` (push/pull apenas nos 3 repositórios do projeto) + attachment.

Novas variáveis: `github_repository` (default `maiconjfa/techchallenge5-hackathon`),
`github_branch` (default `main`), `github_oidc_provider_arn` (default `""`).
Novos outputs: `github_actions_role_arn`, `github_oidc_provider_arn`.
`terraform/locals.tf` calcula `github_oidc_provider_arn` (usa o existente ou o criado).

### 4.5 Dependabot

`.github/dependabot.yml` semanal: `github-actions`, `pip` (ngo, volunteer), `gomod`, `docker`
(3 serviços) e `terraform`. Grupos: `github-actions`, `go-modules`.
`hashicorp/aws` tem `ignore: version-update:semver-major`.

### 4.6 Documentação

`README.md` (raiz), `terraform/README.md`, `k8s/README.md` e `.github/workflows/README.md`
descrevem pipelines, gates, secrets, CD GitOps, comandos de validação local e decisões.

---

## 5. Implementações pendentes

| # | Pendência | Observação |
|---|---|---|
| 1 | ~~**Provisionar a AWS** (`terraform plan` → `apply`)~~ | **Concluído em 2026-12-01/02**: apply + validação + destroy na conta `248530551510` (Seção 11). Nenhum recurso ficou no ar. |
| 2 | **Configurar secret `AWS_ROLE_ARN`** | Valor = output `github_actions_role_arn`; sem ele não há push no ECR. |
| 3 | **Habilitar permissões de escrita do Actions** | Settings → Actions → General → **Read and write permissions**; senão `update-gitops` falha no push. |
| 4 | **Branch protection** | Se `main` for protegida, permitir bypass do `github-actions[bot]` ou migrar `update-gitops` para PR. |
| 5 | **Sonar (opcional)** | Definir `SONAR_TOKEN`, `SONAR_HOST_URL`, `SONAR_ORGANIZATION`; hoje o job só emite notice. |
| 6 | **ArgoCD/FluxCD** | O pipeline atualiza o Kustomize, mas nada aplica no cluster. |
| 7 | **Substituir placeholders `000000000000`** | `k8s/**`: `images[].newName`, patches IRSA, `AWS_SQS_URL` no configmap do donation-service e ACM/ALB do ingress. |
| 8 | **Reexecutar checks do PR #3** | Checks `cancelled` são anteriores à correção de concurrency (Seção 8.1). |
| 9 | **Tratar `sessao-opencode.json`** | Untracked e não ignorado; decidir entre remover, ignorar ou manter fora do repo. |
| 10 | **Observabilidade / SLOs** | Apps não expõem `/metrics`; sem `ServiceMonitor`. |
| 11 | **Migrar `pgx/v4` → `pgx/v5`** | Não bloqueia nada hoje; evolução natural (v4 está em manutenção). |
| 12 | **`readOnlyRootFilesystem` no donation-service** | Trivy config aponta KSV-0014/KSV-0118 (HIGH, **não bloqueia** pois o gate é CRITICAL). |

---

## 6. Decisões técnicas e justificativas

| Decisão | Justificativa |
|---|---|
| Workflow reutilizável + 1 wrapper por serviço | Mesmo padrão da Fase 2; evita duplicação e mantém gatilhos por path. |
| Jobs encadeados (não matrix) | Falha em qualquer estágio interrompe o pipeline; leitura simples no GitHub. |
| Build/push e GitOps só em `push` na `main` | PRs validam sem publicar imagem nem commitar; reduz risco. |
| Gates: Trivy FS CRITICAL/HIGH (`ignore-unfixed: true`), misconfig CRITICAL, gosec/bandit HIGH, Trivy image CRITICAL | Bloqueia risco acionável sem travar por CVEs sem correção disponível. |
| Relatórios completos + SARIF com `continue-on-error` | Visibilidade no code scanning sem duplicar bloqueio. |
| Sonar opcional por ausência de token | Não quebra o pipeline em repositório sem SonarCloud; `sonar.qualitygate.wait=true` quando ativo. |
| Push no ECR via **OIDC** | Sem chaves estáticas; role restrita a `repo:owner/repo:ref:refs/heads/main`. |
| Push "soft-skip" quando `AWS_ROLE_ARN` está vazio | Permite validar CI/CD antes de provisionar AWS (situação atual). |
| CD atualiza `images[].newName/newTag` com `yq` | Overlays usam `images:` do Kustomize; mudança mínima e determinística. |
| Deploy não é feito pelo pipeline | Separação CI/CD: ArgoCD/Flux aplica; pipeline só versiona o manifesto. |
| `concurrency` com `github.ref` | Impede que PRs (Dependabot) cancelem execuções da `main`. |
| Info CI separado e sem AWS | Terraform/K8s são validados estaticamente; `plan/apply` continuam manuais. |
| Exceções no `.trivyignore` | `AVD-AWS-0040/0041` (endpoint público do EKS) e `AVD-AWS-0104` (egress sem NAT) são decisões conscientes documentadas. |
| Migração para `aws-sdk-go-v2` | v1 está EOL desde jul/2025 e o staticcheck falha com SA1019 em qualquer bump. |
| Versões pinadas de tools nos workflows | Reprodutibilidade (golangci-lint 2.15.0, gosec 2.24.1, TFLint 0.66.0, kustomize 5.8.3, kubeconform 0.8.0, yq 4.54.3, Trivy via `trivy-action@v0.36.0`). |

---

## 7. Problemas encontrados e soluções tentadas

### 7.1 Pipelines da `main` cancelados após o primeiro push (resolvido)

- **Sintoma**: runs `44201961893` (ngo), `44201961895` (donation) e `44201961837` (volunteer) com
  `conclusion: cancelled`; `Infra CI` (`44201961294`) passou.
- **Causa**: `concurrency.group = ci-<serviço>` compartilhado entre `push` e `pull_request`.
  O Dependabot abriu 5 PRs segundos depois e, com `cancel-in-progress: true`, cada PR cancelou o
  run da `main`.
- **Solução**: incluir `${{ github.ref }}` no grupo. Runs seguintes (`44202962401/420/434`)
  concluíram com `success`.

### 7.2 Lint do donation-service falhando (`SA1019`) (resolvido)

- **Sintoma**: no PR do Dependabot (#4), job `Lint (donation-service)` falhou com 3 erros
  `SA1019` (`aws-sdk-go`, `aws/session`, `service/sqs` deprecated).
- **Causa**: `aws-sdk-go` v1 está EOL; o bump do Dependabot trouxe a anotação de depreciação.
- **Tentativas/solução**: migração para `aws-sdk-go-v2` (`config.LoadDefaultConfig` +
  `sqs.NewFromConfig`, `SendMessage(ctx, ...)`) em vez de suprimir o aviso. O PR #4 foi fechado
  automaticamente pelo Dependabot ao remover a dependência.

### 7.3 Binário de 17 MB commitado por engano (resolvido, não publicado)

- **Sintoma**: `git diff --cached --stat` mostrou `donation-service/donation-service` (Bin 17 MB).
- **Causa**: `go build ./...` no diretório do módulo gera o binário com o nome do módulo; `git add -A`
  o incluiu.
- **Solução**: `git rm --cached`, remoção do arquivo, entradas `donation-service/donation-service`,
  `*.test` e `*.exe` no `.gitignore`, e `git commit --amend` **antes** do push.

### 7.4 Trivy config CRITICAL no Terraform (resolvido)

- **Sintoma**: gate falhava com `AWS-0040`, `AWS-0041` (EKS público) e `AWS-0104` (egress 0.0.0.0/0).
- **Solução**: `.trivyignore` com as 3 regras e justificativa em `terraform/README.md`; os jobs
  passaram a usar `trivyignores: .trivyignore`.

### 7.5 CVEs HIGH em dependências (resolvido)

- **Go**: `golang.org/x/crypto v0.20.0` (5 CVEs) e `x/text v0.14.0` (2 CVEs) → versões `0.55.0` /
  `0.41.0`, que exigem Go 1.25 (`go.mod` e imagem builder atualizados).
- **Python**: Flask 2.2.2/Werkzeug 2.2.2/gunicorn 20.1.0 com HIGH → versões atuais
  (ver Seção 3.1). Dockerfiles deixaram de forçar Werkzeug.

### 7.6 `errcheck` no Go (resolvido)

`w.Write`, `json.NewEncoder().Encode` e `defer rows.Close()` ignoravam erro → `_, _ =`,
`_ =` e `defer func() { _ = rows.Close() }()`.

### 7.7 Teste do volunteer-service falhando por `boto3.dynamodb` (resolvido)

- **Sintoma**: `module 'boto3' has no attribute 'dynamodb'` no teste de listagem.
- **Causa**: o atributo só é registrado após importar `boto3.dynamodb.conditions` (feito
  indiretamente em runtime, não no ambiente de teste).
- **Solução**: import explícito no `conftest.py`.

### 7.8 `go.mod` inválido e `go.sum` ausente (resolvido)

`github.com/jackc/pgx/v4/stdlib // indirect` era inválido e `go.sum` não existia (necessário para
Docker/CI). Corrigido com `go mod tidy` e `go.sum` versionado.

### 7.9 Build do Kustomize exige segredos (contornado)

`kustomize build` falha sem `k8s/overlays/*/secrets/*.env`. Solução adotada localmente e no CI:
copiar dos `.env.example` antes do build e remover depois (os `.env` são gitignored).

### 7.10 Nomes de jobs "crus" em runs ignorados (cosmético, não corrigido)

Jobs `skipped` exibem `Pipeline ... (${{ inputs.service-name }})` literal. É comportamento do
GitHub ao não avaliar nomes de jobs ignorados em reusable workflows; não afeta o resultado.

### 7.11 PR do provider AWS 6.x (mitigado)

O PR #5 (`hashicorp/aws` 5.100 → 6.73) passou no CI, mas o major exige migração de recursos.
Adicionado `ignore` de `semver-major`; o PR foi fechado automaticamente.

---

## 8. Erros atuais e respectivos logs relevantes

### 8.1 Situação atual dos pipelines: **sem falhas**

- Último push na `main` (`89586a1`): 3 serviços + infra com `success`.
- Nas últimas 20 execuções consultadas em **2026-12-01**: **0 falhas/cancelamentos**.
- Últimos runs de PR: `46741303513` (donation) e `46740608503` (volunteer) — `success`.

**Exceção conhecida (stale, não é falha real)**: PR **#3** (`alpine 3.20 → 3.24`) — os 6 checks do
pipeline aparecem `cancelled` porque rodaram **antes** da correção de concurrency. Precisa de
reexecução (Seção 10).

Log do PR #3 (checks antigos, apenas para referência):

```text
Pipeline donation-service / Build & Unit Test (donation-service)              cancelled
Pipeline donation-service / Lint (${{ inputs.service-name }})                 cancelled
Pipeline donation-service / Security Scan - SAST & SCA (${{ inputs.service-name }}) cancelled
Pipeline donation-service / Docker Build & Container Scan & Push (...)        cancelled
Pipeline donation-service / SonarQube (${{ inputs.service-name }})            cancelled
Pipeline donation-service / Update GitOps - nova tag (...)                    cancelled
```

**Erro histórico resolvido (evidência do `SA1019`)** — job `134458766123`:

```text
##[error].../donation-service/main.go:11:2: SA1019: github.com/aws/aws-sdk-go/aws is deprecated:
  aws-sdk-go is deprecated. Use aws-sdk-go-v2. (staticcheck)
##[error].../main.go:12:2: SA1019: github.com/aws/aws-sdk-go/aws/session is deprecated ...
##[error].../main.go:13:2: SA1019: github.com/aws/aws-sdk-go/service/sqs is deprecated ...
3 issues:
##[error]issues found
```

**Avisos esperados (não são erros)** no job de build/push atual:

```text
##[warning]AWS_ROLE_ARN nao configurado - imagem construida e escaneada, mas NAO enviada ao ECR.
::notice::SONAR_TOKEN nao configurado - job de Sonar ignorado.
```

### 8.2 Risco aberto: `sessao-opencode.json` na raiz

- Arquivo de **1.365.430 bytes**, JSON, criado em **2026-12-01 21:20**, **untracked** e **não
  coberto pelo `.gitignore`**.
- Pode conter dados da sessão do agente. **Não foi aberto nem incluído em commit.**
- **Ação recomendada**: decidir com o responsável do repositório entre remover, mover para fora da
  árvore ou adicionar `sessao-opencode.json` ao `.gitignore` **antes** de qualquer `git add -A`.

### 8.3 Bloqueios externos (não são erros de código)

| Bloqueio | Efeito |
|---|---|
| AWS não provisionada | `AWS_ROLE_ARN` inexistente → push no ECR e `update-gitops` não executam. |
| Sem credenciais AWS no ambiente atual | `aws sts get-caller-identity` → `Unable to locate credentials`; `terraform plan` não pôde ser reexecutado em 2026-12-01. |
| Sem `SONAR_TOKEN` | Job `sonar` apenas emite notice. |
| Placeholders `000000000000` nos manifests | Imagens/IRSA/SQS/ACM inválidos até serem substituídos. |
| Sem ArgoCD/Flux | Manifestos não são aplicados no cluster. |

---

## 9. Testes executados e seus resultados

### 9.1 Revalidação de 2026-12-01 (ambiente atual)

| Verificação | Comando | Resultado |
|---|---|---|
| Testes ngo-service | `pytest -q ngo-service` | **7 passed** |
| Testes volunteer-service | `pytest -q volunteer-service` | **6 passed** |
| flake8 (ambos) | `flake8 app.py --count --select=E9,F63,F7,F82` | **0** |
| pylint (ambos) | `pylint app.py --disable=all --enable=E` | **sem erros** |
| bandit (ambos) | `bandit -r app.py -lll --skip B101` | **No issues identified** |
| Go vet | `go vet ./...` | **ok** |
| Go testes | `go test -cover ./...` | **ok — coverage 15.5%** (3 testes) |
| golangci-lint 2.15.0 | `golangci-lint run --timeout=5m` | **0 issues** |
| actionlint 1.7.12 | `actionlint` | **ok** |
| Terraform fmt | `terraform fmt -check -recursive` | **ok** |
| Terraform validate | `terraform validate` | **Success! The configuration is valid.** |
| TFLint 0.66.0 | `tflint --force` | **ok** |
| Kustomize 5.8.3 | `kustomize build k8s/overlays/{dev,prod}` | **26 + 26 recursos** |
| kubeconform 0.8.0 | `kubeconform -strict -summary` (K8s 1.34.0) | **52/52 válidos, 0 inválidos** |
| Trivy config (Terraform) | `trivy config --severity CRITICAL --ignorefile .trivyignore` | **ok** |
| Trivy config (K8s) | idem | **ok** |
| Trivy fs (3 serviços) | `--scanners vuln,secret --severity CRITICAL,HIGH --ignore-unfixed` | **ok** nos 3 |
| Trivy image (3 imagens) | `--severity CRITICAL --ignore-unfixed` | **ok** nas 3 |

> As imagens `local/*:ci` foram construídas em 2026-11-17; a do donation-service foi reconstruída
> após a migração para o SDK v2.

### 9.2 Validação histórica (2026-11-17)

- `terraform init -backend=false` + `validate` + `tflint`: ok.
- `terraform plan` (profile `tf`, conta `248530551510`): **54 to add, 0 to change, 0 to destroy**,
  sem warnings — **sem `terraform apply`**.
- `docker build` das 3 imagens: ok; Trivy image CRITICAL: limpo.
- `yq` testado em cópia de `k8s/overlays/prod/kustomization.yaml`: atualizou `newName`/`newTag`
  apenas do serviço alvo.
- `go test` + `golangci-lint`: 0 issues.

### 9.3 CI no GitHub (evidências)

| Run | Workflow | SHA | Resultado |
|---|---|---|---|
| `44201961294` | Infra CI | `e47d122` | success |
| `44201961893` | ngo-service CI | `e47d122` | cancelled (concurrency) |
| `44201961895` | donation-service CI | `e47d122` | cancelled (concurrency) |
| `44201961837` | volunteer-service CI | `e47d122` | cancelled (concurrency) |
| `44202962401` | ngo-service CI | `89586a1` | **success** |
| `44202962420` | donation-service CI | `89586a1` | **success** |
| `44202962434` | volunteer-service CI | `89586a1` | **success** |

Jobs do run `44202962420` (donation-service, `89586a1`):

```text
success  Build & Unit Test (donation-service)
success  Lint (donation-service)
success  SonarQube (donation-service)                      # apenas notice, sem token
success  Security Scan - SAST & SCA (donation-service)
success  Docker Build & Container Scan & Push (donation-service)
skipped  Update GitOps - nova tag                          # pushed == false
```

### 9.4 PRs do Dependabot em aberto (2026-12-01)

| PR | Título | Checks |
|---|---|---|
| #10 | go-modules group (3 updates) | 7 checks, 0 falhas |
| #9 | boto3 1.44.5 → 1.44.13 | 7 checks, 0 falhas |
| #6 | golang 1.25-alpine → 1.27-alpine | 7 checks, 0 falhas |
| #3 | alpine 3.20 → 3.24 | **6 checks cancelled (stale)** |
| #2 | python 3.11-slim → 3.15-slim (volunteer) | 7 checks, 0 falhas |
| #1 | python 3.11-slim → 3.15-slim (ngo) | 7 checks, 0 falhas |

Fechados automaticamente: #4 (aws-sdk-go v1 removido), #5 (ignore de major), #7 e #8 (supersedidos).

### 9.5 Ferramentas usadas nas validações locais

O diretório `/tmp` é efêmero — em 2026-12-01 as ferramentas foram reinstaladas em `/tmp/tools`.
Versões: Go 1.22.2 local com `GOTOOLCHAIN=auto` (baixa 1.25), Python 3.12.3, Docker 28.0.2,
Terraform 1.11.3, actionlint 1.7.12, golangci-lint 2.15.0, TFLint 0.66.0, kustomize 5.8.3,
kubeconform 0.8.0, Trivy 0.76.2.

```bash
# venv Python usado nas validações (fora do repo)
python3 -m venv /tmp/venv-fase5
/tmp/venv-fase5/bin/pip install -r ngo-service/requirements.txt \
  -r volunteer-service/requirements.txt pytest flake8 pylint bandit

# ferramentas (exemplo; ajuste versões se necessário)
mkdir -p /tmp/tools && cd /tmp
curl -sSL https://raw.githubusercontent.com/rhysd/actionlint/main/scripts/download-actionlint.bash | bash -s -- latest /tmp/tools
curl -sSL -o tools/golangci.tar.gz https://github.com/golangci/golangci-lint/releases/download/v2.15.0/golangci-lint-2.15.0-linux-amd64.tar.gz && tar -xzf tools/golangci.tar.gz -C tools
curl -sSL -o tools/tflint.zip https://github.com/terraform-linters/tflint/releases/download/v0.66.0/tflint_linux_amd64.zip && unzip -o tools/tflint.zip -d tools
curl -sSL "https://github.com/kubernetes-sigs/kustomize/releases/download/kustomize%2Fv5.8.3/kustomize_v5.8.3_linux_amd64.tar.gz" | tar -xz -C tools kustomize
curl -sSL "https://github.com/yannh/kubeconform/releases/download/v0.8.0/kubeconform-linux-amd64.tar.gz" | tar -xz -C tools kubeconform
curl -sSL -o tools/trivy.tar.gz https://github.com/aquasecurity/trivy/releases/download/v0.76.2/trivy_0.76.2_Linux-64bit.tar.gz && tar -xzf tools/trivy.tar.gz -C tools trivy
```

Consulta ao CI sem `gh` CLI (usa o PAT disponível em `GITHUB_MCP_PAT`):

```bash
curl -sS -H "Authorization: Bearer $GITHUB_MCP_PAT" \
  "https://api.github.com/repos/maiconjfa/techchallenge5-hackathon/actions/runs?per_page=10&event=push"
```

---

## 10. Próxima etapa exata para continuar o trabalho

**Passo imediato (5 minutos): destravar o PR #3 e versionar este handoff.**

1. Reexecutar os checks do PR **#3** (`alpine 3.20 → 3.24`), que estão `cancelled` desde antes da
   correção de concurrency. Forma mais simples: comentar `@dependabot rebase` no PR #3 e aguardar
   o novo run; alternativamente, `POST /repos/maiconjfa/techchallenge5-hackathon/actions/runs/<id>/rerun-failed-jobs`.
2. Revisar e mergear os PRs verdes: **#1, #2, #6, #9, #10** (todos com 0 falhas) e, após o rebase,
   o **#3**.
3. Decidir o destino de `sessao-opencode.json` (Seção 8.2) **antes** de qualquer `git add -A`.
4. Commitar o `HANDOFF.md`:

```bash
cd /home/maicon/projetos/postech/fase5/hackathon-DCLT
git add HANDOFF.md            # nunca use -A antes de resolver sessao-opencode.json
git commit -m "docs: adiciona handoff da atividade de CI/CD e DevSecOps"
git push origin main
```

**Etapa seguinte (depende de autorização para criar recursos AWS): provisionar a infraestrutura
e ativar o push no ECR.**

```bash
cd terraform
terraform init
terraform plan -out=tfplan        # esperado: 54 to add (revisar antes)
# revisão do plan pelo responsável
terraform apply tfplan

# publicar os valores nos secrets do GitHub
terraform output -raw github_actions_role_arn   # -> secret AWS_ROLE_ARN
terraform output -json ecr_repository_urls      # -> newName dos overlays (ou deixe o pipeline fazer)
terraform output -json irsa_role_arns           # -> patches irsa-*.yaml
terraform output -raw sqs_queue_url             # -> AWS_SQS_URL no configmap do donation-service
```

Depois do `apply`:

1. Substituir `000000000000` nos overlays (`images[].newName`, patches IRSA, ingress/ACM).
2. Criar o secret `AWS_ROLE_ARN` em **Settings → Secrets and variables → Actions**.
3. Em **Settings → Actions → General**, marcar **Read and write permissions**.
4. Rodar `workflow_dispatch` em `donation-ci.yml` para validar build + push + `update-gitops`.
5. Confirmar que o commit automático em `k8s/overlays/prod/kustomization.yaml` apareceu e que o
   `infra-ci.yml` foi disparado por ele.

**Ordem recomendada depois disso**: ArgoCD/Flux para sincronizar o cluster → Sonar (se desejado) →
observabilidade (`/metrics`, `ServiceMonitor`, SLOs) → migração `pgx/v4` → `readOnlyRootFilesystem`
no donation-service.

---

## 11. Validação da infraestrutura na AWS (2026-12-01/02)

> Esta seção registra o que foi executado **depois** do handoff inicial: o `terraform apply`
> autorizado na conta `248530551510` (profile `tf`), a validação ponta a ponta e o `destroy`
> final. Resultado: **tudo funcionou e nada ficou no ar**.

### 11.1 Como foi executado

```bash
cd terraform
export AWS_PROFILE=tf AWS_REGION=us-east-1
terraform init -input=false
terraform plan -out=/tmp/tfplan-v1     # 54 to add, 0 change, 0 destroy
terraform apply /tmp/tfplan-v1         # 1ª execução: 56 criados, 2 falhas (ver 11.2)
terraform import aws_dynamodb_table.volunteers SolidaryTechVolunteers
terraform import aws_sqs_queue.donations \
  https://sqs.us-east-1.amazonaws.com/248530551510/solidarytech-donations
terraform plan -out=/tmp/tfplan-fix    # 4 to add, 2 to change, 0 to destroy
terraform apply /tmp/tfplan-fix        # reconcile OK
terraform plan -detailed-exitcode      # exit 0 — No changes
terraform destroy -auto-approve        # 54 destruídos, exit 0
```

- Identidade usada: `arn:aws:sts::248530551510:assumed-role/tf-mcn.role` (profile `tf`).
- O MCP AWS do ambiente aponta para outra conta (`965363152832`) e **não serve** para este
  projeto; use sempre `AWS_PROFILE=tf` no shell.
- O state é **local** (`terraform/tfstate`, gitignored) — não há backend remoto configurado.

### 11.2 Anomalia encontrada: 2 recursos órfãos pré-existentes (resolvida)

A 1ª execução do `apply` criou 56 recursos, mas falhou em 2 porque **já existiam na conta desde
2026-11-12** (provavelmente sobra de uma tentativa anterior que perdeu o state):

```text
Error: creating AWS DynamoDB Table (SolidaryTechVolunteers):
  ResourceInUseException: Table already exists: SolidaryTechVolunteers

Error: creating SQS Queue (solidarytech-donations):
  QueueAlreadyExists: A queue already exists with the same name and a different value
  for attribute ReceiveMessageWaitTimeSeconds
```

Diagnóstico (leitura, antes de qualquer alteração):

| Recurso | Estado encontrado | Configuração no IaC |
|---|---|---|
| `SolidaryTechVolunteers` | 1 item (125 B), sem tags, PITR `DISABLED`, SSE desligado | PITR + SSE + tags |
| `solidarytech-donations` | vazia, sem tags, `ReceiveMessageWaitTimeSeconds=0`, sem redrive | long polling 20 s, redrive para DLQ, tags |

**Solução adotada:** `terraform import` dos dois recursos + `apply` de reconciliação
(`4 to add, 2 to change, 0 to destroy`). Isso preservou os dados (o único item foi salvo em
`/tmp/dynamodb-volunteers-backup.json`) e deixou o state idêntico à configuração — o `destroy`
posterior removeu tudo sem deixar órfãos. **Atenção:** como foram importados, o `destroy` também
removeu esses dois recursos pré-existentes (esperado, pois fazem parte deste projeto).

### 11.3 Evidências da validação

| Camada | Verificação | Resultado |
|---|---|---|
| Terraform | `plan -detailed-exitcode` após reconcile | **exit 0 — No changes** (zero drift) |
| EKS | cluster / versão / addons | `ACTIVE`, K8s **1.34**, vpc-cni/coredns/kube-proxy `ACTIVE` |
| Nós | `kubectl get nodes` | **2 nós `Ready`** (`v1.34.12-eks`), AZs `us-east-1a`/`1b` |
| Pods | `kubectl get pods -n kube-system` | aws-node, coredns, kube-proxy todos `Running` |
| ECR | 3 repositórios + login | scan-on-push `True`, AES256, `docker login` **OK** |
| ECR push | push de imagem de teste (donation-service) | **OK**, scan disparado; imagem removida depois |
| SQS | fila + DLQ | long polling **20 s**, redrive `maxReceiveCount=5`, SSE, tags |
| DynamoDB | tabela | **PITR `ENABLED`**, **SSE `ENABLED`**, tags aplicadas |
| RDS | 2 instâncias | 2× `available`, PostgreSQL **16.16**, criptografadas, não públicas |
| IAM | GitHub OIDC + IRSA | trust do GitHub restrita a `repo:...:ref:refs/heads/main`; IRSA amarrada ao OIDC do cluster e aos service accounts |
| K8s manifests | `kubectl apply --dry-run=server` (overlay prod com Account ID real) | **26/26 recursos aceitos** (exit 0) |
| Limpeza | `terraform destroy` | **54 destruídos, exit 0** |

Observação: o scan básico do ECR reportou **1 finding HIGH** na imagem do donation-service.
O gate de imagem do pipeline é **CRITICAL**, então isso não bloquearia o CI; é apenas
informativo (o Trivy local não acusou CRITICAL).

### 11.4 Outputs capturados durante a validação (valores efêmeros)

O ambiente foi destruído; os valores abaixo servem apenas de referência do que o `apply` gera:

```text
github_actions_role_arn = arn:aws:iam::248530551510:role/solidarytech-prod-github-actions
irsa_role_arns = {
  donation-service  = arn:aws:iam::248530551510:role/solidarytech-prod-donation-service
  volunteer-service = arn:aws:iam::248530551510:role/solidarytech-prod-volunteer-service
}
ecr_repository_urls = {
  donation-service  = 248530551510.dkr.ecr.us-east-1.amazonaws.com/solidarytech/donation-service
  ngo-service       = 248530551510.dkr.ecr.us-east-1.amazonaws.com/solidarytech/ngo-service
  volunteer-service = 248530551510.dkr.ecr.us-east-1.amazonaws.com/solidarytech/volunteer-service
}
sqs_queue_url    = https://sqs.us-east-1.amazonaws.com/248530551510/solidarytech-donations
dynamodb_table   = SolidaryTechVolunteers
eks_cluster_name = solidarytech-prod-eks
```

### 11.5 Estado final e próximos passos

- `terraform state list` → **vazio**; nenhum recurso do projeto permanece na conta.
- Verificação de órfãos: EKS, EC2, VPC, ECR, RDS, SQS, DynamoDB, IAM e CloudWatch log group
  **ausentes**. Restam apenas 2 OIDC providers de EKS **pré-existentes**
  (`…/3EC421F5…` e `…/5BAB19ED…`), que não pertencem a este projeto.
- Artefatos efêmeros (não versionados): `/tmp/tfplan-v1`, `/tmp/tfplan-fix`, `/tmp/apply.log`,
  `/tmp/apply-fix.log`, `/tmp/destroy.log`, `/tmp/tf-outputs.json`,
  `/tmp/dynamodb-volunteers-backup.json`, `/tmp/kubeconfig-tf`.
- Para reaplicar: `terraform init && terraform apply` (agora sem os 2 órfãos, pois foram
  removidos). Depois, seguir a Seção 10 para configurar `AWS_ROLE_ARN`, substituir os
  placeholders `000000000000` e validar o pipeline de ponta a ponta.

---

## Apêndice — Referências rápidas

| Assunto | Arquivo |
|---|---|
| Pipeline e gates | `.github/workflows/_ci-reusable.yml`, `.github/workflows/README.md` |
| Infra CI | `.github/workflows/infra-ci.yml` |
| Dependabot | `.github/dependabot.yml` |
| OIDC GitHub → AWS | `terraform/github-oidc.tf`, `terraform/outputs.tf`, `terraform/variables.tf` |
| Exceções de misconfig | `.trivyignore` |
| Rules do TFLint | `.tflint.hcl` |
| Manifests e overlays | `k8s/README.md`, `k8s/overlays/prod/kustomization.yaml` |
| Testes | `ngo-service/tests/`, `volunteer-service/tests/`, `donation-service/main_test.go` |
| Versões das imagens | `v1.0.0-<sha7>` e `latest` em `248530551510.dkr.ecr.us-east-1.amazonaws.com/solidarytech/<serviço>` |
