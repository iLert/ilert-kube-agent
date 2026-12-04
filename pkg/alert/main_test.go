package alert

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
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

	cutErr := fmt.Errorf(`status=403 body="... /api/v1/events/kubernetes/%s...(truncated)"`, testKey[:10])
	if got, want := redactError(cutErr, testKey).Error(), `status=403 body="... /api/v1/events/kubernetes/***cdef...(truncated)"`; got != want {
		t.Errorf("redactError(cut-off key) = %q, want %q", got, want)
	}

	unrelated := errors.New("timeout")
	if got := redactError(unrelated, testKey); got != unrelated {
		t.Errorf("redactError changed an error without the key: %v", got)
	}
	if redactError(nil, testKey) != nil {
		t.Error("redactError(nil) should be nil")
	}
}

// TestRedactErrorCutOffKey sends events through the ilert-go client to an
// intermediary's error page that echoes the request path, padded so that
// ilert-go's cut of the body after 512 bytes lands at every position in the key.
func TestRedactErrorCutOffKey(t *testing.T) {
	const eventPath = "/api/v1/events/kubernetes/"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kept, _ := strconv.Atoi(r.URL.Query().Get("kept"))
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusForbidden)
		_, _ = fmt.Fprint(w, strings.Repeat("x", 512-len(eventPath)-kept)+r.URL.Path)
	}))
	defer server.Close()

	for kept := 1; kept < len(testKey); kept++ {
		eventURL := fmt.Sprintf("%s%s%s?kept=%d", server.URL, eventPath, testKey, kept)
		_, err := getClient().CreateEvent(&ilert.CreateEventInput{
			Event: &ilert.Event{EventType: ilert.EventTypes.Alert, Summary: "test"},
			URL:   &eventURL,
		})
		if err == nil || !strings.Contains(err.Error(), eventPath+testKey[:kept]+"...(truncated)") {
			t.Fatalf("kept=%d: want an error with the body cut after %d characters of the key, got %v", kept, kept, err)
		}
		got := redactError(err, testKey).Error()
		if kept >= minKeyPrefix && strings.Contains(got, testKey[:minKeyPrefix]) {
			t.Errorf("kept=%d: the redacted error still contains the start of the key: %s", kept, got)
		}
		if !strings.Contains(got, "status=403") {
			t.Errorf("kept=%d: the redacted error lost the status: %s", kept, got)
		}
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
