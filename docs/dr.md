# DR & Continuidade de Negócio — SolidaryTech

> Estratégia de recuperação de desastre, plano de continuidade (PCN) e testes.
> Manifests em [`dr/velero/`](../dr/velero/) — **não aplicados** neste repositório.

## 1. Objetivos

| Métrica | Definição | Meta |
|---|---|---|
| **RTO** | tempo máximo para restaurar o serviço | Hot path: **≤ 2h**; demais: ≤ 8h |
| **RPO** | perda máxima de dados aceitável | RDS: **≤ 15 min** (PITR); K8s: **≤ 24h**; S3: ~0 |
| **MTPD** | tempo máximo tolerável de indisponibilidade | 8h (hot path: 4h) |

Justificativa: doações são transacionais. O RPO de 15 min vem do **PITR do RDS**; o RPO de 24h
para configuração de cluster vem do snapshot diário do Velero. Perder configuração é tolerável;
perder doação, não.

## 2. Cenários e estratégia

| Cenário | Impacto | Estratégia | RTO/RPO |
|---|---|---|---|
| Falha de pod/nó | Local | HPA + ReplicaSet + PDB + topology spread | segundos |
| Falha de AZ | Parcial | RDS single-AZ (risco) / Multi-AZ (evolução) | 15 min–1h |
| Corrupção de dados | Alto | PITR do RDS + restore seletivo | ≤ 2h / ≤ 15 min |
| Perda do namespace | Alto | Velero restore + ArgoCD sync | ≤ 2h / ≤ 24h |
| Perda da região `us-east-1` | Crítico | **Opção A**: Velero + S3 cross-region; **Opção B**: multicloud | 4–8h |
| Vazamento de credencial | Crítico | rotação IRSA/OIDC + auditoria CloudTrail | ≤ 2h |

## 3. Estratégia recomendada — Opção A (AWS, Velero + S3 cross-region)

```mermaid
flowchart LR
    subgraph us-east-1 [Região primária us-east-1]
      EKS[EKS + workloads]
      RDS[(RDS PostgreSQL<br/>PITR 15 min)]
      VEL[Velero]
    end
    subgraph us-west-2 [Região secundária us-west-2]
      S3[(S3 backups<br/>versionado + SSE-KMS)]
      RDSR[(RDS snapshot copy)]
    end
    VEL -->|backup diário + on-demand| S3
    RDS -->|automated snapshot| RDSR
    S3 -->|restore em cluster novo| EKS2[EKS secundário]
    RDSR -->|restore| EKS2
```

Componentes:

1. **Velero** no cluster primário, com `BackupStorageLocation` em **S3 de outra região**.
2. **Backups diários** de todos os namespaces `solidarytech-*` + `observability`, retenção 30 dias.
3. **Backup on-demand** antes de mudanças de risco (change management).
4. **RDS**: backup automático 7 dias + **PITR**; cópia de snapshot para a região secundária.
5. **IaC**: o cluster secundário é recriado pelo **Terraform** (mesmo código, `aws_region` variável).
6. **GitOps**: ArgoCD reaplica os manifests; o Velero restaura o estado persistente (PVCs) e
   segredos criptografados.
7. **S3 de aplicação** (se houver uploads): versionamento + replicação cross-region.

### 3.1 Ordem de restauração (failover)

1. **Declarar desastre** — IC + Service Owner; comunicar stakeholders.
2. **Provisionar** o cluster secundário (Terraform) e instalar ArgoCD.
3. **Restaurar dados** — RDS a partir do snapshot/PITR mais recente.
4. **Restaurar namespace** — `velero restore` (workloads, configmaps, secrets, PVCs).
5. **Sincronizar GitOps** — ArgoCD converge para o estado do Git.
6. **Validar** — `/health`, `/ready`, `/metrics`, `POST /donations` sintético, outbox e DLQ.
7. **Redirecionar tráfego** — DNS (Route 53) para o novo ALB.
8. **Monitorar** — SLOs por 1h antes de declarar recuperado.

### 3.2 Failback

1. Só após a região primária estar saudável e validada.
2. Replicar dados de volta (snapshot/PITR ou replicação lógica).
3. Repetir restore + sync + validação.
4. Alterar DNS com TTL baixo e janela comunicada.
5. Manter a região secundária pronta (não destruir imediatamente).

## 4. Opção B — Infraestrutura Ativo-Passivo (Warm Standby)

Ambiente "espelho" em outra região da AWS, levantado com **um comando** a partir do Terraform.
Região escolhida: **us-west-2** (Oregon). O primário fica em us-east-1.

| Camada | Primário (us-east-1) | Espelho (us-west-2) | Estado no espelho |
|---|---|---|---|
| Rede | VPC 10.0.0.0/16 | VPC 10.1.0.0/16 (própria) | ligado |
| Kubernetes | EKS (control plane + 2 nós) | EKS (control plane) | nós zerados (sobem com `up.sh 2`) |
| Banco relacional | RDS PostgreSQL ×2 | **réplica de leitura cross-region** ×2 | ligado, replicando |
| NoSQL | DynamoDB | a definir (global table ou restore) | fora do escopo desta entrega |
| Mensageria | SQS | a definir | fora do escopo desta entrega |
| Imagens | ECR | pull do ECR primário (us-east-1) | sem replicação ainda |

Código e comandos:

- Stack: `terraform/dr-standby/` (estado separado do primário).
- Subir: `dr/warm-standby/up.sh [numero_de_nos]` (padrão 0).
- Derrubar após a apresentação: `dr/warm-standby/down.sh`.

Failover (manual): promover as réplicas a primárias, subir os nós e apontar o DNS. O passo de
promoção não é automático nesta versão.

Custo estimado do espelho com control plane e 2 réplicas (db.t3.micro), por mês: **≈ US$ 105**
(EKS ~US$ 73 + duas réplicas ~US$ 16 cada). Como o ambiente é só para apresentação e é destruído
depois, o custo efetivo é proporcional ao tempo em que fica ligado.

Trade-off: o RTO do espelho depende de subir os nós e promover as réplicas. RPO é de minutos
(replicação assíncrona do RDS).

## 5. Backups

| Objeto | Ferramenta | Frequência | Retenção | Criptografia |
|---|---|---|---|---|
| Namespaces K8s | Velero | diário 02:00 UTC | 30d | SSE-KMS |
| RDS | AWS automated + PITR | contínuo | 7d | KMS |
| RDS snapshot cross-region | AWS | diário | 30d | KMS |
| Terraform state | S3 + DynamoDB lock (backend) | a cada apply | versionado | SSE |
| Segredos | Kubernetes Secrets + Velero | diário | 30d | KMS |
| Repositório Git | GitHub | contínuo | — | — |

> O backend remoto do Terraform está em `terraform/backend.tf.example`; habilitar antes de uso
> real (o state local contém dados sensíveis e **não** deve ser versionado).

## 6. Testes de DR (game days)

| Teste | Cadência | Critério de sucesso |
|---|---|---|
| Restore de namespace em cluster limpo | trimestral | workloads prontos e `/ready` OK em ≤ 2h |
| Restore de RDS a partir de PITR | trimestral | dados íntegros, RPO ≤ 15 min |
| Simulação de perda de AZ | semestral | serviço disponível via outra AZ |
| Failover para região secundária | semestral | RTO ≤ 8h documentado |
| Rotação de credenciais IRSA/OIDC | trimestral | serviços continuam autenticando |

Cada teste gera um registro em `docs/evidence/` com data, tempo real e desvios.
Procedimento detalhado: [runbook dr-restore](itsm/runbooks/dr-restore.md).

## 7. Plano de continuidade de negócio (PCN)

### 7.1 Pessoas

- On-call primário e secundário definidos; contatos fora do repositório (não versionar telefones).
- IC designado por incidente; comunicação centralizada.
- Se o responsável técnico estiver indisponível, o secundário assume com os runbooks.

### 7.2 Processos

1. **Ativação**: IC declara desastre com base nos critérios (RTO estourado, perda de região).
2. **Comunicação**: stakeholders a cada 30 min; status page.
3. **Execução**: ordem de restauração da Seção 3.1.
4. **Validação**: checklist técnico + aprovação do Service Owner.
5. **Encerramento**: postmortem em 5 dias úteis + ações.

### 7.3 Tecnologia

- IaC reproduzível (Terraform) e GitOps (ArgoCD) — o cluster é descartável.
- Backups fora da região primária.
- Observabilidade vendor-neutral (Prometheus/OTLP) para sobreviver à troca de nuvem.
- Documentação e runbooks no Git (disponíveis mesmo sem o cluster).

## 8. Riscos e lacunas

| Risco | Estado | Mitigação |
|---|---|---|
| RDS single-AZ por padrão | aceito no hackathon | ativar Multi-AZ em produção (`db_multi_az=true`) |
| Prometheus/Loki/Tempo sem PVC | aceito | produção exige EBS + Velero |
| Velero não aplicado | documentado | aplicar após autorização AWS |
| ArgoCD instalado manualmente | documentado | bootstrap versionado/automatizado |
| Sem replicação cross-region ativa | Opção A (backup/restore) | avaliar réplica read e promoção |
| Multicloud não implementado | Opção B documentada | roadmap incremental |

## 9. Referências

- [Velero — Disaster recovery](https://velero.io/docs/main/disaster-recovery/)
- [AWS — RDS Point-in-Time Recovery](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/USER_PIT.html)
- [AWS — Backup and restore for EKS](https://docs.aws.amazon.com/eks/latest/userguide/backup-and-restore.html)
