# DR — Velero (backup e restauração de cluster)

> **Status:** manifests de referência. **Não aplicados** por este repositório.
> A estratégia está descrita em [docs/dr.md](../../docs/dr.md) e o procedimento em
> [docs/itsm/runbooks/dr-restore.md](../../docs/itsm/runbooks/dr-restore.md).

## Por que Velero

- Backups de **namespaces inteiros** (Deployments, ConfigMaps, Secrets, ServiceAccounts, PVCs).
- Armazenamento **fora da região primária** (S3 cross-region), sobrevivendo à perda de `us-east-1`.
- Restauração em cluster novo recriado pelo Terraform, em conjunto com o ArgoCD.
- Complementa (não substitui) o **PITR do RDS**, que cobre o RPO de 15 min dos dados transacionais.

## Pré-requisitos

1. Cluster EKS secundário ou bucket na região de backup (ex.: `us-west-2`).
2. Bucket S3 versionado, com SSE-KMS e bloqueio de acesso público.
3. IRSA para o ServiceAccount `velero` com permissão no bucket:

   ```json
   {
     "Version": "2012-10-17",
     "Statement": [
       {
         "Effect": "Allow",
         "Action": [
           "s3:GetObject", "s3:PutObject", "s3:DeleteObject",
           "s3:ListBucket", "s3:AbortMultipartUpload",
           "s3:ListMultipartUploadParts"
         ],
         "Resource": [
           "arn:aws:s3:::REPLACE_BACKUP_BUCKET",
           "arn:aws:s3:::REPLACE_BACKUP_BUCKET/*"
         ]
       }
     ]
   }
   ```

4. Velero instalado (exemplo com Helm, sem credenciais estáticas):

   ```bash
   helm repo add vmware-tanzu https://vmware-tanzu.github.io/helm-charts
   helm repo update

   helm install velero vmware-tanzu/velero \
     --namespace velero --create-namespace \
     --set serviceAccount.server.annotations."eks\.amazonaws\.com/role-arn"=arn:aws:iam::000000000000:role/solidarytech-velero \
     --set configuration.backupStorageLocation[0].provider=aws \
     --set configuration.backupStorageLocation[0].bucket=REPLACE_BACKUP_BUCKET \
     --set configuration.backupStorageLocation[0].config.region=us-west-2 \
     --set configuration.volumeSnapshotLocation[0].provider=aws \
     --set configuration.volumeSnapshotLocation[0].config.region=us-west-2 \
     --set initContainers[0].name=velero-plugin-for-aws \
     --set initContainers[0].image=velero/velero-plugin-for-aws:v1.11.0 \
     --set initContainers[0].volumeMounts[0].mountPath=/target \
     --set initContainers[0].volumeMounts[0].name=plugins
   ```

   > Substitua `000000000000`, o bucket e a role. O plugin AWS é obrigatório.

## Aplicar os manifests

```bash
# 1. Substituir placeholders
sed -i 's/REPLACE_BACKUP_BUCKET/meu-bucket-solidarytech/g' dr/velero/*.yaml

# 2. Validar sem aplicar
kubectl apply --dry-run=server -f dr/velero/

# 3. Aplicar (requer autorização)
kubectl apply -f dr/velero/
```

## Verificação

```bash
velero backup-location get
velero schedule get
velero backup get

# Forçar um backup e acompanhar
velero backup create smoke-$(date +%Y%m%d) --include-namespaces solidarytech-prod --wait
velero backup describe smoke-$(date +%Y%m%d) --details
```

## Segurança

- **Sem** `AWS_ACCESS_KEY_ID`/`SECRET` nos manifests: o acesso ao S3 vem de **IRSA**.
- Bucket com versionamento, SSE-KMS, bloqueio público e política de ciclo de vida.
- Backups contêm Secrets: restrinja leitura do bucket e do namespace `velero`.
- Nunca versione o `credentials-velero` nem o kubeconfig.

## Placeholders

| Placeholder | Onde | Substituir por |
|---|---|---|
| `000000000000` | README (role ARN) | Account ID |
| `REPLACE_BACKUP_BUCKET` | `backup-storage-location.yaml`, `schedule.yaml` | bucket real |
| `REPLACE_KMS_KEY_ID` | `backup-storage-location.yaml` | chave KMS |
| `us-west-2` | região secundária | região de DR |
