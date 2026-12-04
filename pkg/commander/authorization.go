package commander

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/iLert/ilert-kube-agent/pkg/config"
)

// Trimmed: a key file created with echo ends in a newline.
func authorizationKey(cfg *config.Config) string {
	return strings.TrimSpace(cfg.Settings.HttpAuthorizationKey)
}

func CheckAuthorization(ctx *gin.Context, cfg *config.Config) error {
	authorizationHeader := ctx.Request.Header.Get("Authorization")
	if authorizationHeader == "" {
		ctx.PureJSON(http.StatusUnauthorized, gin.H{"message": "Unauthorized"})
		return errors.New("unauthorized")
	}

	key := authorizationKey(cfg)
	scheme, token, _ := strings.Cut(strings.TrimSpace(authorizationHeader), " ")
	if key == "" || !strings.EqualFold(scheme, "Bearer") ||
		subtle.ConstantTimeCompare([]byte(strings.TrimSpace(token)), []byte(key)) != 1 {
		ctx.PureJSON(http.StatusForbidden, gin.H{"message": "Forbidden"})
		return errors.New("incorrect authorization")
	}

	return nil
}
