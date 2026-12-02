# Documentação SolidaryTech — Hackathon POSTECH Fase 5

Índice da entrega. Todos os documentos foram escritos para serem reproduzíveis: comandos,
arquivos e critérios de aceite estão referenciados.

| Documento | Conteúdo |
|---|---|
| [architecture.md](architecture.md) | Visão de arquitetura, fluxo de doações (outbox/worker), observabilidade, GitOps e DR. |
| [sre.md](sre.md) | SLI/SLO/SLA, error budget, burn rate, MTTA/MTTR, capacidade e alertas. |
| [finops.md](finops.md) | Forecast, rightsizing, tagging, orçamento e ações de economia. |
| [itsm.md](itsm.md) | Matriz de severidade, ciclo de incidente, change/problem management, SLA e postmortem. |
| [dr.md](dr.md) | RTO/RPO, estratégia Velero + S3 cross-region, plano de continuidade e opção multicloud. |
| [security.md](security.md) | DevSecOps, IRSA, segredos, supply chain, LGPD e riscos residuais. |
| [compliance-matrix.md](compliance-matrix.md) | Matriz de conformidade dos requisitos do hackathon com evidências. |
| [evidence.md](evidence.md) | Evidências reais de validação (testes, builds, scans, manifests). |
| [video-script.md](video-script.md) | Roteiro do vídeo de demonstração (≤ 20 minutos). |
| [relatorio-final.md](relatorio-final.md) | Relatório final com placeholders para nome/RM/links. |
| [postmortem-template.md](postmortem-template.md) | Template de post-mortem blameless. |
| [itsm/runbooks/](itsm/runbooks/) | Runbooks operacionais por sintoma. |

## Runbooks

- [donation-hot-path.md](itsm/runbooks/donation-hot-path.md) — erros/latência no caminho crítico de doações.
- [sqs-outbox.md](itsm/runbooks/sqs-outbox.md) — backlog do outbox e indisponibilidade do SQS.
- [dlq.md](itsm/runbooks/dlq.md) — mensagens na dead-letter queue.
- [observability-stack.md](itsm/runbooks/observability-stack.md) — Prometheus/Grafana/Loki/Tempo/OTel.
- [dr-restore.md](itsm/runbooks/dr-restore.md) — drill de restauração com Velero.
- [cost-spike.md](itsm/runbooks/cost-spike.md) — pico de custo e investigação FinOps.

## Convenções

- Placeholders `000000000000`, `REPLACE_*` e `{{...}}` **precisam** ser substituídos antes de
  qualquer `apply` em AWS ou publicação do relatório.
- Nenhum documento contém credenciais reais. Segredos ficam em Secrets do Kubernetes/GitHub.
- As evidências em `docs/evidence/` são saídas reais dos comandos listados em
  [evidence.md](evidence.md); não foram editadas manualmente.
