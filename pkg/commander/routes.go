package commander

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/iLert/ilert-kube-agent/pkg/config"
	"github.com/rs/zerolog/log"
)

func SetUpMcpRoutes(router *gin.Engine, cfg *config.Config) {
	err := ErrorMatchers.Init()
	if err != nil {
		log.Error().Err(err).Msg("Failed to init regexp error matchers.")
	}

	router.GET("/api/pods", AuthorizedHandler(cfg, GetPodsHandler))
	router.GET("/api/pods/:podName", AuthorizedHandler(cfg, GetPodHandler))
	router.GET("/api/pods/:podName/logs", AuthorizedHandler(cfg, GetPodLogsHandler))
	router.PATCH("/api/workloads/:podName", AuthorizedHandler(cfg, PatchResourcesByPodNameHandler))
	router.PATCH("/api/workloads/:podName/rollback", AuthorizedHandler(cfg, RollbackWorkloadByPodNameHandler))
	router.DELETE("/api/pods/:podName", AuthorizedHandler(cfg, DeletePodHandler))
}

func AuthorizedHandler(cfg *config.Config, handler func(*gin.Context, *config.Config)) func(*gin.Context) {
	return func(ctx *gin.Context) {
		if authorizationKey(cfg) == "" {
			log.Warn().Msg("HTTP_AUTHORIZATION_KEY is not set")
			ctx.PureJSON(http.StatusForbidden, gin.H{"message": "HTTP_AUTHORIZATION_KEY is not set"})
			return
		}
		if err := CheckAuthorization(ctx, cfg); err != nil {
			log.Warn().Err(err).Msg("Authorization failed")
			return
		}
		handler(ctx, cfg)
	}
}

// requireNamespace returns the namespace query parameter. Without one it answers
// 400 and returns false: pods and workloads are looked up by name, which is
// only unique within a namespace.
func requireNamespace(ctx *gin.Context) (string, bool) {
	namespace := ctx.Query("namespace")
	if namespace == "" {
		log.Warn().Msg("Namespace is required")
		ctx.PureJSON(http.StatusBadRequest, gin.H{"message": "Query parameter namespace is required"})
		return "", false
	}
	return namespace, true
}
