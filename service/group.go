package service

import (
	"cmp"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/gin-gonic/gin"
)

func GetUserUsableGroups(userGroup string) map[string]string {
	groupsCopy := setting.GetUserUsableGroupsCopy()
	if userGroup != "" {
		specialSettings, b := ratio_setting.GetGroupRatioSetting().GroupSpecialUsableGroup.Get(userGroup)
		if b {
			// 处理特殊可用分组
			for specialGroup, desc := range specialSettings {
				if after, ok := strings.CutPrefix(specialGroup, "-:"); ok {
					// 移除分组
					groupToRemove := after
					delete(groupsCopy, groupToRemove)
				} else if after, ok := strings.CutPrefix(specialGroup, "+:"); ok {
					// 添加分组
					groupToAdd := after
					groupsCopy[groupToAdd] = desc
				} else {
					// 直接添加分组
					groupsCopy[specialGroup] = desc
				}
			}
		}
		if _, ok := groupsCopy[userGroup]; !ok {
			groupsCopy[userGroup] = "User group"
		}
	}
	return groupsCopy
}

func GroupInUserUsableGroups(userGroup, groupName string) bool {
	_, ok := GetUserUsableGroups(userGroup)[groupName]
	return ok
}

func IsUserSelectableGroup(userGroup, groupName string) bool {
	if groupName == "" || groupName == "auto" {
		return false
	}
	return GroupInUserUsableGroups(userGroup, groupName) && ratio_setting.ContainsGroupRatio(groupName)
}

// GetUserAutoGroup 根据用户分组获取自动分组设置
func GetUserAutoGroup(userGroup string) []string {
	autoGroups := make([]string, 0)
	seen := make(map[string]struct{})
	for _, group := range setting.GetAutoGroups() {
		if !IsUserSelectableGroup(userGroup, group) {
			continue
		}
		if _, ok := seen[group]; ok {
			continue
		}
		seen[group] = struct{}{}
		autoGroups = append(autoGroups, group)
	}
	return autoGroups
}

// FilterUserTokenAutoGroups applies current permissions before the current
// per-token limit. It intentionally does not fall back to the global Auto list.
func FilterUserTokenAutoGroups(userGroup string, groups []string) []string {
	maxCount := setting.GetMaxTokenAutoGroups()
	filtered := make([]string, 0, min(len(groups), maxCount))
	seen := make(map[string]struct{})
	for _, group := range groups {
		if !IsUserSelectableGroup(userGroup, group) {
			continue
		}
		if _, ok := seen[group]; ok {
			continue
		}
		seen[group] = struct{}{}
		filtered = append(filtered, group)
		if len(filtered) == maxCount {
			break
		}
	}
	return filtered
}

// GetUserEffectiveAutoGroups returns the ordered route groups visible when
// expanding the auto group for a user without a per-token override.
func GetUserEffectiveAutoGroups(userGroup string) []string {
	ordered := GetUserAutoGroup(userGroup)
	if !(model.TokenRouting{Strategy: setting.GetDefaultRoutingStrategy()}).UsesAllGroups() {
		return ordered
	}
	extra := make([]string, 0)
	for group := range GetUserUsableGroups(userGroup) {
		if group != "" && group != "auto" && ratio_setting.ContainsGroupRatio(group) && !slices.Contains(ordered, group) {
			extra = append(extra, group)
		}
	}
	slices.Sort(extra)
	return append(ordered, extra...)
}

// GetRequestAutoGroups resolves the ordered Auto groups for the current token.
// The absence of the context value means that the token inherits the complete
// global Auto list; a present (even empty) value is an explicit token snapshot.
func GetRequestAutoGroups(c *gin.Context, userGroup string) []string {
	routing := EffectiveRequestRouting(c)
	if routing.UsesAllGroups() {
		groups := make([]string, 0)
		ratios := make(map[string]float64)
		for group := range GetUserUsableGroups(userGroup) {
			if group != "" && group != "auto" && ratio_setting.ContainsGroupRatio(group) {
				groups = append(groups, group)
				if routing.Strategy == "cost" || routing.Strategy == "balanced" {
					ratios[group] = GetUserGroupRatio(userGroup, group)
				}
			}
		}
		slices.Sort(groups)
		ordered := GetUserAutoGroup(userGroup)
		for _, group := range groups {
			if !slices.Contains(ordered, group) {
				ordered = append(ordered, group)
			}
		}
		if routing.Strategy == "cost" || routing.Strategy == "balanced" {
			slices.SortStableFunc(ordered, func(a, b string) int { return cmp.Compare(ratios[a], ratios[b]) })
		}
		return ordered
	}
	value, ok := common.GetContextKey(c, constant.ContextKeyTokenAutoGroups)
	if !ok {
		return GetUserAutoGroup(userGroup)
	}
	groups, ok := value.([]string)
	if !ok {
		return []string{}
	}
	return FilterUserTokenAutoGroups(userGroup, groups)
}

// A model override can only narrow the current pool, including after permission changes.
func ModelRouteGroups(c *gin.Context, name string, pool []string) []string {
	groups, _ := modelRoutePool(c, name, pool)
	return groups
}

func modelRoutePool(c *gin.Context, name string, pool []string) ([]string, bool) {
	routing, ok := common.GetContextKeyType[model.TokenRouting](c, constant.ContextKeyTokenRouting)
	if !ok {
		return pool, false
	}
	groups, exists := routing.Models[name]
	if !exists {
		groups, exists = routing.Models[ratio_setting.RoutingMatchModelName(name)]
	}
	if !exists {
		return pool, false
	}
	selected := make([]string, 0, len(groups))
	for _, g := range groups {
		if slices.Contains(pool, g) {
			selected = append(selected, g)
		}
	}
	return selected[:min(len(selected), setting.GetMaxTokenAutoGroups())], true
}

// GetGroupsEnabledModels 按 groups 顺序获取各分组启用的模型并去重
func GetGroupsEnabledModels(groups []string) []string {
	seen := make(map[string]struct{})
	models := make([]string, 0)
	for _, group := range groups {
		for _, modelName := range model.GetGroupEnabledModels(group) {
			if _, ok := seen[modelName]; !ok {
				seen[modelName] = struct{}{}
				models = append(models, modelName)
			}
		}
	}
	return models
}

// GetUserGroupRatio 获取用户使用某个分组的倍率
// userGroup 用户分组
// group 需要获取倍率的分组
func GetUserGroupRatio(userGroup, group string) float64 {
	ratio, ok := ratio_setting.GetGroupGroupRatio(userGroup, group)
	if ok {
		return ratio
	}
	return ratio_setting.GetGroupRatio(group)
}
