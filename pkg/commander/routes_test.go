package commander

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/iLert/ilert-kube-agent/pkg/config"
)

// The endpoints that address a pod by name need its namespace. They answer
// 400 before calling the Kubernetes API.
func TestNamespaceRequired(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{}
	cfg.Settings.HttpAuthorizationKey = "secret"
	router := gin.New()
	SetUpMcpRoutes(router, cfg)

	requests := []struct{ method, path string }{
		{http.MethodGet, "/api/pods/web-0"},
		{http.MethodGet, "/api/pods/web-0/logs"},
		{http.MethodDelete, "/api/pods/web-0"},
		{http.MethodPatch, "/api/workloads/web-0"},
		{http.MethodPatch, "/api/workloads/web-0/rollback"},
	}
	for _, r := range requests {
		req := httptest.NewRequest(r.method, r.path, nil)
		req.Header.Set("Authorization", "Bearer secret")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s %s without namespace: status %d, want %d", r.method, r.path, rec.Code, http.StatusBadRequest)
		}
	}
}
