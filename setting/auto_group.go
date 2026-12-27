package setting

import (
	"fmt"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/QuantumNous/new-api/common"
)

const DefaultMaxTokenAutoGroups = 5
const DefaultRoutingStrategyValue = "balanced"

var autoGroups = []string{
	"default",
}

var DefaultUseAutoGroup = true

var maxTokenAutoGroups atomic.Int64

var (
	defaultRoutingStrategy      = DefaultRoutingStrategyValue
	defaultRoutingStrategyMutex sync.RWMutex
)

func init() {
	maxTokenAutoGroups.Store(DefaultMaxTokenAutoGroups)
}

func GetDefaultRoutingStrategy() string {
	defaultRoutingStrategyMutex.RLock()
	defer defaultRoutingStrategyMutex.RUnlock()
	return defaultRoutingStrategy
}

func ValidateDefaultRoutingStrategy(value string) error {
	switch value {
	case "", "inherit", "all", "balanced", "cost", "stability", "speed":
		return nil
	default:
		return fmt.Errorf("DefaultRoutingStrategy must be one of inherit, all, balanced, cost, stability, speed")
	}
}

func UpdateDefaultRoutingStrategy(value string) error {
	if err := ValidateDefaultRoutingStrategy(value); err != nil {
		return err
	}
	if value == "" {
		value = "inherit"
	}
	defaultRoutingStrategyMutex.Lock()
	defaultRoutingStrategy = value
	defaultRoutingStrategyMutex.Unlock()
	return nil
}

func ContainsAutoGroup(group string) bool {
	return slices.Contains(autoGroups, group)
}

func UpdateAutoGroupsByJsonString(jsonString string) error {
	autoGroups = make([]string, 0)
	return common.Unmarshal([]byte(jsonString), &autoGroups)
}

func AutoGroups2JsonString() string {
	jsonBytes, err := common.Marshal(autoGroups)
	if err != nil {
		return "[]"
	}
	return string(jsonBytes)
}

func GetAutoGroups() []string {
	return autoGroups
}

func GetMaxTokenAutoGroups() int {
	return int(maxTokenAutoGroups.Load())
}

func ValidateMaxTokenAutoGroups(value string) error {
	maxCount, err := strconv.Atoi(value)
	if err != nil || maxCount <= 0 {
		return fmt.Errorf("MaxTokenAutoGroups must be a positive integer")
	}
	return nil
}

func UpdateMaxTokenAutoGroups(value string) error {
	if err := ValidateMaxTokenAutoGroups(value); err != nil {
		return err
	}
	maxCount, _ := strconv.Atoi(value)
	maxTokenAutoGroups.Store(int64(maxCount))
	return nil
}
