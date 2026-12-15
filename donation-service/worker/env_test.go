package main

import "testing"

// Valores fora da faixa sao limitados; valores que nem cabem em int32
// (overflow) ou nao numericos sao tratados como invalidos e usam o fallback.
func TestEnvInt32InRange(t *testing.T) {
	cases := []struct {
		name       string
		value      string
		fallback   int32
		minV, maxV int32
		want       int32
	}{
		// faixa de WORKER_MAX_MESSAGES (1-10)
		{name: "ausente usa fallback", value: "", fallback: 7, minV: 1, maxV: 10, want: 7},
		{name: "valor valido", value: "5", fallback: 7, minV: 1, maxV: 10, want: 5},
		{name: "sinal positivo explicito", value: "+5", fallback: 7, minV: 1, maxV: 10, want: 5},
		{name: "borda minima", value: "1", fallback: 7, minV: 1, maxV: 10, want: 1},
		{name: "borda maxima", value: "10", fallback: 7, minV: 1, maxV: 10, want: 10},
		{name: "abaixo do minimo", value: "-3", fallback: 7, minV: 1, maxV: 10, want: 1},
		{name: "acima do maximo", value: "50", fallback: 7, minV: 1, maxV: 10, want: 10},
		{name: "overflow positivo", value: "99999999999", fallback: 7, minV: 1, maxV: 10, want: 7},
		{name: "overflow negativo", value: "-99999999999", fallback: 7, minV: 1, maxV: 10, want: 7},
		{name: "nao numerico", value: "abc", fallback: 7, minV: 1, maxV: 10, want: 7},
		{name: "decimal", value: "5.5", fallback: 7, minV: 1, maxV: 10, want: 7},
		{name: "espaco", value: " 5", fallback: 7, minV: 1, maxV: 10, want: 7},
		// faixa de WORKER_WAIT_SECONDS (0-20)
		{name: "wait zero", value: "0", fallback: 20, minV: 0, maxV: 20, want: 0},
		{name: "wait negativo", value: "-1", fallback: 20, minV: 0, maxV: 20, want: 0},
		{name: "wait borda maxima", value: "20", fallback: 20, minV: 0, maxV: 20, want: 20},
		{name: "wait acima", value: "21", fallback: 20, minV: 0, maxV: 20, want: 20},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TEST_WORKER_INT", tc.value)
			if got := envInt32InRange("TEST_WORKER_INT", tc.fallback, tc.minV, tc.maxV); got != tc.want {
				t.Fatalf("envInt32InRange(%q) = %d, want %d", tc.value, got, tc.want)
			}
		})
	}
}
