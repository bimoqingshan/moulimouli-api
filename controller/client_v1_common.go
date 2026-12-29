package controller

import (
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

const (
	clientV1ErrBadRequest     = 40001
	clientV1ErrUnauthorized   = 40100
	clientV1ErrRefreshInvalid = 40105
	clientV1ErrRefreshExpired = 40106
	clientV1ErrRefreshRevoked = 40107
	clientV1ErrForbidden      = 40300
	clientV1ErrNotFound       = 40400
	clientV1ErrConflict       = 40900

	clientV1CtxUserID   = "client_v1_user_id"
	clientV1CtxIdentity = "client_v1_identity"
	clientV1CtxUser     = "client_v1_user"
)

func clientV1OK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "",
		"data":    data,
	})
}

func clientV1Fail(c *gin.Context, httpStatus, code int, message string) {
	c.AbortWithStatusJSON(httpStatus, gin.H{
		"code":    code,
		"message": message,
		"data":    nil,
	})
}

func clientV1BearerToken(c *gin.Context) string {
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	if len(header) > 7 && strings.EqualFold(header[:7], "Bearer ") {
		return strings.TrimSpace(header[7:])
	}
	return ""
}

func clientV1AuthenticateJWT(raw string) (service.AuthIdentity, *model.UserBase, bool) {
	if raw == "" {
		return service.AuthIdentity{}, nil, false
	}
	identity, err := service.ParseAccessToken(raw)
	if err != nil {
		return service.AuthIdentity{}, nil, false
	}
	_, user, err := service.ValidateLoginSession(identity)
	if err != nil || user == nil || user.Status != common.UserStatusEnabled {
		return service.AuthIdentity{}, nil, false
	}
	return identity, user, true
}

// ClientV1AuthMiddleware verifies standard dashboard HS256 JWTs issued by
// service.CreateLoginSession and attaches identity context in the /api/v1 envelope.
func ClientV1AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		identity, user, ok := clientV1AuthenticateJWT(clientV1BearerToken(c))
		if !ok {
			clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "unauthorized")
			return
		}
		c.Set(clientV1CtxUserID, user.Id)
		c.Set(clientV1CtxIdentity, identity)
		c.Set(clientV1CtxUser, user)
		c.Set("id", user.Id)
		c.Set("role", user.Role)
		c.Set("group", user.Group)
		c.Set("username", user.Username)
		c.Set("session_id", identity.SessionID)
		c.Set("auth_version", identity.UserAuthVersion)
		c.Set("session_version", identity.SessionVersion)
		c.Next()
	}
}
