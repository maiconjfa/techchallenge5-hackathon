# Roteiro do vídeo — SolidaryTech (Hackathon POSTECH Fase 5)

**Duração alvo:** 18–20 minutos · **Formato:** gravação de tela + voz · **Resolução:** 1080p
**Objetivo:** demonstrar que a plataforma atende às cinco frentes do desafio (conteinerização,
IaC/FinOps, CI/CD & GitOps, observabilidade/SRE, ITSM/DR) com evidências reproduzíveis.

> Substitua `{{NOME}}`, `{{RM}}` e `{{LINK_REPO}}` antes de gravar/publicar.
> Mantenha o terminal com fonte grande e as abas já abertas para não estourar o tempo.

## Preparação (antes de gravar)

```bash
# Stack local no ar (sem AWS)
cp .env.example .env
docker compose up -d --build

# Abas/janelas abertas
# 1) Terminal no repositório
# 2) Grafana      http://localhost:3000     (admin / admin)
# 3) Prometheus   http://localhost:9090
# 4) Diagramas    docs/architecture.md
# 5) ArgoCD manifests (apenas leitura) gitops/argocd/
```

Checklist rápido: `docker compose ps` com 11 containers `healthy` e os 4 endpoints `/ready` em 200.

---

## Bloco 0 — Abertura (0:00 – 1:00)

**Tela:** `README.md` do repositório.

**Fala:**
> "Olá, eu sou {{NOME}}, RM {{RM}}. Este é o SolidaryTech, o hackathon da Fase 5 da POSTECH.
> A base eram três microsserviços — ONGs em Python/Flask, doações em Go e voluntários em
> Python com DynamoDB. Meu trabalho foi transformar essa base em uma plataforma operável:
> conteinerizada, provisionada por código, entregue por GitOps, observável, com SRE, FinOps,
> ITSM e plano de recuperação de desastre. Tudo que vou mostrar roda localmente e tem evidência
> versionada no repositório."

---

## Bloco 1 — Arquitetura e o hot path (1:00 – 3:30)

**Tela:** `docs/architecture.md` (diagrama e seção "Hot path de doações").

**Fala:**
> "São três serviços independentes e um worker. O caminho crítico é a doação: o
> `donation-service` grava a doação e um evento na tabela de outbox **na mesma transação**.
> Um publisher pega esse evento e publica no SQS. O worker consome, processa com idempotência
> — a tabela `processed_events` garante que reentrega não duplica efeito — e, se falhar,
> aplica retry com backoff; esgotadas as tentativas, vai para a dead-letter queue.
> Isso resolve o clássico problema de perder evento entre o banco e a fila."

**Mostrar:** trecho de `donation-service/internal/store/store.go` (insert da outbox) e
`donation-service/worker/worker.go` (idempotência + retry).

**Fala:**
> "A escolha foi outbox transacional em vez de publicar direto no SQS, porque publicar direto
> cria uma janela onde a doação existe e o evento não. Com outbox, o eventual inconsistente vira
> apenas um evento pendente que o publisher reenvia."

---

## Bloco 2 — Conteinerização (3:30 – 5:00)

**Tela:** `donation-service/Dockerfile`, `ngo-service/Dockerfile`.

**Fala:**
> "Todos os serviços têm Dockerfile multi-stage. No Go, compilo um binário estático e levo para
> uma imagem Alpine; a mesma imagem contém o binário da API e o do worker — o Deployment escolhe
> qual rodar por `command`. Resultado: 54 MB por imagem. Nos serviços Python, o estágio de build
> instala dependências e o runtime roda com gunicorn."
>
> "Todos rodam como usuário não-root `app`, com filesystem somente leitura e capabilities
> removidas no Kubernetes."

**Mostrar:** terminal com `docker compose images` (evidência `docs/evidence/03-containers.txt`).

---

## Bloco 3 — Infraestrutura como Código e FinOps (5:00 – 7:00)

**Tela:** `terraform/` — `main.tf`, `locals.tf`, `dynamodb.tf`, `iam.tf`, `elasticache.tf`,
`terraform.tfvars.example`.

**Fala:**
> "A infraestrutura é Terraform: VPC com subnets públicas e privadas, EKS com node group
> gerenciado, dois RDS PostgreSQL com backup de 7 dias e PITR, SQS com DLQ e redrive, DynamoDB
> on-demand com o GSI `ngo_id-index` usado pela consulta de voluntários por ONG, ECR com
> lifecycle e IAM por IRSA — nenhuma chave estática."
>
> "ElastiCache é um módulo **opcional**, desligado por padrão: a aplicação não usa cache hoje,
> então provisionar Redis seria custo sem benefício. O código existe para quando o cache for
> necessário. Essa é uma decisão de FinOps: não provisionar o que não se usa."

**Mostrar:** `terraform validate` e `tflint` (evidência `docs/evidence/05-terraform.txt`).
Mencionar as tags obrigatórias `Project`, `Environment`, `CostCenter` e a validação em
`variables.tf`.

**Fala:**
> "O ciclo completo foi apply, validação e destroy. Nada ficou ligado — o custo da entrega é zero.
> O forecast e o rightsizing estão em `docs/finops.md`, com o backlog de otimização priorizado."

---

## Bloco 4 — CI/CD e GitOps (7:00 – 9:00)

**Tela:** `.github/workflows/_ci-reusable.yml`, `devsecops.yml`, `gitops/argocd/root-app.yaml`.

**Fala:**
> "O CI é um pipeline reutilizável chamado por um workflow por serviço. Cada PR roda testes,
> lint, SAST/SCA com Trivy, gosec e bandit — e falha em HIGH ou CRITICAL. O build gera a imagem,
> escaneia e publica no ECR assumindo role via OIDC; não existe access key no repositório."
>
> "Depois do push, o job de GitOps atualiza a tag da imagem no overlay de produção e commita.
> O ArgoCD observa o repositório e sincroniza. O padrão é app-of-apps com sync waves: primeiro
> o kube-prometheus-stack, depois a stack de observabilidade, depois dev e prod. Self-heal e
> prune estão ligados, então divergência manual é corrigida sozinha."

**Mostrar:** `gitops/argocd/apps/` e o resultado de `kustomize build` (evidência
`docs/evidence/06-kustomize-kubeconform.txt`).

---

## Bloco 5 — Observabilidade na prática (9:00 – 12:30)

**Tela:** Grafana → dashboard **Golden Signals**, depois **SLO / Error Budget**.

**Fala:**
> "Os quatro componentes expõem `/metrics` no padrão Prometheus, logs em JSON com `trace_id` e
> tracing OTLP. No cluster, o OTel Collector envia traces para o Tempo e o Prometheus coleta via
> ServiceMonitor; o Loki guarda os logs. Os dashboards são versionados em JSON — não foram
> criados à mão no Grafana."

**Ação:** gerar tráfego ao vivo.

```bash
for i in $(seq 1 20); do
  curl -s -o /dev/null -X POST http://localhost:8082/donations \
    -H 'Content-Type: application/json' -H "Idempotency-Key: demo-$i" \
    -d '{"ngo_id":1,"amount":10.00,"donor_name":"Demo"}'
done
```

**Fala (enquanto o gráfico sobe):**
> "Aqui estão os golden signals: latência p95, taxa de requisições, erros e saturação. No
> dashboard de SLO, o objetivo do hot path é 99,5% em 30 dias; o error budget restante e o burn
> rate aparecem em tempo real. Os alertas são por sintoma — queimação de budget e latência —
> não por CPU, porque CPU alta sem impacto no usuário não é incidente."

**Mostrar:** Prometheus em `/alerts` com as regras e `runbook_url` em cada alerta.

---

## Bloco 6 — SRE, resiliência e prova de fogo (12:30 – 15:30)

**Tela:** terminal.

**Fala:**
> "Vou provar a idempotência e o fluxo assíncrono."

```bash
# 1. Doação com chave fixa
KEY="demo-video-$(date +%s)"
curl -s -X POST http://localhost:8082/donations -H 'Content-Type: application/json' \
  -H "Idempotency-Key: $KEY" -d '{"ngo_id":1,"amount":25.50,"donor_name":"Video"}'

# 2. Replay da MESMA chave -> 200 + Idempotent-Replay: true
curl -s -D - -o /dev/null -X POST http://localhost:8082/donations -H 'Content-Type: application/json' \
  -H "Idempotency-Key: $KEY" -d '{"ngo_id":1,"amount":25.50,"donor_name":"Video"}' | grep -i idempotent

# 3. Outbox consumida e DLQ vazia
docker compose exec -T postgres psql -U solidarytech -d donation_db \
  -c "SELECT status, sent_at IS NOT NULL AS sent FROM donation_outbox ORDER BY id DESC LIMIT 3;"
docker compose exec -T postgres psql -U solidarytech -d donation_db \
  -c "SELECT count(*) FROM dead_letter_events;"
```

**Fala:**
> "O replay devolve 200 com `Idempotent-Replay: true` e o mesmo `id` — não cria doação nova.
> A outbox está `SENT`, o worker registrou `processed` e a DLQ está vazia. Se eu derrubar o
> LocalStack, o publisher mantém o evento pendente com backoff e reprocessa quando o SQS volta:
> é o auto-healing do fluxo."

**Opcional (se o tempo permitir):** `docker compose stop localstack`, mostrar
`donation_outbox_pending` subindo, `docker compose start localstack` e o contador voltando a zero.

---

## Bloco 7 — ITSM e AIOps (15:30 – 17:00)

**Tela:** `docs/itsm.md` e `docs/itsm/runbooks/`.

**Fala:**
> "No ITSM, a severidade vai de SEV-1 a SEV-4 com MTTA e MTTR acordados. Todo alerta aponta para
> um runbook: hot path, backlog de outbox, DLQ, stack de observabilidade, restore de DR e pico de
> custo. O ciclo é detectar, reconhecer, mitigar e aprender, com postmortem blameless em template
> versionado."
>
> "AIOps hoje é correlação por `trace_id` e auto-heal do ArgoCD. Auto-rollback por SLO é roadmap
> declarado — prefiro dizer o que não fiz do que inflar a entrega. A notificação para Slack está
> pronta na configuração, com receiver `null` até a autorização de credenciais."

---

## Bloco 8 — DR e multicloud (17:00 – 18:30)

**Tela:** `docs/dr.md` e `dr/velero/`.

**Fala:**
> "O DR recomendado é a opção A: Velero com snapshots de volume e backup do cluster para S3
> replicado cross-region. RTO de até 2 horas e RPO de até 15 minutos para o hot path, com RDS
> PITR cobrindo o banco. Os manifests de schedule e backup storage location estão no repositório,
> prontos para aplicar — não apliquei porque exigiria provisionar AWS."
>
> "A opção B, multicloud com GCP ou Azure, está documentada como evolução: o que é vendor-neutral,
> como OTLP, Kustomize e Terraform modular, já ajuda na portabilidade; o que é AWS-first, como
> SQS e DynamoDB, está mapeado para equivalentes."

---

## Bloco 9 — Encerramento (18:30 – 19:30)

**Tela:** `docs/compliance-matrix.md` e `docs/evidence.md`.

**Fala:**
> "A matriz de conformidade tem 77 requisitos avaliados: 67 atendidos e validados, 8 parciais e 2
> não implementados — Datadog, que exige credenciais, e WAF/rate limit, que é roadmap. Cada linha
> aponta para o arquivo e para a evidência. As evidências são saídas reais de comando: testes,
> lint, tamanhos de imagem, validação de Terraform, kubeconform e o fluxo ponta a ponta com outbox
> e DLQ."
>
> "Tudo roda com `docker compose up` e o repositório está em {{LINK_REPO}}. Obrigado!"

---

## Plano B (se algo falhar ao vivo)

| Problema | Contorno |
|---|---|
| Serviço não sobe | Mostrar `docs/evidence/07-runtime-health.txt` e explicar que a stack foi validada |
| LocalStack lento | Pular a demo de derrubar SQS; mostrar `09-outbox-sqs.txt` |
| Grafana sem dados | Abrir o JSON do dashboard e as regras do Prometheus direto no arquivo |
| Tempo curto | Cortar o bloco 6 opcional e o bloco 8 (manter 1, 3, 5, 9) |

## Checklist final antes de publicar

- [ ] Placeholders `{{NOME}}`, `{{RM}}`, `{{LINK_REPO}}` substituídos.
- [ ] Stack encerrada com `docker compose down` (sem `-v`).
- [ ] Nenhum segredo, token ou credencial visível em tela.
- [ ] Duração ≤ 20 minutos.
- [ ] Link do vídeo preenchido em `docs/relatorio-final.md`.
