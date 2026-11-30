package alert

import "testing"

func TestRedactKey(t *testing.T) {
	tests := map[string]string{
		"":                       "***",
		"short":                  "***",
		"il1k8s0123":             "***",
		"il1k8s0123456789abcdef": "il1k8s***",
	}
	for key, want := range tests {
		if got := redactKey(key); got != want {
			t.Errorf("redactKey(%q) = %q, want %q", key, got, want)
		}
	}
}
