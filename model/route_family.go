package model

import (
	"fmt"
	"os"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

// Loaded once before starting the workers. Only explicitly listed names are interchangeable.
var routeRoots map[string]string
var routeFamilies map[string][]string
var routeConstraints map[string]string

func LoadRouteFamilies(path string) error {
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var config struct {
		Families    map[string][]string `json:"families"`
		Constraints map[string]string   `json:"constraints"`
	}
	if err := common.Unmarshal(raw, &config); err != nil {
		return err
	}
	families := config.Families
	if families == nil {
		return fmt.Errorf("missing route families")
	}
	roots := make(map[string]string)
	for root, aliases := range families {
		members := append([]string{root}, aliases...)
		for _, name := range members {
			if strings.TrimSpace(name) == "" || name != strings.TrimSpace(name) || roots[name] != "" {
				return fmt.Errorf("invalid or duplicate route model %q", name)
			}
			roots[name] = root
		}
		families[root] = members
	}
	for name, rule := range config.Constraints {
		if roots[name] == "" || roots[name] == name {
			return fmt.Errorf("expected route alias for %q", name)
		}
		switch rule {
		case "standard_image", "text_video", "long_video", "min_five_seconds":
		default:
			return fmt.Errorf("unknown route constraint %q", rule)
		}
	}
	routeFamilies, routeRoots, routeConstraints = families, roots, config.Constraints
	return nil
}

func RouteFamily(name string) []string {
	return routeFamilies[name]
}

func RouteRoot(name string) string {
	return routeRoots[name]
}

func RouteConstraint(name string) string {
	return routeConstraints[name]
}
