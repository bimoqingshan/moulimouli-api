package controller

import (
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
)

func TestCatalogPromotion(t *testing.T) {
	raw := `{"campaigns":[{"title":"Offer","body":"Details","action":"Go","target":"/pricing?search=a","start":"2026-01-01T00:00:00Z","end":"2027-01-01T00:00:00Z","frequency":"daily","audience":"all"}],"references":[{"model":"alpha","input":0,"output":2,"source":"https://example.com/pricing","date":"2026-01-01"}]}`
	config, ok := parseCatalogPromotion(raw)
	require.True(t, ok)
	require.Len(t, config.References, 1)
	assert.Zero(t, *config.References[0].Input)
	for from, to := range map[string]string{"/pricing?search=a": "//example.org/pricing", "https://": "http://", "2027-": "2025-", "daily": "always", "all": "anyone", `"output":2`: `"output":-1`} {
		_, ok := parseCatalogPromotion(strings.Replace(raw, from, to, 1))
		assert.False(t, ok, from)
	}
}
