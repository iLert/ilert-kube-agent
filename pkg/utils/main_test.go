package utils

import "testing"

func TestStringContains(t *testing.T) {
	reasons := []string{"OOMKilled", "Error"}
	if !StringContains(reasons, "OOMKilled") {
		t.Error("expected OOMKilled to be found")
	}
	if StringContains(reasons, "oomkilled") {
		t.Error("matching must be case-sensitive")
	}
	if StringContains(nil, "Error") {
		t.Error("nil slice must not contain anything")
	}
}

func TestGetEnv(t *testing.T) {
	t.Setenv("ILERT_TEST_SET", "value")
	t.Setenv("ILERT_TEST_EMPTY", "")
	if got := GetEnv("ILERT_TEST_SET", "default"); got != "value" {
		t.Errorf("GetEnv(set) = %q, want %q", got, "value")
	}
	if got := GetEnv("ILERT_TEST_EMPTY", "default"); got != "default" {
		t.Errorf("GetEnv(empty) = %q, want %q", got, "default")
	}
}
