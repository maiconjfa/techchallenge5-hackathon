# ☸️ Kubernetes — SolidaryTech (EKS)

Manifestos dos 3 microsserviços **e do worker do hot path** organizados com **Kustomize**:

- `base/` — Deployments, Services, ConfigMaps, ServiceAccounts, HPA, PDB, Ingress,
  NetworkPolicies, worker do `donation-service` e ServiceMonitors.
- `overlays/dev/` — namespace `solidarytech-dev`, 1 réplica por serviço, HTTP, imagens `:dev`,
  IRSA do worker.
- `overlays/prod/` — namespace `solidarytech-prod`, HA mínima, HTTPS no ALB, imagens versionadas.

Os bancos e a mensageria **não sobem no cluster**: os serviços apontam para RDS, DynamoDB e SQS
externos, conforme a arquitetura da fase 5. Enquanto a infra AWS não existir, os pods de
`ngo-service`, `donation-service` e `donation-worker` vão reiniciar (o código faz conexão/ping no
startup e o `/ready` reprova), e o `volunteer-service` responderá `/health` mas o `/ready`
retornará 503 nas rotas que usam DynamoDB.

---

## 📁 Estrutura

```text
k8s/
├── base/
│   ├── kustomization.yaml
│   ├── ingress.yaml                 # Ingress ALB com rotas /ngos, /donations, /volunteers
│   ├── networkpolicy.yaml           # default-deny + allow por serviço
│   ├── ngo-service/
│   │   ├── configmap.yaml           # PORT
│   │   ├── deployment.yaml          # probes /health e /ready
│   │   ├── hpa.yaml
│   │   ├── pdb.yaml
│   │   ├── service.yaml
│   │   └── serviceaccount.yaml
│   ├── donation-service/            # idem + AWS_REGION/AWS_SQS_URL
│   ├── donation-worker/             # Deployment, Service :8090, SA, ConfigMap, HPA, PDB
│   ├── volunteer-service/           # idem + AWS_REGION/AWS_DYNAMODB_TABLE
│   └── monitoring/                  # ServiceMonitors + NetworkPolicy de scrape
└── overlays/
    ├── dev/
    │   ├── kustomization.yaml
    │   ├── namespace.yaml
    │   ├── patches/                 # replicas, HPA, IRSA (inclui worker), Ingress
    │   └── secrets/*.env.example    # DATABASE_URL (copiar e preencher)
    └── prod/                        # idem + HTTPS, PDB, resources e IRSA do worker
```

---

## ✅ Pré-requisitos no cluster

| Item | Por quê |
|---|---|
| Cluster EKS com OIDC provider habilitado | IRSA para SQS/DynamoDB |
| [AWS Load Balancer Controller](https://docs.aws.amazon.com/eks/latest/userguide/aws-load-balancer-controller.html) | criar o ALB a partir do Ingress |
| Subnets públicas com `kubernetes.io/role/elb=1` | ALB `internet-facing` |
| [metrics-server](https://github.com/kubernetes-sigs/metrics-server) | HPA de CPU |
| VPC CNI com Network Policy (opcional) | aplicar as NetworkPolicies |
| IAM Roles para os ServiceAccounts | `donation-service`, `donation-worker` (SQS) e `volunteer-service` (DynamoDB) |
| Repositórios ECR | `solidarytech/ngo-service`, `solidarytech/donation-service`, `solidarytech/volunteer-service` |
| ArgoCD (opcional) | aplicar `gitops/argocd/` em vez de `kubectl apply -k` |

A infraestrutura é criada por `terraform/` (VPC, EKS, RDS, SQS, DynamoDB, ECR e IRSA). Os
manifests não criam recursos AWS; eles apenas consomem os outputs.

### Permissões IAM esperadas (IRSA)

- `donation-service` e `donation-worker`: `sqs:SendMessage`/`ReceiveMessage`/`DeleteMessage` na
  fila `solidarytech-donations` e na DLQ.
- `volunteer-service`: `dynamodb:PutItem`, `dynamodb:Query` (GSI `ngo_id-index`) e fallback
  `dynamodb:Scan` na tabela `SolidaryTechVolunteers`.
- `ngo-service`: nenhuma permissão AWS (apenas RDS via `DATABASE_URL`).

Os pods **não** usam `AWS_ACCESS_KEY_ID`/`AWS_SECRET_ACCESS_KEY`. As credenciais vêm do token
projetado pelo IRSA.

---

## 🐳 1. Build e push das imagens

Os Dockerfiles já existem em cada serviço. Exemplo (ajuste conta/região):

```bash
AWS_ACCOUNT_ID=000000000000
AWS_REGION=us-east-1
REGISTRY="${AWS_ACCOUNT_ID}.dkr.ecr.${AWS_REGION}.amazonaws.com"

aws ecr get-login-password --region "$AWS_REGION" \
  | docker login --username AWS --password-stdin "$REGISTRY"

# Repita para ngo-service e volunteer-service
docker build -t "$REGISTRY/solidarytech/donation-service:v1.0.0" donation-service
docker push "$REGISTRY/solidarytech/donation-service:v1.0.0"
```

A mesma imagem do `donation-service` contém o binário do worker; o Deployment do
`donation-worker` a referencia e define `command: ["/usr/local/bin/donation-worker"]`.
Os repositórios ECR são criados pelo Terraform (`terraform/ecr.tf`). Em EKS, o pull do ECR
funciona pelo IAM do node group (ou Pod Identity); não há `imagePullSecrets` nos manifestos.

---

## ⚙️ 2. Ajustar placeholders

Substitua nos overlays:

| Placeholder | Onde |
|---|---|
| `000000000000` | `images.newName`, `eks.amazonaws.com/role-arn`, `certificate-arn` |
| `REPLACE_RDS_ENDPOINT`, `REPLACE_USER`, `REPLACE_PASSWORD` | `secrets/*.env` |
| `000000000000` em `AWS_SQS_URL` | `base/donation-service/configmap.yaml` |
| `dev.solidarytech.example.com` / `api.solidarytech.example.com` | `patches/ingress.yaml` |
| `REPLACE_CERTIFICATE_ID` | `overlays/prod/patches/ingress.yaml` |
| `10.0.0.0/16` | `base/networkpolicy.yaml` (CIDR da VPC) |
| `v1.0.0` | `overlays/prod/kustomization.yaml` (use tag imutável/SHA) |

> Em produção, prefira tags imutáveis por digest (`@sha256:...`) ou o SHA do commit.
> Os Deployments usam `imagePullPolicy: Always` para que uma tag reutilizada (ex.: `:dev`) seja
> atualizada no cluster. Com tags imutáveis, `IfNotPresent` reduz chamadas ao ECR.

---

## 🔐 3. Criar os Secrets

Os valores reais ficam fora do Git (`.gitignore` ignora `k8s/overlays/*/secrets/*.env`).

```bash
cp k8s/overlays/dev/secrets/ngo-service.env.example \
   k8s/overlays/dev/secrets/ngo-service.env
cp k8s/overlays/dev/secrets/donation-service.env.example \
   k8s/overlays/dev/secrets/donation-service.env

# edite os dois arquivos e repita para prod
```

O `secretGenerator` cria `ngo-service-secrets` e `donation-service-secrets` com a chave
`DATABASE_URL`, sem sufixo de hash (os nomes são referenciados pelos Deployments).

Para ambientes mais maduros, troque o `secretGenerator` por **External Secrets Operator**,
**Sealed Secrets** ou **SOPS** — o formato do Secret consumido pelos pods não muda.

---

## 🚀 4. Validar e aplicar

```bash
# Renderiza sem aplicar (falha se faltar secret ou YAML inválido)
kubectl kustomize k8s/overlays/dev > /tmp/solidarytech-dev.yaml
kubectl kustomize k8s/overlays/prod > /tmp/solidarytech-prod.yaml

# Aplica
kubectl apply -k k8s/overlays/dev

# Acompanha
kubectl -n solidarytech-dev get pods,svc,ingress,hpa,pdb -w
kubectl -n solidarytech-dev rollout status deploy/ngo-service
kubectl -n solidarytech-dev rollout status deploy/donation-service
kubectl -n solidarytech-dev rollout status deploy/donation-worker
kubectl -n solidarytech-dev rollout status deploy/volunteer-service
```

Após o ALB ficar `ACTIVE`:

```bash
kubectl -n solidarytech-dev get ingress solidarytech \
  -o jsonpath='{.status.loadBalancer.ingress[0].hostname}'

curl -i http://<ALB_DNS>/ngos
curl -i -X POST http://<ALB_DNS>/donations \
  -H 'Content-Type: application/json' \
  -d '{"ngo_id":1,"amount":50.0,"donor_name":"Maria"}'
```

O DNS do ALB não é criado automaticamente. Aponte o host do Ingress via Route 53
(ou instale o ExternalDNS).

Para remover:

```bash
kubectl delete -k k8s/overlays/dev
```

---

## 🛡️ Decisões de SRE / resiliência

- **RollingUpdate** com `maxUnavailable: 0` e `maxSurge: 1`: nenhum pod é derrubado antes do novo ficar Ready.
- **Probes** de startup/liveness em `/health` (shallow) e readiness em `/ready`, que valida a
  dependência (RDS/SQS/DynamoDB). Assim o tráfego só chega ao pod quando ele consegue atender,
  mas uma oscilação de dependência não provoca reinício em cascata.
- **preStop sleep 5s** + `terminationGracePeriodSeconds: 30`: dá tempo do ALB desregistrar o pod.
- **PDB**: `minAvailable: 1` (2 no `donation-service` em prod) protege drenagens de node. Em dev, com 1 réplica, o PDB é trocado por `maxUnavailable: 1` para não travar manutenções.
- **topologySpreadConstraints** por zona e por nó: reduz blast radius de falha de AZ.
- **HPA** por CPU (70% do request): `donation-service` escala mais rápido (hot path).
- **NetworkPolicy** default-deny + allow por porta: reduz movimento lateral.
- **Pod Security Admission `restricted`**, `runAsNonRoot`, rootfs read-only, `drop: ALL` e `seccomp: RuntimeDefault`.

## 💰 FinOps

- Requests enxutos e limits separados; `donation-service` recebe mais CPU por ser hot path.
- HPA reduz capacidade ociosa; `scaleDown` com janela de 5 min evita flapping.
- Dev com 1 réplica e teto menor de HPA.
- Tags `Project`, `Environment` e `ManagedBy` propagadas ao ALB.
- Próximos passos: `ResourceQuota`/`LimitRange` por namespace, VPA em modo recomendação,
  Karpenter/Cluster Autoscaler com node pools Spot para cargas tolerantes, budgets no AWS Budgets.

---

## 🔭 Observabilidade

Os 4 componentes expõem `/metrics` no padrão Prometheus, logs JSON com `trace_id` e tracing OTLP.
O kube-prometheus-stack é instalado via ArgoCD (multi-source) e os alvos são declarados em
`k8s/base/monitoring/servicemonitors.yaml`:

| ServiceMonitor | Alvo |
|---|---|
| `ngo-service` | `ngo-service:8081/metrics` |
| `donation-service` | `donation-service:8082/metrics` |
| `donation-worker` | `donation-worker:8090/metrics` |
| `volunteer-service` | `volunteer-service:8083/metrics` |

A NetworkPolicy de `k8s/base/monitoring/networkpolicy.yaml` libera o scrape do namespace de
observabilidade. Dashboards e alertas (SLI/SLO, outbox, DLQ) ficam em `observability/`.
No ambiente local, use `docker compose --profile observability up`.

## 🔄 GitOps

O deploy é feito por **ArgoCD**, não por `kubectl apply` no CI:

- `gitops/argocd/root-app.yaml` — app-of-apps com sync waves (10 observabilidade de cluster,
  20 stack de observabilidade, 30 aplicações dev/prod).
- `gitops/argocd/apps/` — Applications de `kube-prometheus-stack`, `observability`,
  `k8s/overlays/dev` e `k8s/overlays/prod`.
- `selfHeal: true` e `prune: true` corrigem divergências manuais.

O pipeline de CI/CD (`.github/workflows/_ci-reusable.yml`) faz a parte de **build e atualização
do GitOps**: após o push da imagem no ECR, ele atualiza `images.newName`/`newTag` do serviço em
`k8s/overlays/prod/kustomization.yaml` e commita. O ArgoCD detecta o commit e sincroniza.

---

## ⚠️ Limitações conhecidas

- Sem a infra AWS provisionada, `ngo-service`, `donation-service` e `donation-worker` entram em
  `CrashLoopBackOff` por não conectarem ao PostgreSQL/SQS. É o comportamento esperado até o
  `terraform apply`.
- O `/health` é shallow; o `/ready` é quem valida dependências e é usado no tráfego.
- O Ingress usa um único `healthcheck-path` (`/health`) para os 3 target groups — válido porque
  todos os serviços expõem a rota.
- As NetworkPolicies exigem VPC CNI com suporte habilitado; sem isso os objetos são aceitos e
  ignorados, sem bloquear tráfego.
- Secrets via `secretGenerator` são um bootstrap; para produção real use um cofre/operator.
