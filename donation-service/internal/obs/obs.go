// Package obs concentra metricas Prometheus e tracing OpenTelemetry.
package obs

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

var (
	// HTTPRequests conta requisicoes por rota, metodo e status (Golden Signals).
	HTTPRequests = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "solidarytech_http_requests_total",
		Help: "Total de requisicoes HTTP do donation-service.",
	}, []string{"service", "method", "route", "status"})

	// HTTPDuration mede a latencia das requisicoes (Golden Signals).
	HTTPDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "solidarytech_http_request_duration_seconds",
		Help:    "Latencia das requisicoes HTTP do donation-service.",
		Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 5},
	}, []string{"service", "method", "route"})

	// OutboxPending expoe o backlog de eventos ainda nao publicados.
	OutboxPending = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "donation_outbox_pending",
		Help: "Eventos de doacao pendentes de publicacao no SQS.",
	})

	// OutboxPublished conta tentativas de publicacao no SQS.
	OutboxPublished = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "donation_outbox_published_total",
		Help: "Tentativas de publicacao de eventos de doacao no SQS.",
	}, []string{"result"})

	// WorkerMessages conta mensagens processadas pelo worker.
	WorkerMessages = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "donation_worker_messages_total",
		Help: "Mensagens processadas pelo worker de doacoes.",
	}, []string{"result"})

	// DLQMessages conta mensagens tratadas na dead-letter queue.
	DLQMessages = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "donation_dlq_messages_total",
		Help: "Mensagens registradas a partir da dead-letter queue.",
	}, []string{"result"})
)

func init() {
	prometheus.MustRegister(HTTPRequests, HTTPDuration, OutboxPending, OutboxPublished, WorkerMessages, DLQMessages)
}

// MetricsHandler serve o endpoint /metrics.
func MetricsHandler(w http.ResponseWriter, r *http.Request) {
	promhttp.Handler().ServeHTTP(w, r)
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// routeKey guarda no contexto um ponteiro onde o padrao da rota e gravado.
type routeKey struct{}

type routeCapture struct {
	pattern string
}

// routeLabel converte o padrao do ServeMux ("POST /donations") no label de rota
// ("/donations"). Sem padrao (404 ou rota nao casada), devolve "unknown".
func routeLabel(pattern string) string {
	if i := strings.IndexByte(pattern, ' '); i >= 0 {
		pattern = pattern[i+1:]
	}
	if pattern == "" {
		return "unknown"
	}
	return pattern
}

// Wrap aplica metricas e tracing HTTP ao handler da aplicacao.
//
// O otelhttp repassa uma copia do *http.Request para o handler interno. O
// ServeMux grava r.Pattern nessa copia, entao o padrao precisa ser capturado
// de dentro do handler interno (e nao do request original, que fica vazio).
func Wrap(next http.Handler, service string) http.Handler {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r)
		if rc, ok := r.Context().Value(routeKey{}).(*routeCapture); ok {
			rc.pattern = r.Pattern
		}
	})
	instrumented := otelhttp.NewHandler(inner, service)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		rc := &routeCapture{}
		instrumented.ServeHTTP(sw, r.WithContext(context.WithValue(r.Context(), routeKey{}, rc)))

		route := routeLabel(rc.pattern)
		HTTPRequests.WithLabelValues(service, r.Method, route, strconv.Itoa(sw.status)).Inc()
		HTTPDuration.WithLabelValues(service, r.Method, route).Observe(time.Since(start).Seconds())
	})
}

// InitTracing configura o exportador OTLP quando OTEL_EXPORTER_OTLP_ENDPOINT
// esta definido. Sem endpoint, o tracing permanece no-op (ambiente local/testes).
func InitTracing(ctx context.Context, service string) (func(context.Context) error, error) {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{},
	))

	endpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if endpoint == "" {
		return func(context.Context) error { return nil }, nil
	}

	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" {
		return func(context.Context) error { return nil }, err
	}

	opts := []otlptracehttp.Option{otlptracehttp.WithEndpoint(u.Host)}
	if u.Scheme != "https" {
		opts = append(opts, otlptracehttp.WithInsecure())
	}
	tracesPath := path.Join(u.Path, "/v1/traces")
	opts = append(opts, otlptracehttp.WithURLPath(tracesPath))

	exporter, err := otlptracehttp.New(ctx, opts...)
	if err != nil {
		return func(context.Context) error { return nil }, err
	}

	environment := os.Getenv("DEPLOYMENT_ENVIRONMENT")
	if environment == "" {
		environment = "local"
	}

	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(resource.NewSchemaless(
			attribute.String("service.name", service),
			attribute.String("deployment.environment", environment),
		)),
	)
	otel.SetTracerProvider(provider)
	return provider.Shutdown, nil
}
