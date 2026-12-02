# Postmortem blameless — `<título do incidente>`

> Preencher em até **5 dias úteis** após incidentes SEV-1/SEV-2.
> Foco em **sistemas e processos**, nunca em pessoas. Revisão em reunião de até 45 min.

## 1. Metadados

| Campo | Valor |
|---|---|
| ID do incidente | `INC-YYYYMMDD-NN` |
| Data/hora de início (UTC) | |
| Data/hora de detecção (UTC) | |
| Data/hora de mitigação (UTC) | |
| Data/hora de resolução (UTC) | |
| Severidade | SEV-1 / SEV-2 / SEV-3 |
| Serviços afetados | |
| Incident Commander | |
| Autores do postmortem | |
| Status | rascunho / em revisão / aprovado |

## 2. Resumo executivo (≤ 5 linhas)

O que aconteceu, quem foi impactado, por quanto tempo e qual foi a causa.

## 3. Impacto

| Dimensão | Valor |
|---|---|
| Usuários/doações afetados | |
| Requisições com erro | |
| Duração do impacto | |
| Violação de SLO? | sim/não — budget consumido: __% |
| Perda de dados? | sim/não — RPO atingido: |
| Impacto financeiro estimado | |

## 4. Linha do tempo (UTC)

| Hora | Evento | Fonte |
|---|---|---|
| 14:05 | Alerta `SolidaryTechHighErrorRate` dispara | Alertmanager |
| 14:07 | On-call faz ack | PagerDuty/Slack |
| 14:10 | Rollback iniciado | ArgoCD |
| 14:18 | 5xx normaliza | Prometheus |
| 14:45 | Incidente encerrado | IC |

## 5. Detecção

- Como foi detectado? (alerta, dashboard, usuário)
- O alerta foi útil? Disparou cedo/tarde? Houve ruído?
- Se um usuário reportou antes do alerta, **por quê**?

## 6. Análise da causa

### 6.1 Causa raiz

Descrever a falha técnica e a condição que a permitiu (ex.: "o pool de conexões do RDS esgotou
porque o worker e a API compartilham o mesmo limite e o HPA escalou a API sem ajustar o pool").

### 6.2 Fatores contribuintes

- Fator 1
- Fator 2
- Fator 3

### 6.3 O que funcionou bem

- Detecção rápida pelo burn rate.
- Rollback via Git/ArgoCD sem intervenção manual no cluster.

## 7. Ações corretivas

| # | Ação | Tipo | Dono | Prazo | Status |
|---|---|---|---|---|---|
| 1 | Adicionar alerta de conexões do RDS | preventivo | | | |
| 2 | Ajustar pool e documentar no runbook | preventivo | | | |
| 3 | Teste de carga com HPA no máximo | detecção | | | |
| 4 | Atualizar runbook de hot path | resposta | | | |

Tipos: **preventivo** (evita recorrência), **detecção** (detecta antes), **resposta** (reduz MTTR),
**mitigação** (reduz impacto).

> Ações sem dono e prazo **não contam**. Acompanhar no backlog semanal de problemas.

## 8. Lições aprendidas

- O que faríamos diferente?
- O que deve virar padrão no repositório?
- Que suposição estava errada?

## 9. Anexos

- Gráficos do Grafana (janela do incidente).
- Queries PromQL usadas.
- Trechos de log/trace (sem PII).
- Link para o PR do fix.

## 10. Aprovação

| Papel | Nome | Data |
|---|---|---|
| Incident Commander | | |
| Service Owner | | |
| SRE/Plataforma | | |
