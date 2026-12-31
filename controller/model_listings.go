package controller

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/gin-gonic/gin"
)

type modelListing struct {
	ModelName            string                               `json:"model_name"`
	ChannelID            int                                  `json:"channel_id"`
	ChannelName          string                               `json:"channel_name"`
	ChannelEnabled       bool                                 `json:"channel_enabled"`
	PluginKey            string                               `json:"plugin_key,omitempty"`
	UsageSchema          map[string]jsplugin.UsageFieldSchema `json:"usage_schema,omitempty"`
	Status               string                               `json:"status"`
	Version              string                               `json:"version"`
	SellingExpr          string                               `json:"selling_expr,omitempty"`
	SuggestedExpr        string                               `json:"suggested_expr,omitempty"`
	UpstreamQuote        string                               `json:"upstream_quote,omitempty"`
	CostExpr             string                               `json:"cost_expr,omitempty"`
	CustomPrice          bool                                 `json:"custom_price"`
	SharedPrice          bool                                 `json:"shared_price"`
	Locked               bool                                 `json:"locked"`
	ChannelMarkupPercent float64                              `json:"channel_markup_percent"`
	CustomMarkup         bool                                 `json:"custom_markup"`
	MarkupPercent        float64                              `json:"markup_percent"`
	Priced               bool                                 `json:"priced"`
}

type listingKey struct {
	channelID int
	modelName string
}

type listingTarget struct {
	ChannelID int    `json:"channel_id"`
	ModelName string `json:"model_name"`
	Version   string `json:"version"`
}

type listingChange struct {
	Items         []listingTarget `json:"items,omitempty"`
	ChannelID     int             `json:"channel_id"`
	ModelName     string          `json:"model_name"`
	Version       string          `json:"version"`
	Action        string          `json:"action"`
	BillingExpr   string          `json:"billing_expr"`
	MarkupPercent *float64        `json:"markup_percent,omitempty"`
}

// The channel's Models field remains the only list of live routes. A rejected
// candidate stays hidden while offered, then needs a fresh review on return.
func setListingCandidates(settings *dto.ChannelOtherSettings, added, removed []string) {
	settings.ListingHiddenModels = subtractModelNames(settings.ListingHiddenModels, removed)
	settings.ListingUnavailableModels = subtractModelNames(mergeModelNames(settings.ListingUnavailableModels, removed), added)
	settings.UpstreamModelUpdateLastDetectedModels = subtractModelNames(added, settings.ListingHiddenModels)
}

func listingMarkup(settings dto.ChannelOtherSettings, name string) (float64, bool) {
	if percent, ok := settings.ListingMarkupOverrides[name]; ok {
		return percent, true
	}
	return settings.PriceMarkupPercent, false
}

func currentListingExpr(ch *model.Channel, name string) string {
	if ch.Type == constant.ChannelTypeTaskPlugin {
		plugin, ok := service.PluginOfChannel(ch)
		if !ok {
			return ""
		}
		expr, overridden, found := billing_setting.ResolveTaskBillingExpr(plugin.Meta.Key, name, resolveMappedModelName(name, ch.GetModelMapping()))
		if found && billing_setting.TaskPriceExpr(expr, overridden, plugin.Meta.RelaysModel(name)) {
			return expr
		}
		return ""
	}
	if expr, ok := billing_setting.GetChannelBillingExpr(ch.Id, name); ok {
		return expr
	}
	if billing_setting.GetBillingMode(name) == billing_setting.BillingModeTieredExpr {
		expr, _ := billing_setting.GetBillingExpr(name)
		return expr
	}
	return ""
}

func modelListings(channels []*model.Channel, positions map[listingKey]int) ([]modelListing, error) {
	locked, err := loadGlobalLockedModels()
	if err != nil {
		return nil, err
	}
	type pluginRoute struct{ key, model string }
	pluginRoutes := map[pluginRoute][]listingKey{}
	for _, ch := range channels {
		if ch.Status != common.ChannelStatusEnabled {
			continue
		}
		for _, name := range ch.GetOtherSettings().PriceLockedModels {
			locked[strings.TrimSpace(name)] = true
		}
		if ch.Type == constant.ChannelTypeTaskPlugin {
			key := ch.GetSetting().TaskPluginKey
			for _, name := range ch.GetModels() {
				route := pluginRoute{key, name}
				client := listingKey{ch.Id, name}
				pluginRoutes[route] = append(pluginRoutes[route], client)
				// An alias without its own override also uses the mapped model's price.
				if mapped := resolveMappedModelName(name, ch.GetModelMapping()); mapped != name {
					if _, overridden := billing_setting.GetPluginBillingExpr(key, name); !overridden {
						fallback := pluginRoute{key, mapped}
						pluginRoutes[fallback] = append(pluginRoutes[fallback], client)
					}
				}
			}
		}
	}

	rows := make([]modelListing, len(positions))
	for _, ch := range channels {
		settings := ch.GetOtherSettings()
		states := make(map[string]string)
		for _, name := range settings.UpstreamModelUpdateLastDetectedModels {
			states[name] = "pending"
		}
		for _, name := range settings.ListingHiddenModels {
			states[name] = "delisted"
		}
		for _, name := range settings.ListingUnavailableModels {
			states[name] = "unavailable"
		}
		for _, name := range ch.GetModels() {
			states[name] = "listed"
		}
		for name, status := range states {
			index, selected := positions[listingKey{ch.Id, name}]
			if positions != nil && !selected {
				continue
			}
			row := modelListing{
				ChannelID: ch.Id, ChannelName: ch.Name, ChannelEnabled: ch.Status == common.ChannelStatusEnabled,
				ModelName: name, Status: status, ChannelMarkupPercent: settings.PriceMarkupPercent,
				Locked: locked[name], CustomPrice: status == "listed" && settings.ListingPriceOverrides[name] != "",
			}
			row.MarkupPercent, row.CustomMarkup = listingMarkup(settings, name)
			if ch.Type == constant.ChannelTypeTaskPlugin {
				key, schema, ok := taskPluginUsageSchemaForModel(ch, name)
				row.PluginKey, row.UsageSchema = key, schema
				if !ok {
					row.Locked = true
				}
				clients := pluginRoutes[pluginRoute{key, name}]
				row.SharedPrice = len(clients) > 1 || (len(clients) == 1 && clients[0] != (listingKey{ch.Id, name}))
			}
			if cost, ok := settings.ProbedCostPrices[name]; ok {
				row.CostExpr, _ = applyMarkupToCostPriceWithSchema(cost, 0, row.UsageSchema)
				row.SuggestedExpr, _ = applyMarkupToCostPriceWithSchema(cost, row.MarkupPercent, row.UsageSchema)
			}
			if row.CostExpr == "" && (status == "pending" || status == "delisted") {
				row.UpstreamQuote = settings.ListingUpstreamQuotes[name]
			}
			switch status {
			case "listed":
				row.SellingExpr = currentListingExpr(ch, name)
			case "pending", "delisted":
				// A protected price can only be reused if it equals the reviewed terms.
				if !(row.Locked || row.SharedPrice) || currentListingExpr(ch, name) == row.SuggestedExpr {
					row.SellingExpr = row.SuggestedExpr
				}
			}
			row.Priced = row.SellingExpr != ""
			// Compare the reviewed terms, not the probe time or unrelated rows.
			encoded, err := common.Marshal([]any{row, ch.Type, ch.GetModelMapping(), ch.GetPriority()})
			if err != nil {
				return nil, err
			}
			row.Version = fmt.Sprintf("%x", sha256.Sum256(encoded))
			if selected {
				rows[index] = row
			} else {
				rows = append(rows, row)
			}
		}
	}
	return rows, nil
}

func GetModelListings(c *gin.Context) {
	channels, err := model.GetAllChannels(0, 0, true, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	rows, err := modelListings(channels, nil)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, rows)
}

func PreviewModelListing(c *gin.Context) {
	processListingChange(c, false, true)
}

func UpdateModelListing(c *gin.Context) {
	processListingChange(c, false, false)
}

func BatchModelListings(c *gin.Context) {
	processListingChange(c, true, c.Request.Method == http.MethodPost)
}

func (change *listingChange) selection(batch, preview bool) (map[listingKey]int, error) {
	invalid := common.NewMessage("Invalid listing action")
	if strings.TrimSpace(change.BillingExpr) != "" {
		return nil, invalid
	}
	if batch {
		if len(change.Items) == 0 {
			return nil, common.NewMessage("Select at least one listed model.")
		}
		if change.ChannelID != 0 || change.ModelName != "" || change.Version != "" || (change.Action != "set_markup" && change.Action != "reset_markup") {
			return nil, invalid
		}
	} else {
		if change.Items != nil {
			return nil, invalid
		}
		if preview {
			change.Action = "set_markup"
		}
		change.Items = []listingTarget{{ChannelID: change.ChannelID, ModelName: change.ModelName, Version: change.Version}}
	}
	switch change.Action {
	case "set_markup":
		if change.MarkupPercent == nil {
			return nil, invalid
		}
	case "reset_markup", "delist", "reject":
		if change.MarkupPercent != nil {
			return nil, invalid
		}
	case "list":
	default:
		return nil, invalid
	}
	if change.MarkupPercent != nil && !validChannelMarkup(*change.MarkupPercent) {
		return nil, common.NewMessage("Markup must be greater than -100% and at most 10000%.")
	}
	positions := make(map[listingKey]int, len(change.Items))
	for i, item := range change.Items {
		if item.ChannelID <= 0 || strings.TrimSpace(item.ModelName) == "" || strings.Contains(item.ModelName, ",") || item.Version == "" {
			return nil, invalid
		}
		key := listingKey{item.ChannelID, item.ModelName}
		if _, exists := positions[key]; exists {
			return nil, common.NewMessage("Duplicate model selection.")
		}
		positions[key] = i
	}
	return positions, nil
}

func processListingChange(c *gin.Context, batch, preview bool) {
	var change listingChange
	if err := common.DecodeJson(c.Request.Body, &change); err != nil {
		common.ApiError(c, err)
		return
	}
	positions, err := change.selection(batch, preview)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	channels, err := model.GetAllChannels(0, 0, true, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	rows, err := modelListings(channels, positions)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	updates, err := change.prepare(channels, rows, batch)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if preview {
		if batch {
			common.ApiSuccess(c, rows)
		} else {
			common.ApiSuccess(c, rows[0])
		}
		return
	}
	row := rows[0]
	if batch || ((row.Status == "listed" || change.Action == "list") && !row.SharedPrice && !row.Locked) {
		_, err = applyChannelSellingPrices(c.Request.Context(), channels, 0, updates, rows)
	} else {
		err = model.UpdateModelPricingAndChannels(nil, updates, nil)
		if err == nil && (change.Action == "list" || change.Action == "delist") {
			model.BumpSyncTopic(model.SyncTopicChannels)
			model.InitChannelCache()
		}
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if batch {
		selection := make([]map[string]any, 0, len(rows))
		for _, r := range rows {
			selection = append(selection, map[string]any{"channel_id": r.ChannelID, "model": r.ModelName, "markup_percent": r.MarkupPercent})
		}
		recordManageAudit(c, "model.listing.batch."+change.Action, map[string]any{"count": len(rows), "items": selection})
	} else {
		recordManageAudit(c, "model.listing."+change.Action, map[string]any{"channel_id": row.ChannelID, "model": row.ModelName, "previous_status": row.Status, "markup_percent": row.MarkupPercent})
	}
	common.ApiSuccess(c, nil)
}

// Group edits in memory before taking any write locks. All rows on a channel
// must share one settings draft and one unchanged optimistic-lock snapshot.
func (change listingChange) prepare(channels []*model.Channel, rows []modelListing, batch bool) ([]model.ChannelPriceUpdate, error) {
	grouped := make(map[int][]int)
	for i, row := range rows {
		if row.Version != change.Items[i].Version {
			return nil, common.NewMessage("This listing has changed. Refresh and review it again.")
		}
		if !row.ChannelEnabled || row.Status == "unavailable" || (batch && row.Status != "listed") {
			return nil, common.NewMessage("Invalid listing action")
		}
		grouped[row.ChannelID] = append(grouped[row.ChannelID], i)
	}
	updates := make([]model.ChannelPriceUpdate, 0, len(grouped))
	for _, ch := range channels {
		indices, ok := grouped[ch.Id]
		if !ok {
			continue
		}
		update := model.ChannelPriceUpdate{Before: ch, Models: ch.GetModels(), Settings: ch.GetOtherSettings()}
		for _, i := range indices {
			if err := prepareListingChange(&update, &rows[i], change); err != nil {
				return nil, err
			}
		}
		updates = append(updates, update)
	}
	return updates, nil
}

// Preview and commit both derive the complete selling expression from this
// channel's cost. Only the percentage is persisted across upstream price changes.
func applyListingMarkup(settings *dto.ChannelOtherSettings, row *modelListing, markup *float64) error {
	name := row.ModelName
	percent := settings.PriceMarkupPercent
	if markup != nil {
		percent = *markup
	}
	expr, err := applyMarkupToCostPriceWithSchema(settings.ProbedCostPrices[name], percent, row.UsageSchema)
	if err != nil {
		return common.NewMessage("Invalid selling price")
	}
	if percent == settings.PriceMarkupPercent {
		delete(settings.ListingMarkupOverrides, name)
	} else {
		if settings.ListingMarkupOverrides == nil {
			settings.ListingMarkupOverrides = make(map[string]float64)
		}
		settings.ListingMarkupOverrides[name] = percent
	}
	delete(settings.ListingPriceOverrides, name)
	row.MarkupPercent, row.CustomMarkup = listingMarkup(*settings, name)
	row.SellingExpr, row.SuggestedExpr = expr, expr
	row.CustomPrice, row.Priced = false, true
	return nil
}

func prepareListingChange(update *model.ChannelPriceUpdate, row *modelListing, change listingChange) error {
	settings := &update.Settings
	name := row.ModelName
	selected := []string{name}
	invalid := common.NewMessage("Invalid listing action")
	adjustMarkup := change.MarkupPercent != nil || change.Action == "reset_markup"
	if adjustMarkup && (row.Locked || row.SharedPrice) {
		return common.NewMessage("Price locked")
	}
	if (adjustMarkup || change.Action == "list") && row.CostExpr == "" {
		return common.NewMessage("A usable upstream cost is required for review.")
	}
	if adjustMarkup {
		if err := applyListingMarkup(settings, row, change.MarkupPercent); err != nil {
			return err
		}
	}
	switch change.Action {
	case "list":
		if row.Status != "pending" && row.Status != "delisted" {
			return invalid
		}
		if row.SellingExpr == "" {
			if row.Locked || row.SharedPrice {
				return common.NewMessage("Price locked")
			}
			return common.NewMessage("Invalid selling price")
		}
		delete(settings.ListingPriceOverrides, name)
		update.Models = mergeModelNames(update.Models, selected)
		delete(settings.ListingUpstreamQuotes, name)
		settings.ListingHiddenModels = subtractModelNames(settings.ListingHiddenModels, selected)
		settings.UpstreamModelUpdateLastDetectedModels = subtractModelNames(settings.UpstreamModelUpdateLastDetectedModels, selected)
	case "delist", "reject":
		if (change.Action == "delist" && row.Status != "listed") || (change.Action == "reject" && row.Status != "pending") {
			return invalid
		}
		update.Models = subtractModelNames(update.Models, selected)
		settings.ListingHiddenModels = mergeModelNames(settings.ListingHiddenModels, selected)
		settings.UpstreamModelUpdateLastDetectedModels = subtractModelNames(settings.UpstreamModelUpdateLastDetectedModels, selected)
		settings.UpstreamModelUpdateLastRemovedModels = subtractModelNames(settings.UpstreamModelUpdateLastRemovedModels, selected)
	}
	return nil
}
