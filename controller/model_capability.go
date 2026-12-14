package controller

import (
	"net/http"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

type modelCapabilityChannel struct {
	ID   int `json:"id"`
	Type int `json:"type"`
}

type modelCapability struct {
	ModelName string                   `json:"model_name"`
	Groups    []string                 `json:"groups"`
	Endpoints []constant.EndpointType  `json:"endpoints"`
	Channels  []modelCapabilityChannel `json:"channels"`
}

func buildModelCapabilities(abilities []model.AbilityWithChannel, channels map[int]*model.Channel) []modelCapability {
	capabilitiesByModel := make(map[string]*modelCapability)
	channelSets := make(map[string]map[modelCapabilityChannel]struct{})
	groupSets := make(map[string]map[string]struct{})
	endpointSets := make(map[string]map[constant.EndpointType]struct{})
	enabledChannelModels := make(map[string]bool)

	for _, ability := range abilities {
		if ability.Model == "" || ability.ChannelType == constant.ChannelTypeUnknown {
			continue
		}
		capability := capabilitiesByModel[ability.Model]
		if capability == nil {
			capability = &modelCapability{
				ModelName: ability.Model,
				Endpoints: model.GetModelSupportEndpointTypes(ability.Model),
			}
			capabilitiesByModel[ability.Model] = capability
			channelSets[ability.Model] = make(map[modelCapabilityChannel]struct{})
			groupSets[ability.Model] = make(map[string]struct{})
			endpointSets[ability.Model] = make(map[constant.EndpointType]struct{})
		}
		channelSets[ability.Model][modelCapabilityChannel{ID: ability.ChannelId, Type: ability.ChannelType}] = struct{}{}
		groupSets[ability.Model][ability.Group] = struct{}{}
		if channel := channels[ability.ChannelId]; channel != nil && channel.Status == common.ChannelStatusEnabled {
			enabledChannelModels[ability.Model] = true
			for _, endpoint := range model.GetChannelModelEndpointTypes(channel, ability.Model) {
				endpointSets[ability.Model][endpoint] = struct{}{}
			}
		}
	}

	capabilities := make([]modelCapability, 0, len(capabilitiesByModel))
	for modelName, capability := range capabilitiesByModel {
		if enabledChannelModels[modelName] {
			capability.Endpoints = nil
		}
		for endpoint := range endpointSets[modelName] {
			capability.Endpoints = append(capability.Endpoints, endpoint)
		}
		for group := range groupSets[modelName] {
			capability.Groups = append(capability.Groups, group)
		}
		for channel := range channelSets[modelName] {
			capability.Channels = append(capability.Channels, channel)
		}
		slices.Sort(capability.Groups)
		slices.Sort(capability.Endpoints)
		slices.SortFunc(capability.Channels, func(a, b modelCapabilityChannel) int {
			if a.ID != b.ID {
				return a.ID - b.ID
			}
			return a.Type - b.Type
		})
		capabilities = append(capabilities, *capability)
	}
	slices.SortFunc(capabilities, func(a, b modelCapability) int {
		if a.ModelName < b.ModelName {
			return -1
		}
		if a.ModelName > b.ModelName {
			return 1
		}
		return 0
	})
	return capabilities
}

func GetModelCapabilities(c *gin.Context) {
	model.GetPricing()
	abilities, err := model.GetAllEnableAbilityWithChannels()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	channels := make(map[int]*model.Channel, len(abilities))
	for _, ability := range abilities {
		if _, loaded := channels[ability.ChannelId]; loaded {
			continue
		}
		channel, cacheErr := model.CacheGetChannel(ability.ChannelId)
		if cacheErr == nil {
			channels[ability.ChannelId] = channel
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    buildModelCapabilities(abilities, channels),
	})
}

type modelRouteExplainRequest struct {
	Model    string `form:"model"`
	Group    string `form:"group"`
	Endpoint string `form:"endpoint"`
	Path     string `form:"path"`
}

type modelRouteCandidate struct {
	ChannelID   int                     `json:"channel_id"`
	ChannelType int                     `json:"channel_type"`
	ChannelName string                  `json:"channel_name"`
	Group       string                  `json:"group"`
	Priority    int64                   `json:"priority"`
	Weight      uint                    `json:"weight"`
	Eligible    bool                    `json:"eligible"`
	Reason      string                  `json:"reason,omitempty"`
	Endpoints   []constant.EndpointType `json:"endpoints"`
}

func explainModelRouteCandidate(ability model.AbilityWithChannel, channel *model.Channel, endpoint, requestPath string) modelRouteCandidate {
	candidate := modelRouteCandidate{
		ChannelID: ability.ChannelId, ChannelType: ability.ChannelType,
		Group: ability.Group, Weight: ability.Weight,
	}
	if ability.Priority != nil {
		candidate.Priority = *ability.Priority
	}
	if !ability.Enabled {
		candidate.Reason = "model_binding_disabled"
		return candidate
	}
	if channel == nil {
		candidate.Reason = "channel_unavailable"
		return candidate
	}
	candidate.ChannelID = channel.Id
	candidate.ChannelType = channel.Type
	candidate.ChannelName = channel.Name
	candidate.Endpoints = model.GetChannelModelEndpointTypes(channel, ability.Model)
	if channel.Status != common.ChannelStatusEnabled {
		candidate.Reason = "channel_disabled"
		return candidate
	}
	if requestPath != "" {
		if eligible, _ := model.ChannelSatisfiesFilters(channel, ability.Model, []dto.ChannelFilter{{
			Kind:        dto.FilterRequestPath,
			RequestPath: common.NormalizeRelayPath(requestPath),
		}}); !eligible {
			candidate.Reason = "request_path_unsupported"
			return candidate
		}
	}
	if endpoint != "" && !slices.Contains(candidate.Endpoints, constant.EndpointType(endpoint)) {
		candidate.Reason = "endpoint_unsupported"
		return candidate
	}
	candidate.Eligible = true
	return candidate
}

func GetModelRouteExplanation(c *gin.Context) {
	request := modelRouteExplainRequest{
		Model:    strings.TrimSpace(c.Query("model")),
		Group:    strings.TrimSpace(c.Query("group")),
		Endpoint: strings.TrimSpace(c.Query("endpoint")),
		Path:     strings.TrimSpace(c.Query("path")),
	}
	if request.Model == "" {
		common.ApiErrorMsg(c, "model is required")
		return
	}
	model.GetPricing()
	abilities, err := model.GetAbilityWithChannelsForModel(request.Model)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	candidates := make([]modelRouteCandidate, 0)
	for _, ability := range abilities {
		if request.Group != "" && ability.Group != request.Group {
			continue
		}
		channel, err := model.CacheGetChannel(ability.ChannelId)
		if err != nil {
			channel = nil
		}
		candidates = append(candidates, explainModelRouteCandidate(ability, channel, request.Endpoint, request.Path))
	}
	slices.SortFunc(candidates, func(a, b modelRouteCandidate) int {
		if a.Priority != b.Priority {
			if a.Priority > b.Priority {
				return -1
			}
			return 1
		}
		if a.Weight != b.Weight {
			if a.Weight > b.Weight {
				return -1
			}
			return 1
		}
		return a.ChannelID - b.ChannelID
	})
	c.JSON(http.StatusOK, gin.H{"success": true, "data": gin.H{
		"model": request.Model, "group": request.Group, "endpoint": request.Endpoint, "path": request.Path,
		"scope":      "endpoint_and_request_path",
		"candidates": candidates,
	}})
}
