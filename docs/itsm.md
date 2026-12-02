# ITSM & AIOps — Operação da SolidaryTech

> Define como incidentes, mudanças e problemas são classificados, tratados e aprendidos.
> Runbooks operacionais em [itsm/runbooks/](itsm/runbooks/).

## 1. Escopo e papéis

| Papel | Responsabilidade |
|---|---|
| **Incident Commander (IC)** | Coordena o incidente, decide mitigação e comunicação |
| **On-call primário** | Primeiro a responder; executa o runbook |
| **On-call secundário** | Escala e cobre o primário |
| **SRE/Plataforma** | Diagnóstico de infra, cluster, observabilidade |
| **Service Owner** | Decisão de negócio (rollback, congelamento, comunicação) |
| **Comunicação** | Atualiza stakeholders e status page |
| **Problem Manager** | Conduz postmortem e ações corretivas |

Em equipes pequenas, papéis acumulam — mas o **IC nunca é quem está depurando** ao mesmo tempo.

## 2. Matriz de severidade

| Sev | Critério | Exemplos | Primeira resposta | Atualização | Resolução alvo |
|---|---|---|---|---|---|
| **SEV-1** | Perda de receita/dados, indisponibilidade total do hot path | `POST /donations` retornando 5xx > 80%; DLQ crescendo; RDS indisponível | **5 min** | a cada 15 min | **≤ 1h** |
| **SEV-2** | Degradação relevante de um serviço ou SLO queimando rápido | p95 > 500ms; 5xx entre 5–80%; worker > 5% erro | **15 min** | a cada 30 min | **≤ 4h** |
| **SEV-3** | Degradação parcial, sem impacto direto ao doador | backlog de outbox > 50; serviço de leitura lento | **1h** | diária | **≤ 1 dia útil** |
| **SEV-4** | Cosmético, dúvida, melhoria | dashboard quebrado, alerta ruidoso | **1 dia útil** | semanal | backlog |

Regras:

- Na dúvida entre duas severidades, **assuma a mais alta** e rebaixe depois.
- **Perda de mensagem/evento** de doação é sempre **SEV-1**, mesmo com volume baixo.
- **Error budget esgotado** escala para SEV-2 (congelamento de mudanças).

## 3. SLA/SLO interno de atendimento

| Severidade | MTTA | MTTR | Escalonamento se não reconhecido |
|---|---|---|---|
| SEV-1 | 5 min | 1h | 10 min → secundário; 15 min → Service Owner |
| SEV-2 | 15 min | 4h | 30 min → secundário; 1h → Service Owner |
| SEV-3 | 1h | 1 dia útil | 4h → secundário |
| SEV-4 | 1 dia | backlog | — |

MTTA/MTTR são medidos a partir do **timestamp do alerta** em `alerts` (Prometheus/Alertmanager).

## 4. Ciclo de vida do incidente

```mermaid
stateDiagram-v2
    [*] --> Detectado: alerta/monitoração
    Detectado --> Reconhecido: on-call faz ack
    Reconhecido --> Mitigando: runbook aplicado
    Mitigando --> Mitigado: impacto cessou
    Mitigado --> Resolvido: causa tratada
    Resolvido --> Postmortem: SEV-1/SEV-2 ou reincidência
    Postmortem --> [*]: ações concluídas
```

1. **Detectar** — alerta (Prometheus), dashboard ou relato.
2. **Reconhecer** — ack em até MTTA; abrir canal do incidente.
3. **Classificar** — aplicar a matriz de severidade.
4. **Mitigar** — priorizar contenção (rollback, scale, feature flag, drenar fila).
5. **Comunicar** — status page/stakeholders conforme cadência.
6. **Resolver** — confirmar SLI saudável por ≥ 30 min.
7. **Aprender** — postmortem blameless em até **5 dias úteis** (SEV-1/2).

## 5. Gestão de mudanças

| Tipo | Exemplos | Aprovação | Janela |
|---|---|---|---|
| **Padrão** | deploy de tag já validada, ajuste de HPA dentro do range | pipeline + ArgoCD (automático) | qualquer |
| **Normal** | mudança de schema, novo alerta, alteração de SLO | review de PR + Service Owner | horário comercial |
| **Emergencial** | hotfix de SEV-1, rollback | IC + Service Owner (registro posterior) | imediata |

Regras:

- Toda mudança passa por **PR** (mesmo emergencial, regularizado depois).
- `main` protegida: CI verde + review (quando o plano do GitHub permitir).
- Mudanças de risco no `donation-service` exigem **error budget > 25%**.
- Rollback: `git revert` da tag no overlay + sync do ArgoCD (ver [runbook](itsm/runbooks/donation-hot-path.md)).
- **Freeze** automático quando `SolidaryTechErrorBudgetExhausted` dispara.

## 6. Gestão de problemas

- Problema = causa recorrente de um ou mais incidentes.
- Aberto após **2 incidentes com a mesma causa** ou 1 SEV-1.
- Dono nominal + prazo + vínculo com o postmortem.
- Revisão semanal do backlog de problemas; itens sem progresso escalam ao Service Owner.

Causas conhecidas e seus itens:

| Causa | Problema associado | Ação |
|---|---|---|
| SQS indisponível/limite | Backlog de outbox | retry/backoff + alarme + revisão de quota |
| Conexões esgotadas no RDS | Latência/5xx no hot path | pool + RDS Proxy (avaliar) |
| HPA por CPU não reflete fila | Worker sub/sobre-escalado | KEDA por profundidade de fila |
| Alerta ruidoso | Fadiga de alerta | ajustar `for`, limiar, agrupamento |

## 7. Base de conhecimento

- Runbooks versionados neste repositório (fonte única).
- Cada alerta tem `runbook_url` no `PrometheusRule`.
- Postmortems ficam em `docs/postmortems/` (criar por incidente) usando
  [postmortem-template.md](postmortem-template.md).
- Após cada incidente, o runbook usado é **atualizado no mesmo PR** das ações.

## 8. AIOps e automação

| Capacidade | Hoje | Evolução |
|---|---|---|
| Detecção | Prometheus + regras SLO/burn rate | — |
| Correlação | `trace_id` em logs e traces (Loki/Tempo) | regras de correlação no Grafana |
| Triagem | runbooks por sintoma | enriquecimento automático do alerta (links, últimos deploys) |
| Remediação | HPA, ArgoCD self-heal, restart de pod | auto-rollback por SLO (Argo Rollouts) |
| Deduplicação | Alertmanager `group_by` | inibição por severidade + silêncio programado |
| Notificação | receiver `"null"` (desabilitado) | Slack/PagerDuty **após autorização** |

### 8.1 Destino de notificação (quando autorizado)

No `observability/cluster/kube-prometheus-stack-values.yaml`, o Alertmanager usa:

```yaml
route:
  receiver: "null"
receivers:
  - name: "null"
```

Para habilitar, **após autorização explícita**:

1. Criar o secret com o webhook (nunca versionar o valor):

   ```bash
   kubectl create secret generic alertmanager-slack -n observability \
     --from-literal=webhook-url='https://hooks.slack.com/services/...'
   ```

2. Adicionar o receiver e a rota no values, referenciando o secret.
3. Aplicar via commit + sync do ArgoCD (não `kubectl edit`).
4. Validar com um alerta de teste (`amtool alert add` ou alerta sintético).

## 9. Comunicação

Template de atualização:

```text
[SEV-2] donation-service — latência p95 acima do SLO
Status: mitigando
Impacto: doações mais lentas; nenhuma perda confirmada
Início: 2026-12-01 14:05 UTC
Ações: rollback da tag v1.4.2; acompanhando p95 e outbox
Próxima atualização: 14:35 UTC
IC: <nome>
```

Regras: linguagem sem jargão para stakeholders, sempre com impacto e próxima atualização.

## 10. Encerramento e melhoria

Checklist de encerramento:

- [ ] SLI estável por ≥ 30 min.
- [ ] Outbox/DLQ sem crescimento anormal.
- [ ] Incidente documentado (timeline, impacto, causa, ações).
- [ ] Postmortem aberto (SEV-1/2) com donos e prazos.
- [ ] Runbook/alerta ajustado se necessário.
- [ ] Lição registrada e compartilhada.

## 11. Runbooks

| Sintoma | Runbook |
|---|---|
| Erro/latência no hot path de doações | [donation-hot-path.md](itsm/runbooks/donation-hot-path.md) |
| Backlog de outbox / SQS indisponível | [sqs-outbox.md](itsm/runbooks/sqs-outbox.md) |
| Mensagens na DLQ | [dlq.md](itsm/runbooks/dlq.md) |
| Stack de observabilidade fora | [observability-stack.md](itsm/runbooks/observability-stack.md) |
| Restauração de dados/namespace | [dr-restore.md](itsm/runbooks/dr-restore.md) |
| Pico de custo | [cost-spike.md](itsm/runbooks/cost-spike.md) |
