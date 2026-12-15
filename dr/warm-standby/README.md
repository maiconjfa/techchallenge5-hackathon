# Warm Standby (DR Opção B) — SolidaryTech

Ambiente espelho em **us-west-2**, criado pelo stack `terraform/dr-standby/`.
Detalhes, custo e trade-offs: [docs/dr.md, seção 4](../../docs/dr.md#4-opção-b--infraestrutura-ativo-passivo-warm-standby).

## Comandos

```bash
# 1. Subir o espelho (control plane + replicas do RDS; nos opcionais)
dr/warm-standby/up.sh        # 0 nos
dr/warm-standby/up.sh 2      # 2 nos para rodar os pods

# 2. Depois da apresentacao: destruir o espelho
dr/warm-standby/down.sh
```

## Pré-requisitos

- O primário (`terraform/`) já aplicado na mesma máquina, com o output `rds_instance_arns`.
- Profile AWS `tf` com permissão para EKS, RDS, EC2, IAM e KMS.
- Terraform >= 1.6 e a AWS CLI.

## Estado

- Validado localmente: `terraform fmt`, `terraform validate` e Checkov (sem `apply`).
- Não aplicado na AWS. A primeira execução real ainda precisa ser feita e verificada.
- Add-ons do EKS: vpc-cni e kube-proxy sobem sempre; coredns só quando há nós (`up.sh N` com N > 0).
- Itens fora desta versão: DynamoDB e SQS no espelho, replicação do ECR e promoção automática
  das réplicas.
