package alert

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/iLert/ilert-go/v3"
)

const testKey = "il1k8s0123456789abcdef"

func TestRedactKey(t *testing.T) {
	tests := map[string]string{
		"":             "***",
		"short":        "***",
		"il1k8s012345": "***",
		testKey:        "***cdef",
	}
	for key, want := range tests {
		if got := redactKey(key); got != want {
			t.Errorf("redactKey(%q) = %q, want %q", key, got, want)
		}
	}
}

func TestKeyID(t *testing.T) {
	id := keyID(testKey)
	if len(id) != 12 || strings.Contains(testKey, id) {
		t.Errorf("keyID(%q) = %q, want 12 hex characters not taken from the key", testKey, id)
	}
	if id != keyID(testKey) || id == keyID(testKey+"x") {
		t.Error("keyID must be stable and differ between keys")
	}
}

func TestRedactError(t *testing.T) {
	eventURL := "https://api.ilert.com/api/v1/events/kubernetes/" + testKey

	transportErr := &url.Error{Op: "Post", URL: eventURL, Err: errors.New("dial tcp 127.0.0.1:443: connect: connection refused")}
	got := redactError(transportErr, testKey)
	var urlErr *url.Error
	if !errors.As(got, &urlErr) {
		t.Fatalf("redactError(*url.Error) = %T, want *url.Error", got)
	}
	if want := "https://api.ilert.com/api/v1/events/kubernetes/***cdef"; urlErr.URL != want {
		t.Errorf("URL = %q, want %q", urlErr.URL, want)
	}

	apiErr := fmt.Errorf("alert source %s not found", testKey)
	if got := redactError(apiErr, testKey).Error(); got != "alert source ***cdef not found" {
		t.Errorf("redactError(other) = %q", got)
	}

	for _, err := range []error{transportErr, apiErr} {
		if strings.Contains(redactError(err, testKey).Error(), testKey) {
			t.Errorf("redacted error still contains the key: %v", redactError(err, testKey))
		}
	}

	unrelated := errors.New("timeout")
	if got := redactError(unrelated, testKey); got != unrelated {
		t.Errorf("redactError changed an error without the key: %v", got)
	}
	if redactError(nil, testKey) != nil {
		t.Error("redactError(nil) should be nil")
	}
}

func TestIsRetryable(t *testing.T) {
	tests := []struct {
		err  error
		want bool
	}{
		{&url.Error{Op: "Post", URL: "https://api.ilert.com", Err: errors.New("connection refused")}, true},
		{&ilert.RetryableAPIError{Status: 503}, true},
		{&ilert.BadRequestAPIError{Status: 400}, false},
		{&ilert.NotFoundAPIError{Status: 404}, false},
		{&ilert.GenericAPIError{Status: 401}, false},
	}
	for _, tt := range tests {
		if got := isRetryable(tt.err); got != tt.want {
			t.Errorf("isRetryable(%T) = %v, want %v", tt.err, got, tt.want)
		}
	}
}

func TestRetryWait(t *testing.T) {
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 5 * time.Second, 5 * time.Second}
	for i, w := range want {
		if got := retryWait(i + 1); got != w {
			t.Errorf("retryWait(%d) = %v, want %v", i+1, got, w)
		}
	}
}
