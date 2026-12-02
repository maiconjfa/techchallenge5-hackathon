"""Observabilidade compartilhada dos servicos Python da SolidaryTech.

Fornece:
- metricas Prometheus (Golden Signals) em /metrics;
- logs estruturados em JSON com trace_id/span_id;
- tracing distribuido via OTLP/OpenTelemetry (ativado por variavel de ambiente).

O modulo nao falha quando o coletor OTLP nao esta configurado: nesse caso o
tracing permanece no-op, o que mantem testes e execucao local funcionando.
"""

import json
import logging
import os
import time
from typing import Optional

from flask import Response, request
from prometheus_client import (
    CONTENT_TYPE_LATEST,
    Counter,
    Gauge,
    Histogram,
    generate_latest,
)

SERVICE_NAME = os.getenv("OTEL_SERVICE_NAME", "solidarytech")

REQUEST_COUNT = Counter(
    "solidarytech_http_requests_total",
    "Total de requisicoes HTTP.",
    ["service", "method", "route", "status"],
)
REQUEST_DURATION = Histogram(
    "solidarytech_http_request_duration_seconds",
    "Latencia das requisicoes HTTP.",
    ["service", "method", "route"],
    buckets=(0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 5),
)
REQUESTS_IN_PROGRESS = Gauge(
    "solidarytech_http_requests_in_progress",
    "Requisicoes HTTP em andamento.",
    ["service"],
)


def _current_span_ids() -> tuple[Optional[str], Optional[str]]:
    """Retorna (trace_id, span_id) do span atual, se houver."""
    try:
        from opentelemetry import trace

        span_context = trace.get_current_span().get_span_context()
        if span_context.is_valid:
            return format(span_context.trace_id, "032x"), format(span_context.span_id, "016x")
    except Exception:  # pragma: no cover - opentelemetry ausente
        pass
    return None, None


class JsonFormatter(logging.Formatter):
    """Formata logs em JSON para coleta centralizada (Loki)."""

    def format(self, record: logging.LogRecord) -> str:
        trace_id, span_id = _current_span_ids()
        payload = {
            "timestamp": self.formatTime(record, "%Y-%m-%dT%H:%M:%S%z"),
            "level": record.levelname,
            "service": SERVICE_NAME,
            "logger": record.name,
            "message": record.getMessage(),
        }
        if trace_id:
            payload["trace_id"] = trace_id
            payload["span_id"] = span_id
        if record.exc_info:
            payload["exception"] = self.formatException(record.exc_info)
        return json.dumps(payload, ensure_ascii=False)


def configure_logging() -> None:
    """Substitui handlers do logging raiz por um handler JSON."""
    handler = logging.StreamHandler()
    handler.setFormatter(JsonFormatter())
    root = logging.getLogger()
    root.handlers = [handler]
    root.setLevel(os.getenv("LOG_LEVEL", "INFO"))


def init_tracing(app) -> Optional[object]:
    """Instrumenta Flask com OpenTelemetry quando OTEL_EXPORTER_OTLP_ENDPOINT existe."""
    endpoint = os.getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
    if not endpoint:
        return None

    try:
        from opentelemetry import trace
        from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
        from opentelemetry.instrumentation.flask import FlaskInstrumentor
        from opentelemetry.sdk.resources import Resource
        from opentelemetry.sdk.trace import TracerProvider
        from opentelemetry.sdk.trace.export import BatchSpanProcessor

        resource = Resource.create(
            {
                "service.name": SERVICE_NAME,
                "deployment.environment": os.getenv("DEPLOYMENT_ENVIRONMENT", "local"),
            }
        )
        provider = TracerProvider(resource=resource)
        provider.add_span_processor(
            BatchSpanProcessor(
                OTLPSpanExporter(endpoint=f"{endpoint.rstrip('/')}/v1/traces")
            )
        )
        trace.set_tracer_provider(provider)
        FlaskInstrumentor().instrument_app(app)
        logging.getLogger(__name__).info("Tracing OTLP habilitado para %s", SERVICE_NAME)
        return provider
    except Exception as exc:  # pragma: no cover - depende do ambiente
        logging.getLogger(__name__).warning("Tracing desativado: %s", exc)
        return None


def register_metrics(app) -> None:
    """Registra middleware de metricas e a rota /metrics."""

    @app.before_request
    def _start_timer():  # pragma: no cover - exercitado via test client
        request._start_time = time.perf_counter()
        REQUESTS_IN_PROGRESS.labels(SERVICE_NAME).inc()

    @app.after_request
    def _observe(response):  # pragma: no cover - exercitado via test client
        start = getattr(request, "_start_time", None)
        if start is not None:
            route = request.url_rule.rule if request.url_rule else "unknown"
            REQUEST_COUNT.labels(
                SERVICE_NAME, request.method, route, response.status_code
            ).inc()
            REQUEST_DURATION.labels(SERVICE_NAME, request.method, route).observe(
                time.perf_counter() - start
            )
            REQUESTS_IN_PROGRESS.labels(SERVICE_NAME).dec()
        return response

    @app.route("/metrics")
    def metrics():
        return Response(generate_latest(), mimetype=CONTENT_TYPE_LATEST)
