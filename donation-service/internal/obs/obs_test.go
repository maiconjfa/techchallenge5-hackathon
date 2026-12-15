package obs

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

// Regressao: o label "route" precisa ser o padrao do ServeMux (ex.: /donations),
// e nao "unknown", que aparecia quando a metrica lia o request original.
func TestWrapRecordsRoutePattern(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /donations", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})
	h := Wrap(mux, "test-service")

	before := testutil.ToFloat64(HTTPRequests.WithLabelValues("test-service", "POST", "/donations", "201"))

	req := httptest.NewRequest(http.MethodPost, "/donations", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
	after := testutil.ToFloat64(HTTPRequests.WithLabelValues("test-service", "POST", "/donations", "201"))
	if after-before != 1 {
		t.Fatalf("counter route=/donations incremento %v, want 1", after-before)
	}
	unknown := testutil.ToFloat64(HTTPRequests.WithLabelValues("test-service", "POST", "unknown", "201"))
	if unknown != 0 {
		t.Fatalf("route=unknown recebeu %v amostras; o padrao deveria ser capturado", unknown)
	}
}
