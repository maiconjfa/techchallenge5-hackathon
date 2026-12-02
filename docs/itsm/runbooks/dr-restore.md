# Runbook — Restauração (DR drill)

> **Uso:** teste trimestral de DR ou recuperação real após perda de namespace/região.
> **Severidade:** planejado (drill) ou SEV-1 (real).
> **Pré-requisito:** Velero instalado e `BackupStorageLocation` disponível (ver [dr/velero](../../../dr/velero/)).

## 1. Antes de começar

- [ ] IC e Service Owner cientes (em drill, avisar stakeholders).
- [ ] Confirmar que o backup existe e está íntegro.
- [ ] Ter o kubeconfig do cluster de destino.
- [ ] Registrar horário de início (para medir RTO).

> Em produção, nunca restaure **por cima** do namespace atual. Restaure em namespace novo
> (`-restore`) ou em cluster limpo e valide antes de trocar o tráfego.

## 2. Listar backups

```bash
velero backup get
velero backup describe <backup-name> --details
velero schedule get
```

Verificar no bucket (fora do cluster):

```bash
aws s3 ls s3://REPLACE_BACKUP_BUCKET/backups/ --recursive | tail -20
```

## 3. Restaurar configuração (Velero)

```bash
# Drill: restaurar em namespace isolado
velero restore create drill-$(date +%Y%m%d-%H%M) \
  --from-backup <backup-name> \
  --namespace-mappings solidarytech-prod:solidarytech-restore \
  --include-namespaces solidarytech-prod \
  --wait

velero restore describe <restore-name> --details
velero restore logs <restore-name>
```

Observações:

- Segredos só são restaurados se o backup incluiu Secrets (padrão do Velero).
- PVCs dependem de snapshot (EBS) ou restic/kopia; validar `VolumeSnapshotLocation`.
- Recursos de cluster (CRDs, ClusterRoles) exigem permissão e ordem correta.

## 4. Restaurar dados (RDS)

Opção A — snapshot:

```bash
aws rds describe-db-snapshots --db-instance-identifier solidarytech-prod-donation \
  --query 'reverse(sort_by(DBSnapshots,&SnapshotCreateTime))[0]'

aws rds restore-db-instance-from-db-snapshot \
  --db-instance-identifier solidarytech-prod-donation-restore \
  --db-snapshot-identifier <snapshot-id> \
  --db-instance-class db.t3.micro \
  --db-subnet-group-name <subnet-group> \
  --vpc-security-group-ids <sg-id>
```

Opção B — point-in-time (RPO ≤ 15 min):

```bash
aws rds restore-db-instance-to-point-in-time \
  --source-db-instance-identifier solidarytech-prod-donation \
  --target-db-instance-identifier solidarytech-prod-donation-pitr \
  --restore-time 2026-12-01T14:00:00Z \
  --db-instance-class db.t3.micro
```

Depois:

1. Aguardar `available`.
2. Atualizar o secret `DATABASE_URL` (via Git/Secrets, não `kubectl edit`).
3. Rodar migrations/init se necessário.
4. Validar contagem de doações e consistência do outbox.

## 5. Reconciliar aplicação

```bash
# Se o namespace foi recriado, o ArgoCD aplica os manifests
kubectl -n argocd get app
kubectl -n argocd patch app solidarytech-prod --type merge \
  -p '{"operation":{"sync":{"revision":"HEAD","prune":false}}}'

# Ou, em cluster limpo, bootstrap do GitOps
kubectl apply -f gitops/argocd/project.yaml
kubectl apply -f gitops/argocd/root-app.yaml
```

## 6. Validar recuperação

```bash
NS=solidarytech-restore   # ou solidarytech-prod no failover real

kubectl -n "$NS" get deploy,po
kubectl -n "$NS" rollout status deploy/donation-service --timeout=180s

for svc in ngo-service:8081 donation-service:8082 volunteer-service:8083 donation-worker:8090; do
  name=${svc%%:*}; port=${svc##*:}
  kubectl -n "$NS" port-forward svc/"$name" "$port":"$port" >/dev/null 2>&1 &
  sleep 1
  echo -n "$name /ready: "; curl -s -o /dev/null -w '%{http_code}\n' "localhost:$port/ready"
  kill %1 2>/dev/null || true
done
```

Checklist:

- [ ] `/health` e `/ready` = 200 nos 4 serviços.
- [ ] `POST /donations` sintético retorna 201.
- [ ] Outbox drenando e DLQ estável.
- [ ] Dados conferem com o backup (amostragem).
- [ ] SLOs voltando ao normal.
- [ ] **RTO medido** registrado em `docs/evidence/`.

## 7. Encerrar o drill

- Destruir o ambiente de restore após a validação (evitar custo):

  ```bash
  velero restore delete <restore-name>
  aws rds delete-db-instance --db-instance-identifier solidarytech-prod-donation-restore \
    --skip-final-snapshot
  ```

  > Em drill, use `--skip-final-snapshot` apenas no ambiente temporário. Em produção, siga a
  > política de retenção.

- Registrar: data, backup usado, RTO real, RPO real, desvios e ações.
- Atualizar [dr.md](../../dr.md) se a estratégia mudou.
