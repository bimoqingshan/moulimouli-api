package controller

import (
	"github.com/QuantumNous/new-api/common"
	"net/url"
	"strings"
	"time"
)

type catalogPromotion struct {
	Campaigns []struct {
		Title     string    `json:"title"`
		Body      string    `json:"body"`
		Cover     string    `json:"cover,omitempty"`
		Action    string    `json:"action"`
		Target    string    `json:"target"`
		Audience  string    `json:"audience"`
		Frequency string    `json:"frequency"`
		Start     time.Time `json:"start"`
		End       time.Time `json:"end"`
	} `json:"campaigns"`
	References []struct {
		Model  string   `json:"model"`
		Source string   `json:"source"`
		Date   string   `json:"date"`
		Input  *float64 `json:"input"`
		Output *float64 `json:"output"`
		Cache  *float64 `json:"cache,omitempty"`
	} `json:"references"`
}

func publicCatalogURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

func parseCatalogPromotion(raw string) (catalogPromotion, bool) {
	var config catalogPromotion
	if raw == "" {
		return config, true
	}
	if len(raw) > 131072 || common.UnmarshalJsonStr(raw, &config) != nil || config.Campaigns == nil || config.References == nil {
		return catalogPromotion{}, false
	}
	for _, c := range config.Campaigns {
		if strings.TrimSpace(c.Title) == "" || strings.TrimSpace(c.Body) == "" || strings.TrimSpace(c.Action) == "" || c.Start.IsZero() || !c.End.After(c.Start) || (c.Cover != "" && !publicCatalogURL(c.Cover)) {
			return catalogPromotion{}, false
		}
		switch c.Audience {
		case "all", "guest", "member", "new":
		default:
			return catalogPromotion{}, false
		}
		switch c.Frequency {
		case "daily", "once", "manual":
		default:
			return catalogPromotion{}, false
		}
		u, err := url.Parse(c.Target)
		if err != nil || u.IsAbs() || u.Host != "" {
			return catalogPromotion{}, false
		}
		switch u.Path {
		case "/pricing", "/wallet", "/docs", "/playground", "/sign-up", "/dashboard", "/keys":
		default:
			return catalogPromotion{}, false
		}
	}
	seen := map[string]bool{}
	for _, r := range config.References {
		_, err := time.Parse(time.DateOnly, r.Date)
		if err != nil || !publicCatalogURL(r.Source) || strings.TrimSpace(r.Model) == "" || seen[r.Model] || r.Input == nil || r.Output == nil || *r.Input < 0 || *r.Output < 0 || (r.Cache != nil && *r.Cache < 0) {
			return catalogPromotion{}, false
		}
		seen[r.Model] = true
	}
	return config, true
}
