package main

import "testing"

func TestEnvInt32InRange(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  int32
	}{
		{name: "ausente usa fallback", value: "", want: 7},
		{name: "valor valido", value: "5", want: 5},
		{name: "abaixo do minimo", value: "-3", want: 1},
		{name: "acima do maximo", value: "50", want: 10},
		{name: "overflow de int32", value: "99999999999", want: 7},
		{name: "invalido usa fallback", value: "abc", want: 7},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TEST_WORKER_INT", tc.value)
			if got := envInt32InRange("TEST_WORKER_INT", 7, 1, 10); got != tc.want {
				t.Fatalf("envInt32InRange(%q) = %d, want %d", tc.value, got, tc.want)
			}
		})
	}
}
