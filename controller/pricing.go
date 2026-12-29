package controller

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
)

func filterPricingByUsableGroups(pricing []model.Pricing, usableGroup map[string]string) []model.Pricing {
	if len(pricing) == 0 {
		return pricing
	}
	if len(usableGroup) == 0 {
		return []model.Pricing{}
	}

	filtered := make([]model.Pricing, 0, len(pricing))
	for _, item := range pricing {
		// The pricing cache is shared by all viewers.
		groups := make([]string, 0, len(item.EnableGroup))
		for _, group := range item.EnableGroup {
			if _, ok := usableGroup[group]; ok || group == "all" {
				groups = append(groups, group)
			}
		}
		if len(groups) > 0 {
			item.EnableGroup = groups
			item.FilterRoutePrices()
			filtered = append(filtered, item)
		}
	}
	return filtered
}

// Run after group filtering, which already copies ChannelRoutes and RoutePlugins.
// Both sides of a catalog change need the same aliases to compare matching prices.
func maskPricingSuppliers(role int, prices ...*model.Pricing) {
	if role >= common.RoleAdminUser {
		// Admin usage logs match their task plugin key against the price schema.
		return
	}
	aliases := map[string]string{"": ""}
	publicKey := func(key string) string {
		if alias, ok := aliases[key]; ok {
			return alias
		}
		alias := "price-" + strconv.Itoa(len(aliases))
		aliases[key] = alias
		return alias
	}
	for _, price := range prices {
		if price == nil {
			continue
		}
		price.BillingPluginVariants = slices.Clone(price.BillingPluginVariants)
		for i := range price.BillingPluginVariants {
			variant := &price.BillingPluginVariants[i]
			variant.PluginKey = publicKey(variant.PluginKey)
			variant.PluginName = "#" + strconv.Itoa(i+1)
			variant.Icon = ""
		}
		for i := range price.ChannelRoutes {
			route := &price.ChannelRoutes[i]
			route.PluginKey = publicKey(route.PluginKey)
		}
		for group, key := range price.RoutePlugins {
			price.RoutePlugins[group] = publicKey(key)
		}
	}
}

func pricingRatios(userGroup string, usableGroup map[string]string) map[string]float64 {
	groupRatio := ratio_setting.GetGroupRatioCopy()
	for group := range groupRatio {
		if _, ok := usableGroup[group]; !ok {
			delete(groupRatio, group)
			continue
		}
		if userGroup != "" {
			if ratio, ok := ratio_setting.GetGroupGroupRatio(userGroup, group); ok {
				groupRatio[group] = ratio
			}
		}
	}

	return groupRatio
}

func modelSquareCounts(pricing []model.Pricing) (families, routes int) {
	visible := make(map[string]bool, len(pricing))
	for i := range pricing {
		visible[pricing[i].ModelName] = true
	}
	for i := range pricing {
		item := &pricing[i]
		// The model square only folds an alias into a root the viewer can see.
		if item.RouteRoot == "" || item.RouteRoot == item.ModelName || !visible[item.RouteRoot] {
			families++
		}
		for _, route := range item.ChannelRoutes {
			if route.Group != "auto" {
				routes++
			}
		}
	}
	return families, routes
}

func GetCatalogUpdates(c *gin.Context) {
	userGroup := common.GetContextKeyString(c, constant.ContextKeyUserGroup)
	groups := service.GetUserUsableGroups(userGroup)
	current := filterPricingByUsableGroups(model.GetPricing(), groups)
	online, routes := modelSquareCounts(current)
	changes := make([]model.CatalogChange, 0)
	role := c.GetInt("role")
	for _, item := range model.CatalogChanges() {
		change, visible := item.ForGroups(groups)
		if visible {
			maskPricingSuppliers(role, change.After, change.Before)
			changes = append(changes, change)
		}
	}
	common.ApiSuccess(c, gin.H{
		"online":      online,
		"routes":      routes,
		"changes":     changes,
		"group_ratio": pricingRatios(userGroup, groups),
	})
}

func GetPricing(c *gin.Context) {
	userGroup := common.GetContextKeyString(c, constant.ContextKeyUserGroup)
	usableGroup := service.GetUserUsableGroups(userGroup)
	pricing := filterPricingByUsableGroups(model.GetPricing(), usableGroup)
	role := c.GetInt("role")
	for i := range pricing {
		maskPricingSuppliers(role, &pricing[i])
	}
	groupRatio := pricingRatios(userGroup, usableGroup)
	c.JSON(200, gin.H{
		"success":            true,
		"data":               pricing,
		"vendors":            model.GetVendors(),
		"group_ratio":        groupRatio,
		"usable_group":       usableGroup,
		"supported_endpoint": model.GetSupportedEndpointMap(),
		"auto_groups":        service.GetUserAutoGroup(userGroup),
		"model_order":        service.BuildModelSquareOrder(pricing),
		"pricing_version":    "a42d372ccf0b5dd13ecf71203521f9d2",
	})
}

type modelSquareUsage struct {
	ModelName  string `json:"model_name"`
	Icon       string `json:"icon,omitempty"`
	VendorName string `json:"vendor_name,omitempty"`
	VendorIcon string `json:"vendor_icon,omitempty"`
	Requests   int64  `json:"requests"`
	Tokens     int64  `json:"tokens"`
}

// GetModelSquareUsage lists every model of the model square, whichever group
// can see it, with its usage for the order preview.
func GetModelSquareUsage(c *gin.Context) {
	days := c.DefaultQuery("days", "7")
	if err := operation_setting.ValidateModelSquareOption("model_square_setting.sort_days", days); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	dayCount, _ := strconv.Atoi(days)
	totals, err := service.GetModelUsageTotals(dayCount)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	usage := make(map[string]model.ModelUsageTotal, len(totals))
	for _, total := range totals {
		usage[total.ModelName] = total
	}
	pricing := model.GetPricing()
	vendors := make(map[int]model.PricingVendor)
	for _, vendor := range model.GetVendors() {
		vendors[vendor.ID] = vendor
	}
	rows := make([]modelSquareUsage, 0, len(pricing))
	for _, item := range pricing {
		vendor := vendors[item.VendorID]
		total := usage[item.ModelName]
		rows = append(rows, modelSquareUsage{
			ModelName:  item.ModelName,
			Icon:       item.Icon,
			VendorName: vendor.Name,
			VendorIcon: vendor.Icon,
			Requests:   total.Requests,
			Tokens:     total.Tokens,
		})
	}
	common.ApiSuccess(c, rows)
}

func ResetModelRatio(c *gin.Context) {
	defaultStr := ratio_setting.DefaultModelRatio2JSONString()
	err := model.UpdateOption("ModelRatio", defaultStr)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	err = ratio_setting.UpdateModelRatioByJSONString(defaultStr)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccessT(c, "Model ratios reset", nil)
}
