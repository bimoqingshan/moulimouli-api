package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

// SetClientV1Router registers the MouliMouli Desktop client protocol (/api/v1/*)
// and in-process JWT-to-Token LLM relay bridge (/llm/v1/*).
// All handlers live in isolated client_v1_* files to keep upstream sync clean.
func SetClientV1Router(router *gin.Engine) {
	model.SetClientV1SubscriptionChangedHook(func(userID int) {
		service.DefaultClientV1SseHub.EmitToUser(userID, "subscription:changed", map[string]any{})
	})

	// Standard OIDC IdP discovery & JWKS endpoints for MouliMouli product SSO (e.g., MouliMouli AIGC)
	router.GET("/.well-known/openid-configuration", controller.ClientV1OIDCDiscovery)
	router.GET("/.well-known/jwks.json", controller.ClientV1OIDCJWKS)

	v1 := router.Group("/api/v1")
	v1.Use(middleware.RouteTag("client_v1"))
	v1.Use(middleware.DisableCache())
	{
		// Public info & auth
		v1.GET("/info", controller.ClientV1Info)
		v1.GET("/products", controller.ClientV1GetProducts)
		v1.POST("/auth/status", controller.ClientV1AuthStatus)
		v1.POST("/auth/login", middleware.CriticalRateLimit(), controller.ClientV1Login)
		v1.POST("/auth/register", middleware.CriticalRateLimit(), controller.ClientV1Register)
		v1.POST("/auth/refresh", middleware.CriticalRateLimit(), controller.ClientV1Refresh)
		v1.POST("/auth/logout", controller.ClientV1Logout)
		v1.POST("/auth/token", middleware.CriticalRateLimit(), controller.ClientV1OAuthTokenExchange)
		v1.POST("/auth/web-handoff/consume", middleware.CriticalRateLimit(), controller.ClientV1WebHandoffConsume)
		v1.GET("/oauth/providers", controller.ClientV1OAuthProviders)

		// Web portal session-authenticated Desktop PKCE authorization
		v1.POST("/auth/deep-link/authorize", middleware.UserAuth(), controller.ClientV1DeepLinkAuthorize)

		// Web portal one-way quota transfers to downstream MouliMouli products
		v1.GET("/transfers/targets", middleware.UserAuth(), controller.ClientV1ListTransferTargets)
		v1.GET("/transfers", middleware.UserAuth(), controller.ClientV1ListMyTransfers)
		v1.POST("/transfers", middleware.UserAuth(), middleware.CriticalRateLimit(), controller.ClientV1CreateQuotaTransfer)
		v1.POST("/transfers/:id/retry", middleware.UserAuth(), middleware.CriticalRateLimit(), controller.ClientV1RetryQuotaTransfer)

		// Standard OIDC Provider endpoints (Authorization Code + S256 PKCE)
		v1.GET("/oidc/authorize", controller.ClientV1OIDCAuthorize)
		v1.GET("/oidc/authorize/info", controller.ClientV1OIDCAuthorizeInfo)
		v1.POST("/oidc/authorize/approve", middleware.UserAuth(), controller.ClientV1OIDCAuthorizeApprove)
		v1.POST("/oidc/token", middleware.CriticalRateLimit(), controller.ClientV1OIDCToken)
		v1.GET("/oidc/userinfo", controller.ClientV1OIDCUserInfo)

		// SSE event stream (token passed via query parameter or Bearer header)
		v1.GET("/events/stream", controller.ClientV1EventsStream)

		// Marketplace abilities (anonymous read)
		v1.GET("/abilities/market", controller.ClientV1ListMarketAbilities)
		v1.GET("/abilities/:type/:slug/info", controller.ClientV1GetAbilityInfo)
		v1.GET("/abilities/:type/:slug/download", controller.ClientV1DownloadAbility)

		// Authenticated client routes
		authed := v1.Group("")
		authed.Use(controller.ClientV1AuthMiddleware())
		{
			authed.POST("/auth/password/change", controller.ClientV1ChangePassword)
			authed.POST("/auth/web-handoff", controller.ClientV1WebHandoff)

			authed.GET("/users/me", controller.ClientV1GetMe)
			authed.PUT("/users/me", controller.ClientV1UpdateMe)

			authed.GET("/subscription/me", controller.ClientV1SubscriptionMe)
			authed.POST("/redeem", middleware.CriticalRateLimit(), controller.ClientV1Redeem)
			authed.GET("/usage/me/series", controller.ClientV1UsageSeries)

			authed.GET("/providers/models.json", controller.ClientV1ProvidersModels)

			authed.GET("/notifications", controller.ClientV1NotificationsList)
			authed.GET("/notifications/unread-count", controller.ClientV1NotificationsUnread)
			authed.POST("/notifications/read-all", controller.ClientV1EmptyOK)
			authed.POST("/notifications/clear-read", controller.ClientV1EmptyOK)
			authed.POST("/notifications/:id/read", controller.ClientV1EmptyOK)
			authed.DELETE("/notifications/:id", controller.ClientV1EmptyOK)

			authed.GET("/announcements", controller.ClientV1AnnouncementsList)
			authed.POST("/announcements/read-all", controller.ClientV1EmptyOK)
			authed.POST("/announcements/:id/read", controller.ClientV1AnnouncementsRead)

			authed.GET("/teams", controller.ClientV1TeamsList)
		}

		// Admin management (reuses native AdminAuth)
		admin := v1.Group("/admin")
		admin.Use(middleware.AdminAuth())
		{
			admin.GET("/abilities", controller.ClientV1AdminListAbilities)
			admin.POST("/abilities", controller.ClientV1AdminUpsertAbility)
			admin.DELETE("/abilities/:type/:slug", controller.ClientV1AdminDeleteAbility)

			admin.GET("/client-config/models", controller.ClientV1AdminGetModelConfig)
			admin.PUT("/client-config/models", controller.ClientV1AdminSaveModelConfig)
			admin.GET("/client-config/models/preview", controller.ClientV1AdminPreviewModels)
			admin.GET("/client-config/pricing-candidates", controller.ClientV1AdminGetPricingCandidates)

			admin.GET("/client-config/products", controller.ClientV1AdminGetProductsConfig)
			admin.PUT("/client-config/products", controller.ClientV1AdminSaveProductsConfig)

			admin.GET("/client-config/oidc", controller.ClientV1AdminGetOIDCConfig)
			admin.PUT("/client-config/oidc", controller.ClientV1AdminSaveOIDCConfig)

			admin.GET("/client-config/transfers", controller.ClientV1AdminGetTransferConfig)
			admin.PUT("/client-config/transfers", controller.ClientV1AdminSaveTransferConfig)

			admin.GET("/announcements", controller.ClientV1AdminListAnnouncements)
			admin.POST("/announcements", controller.ClientV1AdminCreateAnnouncement)
			admin.POST("/announcements/:id/close", controller.ClientV1AdminCloseAnnouncement)
		}
	}

	// In-process zero-hop bridge to native Relay (/llm/v1/* -> Relay).
	llm := router.Group("/llm/v1")
	llm.Use(middleware.CORS())
	llm.Use(middleware.RouteTag("relay"))
	llm.Use(middleware.DecompressRequestMiddleware())
	llm.Use(middleware.BodyStorageCleanup())
	llm.Use(middleware.SystemPerformanceCheck())
	llm.Use(controller.ClientV1RelayBridgeMiddleware())
	llm.Use(middleware.TokenAuth())
	llm.Use(middleware.ModelRequestRateLimit())
	llm.Use(middleware.Distribute())
	{
		llm.POST("/chat/completions", func(c *gin.Context) {
			controller.Relay(c, types.RelayFormatOpenAI)
		})
		llm.POST("/completions", func(c *gin.Context) {
			controller.Relay(c, types.RelayFormatOpenAI)
		})
		llm.POST("/responses", func(c *gin.Context) {
			controller.Relay(c, types.RelayFormatOpenAIResponses)
		})
		llm.POST("/messages", func(c *gin.Context) {
			controller.Relay(c, types.RelayFormatClaude)
		})
	}
}
