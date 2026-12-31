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
	controller.ClientV1CloudAgentEngine = router
	service.StartClientCloudScheduler()
	model.SetClientV1SubscriptionChangedHook(func(userID int) {
		service.DefaultClientV1SseHub.EmitToUser(userID, "subscription:changed", map[string]any{})
	})
	model.SetClientV1PricingChangedHook(service.NotifyClientV1AIGCCatalogChanged)

	// Standard OIDC IdP discovery & JWKS endpoints for MouliMouli product SSO (e.g., MouliMouli AIGC)
	router.GET("/.well-known/openid-configuration", controller.ClientV1OIDCDiscovery)
	router.GET("/.well-known/jwks.json", controller.ClientV1OIDCJWKS)

	// Self-hosted MouliMouli Remote Relay (protocol v2: E2EE control relay, invite mailbox, WebRTC signaling)
	remoteRelay := router.Group("/remote-relay")
	remoteRelay.Use(middleware.RouteTag("client_v1_remote_relay"))
	remoteRelay.Use(middleware.SecurityHeaders())
	remoteRelay.Use(middleware.DisableCache())
	{
		remoteRelay.GET("/health", controller.ClientV1RemoteRelayHealth)
		remoteRelay.Any("/v2/invite/:boxId", controller.ClientV1RemoteRelayInvite)
		remoteRelay.Any("/v2/relay/:pairingId/:role", controller.ClientV1RemoteRelayControl)
		remoteRelay.Any("/v2/desktop/:pairingId/:role", controller.ClientV1RemoteRelayDesktop)
	}

	v1 := router.Group("/api/v1")
	v1.Use(middleware.RouteTag("client_v1"))
	v1.Use(middleware.SecurityHeaders())
	v1.Use(middleware.DisableCache())
	{
		// Public info & auth
		v1.GET("/info", controller.ClientV1Info)
		v1.GET("/internal/aigc/catalog", controller.ClientV1InternalAIGCCatalog)
		v1.GET("/products", controller.ClientV1GetProducts)
		v1.POST("/auth/status", controller.ClientV1AuthStatus)
		v1.POST("/auth/login", middleware.CriticalRateLimit(), controller.ClientV1Login)
		v1.POST("/auth/login/2fa", middleware.CriticalRateLimit(), controller.ClientV1Login2FA)
		v1.POST("/auth/register", middleware.CriticalRateLimit(), middleware.BotProtectionCheck(), controller.ClientV1Register)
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

		// Cloud asset streaming (accepts Bearer JWT or short-lived HMAC ?ticket=)
		v1.GET("/cloud-assets/:id/content", controller.ClientV1CloudAssetContent)

		// Authenticated client routes
		authed := v1.Group("")
		authed.Use(controller.ClientV1AuthMiddleware())
		{
			authed.POST("/auth/password/change", middleware.CriticalRateLimit(), middleware.UserCriticalRateLimit("account-security"), controller.ClientV1ChangePassword)
			authed.POST("/auth/web-handoff", controller.ClientV1WebHandoff)
			authed.POST("/events/ticket", controller.ClientV1IssueSSETicket)

			authed.GET("/users/me", controller.ClientV1GetMe)
			authed.PUT("/users/me", controller.ClientV1UpdateMe)
			authed.POST("/users/me/delete", middleware.CriticalRateLimit(), controller.ClientV1DeleteMe)

			// Synced personal cloud memory, content reports/feedback, and push token registry
			authed.GET("/cloud-memory", controller.ClientV1GetCloudMemory)
			authed.PUT("/cloud-memory", controller.ClientV1PutCloudMemory)
			authed.POST("/reports", middleware.CriticalRateLimit(), controller.ClientV1CreateReport)
			authed.POST("/push-tokens", controller.ClientV1RegisterPushToken)
			authed.GET("/push-tokens/:route/:platform", controller.ClientV1PushStatus)
			authed.DELETE("/push-tokens", controller.ClientV1DeletePushToken)
			authed.POST("/remote-alerts", middleware.UserCriticalRateLimit("remote-alerts"), controller.ClientV1SendRemoteAlert)

			authed.GET("/subscription/me", controller.ClientV1SubscriptionMe)
			authed.POST("/redeem", middleware.CriticalRateLimit(), controller.ClientV1Redeem)
			authed.GET("/usage/me/series", controller.ClientV1UsageSeries)

			authed.GET("/providers/models.json", controller.ClientV1ProvidersModels)

			// Cloud direct chat sync
			authed.POST("/cloud-workspaces", controller.ClientV1SaveCloudWorkspace)
			authed.PATCH("/cloud-workspaces/:id", controller.ClientV1SaveCloudWorkspace)
			authed.DELETE("/cloud-workspaces/:id", controller.ClientV1DeleteCloudWorkspace)
			files := authed.Group("/cloud-workspaces/:id/files")
			files.GET("", controller.ClientV1CloudWorkspaceFileList)
			files.POST("", controller.ClientV1SaveCloudWorkspaceFile)
			files.GET("/:fid", controller.ClientV1CloudWorkspaceFileDetail)
			files.PATCH("/:fid", controller.ClientV1SaveCloudWorkspaceFile)
			files.DELETE("/:fid", controller.ClientV1DeleteCloudWorkspaceFile)
			files.POST("/:fid/run", middleware.UserCriticalRateLimit("workspace-run"), controller.ClientV1CloudWorkspaceRun)
			authed.GET("/cloud-schedule-reminders", controller.ClientV1CloudScheduleReminders)
			const schedulePush = "/cloud-schedule-push/:route/:platform"
			authed.GET(schedulePush, controller.ClientV1CloudSchedulePush)
			authed.PUT(schedulePush, middleware.UserCriticalRateLimit("schedule-push"), controller.ClientV1CloudSchedulePush)
			authed.DELETE(schedulePush, controller.ClientV1CloudSchedulePush)
			schedules := authed.Group("/cloud-workspaces/:id/schedules")
			schedules.GET("", controller.ClientV1CloudScheduleList)
			schedules.POST("", middleware.UserCriticalRateLimit("workspace-schedule"), controller.ClientV1CloudScheduleCreate)
			schedules.PATCH("/:sid", controller.ClientV1CloudScheduleUpdate)
			schedules.DELETE("/:sid", controller.ClientV1CloudScheduleDelete)
			schedules.GET("/:sid/runs", controller.ClientV1CloudScheduleHistory)
			schedules.POST("/:sid/runs/:rid/read", controller.ClientV1CloudScheduleRead)
			git := authed.Group("/cloud-workspaces/:id/git")
			git.GET("", controller.ClientV1CloudGitStatus)
			git.GET("/change", controller.ClientV1CloudGitChange)
			git.POST("/commits", controller.ClientV1CloudGitCommit)
			git.GET("/commits/:oid", controller.ClientV1CloudGitRevision)
			git.GET("/bundle", controller.ClientV1CloudGitBundle)
			authed.GET("/cloud-chats", controller.ClientV1CloudChatList)
			authed.POST("/cloud-chats", controller.ClientV1CloudChatCreate)
			authed.GET("/cloud-chats/:id", controller.ClientV1CloudChatGet)
			authed.PATCH("/cloud-chats/:id", controller.ClientV1CloudChatUpdate)
			authed.DELETE("/cloud-chats/:id", controller.ClientV1CloudChatDelete)
			authed.POST("/cloud-chats/:id/messages", controller.ClientV1CloudChatAppendMessages)
			authed.POST("/cloud-chats/:id/truncate", controller.ClientV1CloudChatTruncate)
			authed.POST("/cloud-chats/:id/fork", controller.ClientV1CloudChatFork)

			// Cloud asset storage & L1 Cloud Agent runs
			authed.GET("/cloud-assets", controller.ClientV1CloudAssetList)
			authed.POST("/cloud-assets", controller.ClientV1CloudAssetCreate)
			authed.DELETE("/cloud-assets/:id", controller.ClientV1CloudAssetDelete)
			authed.POST("/cloud-assets/:id/ticket", controller.ClientV1CloudAssetTicket)
			authed.POST("/cloud-agent/runs", controller.ClientV1CloudAgentRun)
			authed.POST("/cloud-agent/runs/:assistant_message_id/cancel", controller.ClientV1CloudAgentCancel)
			authed.GET("/cloud-agent/media-tasks/:task_id", controller.ClientV1CloudAgentPollMediaTask)

			// Same-account online desktop discovery & pairing signaling
			authed.GET("/remote-devices", controller.ClientV1RemoteDevicesList)
			authed.PUT("/remote-devices/heartbeat", controller.ClientV1RemoteDevicesHeartbeat)
			authed.DELETE("/remote-devices/:deviceId", controller.ClientV1RemoteDevicesOffline)
			authed.POST("/remote-devices/:deviceId/pair-request", controller.ClientV1RemoteDevicesPairRequest)
			authed.GET("/remote-devices/pair-requests/:requestId", controller.ClientV1RemoteDevicesPairRequestGet)
			authed.POST("/remote-devices/pair-requests/:requestId/resolve", controller.ClientV1RemoteDevicesPairRequestResolve)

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
	llm.Use(controller.ClientV1RelayBridgeMiddleware())
	llm.Use(middleware.TokenAuth(), middleware.RouteModelFamily())
	{
		// Text & general relay routes
		llmText := llm.Group("")
		llmText.Use(middleware.SystemPerformanceCheck(), middleware.ModelRequestRateLimit(), middleware.Distribute())
		{
			llmText.POST("/chat/completions", func(c *gin.Context) {
				controller.Relay(c, types.RelayFormatOpenAI)
			})
			llmText.POST("/completions", func(c *gin.Context) {
				controller.Relay(c, types.RelayFormatOpenAI)
			})
			llmText.POST("/responses", func(c *gin.Context) {
				controller.Relay(c, types.RelayFormatOpenAIResponses)
			})
			llmText.POST("/responses/compact", func(c *gin.Context) {
				controller.Relay(c, types.RelayFormatOpenAIResponsesCompaction)
			})
			llmText.POST("/messages", func(c *gin.Context) {
				controller.Relay(c, types.RelayFormatClaude)
			})
			llmText.POST("/models/*path", func(c *gin.Context) {
				controller.Relay(c, types.RelayFormatGemini)
			})
			llmText.POST("/embeddings", func(c *gin.Context) {
				controller.Relay(c, types.RelayFormatEmbedding)
			})
			llmText.POST("/rerank", func(c *gin.Context) {
				controller.Relay(c, types.RelayFormatRerank)
			})
			llmText.POST("/audio/transcriptions", controller.RelayAsyncAudio)
			llmText.POST("/audio/translations", controller.RelayAsyncAudio)
		}

		// Image generation / edit / task query / content proxy
		llmImageSubmit := llm.Group("")
		llmImageSubmit.Use(
			middleware.SystemPerformanceCheck(),
			middleware.ModelRequestRateLimit(),
			middleware.RouteTaskPluginEndpoint(),
			middleware.PrepareTaskPluginEndpoint(),
			middleware.Distribute(),
		)
		{
			llmImageSubmit.POST("/images/generations", func(c *gin.Context) {
				controller.RelayTaskPluginEndpoint(c, controller.RelayAsyncImage)
			})
			llmImageSubmit.POST("/images/edits", func(c *gin.Context) {
				controller.RelayTaskPluginEndpoint(c, controller.RelayAsyncImage)
			})
		}
		llm.GET("/images/:task_id", middleware.Distribute(), controller.RelayTaskFetch)
		llm.GET("/images/:task_id/content", controller.ImageProxy)
		llm.HEAD("/images/:task_id/content", controller.ImageProxy)

		// Video generation (OpenAI Videos & NewAPI Video) / poll / content proxy
		llm.POST(
			"/videos",
			middleware.SystemPerformanceCheck(),
			middleware.RouteTaskPluginEndpoint(),
			middleware.TaskPluginEndpointOnly(middleware.ModelRequestRateLimit()),
			middleware.PrepareTaskPluginEndpoint(),
			middleware.Distribute(),
			func(c *gin.Context) {
				controller.RelayTaskPluginEndpoint(c, controller.RelayTask)
			},
		)
		llm.GET("/videos/:task_id", defaultPluginDispatcher.handOffNativeTaskQuery, middleware.Distribute(), controller.RelayTaskFetch)
		llm.GET("/videos/:task_id/content", controller.VideoProxy)
		llm.HEAD("/videos/:task_id/content", controller.VideoProxy)
		llm.POST("/videos/:video_id/remix", middleware.Distribute(), controller.RelayTask)

		llm.POST(
			"/video/generations",
			middleware.SystemPerformanceCheck(),
			middleware.PinTaskPluginEndpoint(),
			middleware.TaskPluginEndpointOnly(middleware.ModelRequestRateLimit()),
			middleware.PrepareTaskPluginEndpoint(),
			middleware.Distribute(),
			func(c *gin.Context) {
				controller.RelayTaskPluginEndpoint(c, controller.RelayTask)
			},
		)
		llm.GET("/video/generations/:task_id", middleware.Distribute(), controller.RelayTaskFetch)

		// Audio speech synthesis
		llm.POST(
			"/audio/speech",
			middleware.SystemPerformanceCheck(),
			middleware.ModelRequestRateLimit(),
			middleware.RouteTaskPluginEndpoint(),
			middleware.PrepareTaskPluginEndpoint(),
			middleware.Distribute(),
			func(c *gin.Context) {
				controller.RelayTaskPluginEndpoint(c, controller.RelayAsyncAudio)
			},
		)
	}
}
