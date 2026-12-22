# Datadog APM — SolidaryTech

Os três serviços e o worker já geram traces OpenTelemetry. Esta etapa troca o destino:
em vez do OTel Collector (que envia para Tempo), os pods exportam OTLP/HTTP para o
**Datadog Agent que roda em cada nó** (porta 4318, via `hostPort`).

```
pod (ngo/volunteer/donation/worker)
  └─ OTLP/HTTP  http://<status.hostIP>:4318
        └─ Datadog Agent (DaemonSet, 1 por nó)
              └─ intake us5.datadoghq.com  →  APM / Traces (Distributed Tracing)
```

## Componentes

| Arquivo | Função |
|---|---|
| `datadog-values.yaml` | values do chart oficial (site us5, OTLP habilitado, tags FinOps) |
| `k8s/base/*/deployment.yaml` | `DD_AGENT_HOST` (hostIP) e `OTEL_EXPORTER_OTLP_ENDPOINT` |

## Pré-requisitos

- Chart: `datadog/datadog` **3.286.0** (appVersion 7).
- Namespace `datadog`.
- API key da organização Datadog (us5). **Nunca commitar.**

## Instalação (manual, fora do GitOps)

1. Criar o Secret, sem a chave no histórico do shell:

   ```bash
   kubectl create namespace datadog
   read -rsp "DD API key: " DD_API_KEY && echo
   kubectl -n datadog create secret generic datadog-secret --from-literal=api-key="$DD_API_KEY"
   unset DD_API_KEY
   ```

2. Instalar o Agent:

   ```bash
   helm repo add datadog https://helm.datadoghq.com
   helm repo update
   helm upgrade --install datadog-agent datadog/datadog \
     --version 3.286.0 \
     --namespace datadog \
     -f observability/datadog/datadog-values.yaml
   ```

3. Validar: `kubectl -n datadog get ds` (DaemonSet pronto em todos os nós) e, no Datadog,
   **APM → Services** deve listar `ngo-service`, `volunteer-service`, `donation-service`, `donation-worker`.

## Validação local (sem cluster)

```bash
helm template datadog-agent datadog/datadog --version 3.286.0 \
  -f observability/datadog/datadog-values.yaml --namespace datadog > /tmp/datadog-rendered.yaml
kubeconform -strict -ignore-missing-schemas /tmp/datadog-rendered.yaml
```

## Decisões

- **Tags unificadas (`DD_SERVICE`, `DD_ENV`).** Cada serviço tem `DD_SERVICE` no ConfigMap, e
  `DD_ENV` vem de `DEPLOYMENT_ENVIRONMENT` (respeita o overlay dev/prod). `OTEL_RESOURCE_ATTRIBUTES`
  leva `deployment.environment.name` e `service.namespace` para o Datadog.
- **dd-trace nativo não foi adicionado.** Os serviços já usam OpenTelemetry (`observability.py`,
  `internal/obs`) e enviam OTLP ao Agent. Trocar para dd-trace duplicaria a instrumentação.
  Versão (`DD_VERSION`) fica para quando houver tag de imagem por release.
- **Tempo deixa de receber os traces dos serviços.** O OTel Collector continua no cluster
  (Tempo e Loki), mas os serviços passam a exportar só para o Datadog. Se for preciso manter
  os dois, o caminho é o collector fazer fan-out para Datadog e Tempo.
- **Logs** não estão habilitados no chart nesta etapa. A coleta de logs para Loki (P1 pendente)
  é um item separado.
- **AIOps como código.** Os monitores ficam em `monitors/*.json` (payload da API do Datadog).
  Três monitores: taxa de erro 5xx (threshold), latência p95 com detecção de anomalia e
  previsão de queda de volume. **Nada foi aplicado no Datadog.** Para validar localmente:
  `python3 observability/datadog/monitors/validate.py`.
- **Watchdog** é recurso nativo da conta Datadog (ligado por padrão). Não é um monitor
  versionado; ele é revisado no painel de AIOps depois que o Agent estiver enviando dados.
- **Antes de aplicar**, confirme as métricas `trace.http.request.*` e as tags `service`/`env`
  no Datadog. Os nomes foram escritos a partir do padrão do APM, não de dados reais.
