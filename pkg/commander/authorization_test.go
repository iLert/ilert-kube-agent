package commander

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/iLert/ilert-kube-agent/pkg/config"
)

func TestAuthorizedHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name        string
		key         string
		header      string
		wantStatus  int
		wantHandled bool
	}{
		{"no key configured", "", "Bearer anything", http.StatusForbidden, false},
		{"no key configured, empty bearer", "", "Bearer ", http.StatusForbidden, false},
		{"missing header", "secret", "", http.StatusUnauthorized, false},
		{"wrong key", "secret", "Bearer wrong", http.StatusForbidden, false},
		{"key without Bearer scheme", "secret", "secret", http.StatusForbidden, false},
		{"other scheme", "secret", "Basic secret", http.StatusForbidden, false},
		{"key as prefix of the token", "secret", "Bearer secret2", http.StatusForbidden, false},
		{"prefix of the key", "secret", "Bearer secre", http.StatusForbidden, false},
		{"correct key", "secret", "Bearer secret", http.StatusOK, true},
		{"lower-case scheme", "secret", "bearer secret", http.StatusOK, true},
		{"upper-case scheme", "secret", "BEARER secret", http.StatusOK, true},
		{"configured key with trailing newline", "secret\n", "Bearer secret", http.StatusOK, true},
		{"configured key of only whitespace", " \n", "Bearer ", http.StatusForbidden, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{}
			cfg.Settings.HttpAuthorizationKey = tt.key

			handled := false
			router := gin.New()
			router.GET("/api/pods", AuthorizedHandler(cfg, func(ctx *gin.Context, _ *config.Config) {
				handled = true
				ctx.Status(http.StatusOK)
			}))

			req := httptest.NewRequest(http.MethodGet, "/api/pods", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if handled != tt.wantHandled {
				t.Errorf("handler called = %v, want %v", handled, tt.wantHandled)
			}
		})
	}
}
