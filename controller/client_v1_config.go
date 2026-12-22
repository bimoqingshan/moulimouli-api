package controller

import (
	"net/http"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// ClientV1GetProducts returns public product matrix and desktop download metadata.
func ClientV1GetProducts(c *gin.Context) {
	cfg := service.GetClientV1ProductsConfig()
	clientV1OK(c, cfg)
}

func ClientV1AdminGetModelConfig(c *gin.Context) {
	clientV1OK(c, service.GetClientV1ModelCatalogConfig())
}

func ClientV1AdminSaveModelConfig(c *gin.Context) {
	var cfg service.ClientV1ModelCatalogConfig
	if err := common.DecodeJson(c.Request.Body, &cfg); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	saved, err := service.SaveClientV1ModelCatalogConfig(cfg)
	if err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, err.Error())
		return
	}
	service.DefaultClientV1SseHub.Broadcast("subscription:changed", map[string]any{"reason": "models_updated"})
	clientV1OK(c, saved)
}

func ClientV1AdminGetPricingCandidates(c *gin.Context) {
	pricingList := model.GetPricing()
	candidates := make([]gin.H, 0, len(pricingList))
	for _, item := range pricingList {
		inputCost := item.ModelRatio * 2
		outputCost := inputCost * item.CompletionRatio
		if item.CompletionRatio <= 0 {
			outputCost = inputCost
		}
		candidates = append(candidates, gin.H{
			"id":            item.ModelName,
			"modelId":       item.ModelName,
			"name":          item.ModelName,
			"api":           inferClientV1ApiProtocol(item.ModelName, item.SupportedEndpointTypes),
			"enabled":       true,
			"reasoning":     false,
			"input":         []string{"text"},
			"contextWindow": 128000,
			"cost": gin.H{
				"input":      inputCost,
				"output":     outputCost,
				"cacheRead":  0,
				"cacheWrite": 0,
			},
			"allowedGroups": item.EnableGroup,
		})
	}
	clientV1OK(c, candidates)
}

func ClientV1AdminPreviewModels(c *gin.Context) {
	cfg := service.GetClientV1ModelCatalogConfig()
	payload := buildClientV1ProvidersPayload(c, cfg, nil, true, true)
	clientV1OK(c, payload)
}

func ClientV1AdminGetProductsConfig(c *gin.Context) {
	clientV1OK(c, service.GetClientV1ProductsConfig())
}

func ClientV1AdminSaveProductsConfig(c *gin.Context) {
	var cfg service.ClientV1ProductsConfig
	if err := common.DecodeJson(c.Request.Body, &cfg); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	saved, err := service.SaveClientV1ProductsConfig(cfg)
	if err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, err.Error())
		return
	}
	clientV1OK(c, saved)
}

func ClientV1AdminListAnnouncements(c *gin.Context) {
	cfg := service.GetClientV1AnnouncementsConfig()
	clientV1OK(c, cfg.Items)
}

type clientV1CreateAnnouncementRequest struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	Level   string `json:"level"`
}

func ClientV1AdminCreateAnnouncement(c *gin.Context) {
	var req clientV1CreateAnnouncementRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	item, err := service.AddClientV1Announcement(req.Title, req.Content, req.Level)
	if err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, err.Error())
		return
	}
	service.DefaultClientV1SseHub.Broadcast("announcement:new", map[string]any{
		"id":         item.ID,
		"title":      item.Title,
		"content":    item.Content,
		"level":      item.Level,
		"created_at": item.CreatedAt,
	})
	clientV1OK(c, item)
}

func ClientV1AdminCloseAnnouncement(c *gin.Context) {
	item, err := service.CloseClientV1Announcement(c.Param("id"))
	if err != nil {
		clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, err.Error())
		return
	}
	service.DefaultClientV1SseHub.Broadcast("announcement:closed", map[string]any{"id": item.ID})
	clientV1OK(c, item)
}
