# Runbook — Pico de custo (FinOps)

> **Sintomas:** alerta de AWS Budgets (80%/100%), Cost Anomaly Detection ou crescimento anormal
> no Cost Explorer.
> **Severidade típica:** SEV-3 (SEV-2 se o pico comprometer o orçamento do projeto).

## 1. Confirmar o pico

```bash
# Custo por serviço nos últimos 7 dias (requer permissão de Cost Explorer)
aws ce get-cost-and-usage \
  --time-period Start=$(date -u -d '7 days ago' +%F),End=$(date -u +%F) \
  --granularity DAILY \
  --metrics UnblendedCost \
  --group-by Type=DIMENSION,Key=SERVICE \
  --query 'ResultsByTime[].{date:TimePeriod.Start,total:Total.UnblendedCost.Amount,groups:Groups}'

# Recursos rodando
aws ec2 describe-instances --filters Name=instance-state-name,Values=running \
  --query 'Reservations[].Instances[].{id:InstanceId,type:InstanceType,tags:Tags[?Key==`Project`].Value|[0]}'

aws rds describe-db-instances \
  --query 'DBInstances[].{id:DBInstanceIdentifier,class:DBInstanceClass,multiAZ:MultiAZ,status:DBInstanceStatus}'

aws eks list-clusters
```

## 2. Causas comuns

| Causa | Evidência | Ação |
|---|---|---|
| Node group no máximo (`4 × t3.medium`) | EC2 running acima do esperado | revisar HPA/requests; reduzir `desired_size` |
| Cluster/ambiente esquecido ligado | EKS/EC2 sem tag de ambiente ativo | `terraform destroy` do ambiente ocioso |
| ALB/ENI órfão após destroy | Elastic Load Balancing cobrando | remover Ingress/Service; apagar ALB/ENI |
| RDS Multi-AZ sem necessidade | `MultiAZ=true` em dev | `db_multi_az=false` (requer apply autorizado) |
| Logs do CloudWatch crescendo | `IncomingBytes` alto | reduzir retenção/verbosidade |
| NAT Gateway (se criado fora do IaC) | VPC com NAT | remover se não essencial |
| Snapshots/AMIs antigos | storage crescendo | lifecycle de snapshots |
| Savings Plan expirado | compute on-demand | renovar cobertura |

## 3. Mitigação (ordem de menor risco)

1. **Desligar o que não é usado**: destruir ambientes de teste (Terraform), remover ALBs órfãos.
2. **Reduzir escala** com cautela (respeitando SLO/PDB):

   ```bash
   kubectl -n solidarytech-prod get hpa
   # Ajustar minReplicas via Git (overlay) — não editar em produção
   ```

3. **Ajustar retenção** de logs quando permitido.
4. **Aplicar Savings Plans / RI** após 2 semanas de utilização estável.

> Qualquer ação que altere infraestrutura AWS exige **aprovação explícita** e passa pelo
> `terraform plan` revisado. Não execute `destroy`/`modify` em produção por conta própria.

## 4. Validar

- [ ] Custo diário voltou à faixa esperada (baseline ~US$ 6–7/dia).
- [ ] Nenhum recurso órfão (ALB/ENI/EIP/snapshot).
- [ ] Tags `Project`/`Environment`/`CostCenter` presentes nos recursos ativos.
- [ ] Budget e anomaly detection sem novos disparos.

## 5. Prevenção

- AWS Budgets com alertas em 80%/100% e forecast.
- Cost Anomaly Detection por serviço.
- `terraform destroy` ao fim de cada validação (prática adotada no projeto).
- Revisão semanal dos top 5 custos (ver [finops.md](../../finops.md)).
- Ambientes dev/staging com desligamento agendado.
