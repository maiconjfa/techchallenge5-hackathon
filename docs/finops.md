# FinOps — Gestão de custo da SolidaryTech

> Objetivo: tornar o custo **visível, atribuível e otimizável**, sem comprometer SLO.
> As estimativas abaixo usam preços públicos de `us-east-1` (referência 2026) e **não** substituem
> a fatura real. Valores em USD.

## 1. Princípios

1. **Custo é requisito não-funcional** e entra na revisão de arquitetura.
2. **Toda tag obrigatória** (`Project`, `Environment`, `CostCenter`) vem do Terraform.
3. **Ambientes não-produtivos desligam** fora do horário (quando aplicável).
4. **Otimização guiada por dados**: rightsizing e Savings Plans só depois de observar utilização.
5. **Sem otimização que quebre SLO**: economia não pode aumentar risco de indisponibilidade.

## 2. Baseline provisionado (Terraform)

| Recurso | Configuração | Custo mensal estimado |
|---|---|---:|
| EKS control plane | 1 cluster, 1.34 | ~US$ 73,00 |
| Nodes | 2 × `t3.medium` on-demand | ~US$ 61,00 |
| RDS `ngo` | `db.t3.micro`, 20 GiB gp3, single-AZ | ~US$ 16,00 |
| RDS `donation` | `db.t3.micro`, 20 GiB gp3, single-AZ | ~US$ 16,00 |
| DynamoDB | on-demand, volume baixo | ~US$ 1,00 |
| SQS + DLQ | on-demand, volume baixo | < US$ 1,00 |
| ECR | 3 repositórios, ~2 GB | ~US$ 0,20 |
| CloudWatch Logs | logs do control plane, retenção 30d | ~US$ 5,00 |
| **Subtotal sem ALB/tráfego** | | **≈ US$ 173/mês** |
| ALB (quando Ingress é aplicado) | 1 ALB + LCU baixo | ~US$ 20–25 |
| **Total de referência com ALB** | | **≈ US$ 195–200/mês** |

Premissas:

- 730 horas/mês, on-demand, sem Savings Plans.
- Sem NAT Gateway (subnets públicas, decisão consciente do hackathon).
- Sem PVCs de Prometheus/Loki/Tempo no cluster; observabilidade usa storage efêmero.
- Tráfego e armazenamento de logs dentro da faixa gratuita/baixa.

### 2.1 Custo unitário (unit economics)

Modelo para dimensionar o custo por doação (premissas explícitas):

| Premissa | Valor |
|---|---:|
| Requisições de doação/mês | 1.000.000 |
| Requisições totais (inclui leitura/health) | 5.000.000 |
| Custo de infra fixo | US$ 195 |
| Custo variável (SQS/DynamoDB/logs) | ~US$ 5 |

```text
custo por 1.000 doações = (195 + 5) / 1.000.000 × 1.000 ≈ US$ 0,20
```

O custo é **dominado por componentes fixos** (EKS + nodes + RDS). A alavanca de economia não é
reduzir SQS, e sim **rightsizing de nodes/RDS** e **desligamento de ambientes ociosos**.

## 3. Atribuição de custo

### 3.1 Tags obrigatórias

Aplicadas por `local.common_tags` em `terraform/locals.tf`:

```hcl
mandatory_tags = {
  Project     = "SolidaryTech"
  Environment = "Production"   # Development | Staging | Production
  CostCenter  = "NGO-Core"
}
```

- `default_tags` no provider cobre recursos que suportam tagging.
- `extra_tags` não pode sobrescrever as obrigatórias (validação no Terraform).

### 3.2 Ativação no AWS Cost Explorer

As tags só aparecem após ativação como **cost allocation tags** (ação administrativa, uma vez):

```bash
aws ce update-cost-allocation-tags-status \
  --cost-allocation-tags-status \
    TagKey=Project,Status=Active \
    TagKey=Environment,Status=Active \
    TagKey=CostCenter,Status=Active
```

Depois, agrupar por `Project` e `Environment` no Cost Explorer ou via Cost and Usage Report.

## 4. Guardrails de orçamento

### 4.1 AWS Budgets (recomendado antes do go-live)

```bash
aws budgets create-budget \
  --account-id 000000000000 \
  --budget '{
    "BudgetName": "solidarytech-monthly",
    "BudgetLimit": {"Amount": "250", "Unit": "USD"},
    "TimeUnit": "MONTHLY",
    "BudgetType": "COST",
    "CostFilters": {"TagKeyValue": ["user:Project$SolidaryTech"]}
  }' \
  --notifications-with-subscribers '[
    {"Notification":{"NotificationType":"ACTUAL","ComparisonOperator":"GREATER_THAN","Threshold":80,"ThresholdType":"PERCENTAGE"},
     "Subscribers":[{"SubscriptionType":"EMAIL","Address":"finops@example.com"}]},
    {"Notification":{"NotificationType":"FORECASTED","ComparisonOperator":"GREATER_THAN","Threshold":100,"ThresholdType":"PERCENTAGE"},
     "Subscribers":[{"SubscriptionType":"EMAIL","Address":"finops@example.com"}]}
  ]'
```

> Substitua a conta e o e-mail. O budget é um **guardrail**, não um bloqueio automático.

### 4.2 AWS Cost Anomaly Detection

Criar um monitor por serviço (`EC2`, `RDS`, `EKS`) com limite de US$ 20/dia e alerta por e-mail.
Detecta picos (ex.: node group esquecido em 4 réplicas, ALB órfão).

## 5. Ações de otimização (backlog priorizado)

| # | Ação | Economia estimada | Esforço | Risco |
|---|---|---|---|---|
| 1 | Destruir ambientes não usados (`terraform destroy`) | 100% do baseline | baixo | nenhum |
| 2 | Agendar desligamento de dev/staging fora do horário | 40–60% de dev | baixo | baixo |
| 3 | Savings Plans 1 ano (compute) | 20–30% de EKS/nodes | baixo | compromisso 1 ano |
| 4 | Spot para workers tolerantes a interrupção | 60–70% do custo do worker | médio | interrupção |
| 5 | Rightsizing de nodes (`t3.small` se CPU < 30%) | 25–35% dos nodes | médio | impacto em pico |
| 6 | RDS Reserved Instance (1 ano) | ~30% do RDS | baixo | compromisso |
| 7 | ECR lifecycle (já aplicado: 14 dias sem tag) | pequeno | feito | nenhum |
| 8 | Retenção de logs revisada (30d → 14d em dev) | moderado | baixo | investigação |
| 9 | KEDA no worker (escala a zero em ociosidade) | até 1 réplica | médio | latência de pico |

## 6. Monitoramento contínuo

| Cadência | Atividade | Responsável |
|---|---|---|
| Diário | Verificar anomalias e budget | Plataforma |
| Semanal | Revisar top 5 custos e recursos ociosos | Plataforma |
| Mensal | Fechar custo por `Environment`/`CostCenter`, comparar forecast | FinOps/Financeiro |
| Trimestral | Renegociar Savings Plans/RI e revisar rightsizing | FinOps |

KPIs:

- **Forecast accuracy**: `|real − previsto| / real ≤ 10%`.
- **Cobertura de tags**: 100% dos recursos taggable com as 3 tags obrigatórias.
- **Custo por 1.000 doações**: tendência estável ou decrescente.
- **% de recursos ociosos**: < 5%.

## 7. Higiene aplicada no repositório

- `.gitignore` evita artefatos e binários grandes no Git.
- ECR com lifecycle policy de 14 dias para imagens sem tag (`terraform/ecr.tf`).
- Node group com `min=2`/`max=4` e HPA por CPU — sem superprovisionamento fixo.
- Observabilidade no cluster sem PVC (custo zero de storage) e retenção de Prometheus de 30d/20 GB.
- Infra validada e **destruída** após os testes (nenhum recurso cobrado em standby).

## 8. Riscos financeiros residuais

| Risco | Impacto | Mitigação |
|---|---|---|
| ALB/ENIs órfãos após `destroy` | US$ 20+/mês | remover Ingress antes do destroy (documentado) |
| Node group no `max=4` por HPA mal calibrado | +US$ 60/mês | revisar requests/limits e HPA |
| Logs do control plane crescendo | variável | retenção 30d + revisão mensal |
| Snapshots RDS retidos além do necessário | baixo | lifecycle e revisão |
| Multi-AZ acidental em dev | +100% do RDS | `db_multi_az=false` por default e revisão de plano |
