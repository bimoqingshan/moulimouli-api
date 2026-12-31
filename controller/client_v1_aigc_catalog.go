package controller

import (
	"net/http"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// ClientV1InternalAIGCCatalog serves the HMAC-authenticated unified model
// catalog (text, image, video, audio) for MouliMouli AIGC auto-sync.
func ClientV1InternalAIGCCatalog(c *gin.Context) {
	_, secret := service.GetClientV1AIGCSyncConfig()
	if len(secret) < 16 {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "AIGC sync secret not configured"})
		return
	}
	if !service.VerifyClientV1BridgeRequestSignature(
		secret,
		c.GetHeader(service.ClientV1BridgeHeaderTimestamp),
		c.GetHeader(service.ClientV1BridgeHeaderSignature),
		[]byte(c.Request.URL.RequestURI()),
		time.Now(),
	) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid signature"})
		return
	}
	catalog, err := service.BuildClientV1AIGCCatalog()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	etag := `"` + catalog.CatalogVersion + `"`
	if inm := strings.TrimSpace(c.GetHeader("If-None-Match")); inm != "" && strings.Trim(inm, `"`) == catalog.CatalogVersion {
		c.Header("ETag", etag)
		c.Status(http.StatusNotModified)
		return
	}
	payload, err := common.Marshal(catalog)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Header("ETag", etag)
	c.Data(http.StatusOK, "application/json; charset=utf-8", payload)
}
