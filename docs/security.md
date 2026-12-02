# Segurança & DevSecOps — SolidaryTech

> Como a segurança é construída no pipeline, na infraestrutura e no runtime.
> Gates executáveis em [`.github/workflows/`](../.github/workflows/) e
> [`terraform/README.md`](../terraform/README.md).

## 1. Princípios

1. **Shift-left**: segurança falha o pipeline antes do merge.
2. **Zero credenciais estáticas**: IRSA (pods) e OIDC (CI) assumem roles.
3. **Menor privilégio**: uma role por ServiceAccount; policy restrita a recurso e ação.
4. **Defesa em profundidade**: rede, pod, imagem, dados e identidade.
5. **Segredos nunca no Git**: Secrets do Kubernetes/GitHub + Gitleaks no CI.

## 2. Pipeline DevSecOps

```mermaid
flowchart LR
    PR[PR / push] --> BT[Build & Test]
    BT --> LINT[Lint]
    LINT --> SCA[SCA Trivy fs]
    SCA --> SAST[SAST gosec/bandit]
    SAST --> DBS[Docker build]
    DBS --> IMG[Trivy image]
    IMG --> PUSH[Push ECR via OIDC]
    PUSH --> GITOPS[Update GitOps]
    PR --> GL[Gitleaks]
    PR --> CFG[compose / kustomize / kubeconform / actionlint]
```

| Controle | Ferramenta | Gate |
|---|---|---|
| Segredos versionados | Gitleaks 8.30.1 (histórico + árvore) | bloqueia qualquer achado |
| Vulnerabilidades de dependência | Trivy fs (`vuln,secret`) | **CRITICAL/HIGH** (ignora sem correção) |
| Misconfiguração de IaC | Trivy config | **CRITICAL** |
| SAST Go | gosec | **HIGH** |
| SAST Python | bandit | **HIGH** |
| Vulnerabilidade de imagem | Trivy image | **CRITICAL** |
| Terraform | `fmt`, `validate`, TFLint, Trivy config | bloqueia |
| Kubernetes | kustomize build + kubeconform `-strict` | bloqueia |
| Workflows | actionlint | bloqueia |
| Qualidade (opcional) | SonarQube/SonarCloud | quality gate quando configurado |

Exceções conscientes ficam em [`.trivyignore`](../.trivyignore) com justificativa em
[`terraform/README.md`](../terraform/README.md) (EKS endpoint público e egress sem NAT).

## 3. Identidade e acesso

### 3.1 Pods → AWS (IRSA)

| ServiceAccount | Permissões | Recurso |
|---|---|---|
| `donation-service` | `sqs:SendMessage`, `GetQueueUrl`, `GetQueueAttributes` | fila de doações |
| `donation-worker` | `sqs:ReceiveMessage`, `DeleteMessage`, `ChangeMessageVisibility`, `GetQueueUrl`, `GetQueueAttributes` | fila + DLQ |
| `volunteer-service` | `dynamodb:PutItem`, `Query`, `Scan` | tabela + GSI `ngo_id-index` |
| `ngo-service` | nenhuma permissão AWS | — (RDS via `DATABASE_URL`) |

Trust policy vinculada a `system:serviceaccount:<namespace>:<sa>` (ver `terraform/iam.tf`).
Não há `AWS_ACCESS_KEY_ID`/`AWS_SECRET_ACCESS_KEY` nos manifests.

### 3.2 CI → AWS (OIDC)

- Role `github_actions` assumida via `sts:AssumeRoleWithWebIdentity`.
- Trust restrita a `repo:maiconjfa/techchallenge5-hackathon:ref:refs/heads/main`.
- Sem chaves de longa duração no GitHub.

### 3.3 Kubernetes

- `runAsNonRoot`, `allowPrivilegeEscalation: false`, `capabilities.drop: ["ALL"]`.
- `seccompProfile: RuntimeDefault`; `readOnlyRootFilesystem` onde possível.
- `automountServiceAccountToken` desabilitado nas SAs que não usam AWS.
- NetworkPolicies default-deny + liberação explícita (ver `k8s/base/networkpolicy.yaml`).
- HPA/PDB/topology spread para disponibilidade sob ataque de saturação.

## 4. Gestão de segredos

| Segredo | Onde vive | Como é criado |
|---|---|---|
| `DATABASE_URL` | Kubernetes Secret (`secretGenerator`) | cópia de `.env.example` → `.env` (gitignored) |
| `grafana-admin` | Kubernetes Secret | `kubectl create secret` (documentado) |
| Webhook Slack/PagerDuty | Kubernetes Secret | após autorização |
| `AWS_ROLE_ARN` | GitHub Secret | output do Terraform |
| Senhas RDS | Terraform `random_password` → output sensível | nunca versionado |
| Terraform state | backend S3 criptografado (recomendado) | `backend.tf.example` |

Regras:

- `.env`, `*.env`, `terraform.tfstate*` são ignorados pelo Git.
- Gitleaks roda em todo PR; falsos positivos só via allowlist justificada (`.gitleaks.toml`).
- Rotação: credenciais estáticas não existem; IRSA/OIDC rotacionam automaticamente.
- Segredos não aparecem em logs (redaction) nem em dashboards.

## 5. Supply chain

- Imagens construídas em **multi-stage**, base enxuta, usuário não-root.
- Scan de imagem bloqueia CRITICAL antes do push.
- ECR com **scan on push**, lifecycle de 14 dias para imagens sem tag e recomendação de tags
  imutáveis/digest em produção.
- Dependabot ativo para Go, Python, Actions e Terraform (major de provider AWS ignorado).
- Versões de ferramentas **pinadas** nos workflows (reprodutibilidade).
- Ações de terceiros fixadas por versão; revisar antes de atualizar.

## 6. Proteção de dados e LGPD

Dados tratados: nome/e-mail de doadores e voluntários, valor e ONG de destino.

| Princípio LGPD | Implementação |
|---|---|
| Finalidade | dados usados apenas para registro da doação/voluntariado |
| Minimização | não coletar campos além do necessário |
| Segurança | TLS no ALB, RDS/DynamoDB privados, KMS, IRSA |
| Retenção | backups 7–30 dias; definir política formal antes do go-live |
| Direitos do titular | endpoint de consulta por ONG; exclusão via processo operacional |
| Rastreabilidade | logs estruturados com `trace_id`, sem PII em métricas |

Cuidados:

- **Não logar** corpo completo de requisição com dados pessoais.
- Métricas usam labels de baixa cardinalidade (`service`, `status`, `method`) — nunca e-mail/ID.
- Acesso a dados de produção é restrito e auditado (CloudTrail + logs do RDS).

## 7. Modelo de ameaças (resumo STRIDE)

| Ameaça | Exemplo | Controle |
|---|---|---|
| Spoofing | chamada direta aos serviços | ALB + NetworkPolicy + auth de borda (evolução) |
| Tampering | alteração de evento no SQS | IAM restrito, criptografia, idempotência |
| Repudiation | negar uma doação | logs/auditoria + `trace_id` |
| Information disclosure | segredo no Git / PII em log | Gitleaks, Secrets, redaction |
| Denial of service | flood em `POST /donations` | HPA, rate limit no ALB/WAF (evolução) |
| Elevation of privilege | pod comprometido | non-root, drop caps, seccomp, IRSA mínimo |

Lacunas conhecidas (roadmap):

- WAF/rate limiting na borda.
- Autenticação/autorização de API (hoje endpoints abertos no ALB).
- Assinatura de imagem (cosign) e SBOM publicado.
- Policy-as-code no admissão (Kyverno/OPA).
- External Secrets Operator para rotação.

## 8. Resposta a incidente de segurança

1. **Conter**: revogar credenciais (IRSA role / OIDC), isolar namespace, bloquear IP no ALB.
2. **Erradicar**: remover artefato, rotacionar segredos, corrigir a causa.
3. **Recuperar**: restore validado (ver [dr.md](dr.md)) e monitoração reforçada.
4. **Notificar**: encarregado de dados/DPO se houver PII; prazos LGPD.
5. **Aprender**: postmortem com foco em controle, não em pessoa.

Evidências a preservar: logs do CloudTrail, logs do ALB, eventos do Kubernetes, traces, hashes
de imagens e diff do Git.

## 9. Checklist de revisão de segurança (PR)

- [ ] Nenhum segredo ou credencial no diff.
- [ ] Dependências novas justificadas e sem CVE conhecida.
- [ ] Imagem continua non-root e com scan limpo.
- [ ] IAM alterado segue menor privilégio (recurso + ação).
- [ ] NetworkPolicy cobre novas portas/serviços.
- [ ] Logs não expõem PII.
- [ ] Manifesto passa `kubeconform -strict`.
- [ ] Runbook/alerta atualizado se o comportamento mudou.

## 10. Referências

- [OWASP Top 10](https://owasp.org/www-project-top-ten/)
- [NSA/CISA Kubernetes Hardening Guide](https://media.defense.gov/2022/Aug/29/2003066362/-1/-1/0/CTR_KUBERNETES_HARDENING_GUIDANCE_1.2_20220829.PDF)
- [AWS EKS Best Practices — Security](https://aws.github.io/aws-eks-best-practices/security/docs/)
- [LGPD — Lei 13.709/2018](https://www.planalto.gov.br/ccivil_03/_ato2015-2018/2018/lei/l13709.htm)
