package controller

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

const clientV1MaxAbilityArchiveBytes = 50 << 20

var (
	clientV1AbilityTypes = []string{"skill", "mcp", "plugin", "bundle"}
	clientV1SafeSegment  = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)
)

func formatClientV1Ability(row model.ClientAbility) gin.H {
	categoryI18n := map[string]string{}
	if row.CategoryI18nJSON != "" {
		_ = common.UnmarshalJsonStr(row.CategoryI18nJSON, &categoryI18n)
	}
	tags := []string{}
	if row.TagsJSON != "" {
		_ = common.UnmarshalJsonStr(row.TagsJSON, &tags)
	}
	config := map[string]any{}
	if row.ConfigJSON != "" {
		_ = common.UnmarshalJsonStr(row.ConfigJSON, &config)
	}
	detail := map[string]any{}
	if row.DetailJSON != "" {
		_ = common.UnmarshalJsonStr(row.DetailJSON, &detail)
	}
	updatedAt := time.Unix(row.UpdatedAt, 0).UTC().Format(time.RFC3339)
	if row.UpdatedAt <= 0 {
		updatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	result := gin.H{
		"slug":           row.Slug,
		"type":           row.Type,
		"name":           row.Name,
		"description":    row.Description,
		"license":        row.License,
		"version":        row.Version,
		"author":         row.Author,
		"icon":           row.Icon,
		"category":       row.Category,
		"tags":           tags,
		"sha256":         row.SHA256,
		"download_count": row.DownloadCount,
		"config":         config,
		"detail":         detail,
		"updated_at":     updatedAt,
	}
	if len(categoryI18n) > 0 {
		result["category_i18n"] = categoryI18n
	}
	return result
}

func ClientV1ListMarketAbilities(c *gin.Context) {
	rows, err := model.ListPublishedClientAbilities()
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, err.Error())
		return
	}
	list := make([]gin.H, 0, len(rows))
	for _, row := range rows {
		list = append(list, formatClientV1Ability(row))
	}
	clientV1OK(c, list)
}

func ClientV1GetAbilityInfo(c *gin.Context) {
	abilityType := c.Param("type")
	slug := c.Param("slug")
	if !slices.Contains(clientV1AbilityTypes, abilityType) {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid ability type")
		return
	}
	row, err := model.GetClientAbility(abilityType, slug)
	if err != nil {
		clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "ability not found")
		return
	}
	clientV1OK(c, formatClientV1Ability(*row))
}

func ClientV1DownloadAbility(c *gin.Context) {
	abilityType := c.Param("type")
	slug := c.Param("slug")
	if !slices.Contains(clientV1AbilityTypes, abilityType) {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid ability type")
		return
	}
	row, err := model.GetClientAbility(abilityType, slug)
	if err != nil || row.FilePath == "" {
		clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "ability archive not found")
		return
	}
	data, err := os.ReadFile(row.FilePath)
	if err != nil {
		clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "ability archive unavailable")
		return
	}
	_ = model.IncrementClientAbilityDownload(abilityType, slug)
	safeSlug := clientV1SafeSegment.ReplaceAllString(row.Slug, "_")
	safeVersion := clientV1SafeSegment.ReplaceAllString(row.Version, "_")
	c.Header("Content-Disposition", `attachment; filename="`+safeSlug+"-"+safeVersion+`.zip"`)
	c.Header("X-Content-Type-Options", "nosniff")
	if row.SHA256 != "" {
		c.Header("X-Content-SHA256", row.SHA256)
	}
	c.Data(http.StatusOK, "application/zip", data)
}

type clientV1UpsertAbilityRequest struct {
	Slug          string            `json:"slug"`
	Type          string            `json:"type"`
	Name          string            `json:"name"`
	Description   string            `json:"description"`
	License       string            `json:"license"`
	Version       string            `json:"version"`
	Author        string            `json:"author"`
	Icon          string            `json:"icon"`
	Category      string            `json:"category"`
	CategoryI18n  map[string]string `json:"category_i18n"`
	Tags          []string          `json:"tags"`
	Config        map[string]any    `json:"config"`
	Detail        map[string]any    `json:"detail"`
	Published     *int              `json:"published"`
	ArchiveBase64 string            `json:"archive_base64"`
}

func ClientV1AdminListAbilities(c *gin.Context) {
	rows, err := model.ListAllClientAbilities()
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, err.Error())
		return
	}
	list := make([]gin.H, 0, len(rows))
	for _, row := range rows {
		item := formatClientV1Ability(row)
		item["published"] = row.Published == 1
		list = append(list, item)
	}
	clientV1OK(c, list)
}

func ClientV1AdminDeleteAbility(c *gin.Context) {
	abilityType := c.Param("type")
	slug := c.Param("slug")
	if !slices.Contains(clientV1AbilityTypes, abilityType) || strings.TrimSpace(slug) == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid ability type or slug")
		return
	}
	if existing, err := model.GetClientAbilityAny(abilityType, slug); err == nil && existing.FilePath != "" {
		_ = os.Remove(existing.FilePath)
	}
	if err := model.DeleteClientAbility(abilityType, slug); err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, err.Error())
		return
	}
	clientV1OK(c, gin.H{"deleted": true})
}

func ClientV1AdminUpsertAbility(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 70<<20)
	var req clientV1UpsertAbilityRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			clientV1Fail(c, http.StatusRequestEntityTooLarge, clientV1ErrBadRequest, "request body exceeds size limit")
			return
		}
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	req.Slug = strings.TrimSpace(req.Slug)
	req.Name = strings.TrimSpace(req.Name)
	req.Version = strings.TrimSpace(req.Version)
	if !slices.Contains(clientV1AbilityTypes, req.Type) || req.Slug == "" || req.Name == "" || req.Version == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "type, slug, name, and version are required")
		return
	}

	var filePath string
	var hash string
	if strings.TrimSpace(req.ArchiveBase64) != "" {
		trimmedArchive := strings.TrimSpace(req.ArchiveBase64)
		if base64.StdEncoding.DecodedLen(len(trimmedArchive)) > clientV1MaxAbilityArchiveBytes {
			clientV1Fail(c, http.StatusRequestEntityTooLarge, clientV1ErrBadRequest, "ability archive exceeds 50 MiB limit")
			return
		}
		bytes, err := base64.StdEncoding.DecodeString(trimmedArchive)
		if err != nil {
			clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid archive_base64")
			return
		}
		if len(bytes) > clientV1MaxAbilityArchiveBytes {
			clientV1Fail(c, http.StatusRequestEntityTooLarge, clientV1ErrBadRequest, "ability archive exceeds 50 MiB limit")
			return
		}
		storageDir := strings.TrimSpace(os.Getenv("CLIENT_V1_ABILITIES_DIR"))
		if storageDir == "" {
			storageDir = filepath.Join("data", "client-abilities")
		}
		if err := os.MkdirAll(storageDir, 0o755); err != nil {
			clientV1Fail(c, http.StatusInternalServerError, 50000, err.Error())
			return
		}
		fileName := req.Type + "-" + clientV1SafeSegment.ReplaceAllString(req.Slug, "_") + "-" + clientV1SafeSegment.ReplaceAllString(req.Version, "_") + ".zip"
		filePath = filepath.Join(storageDir, fileName)
		if err := os.WriteFile(filePath, bytes, 0o644); err != nil {
			clientV1Fail(c, http.StatusInternalServerError, 50000, err.Error())
			return
		}
		sum := sha256.Sum256(bytes)
		hash = hex.EncodeToString(sum[:])
	}

	categoryI18nJSON, _ := common.Marshal(req.CategoryI18n)
	tagsJSON, _ := common.Marshal(req.Tags)
	configJSON, _ := common.Marshal(req.Config)
	detailJSON, _ := common.Marshal(req.Detail)
	license := req.License
	if license == "" {
		license = "Apache-2.0"
	}
	author := req.Author
	if author == "" {
		author = "MouliMouli"
	}

	published := 1
	if req.Published != nil {
		if *req.Published == 0 {
			published = 0
		} else {
			published = 1
		}
	}
	if existing, err := model.GetClientAbilityAny(req.Type, req.Slug); err == nil {
		if filePath == "" {
			filePath = existing.FilePath
			hash = existing.SHA256
		}
	}

	item := &model.ClientAbility{
		Slug:             req.Slug,
		Type:             req.Type,
		Name:             req.Name,
		Description:      req.Description,
		License:          license,
		Version:          req.Version,
		Author:           author,
		Icon:             req.Icon,
		Category:         req.Category,
		CategoryI18nJSON: string(categoryI18nJSON),
		TagsJSON:         string(tagsJSON),
		SHA256:           hash,
		ConfigJSON:       string(configJSON),
		DetailJSON:       string(detailJSON),
		FilePath:         filePath,
		Published:        published,
		UpdatedAt:        common.GetTimestamp(),
	}
	if err := model.UpsertClientAbility(item); err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, err.Error())
		return
	}
	saved, err := model.GetClientAbilityAny(req.Type, req.Slug)
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, err.Error())
		return
	}
	resp := formatClientV1Ability(*saved)
	resp["published"] = saved.Published == 1
	clientV1OK(c, resp)
}
