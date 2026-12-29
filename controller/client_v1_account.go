package controller

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

type clientV1UpdateProfileRequest struct {
	Nickname *string `json:"nickname"`
	Email    *string `json:"email"`
	Avatar   *string `json:"avatar"`
}

type clientV1RedeemRequest struct {
	Code string `json:"code"`
}

func formatClientV1User(user *model.User) gin.H {
	createdAt := time.Unix(user.CreatedAt, 0).UTC().Format(time.RFC3339)
	if user.CreatedAt <= 0 {
		createdAt = time.Now().UTC().Format(time.RFC3339)
	}
	nickname := user.DisplayName
	if strings.TrimSpace(nickname) == "" {
		nickname = user.Username
	}
	return gin.H{
		"id":         user.Id,
		"username":   user.Username,
		"nickname":   nickname,
		"email":      user.Email,
		"avatar":     "",
		"is_active":  user.Status == common.UserStatusEnabled,
		"created_at": createdAt,
	}
}

func ClientV1GetMe(c *gin.Context) {
	user, err := model.GetUserById(c.GetInt(clientV1CtxUserID), false)
	if err != nil {
		clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "user not found")
		return
	}
	clientV1OK(c, formatClientV1User(user))
}

func ClientV1UpdateMe(c *gin.Context) {
	var req clientV1UpdateProfileRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	user, err := model.GetUserById(c.GetInt(clientV1CtxUserID), true)
	if err != nil {
		clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "user not found")
		return
	}
	if req.Email != nil && model.NormalizeEmail(*req.Email) != model.NormalizeEmail(user.Email) {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "email cannot be changed directly; please verify email in web security settings")
		return
	}
	if req.Nickname != nil {
		if trimmed := strings.TrimSpace(*req.Nickname); trimmed != "" {
			if utf8.RuneCountInString(trimmed) > 20 {
				clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "nickname must be at most 20 characters")
				return
			}
			user.DisplayName = trimmed
		}
	}
	if err := user.Update(false); err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, err.Error())
		return
	}
	clientV1OK(c, formatClientV1User(user))
}

func nextMonthStartRFC3339() string {
	now := time.Now().UTC()
	nextMonth := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC)
	return nextMonth.Format(time.RFC3339)
}

func clientV1CurrencyMeta() gin.H {
	displayType := operation_setting.GetQuotaDisplayType()
	symbol := operation_setting.GetCurrencySymbol()
	rate := operation_setting.GetUsdToCurrencyRate(operation_setting.USDExchangeRate)
	if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) {
		rate = 1
	}
	quotaPerUnit := common.QuotaPerUnit
	if quotaPerUnit <= 0 {
		quotaPerUnit = 500000
	}
	return gin.H{
		"display_type":      displayType,
		"symbol":            symbol,
		"quota_per_unit":    quotaPerUnit,
		"usd_exchange_rate": rate,
	}
}

func ClientV1SubscriptionMe(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	activeSubs, err := model.GetAllActiveUserSubscriptions(userID)
	if err == nil && len(activeSubs) > 0 && activeSubs[0].Subscription != nil {
		sub := activeSubs[0].Subscription
		plan, planErr := model.GetSubscriptionPlanById(sub.PlanId)
		tierID := "plan-" + strconv.Itoa(sub.PlanId)
		tierName := "Subscription"
		description := ""
		if planErr == nil && plan != nil {
			tierName = plan.Title
			description = plan.Subtitle
		}
		windowKind := "month"
		if planErr == nil && plan != nil && plan.QuotaResetPeriod == model.SubscriptionResetWeekly {
			windowKind = "week"
		}
		resetAt := nextMonthStartRFC3339()
		if sub.NextResetTime > 0 {
			resetAt = time.Unix(sub.NextResetTime, 0).UTC().Format(time.RFC3339)
		} else if sub.EndTime > 0 {
			resetAt = time.Unix(sub.EndTime, 0).UTC().Format(time.RFC3339)
		}
		limit := max(int64(0), sub.AmountTotal)
		consumed := max(int64(0), sub.AmountUsed)
		resp := gin.H{
			"active":      true,
			"go_enabled":  true,
			"tier_id":     tierID,
			"tier_name":   tierName,
			"badge_text":  "PRO",
			"badge_color": "#2563eb",
			"description": description,
			"currency":    clientV1CurrencyMeta(),
			"windows": []gin.H{
				{
					"kind":     windowKind,
					"limit":    limit,
					"consumed": consumed,
					"reset_at": resetAt,
				},
			},
		}
		if sub.EndTime > 0 {
			resp["expires_at"] = time.Unix(sub.EndTime, 0).UTC().Format(time.RFC3339)
		}
		clientV1OK(c, resp)
		return
	}

	user, userErr := model.GetUserById(userID, false)
	if userErr != nil {
		clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "user not found")
		return
	}
	if user.Quota > 0 || user.UsedQuota > 0 {
		limit := max(int64(0), int64(user.Quota)+int64(user.UsedQuota))
		consumed := max(int64(0), int64(user.UsedQuota))
		clientV1OK(c, gin.H{
			"active":      user.Quota > 0,
			"go_enabled":  user.Quota > 0,
			"tier_id":     "wallet",
			"tier_name":   "Wallet Balance",
			"badge_text":  "PAYG",
			"badge_color": "#2563eb",
			"description": "Pay-as-you-go wallet balance",
			"currency":    clientV1CurrencyMeta(),
			"windows": []gin.H{
				{
					"kind":     "month",
					"limit":    limit,
					"consumed": consumed,
					"reset_at": nextMonthStartRFC3339(),
				},
			},
		})
		return
	}

	clientV1OK(c, gin.H{
		"active":     false,
		"go_enabled": false,
		"currency":   clientV1CurrencyMeta(),
		"windows":    []gin.H{},
	})
}

func ClientV1Redeem(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	var req clientV1RedeemRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	code := strings.TrimSpace(req.Code)
	if code == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "redeem code is required")
		return
	}
	quota, err := model.Redeem(code, userID)
	if err != nil {
		clientV1Fail(c, http.StatusConflict, clientV1ErrConflict, err.Error())
		return
	}
	cost := 0.0
	if common.QuotaPerUnit > 0 {
		cost = float64(quota) / common.QuotaPerUnit
	}
	service.DefaultClientV1SseHub.EmitToUser(userID, "subscription:changed", map[string]any{})
	clientV1OK(c, gin.H{
		"redeemed": true,
		"currency": clientV1CurrencyMeta(),
		"granted": gin.H{
			"quotaTokens": quota,
			"budgetCost":  cost,
		},
		"orgGrants": gin.H{
			"tokens": quota,
			"cost":   cost,
		},
	})
}

func ClientV1UsageSeries(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	days, err := strconv.Atoi(c.DefaultQuery("days", "30"))
	if err != nil || (days != 7 && days != 30 && days != 90 && days != 365) {
		days = 30
	}
	end := time.Now().UTC()
	start := end.AddDate(0, 0, -(days - 1))
	rows, err := model.GetQuotaDataByUserId(userID, start.Unix(), end.Unix())
	if err != nil {
		rows = nil
	}

	type agg struct {
		credits  float64
		tokens   int64
		requests int64
	}
	byDay := make(map[string]*agg)
	for _, row := range rows {
		if row == nil {
			continue
		}
		day := time.Unix(row.CreatedAt, 0).UTC().Format("2006-01-02")
		item := byDay[day]
		if item == nil {
			item = &agg{}
			byDay[day] = item
		}
		if common.QuotaPerUnit > 0 {
			item.credits += float64(row.Quota) / common.QuotaPerUnit
		}
		item.tokens += int64(row.TokenUsed)
		item.requests += int64(row.Count)
	}

	points := make([]gin.H, 0, len(byDay))
	for i := range days {
		day := start.AddDate(0, 0, i).Format("2006-01-02")
		item := byDay[day]
		if item == nil {
			continue
		}
		points = append(points, gin.H{
			"date":     day,
			"credits":  item.credits,
			"tokens":   item.tokens,
			"requests": item.requests,
		})
	}
	clientV1OK(c, gin.H{
		"points":     points,
		"currency":   clientV1CurrencyMeta(),
		"start_time": start.Format(time.RFC3339),
		"end_time":   end.Format(time.RFC3339),
	})
}

func ClientV1IssueSSETicket(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	ticket, err := service.DefaultClientV1CodeStore.IssueSSETicket(userID)
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to create SSE ticket")
		return
	}
	clientV1OK(c, gin.H{
		"ticket":     ticket,
		"expires_in": int(service.ClientV1SSETicketTTL.Seconds()),
	})
}

func ClientV1EventsStream(c *gin.Context) {
	var userID int
	if bearer := clientV1BearerToken(c); bearer != "" {
		_, user, ok := clientV1AuthenticateJWT(bearer)
		if !ok {
			clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "unauthorized")
			return
		}
		userID = user.Id
	} else if ticket := strings.TrimSpace(c.Query("ticket")); ticket != "" {
		uid, err := service.DefaultClientV1CodeStore.ConsumeSSETicket(ticket)
		if err != nil {
			clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "unauthorized")
			return
		}
		userCache, err := model.GetUserCache(uid)
		if err != nil || userCache == nil || userCache.Status != common.UserStatusEnabled {
			clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "unauthorized")
			return
		}
		userID = uid
	} else if token := strings.TrimSpace(c.Query("token")); token != "" {
		// Legacy fallback for Desktop 0.6.x and contract verifier.
		_, user, ok := clientV1AuthenticateJWT(token)
		if !ok {
			clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "unauthorized")
			return
		}
		userID = user.Id
	} else {
		clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "unauthorized")
		return
	}

	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "streaming unsupported")
		return
	}

	ch, cancel := service.DefaultClientV1SseHub.Subscribe(userID)
	defer cancel()

	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-store, no-cache, no-transform")
	c.Header("Referrer-Policy", "no-referrer")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	_, _ = fmt.Fprint(c.Writer, "event: connected\ndata: {\"ok\":true}\n\n")
	flusher.Flush()

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case frame, open := <-ch:
			if !open {
				return
			}
			_, _ = fmt.Fprint(c.Writer, frame)
			flusher.Flush()
		case <-ticker.C:
			_, _ = fmt.Fprint(c.Writer, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func ClientV1NotificationsList(c *gin.Context) {
	clientV1OK(c, gin.H{
		"list":      []gin.H{},
		"total":     0,
		"page":      1,
		"page_size": 20,
	})
}

func ClientV1NotificationsUnread(c *gin.Context) {
	clientV1OK(c, gin.H{"unread": 0})
}

func ClientV1EmptyOK(c *gin.Context) {
	clientV1OK(c, gin.H{})
}

func ClientV1AnnouncementsList(c *gin.Context) {
	cfg := service.GetClientV1AnnouncementsConfig()
	active := make([]service.ClientV1Announcement, 0, len(cfg.Items))
	for _, item := range cfg.Items {
		if item.Active {
			active = append(active, item)
		}
	}
	clientV1OK(c, gin.H{
		"list":   active,
		"unread": 0,
		"total":  len(active),
	})
}

func ClientV1AnnouncementsRead(c *gin.Context) {
	clientV1OK(c, gin.H{"unread": 0})
}

func ClientV1TeamsList(c *gin.Context) {
	clientV1OK(c, []gin.H{})
}
