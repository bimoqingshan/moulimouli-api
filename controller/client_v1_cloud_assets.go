package controller

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/requestplugin"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	maxCloudAssetBytes        = 30 * 1024 * 1024
	cloudAssetTicketTTL       = 15 * time.Minute
	defaultCloudAssetDir      = "./data/client-v1-assets"
	cloudAssetTicketExpiresIn = 900
)

var (
	cloudAssetFallbackSecretOnce sync.Once
	cloudAssetFallbackSecret     string
)

func cloudAssetTicketSecret() string {
	if s := strings.TrimSpace(os.Getenv("CLIENT_V1_ASSET_TICKET_SECRET")); s != "" {
		return s
	}
	if s := strings.TrimSpace(common.SessionSecret); s != "" {
		return s
	}
	cloudAssetFallbackSecretOnce.Do(func() {
		buf := make([]byte, 32)
		_, _ = rand.Read(buf)
		cloudAssetFallbackSecret = hex.EncodeToString(buf)
	})
	return cloudAssetFallbackSecret
}

func clientV1AssetRootDir() string {
	if dir := strings.TrimSpace(os.Getenv("CLIENT_V1_ASSET_DIR")); dir != "" {
		return dir
	}
	return defaultCloudAssetDir
}

func sanitizeAssetID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func sanitizeAssetKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "image", "video", "html", "slides", "svg", "chart", "pptx", "docx", "xlsx", "pdf", "file":
		return strings.ToLower(strings.TrimSpace(kind))
	default:
		return "file"
	}
}

func sanitizeAssetName(name, fallback string) string {
	base := filepath.Base(strings.TrimSpace(name))
	if base == "" || base == "." || base == "/" || base == ".." {
		return fallback
	}
	if len(base) > 180 {
		base = base[len(base)-180:]
	}
	return base
}

func resolveSafeAssetFilePath(rootDir string, userID int, assetID string) (string, error) {
	if !sanitizeAssetID(assetID) {
		return "", errors.New("invalid asset id")
	}
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return "", err
	}
	target := filepath.Join(absRoot, strconv.Itoa(userID), assetID)
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", errors.New("asset path escapes root directory")
	}
	return absTarget, nil
}

func signClientV1AssetTicket(userID int, assetID string, expUnix int64) string {
	payload := fmt.Sprintf("%s:%d:%d", assetID, userID, expUnix)
	mac := hmac.New(sha256.New, []byte(cloudAssetTicketSecret()))
	_, _ = mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + sig
}

func verifyClientV1AssetTicket(ticket, expectedAssetID string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(ticket), ".")
	if len(parts) != 2 {
		return 0, false
	}
	rawPayload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return 0, false
	}
	mac := hmac.New(sha256.New, []byte(cloudAssetTicketSecret()))
	_, _ = mac.Write(rawPayload)
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[1]), []byte(expectedSig)) {
		return 0, false
	}
	fields := strings.Split(string(rawPayload), ":")
	if len(fields) != 3 {
		return 0, false
	}
	if fields[0] != expectedAssetID {
		return 0, false
	}
	userID, err := strconv.Atoi(fields[1])
	if err != nil || userID <= 0 {
		return 0, false
	}
	expUnix, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil || time.Now().Unix() > expUnix {
		return 0, false
	}
	return userID, true
}

// BuildClientV1CloudAssetURL builds a signed URL valid for 15 minutes so native
// media players (AVPlayer / VideoView / AsyncImage) can stream with HTTP Range.
func BuildClientV1CloudAssetURL(origin string, userID int, assetID string) string {
	if !sanitizeAssetID(assetID) || userID <= 0 {
		return ""
	}
	exp := time.Now().Add(cloudAssetTicketTTL).Unix()
	ticket := signClientV1AssetTicket(userID, assetID, exp)
	path := fmt.Sprintf("/api/v1/cloud-assets/%s/content?ticket=%s", url.PathEscape(assetID), url.QueryEscape(ticket))
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	if origin == "" {
		return path
	}
	return origin + path
}

func saveClientV1CloudAsset(
	userID int,
	conversationID string,
	kind string,
	name string,
	mimeType string,
	data []byte,
	meta map[string]any,
) (*model.ClientCloudAsset, error) {
	if userID <= 0 {
		return nil, errors.New("invalid user id")
	}
	if len(data) == 0 {
		return nil, errors.New("asset content is empty")
	}
	if len(data) > maxCloudAssetBytes {
		return nil, errors.New("asset exceeds maximum size of 30MB")
	}
	assetID := model.NewClientCloudID("casset")
	safeKind := sanitizeAssetKind(kind)
	safeMime := strings.TrimSpace(mimeType)
	if safeMime == "" {
		safeMime = http.DetectContentType(data)
	}
	ext := extensionForMime(safeMime)
	fallbackName := safeKind + ext
	safeName := sanitizeAssetName(name, fallbackName)
	metaJSON := ""
	if len(meta) > 0 {
		if encoded, err := json.Marshal(meta); err == nil {
			metaJSON = string(encoded)
		}
	}

	s3Cfg := service.LoadClientV1S3ConfigFromEnv()
	var storagePath string
	var cleanupLocal string
	if s3Cfg.IsConfigured() {
		s3Client := service.NewClientV1S3Client(s3Cfg)
		objectKey := s3Client.BuildObjectKey(userID, assetID, ext)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if err := s3Client.PutObject(ctx, objectKey, safeMime, data); err != nil {
			return nil, err
		}
		storagePath = "s3:" + objectKey
	} else {
		rootDir := clientV1AssetRootDir()
		fullPath, err := resolveSafeAssetFilePath(rootDir, userID, assetID)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o700); err != nil {
			return nil, err
		}
		if err := os.WriteFile(fullPath, data, 0o600); err != nil {
			return nil, err
		}
		storagePath = filepath.Join(strconv.Itoa(userID), assetID)
		cleanupLocal = fullPath
	}

	asset := &model.ClientCloudAsset{
		Id:             assetID,
		UserId:         userID,
		ConversationId: strings.TrimSpace(conversationID),
		Kind:           safeKind,
		Name:           safeName,
		MimeType:       safeMime,
		SizeBytes:      int64(len(data)),
		StoragePath:    storagePath,
		MetadataJson:   metaJSON,
		CreatedAt:      time.Now().UnixMilli(),
	}
	if err := model.CreateClientCloudAsset(asset); err != nil {
		if cleanupLocal != "" {
			_ = os.Remove(cleanupLocal)
		}
		return nil, err
	}
	return asset, nil
}

func extensionForMime(mimeType string) string {
	mediaType, _, _ := mime.ParseMediaType(mimeType)
	switch strings.ToLower(mediaType) {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "video/mp4":
		return ".mp4"
	case "video/webm":
		return ".webm"
	case "text/html":
		return ".html"
	case "image/svg+xml":
		return ".svg"
	case "application/json":
		return ".json"
	case "application/pdf":
		return ".pdf"
	case "application/vnd.openxmlformats-officedocument.presentationml.presentation":
		return ".pptx"
	case "application/vnd.openxmlformats-officedocument.wordprocessingml.document":
		return ".docx"
	case "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":
		return ".xlsx"
	case "text/plain":
		return ".txt"
	default:
		return ".bin"
	}
}

func decodeDataURLOrBase64(dataURL, dataBase64 string) ([]byte, string, error) {
	raw := strings.TrimSpace(dataURL)
	detectedMime := ""
	if raw != "" {
		if strings.HasPrefix(raw, "data:") {
			comma := strings.Index(raw, ",")
			if comma < 0 {
				return nil, "", errors.New("invalid data_url")
			}
			header := raw[5:comma]
			if semi := strings.Index(header, ";"); semi >= 0 {
				detectedMime = strings.TrimSpace(header[:semi])
			} else {
				detectedMime = strings.TrimSpace(header)
			}
			payload := raw[comma+1:]
			if strings.Contains(header, ";base64") {
				decoded, err := base64.StdEncoding.DecodeString(payload)
				if err != nil {
					return nil, "", errors.New("invalid base64 data_url")
				}
				return decoded, detectedMime, nil
			}
			unescaped, err := url.PathUnescape(payload)
			if err != nil {
				return nil, "", errors.New("invalid text data_url")
			}
			return []byte(unescaped), detectedMime, nil
		}
		return nil, "", errors.New("data_url must start with data:")
	}
	b64 := strings.TrimSpace(dataBase64)
	if b64 == "" {
		return nil, "", nil
	}
	decoded, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, "", errors.New("invalid data_base64")
	}
	return decoded, "", nil
}

// ClientV1CloudAssetCreate handles POST /api/v1/cloud-assets.
func ClientV1CloudAssetCreate(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	var (
		conversationID string
		kind           string
		name           string
		mimeType       string
		data           []byte
		extractText    bool
	)

	contentType := strings.ToLower(c.GetHeader("Content-Type"))
	if strings.HasPrefix(contentType, "multipart/form-data") {
		extractText = c.PostForm("extract_text") == "true"
		conversationID = c.PostForm("conversation_id")
		kind = c.PostForm("kind")
		name = c.PostForm("name")
		mimeType = c.PostForm("mime_type")
		fileHeader, err := c.FormFile("file")
		if err != nil {
			clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "file field is required")
			return
		}
		if fileHeader.Size > maxCloudAssetBytes {
			clientV1Fail(c, http.StatusRequestEntityTooLarge, clientV1ErrBadRequest, "asset exceeds 30MB limit")
			return
		}
		f, err := fileHeader.Open()
		if err != nil {
			clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to read uploaded file")
			return
		}
		defer f.Close()
		buf, err := io.ReadAll(io.LimitReader(f, maxCloudAssetBytes+1))
		if err != nil {
			clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to read uploaded file")
			return
		}
		if len(buf) > maxCloudAssetBytes {
			clientV1Fail(c, http.StatusRequestEntityTooLarge, clientV1ErrBadRequest, "asset exceeds 30MB limit")
			return
		}
		data = buf
		if name == "" {
			name = fileHeader.Filename
		}
		if mimeType == "" {
			mimeType = fileHeader.Header.Get("Content-Type")
		}
	} else {
		var req struct {
			ConversationID string `json:"conversation_id"`
			Kind           string `json:"kind"`
			Name           string `json:"name"`
			MimeType       string `json:"mime_type"`
			DataBase64     string `json:"data_base64"`
			DataURL        string `json:"data_url"`
			TextContent    string `json:"text_content"`
			ExtractText    bool   `json:"extract_text"`
		}
		if err := common.DecodeJson(c.Request.Body, &req); err != nil {
			clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
			return
		}
		extractText = req.ExtractText
		conversationID = req.ConversationID
		kind = req.Kind
		name = req.Name
		mimeType = req.MimeType
		if req.DataURL != "" || req.DataBase64 != "" {
			decoded, detectedMime, err := decodeDataURLOrBase64(req.DataURL, req.DataBase64)
			if err != nil {
				clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, err.Error())
				return
			}
			data = decoded
			if mimeType == "" {
				mimeType = detectedMime
			}
		} else if req.TextContent != "" {
			data = []byte(req.TextContent)
			if mimeType == "" {
				mimeType = "text/plain; charset=utf-8"
			}
		}
	}

	if len(data) == 0 {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "asset content is required")
		return
	}
	asset, err := saveClientV1CloudAsset(userID, conversationID, kind, name, mimeType, data, nil)
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, err.Error())
		return
	}
	origin := resolveClientV1Origin(c)
	response := gin.H{
		"id":         asset.Id,
		"kind":       asset.Kind,
		"name":       asset.Name,
		"mime_type":  asset.MimeType,
		"size_bytes": asset.SizeBytes,
		"asset_url":  BuildClientV1CloudAssetURL(origin, userID, asset.Id),
		"expires_in": cloudAssetTicketExpiresIn,
	}
	if extractText && asset.Kind == "file" {
		text, status := requestplugin.ClientV1DocumentText(c.Request.Context(), asset.Name, asset.MimeType, data)
		response["text_status"] = status
		if text != "" {
			response["text_content"] = text
		}
	}
	clientV1OK(c, response)
}

// ClientV1CloudAssetTicket handles POST /api/v1/cloud-assets/:id/ticket.
func ClientV1CloudAssetTicket(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	assetID := strings.TrimSpace(c.Param("id"))
	if !sanitizeAssetID(assetID) {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid asset id")
		return
	}
	if _, err := model.GetClientCloudAssetForUser(userID, assetID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "asset not found")
			return
		}
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to load asset")
		return
	}
	origin := resolveClientV1Origin(c)
	clientV1OK(c, gin.H{
		"asset_url":  BuildClientV1CloudAssetURL(origin, userID, assetID),
		"expires_in": cloudAssetTicketExpiresIn,
	})
}

// ClientV1CloudAssetContent handles GET /api/v1/cloud-assets/:id/content.
// Accepts either Authorization: Bearer <jwt> or ?ticket=<hmac>.
func ClientV1CloudAssetContent(c *gin.Context) {
	assetID := strings.TrimSpace(c.Param("id"))
	if !sanitizeAssetID(assetID) {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid asset id")
		return
	}
	var userID int
	if bearer := clientV1BearerToken(c); bearer != "" {
		_, user, ok := clientV1AuthenticateJWT(bearer)
		if !ok {
			clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "unauthorized")
			return
		}
		userID = user.Id
	} else if ticket := strings.TrimSpace(c.Query("ticket")); ticket != "" {
		uid, ok := verifyClientV1AssetTicket(ticket, assetID)
		if !ok {
			clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "invalid or expired ticket")
			return
		}
		userID = uid
	} else {
		clientV1Fail(c, http.StatusUnauthorized, clientV1ErrUnauthorized, "unauthorized")
		return
	}

	asset, err := model.GetClientCloudAssetForUser(userID, assetID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "asset not found")
			return
		}
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to load asset")
		return
	}

	if strings.HasPrefix(asset.StoragePath, "s3:") {
		objectKey := strings.TrimPrefix(asset.StoragePath, "s3:")
		s3Cfg := service.LoadClientV1S3ConfigFromEnv()
		if !s3Cfg.IsConfigured() {
			clientV1Fail(c, http.StatusInternalServerError, 50000, "S3 storage is not configured")
			return
		}
		s3Client := service.NewClientV1S3Client(s3Cfg)
		if s3Cfg.PresignRedirect {
			presigned, err := s3Client.PresignGetURL(objectKey, cloudAssetTicketTTL)
			if err != nil {
				clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to presign asset url")
				return
			}
			c.Redirect(http.StatusFound, presigned)
			return
		}
		resp, err := s3Client.GetObject(c.Request.Context(), objectKey, c.GetHeader("Range"))
		if err != nil {
			clientV1Fail(c, http.StatusBadGateway, 50200, "failed to fetch asset from object storage")
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
			clientV1Fail(c, resp.StatusCode, resp.StatusCode, "object storage returned an error")
			return
		}
		contentType := strings.TrimSpace(asset.MimeType)
		if contentType == "" {
			contentType = resp.Header.Get("Content-Type")
		}
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		c.Header("Content-Type", contentType)
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Cache-Control", "private, max-age=300")
		c.Header("Accept-Ranges", "bytes")
		c.Header("Content-Disposition", fmt.Sprintf("inline; filename=%q", sanitizeAssetName(asset.Name, asset.Id)))
		if cl := resp.Header.Get("Content-Length"); cl != "" {
			c.Header("Content-Length", cl)
		}
		if cr := resp.Header.Get("Content-Range"); cr != "" {
			c.Header("Content-Range", cr)
		}
		c.Status(resp.StatusCode)
		_, _ = io.Copy(c.Writer, resp.Body)
		return
	}

	fullPath, err := resolveSafeAssetFilePath(clientV1AssetRootDir(), userID, asset.Id)
	if err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid asset path")
		return
	}
	f, err := os.Open(fullPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "asset file missing")
			return
		}
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to open asset file")
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to stat asset file")
		return
	}

	contentType := strings.TrimSpace(asset.MimeType)
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	c.Header("Content-Type", contentType)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, max-age=300")
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=%q", sanitizeAssetName(asset.Name, asset.Id)))
	http.ServeContent(c.Writer, c.Request, asset.Name, info.ModTime(), f)
}

const (
	maxResourceInlineDataURLBytes = 1_000_000
	maxResourceTextContentChars   = 32_768
)

var (
	resourceImageExts = map[string]struct{}{
		"png": {}, "jpg": {}, "jpeg": {}, "webp": {}, "gif": {},
		"heic": {}, "heif": {}, "svg": {}, "bmp": {}, "ico": {}, "tif": {}, "tiff": {},
	}
	resourceVideoExts = map[string]struct{}{
		"mp4": {}, "m4v": {}, "mov": {}, "webm": {},
	}
	resourceDocumentExts = map[string]struct{}{
		"pdf": {}, "ppt": {}, "pptx": {}, "key": {},
		"doc": {}, "docx": {}, "pages": {},
		"xls": {}, "xlsx": {}, "numbers": {},
		"csv": {}, "tsv": {}, "md": {}, "markdown": {}, "mdx": {},
		"html": {}, "htm": {}, "xhtml": {}, "rtf": {},
	}
	resourceCodeExts = map[string]struct{}{
		"txt": {}, "log": {}, "json": {}, "xml": {}, "yaml": {}, "yml": {}, "toml": {},
		"ts": {}, "tsx": {}, "js": {}, "jsx": {}, "py": {}, "go": {}, "swift": {}, "kt": {},
		"java": {}, "rs": {}, "c": {}, "cpp": {}, "h": {}, "cs": {}, "rb": {}, "php": {},
		"sh": {}, "bash": {}, "zsh": {}, "sql": {}, "css": {}, "scss": {}, "vue": {},
		"svelte": {}, "ini": {}, "conf": {},
	}
)

func classifyCloudResourceCategory(kind, name, mimeType string) string {
	normKind := strings.ToLower(strings.TrimSpace(kind))
	normMime := strings.ToLower(strings.TrimSpace(mimeType))
	if semi := strings.Index(normMime, ";"); semi >= 0 {
		normMime = strings.TrimSpace(normMime[:semi])
	}
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(strings.TrimSpace(name))), ".")

	if normKind == "image" || strings.HasPrefix(normMime, "image/") {
		return "image"
	}
	if _, ok := resourceImageExts[ext]; ok {
		return "image"
	}
	if normKind == "video" || strings.HasPrefix(normMime, "video/") {
		return "video"
	}
	if _, ok := resourceVideoExts[ext]; ok {
		return "video"
	}
	switch normKind {
	case "html", "slides", "chart", "pptx", "docx", "xlsx", "pdf":
		return "document"
	}
	if _, ok := resourceDocumentExts[ext]; ok {
		return "document"
	}
	switch normMime {
	case "application/pdf", "text/html", "application/xhtml+xml", "text/markdown", "text/csv", "text/tab-separated-values", "application/rtf":
		return "document"
	}
	if strings.Contains(normMime, "wordprocessingml") || strings.Contains(normMime, "presentationml") || strings.Contains(normMime, "spreadsheetml") || normMime == "application/msword" || normMime == "application/vnd.ms-excel" || normMime == "application/vnd.ms-powerpoint" {
		return "document"
	}
	if _, ok := resourceCodeExts[ext]; ok {
		return "code"
	}
	if strings.HasPrefix(normMime, "text/") || normMime == "application/json" || normMime == "application/xml" || normMime == "application/javascript" {
		return "code"
	}
	return "other"
}

type clientV1CloudResourceView struct {
	Id                string `json:"id"`
	ConversationId    string `json:"conversation_id"`
	ConversationTitle string `json:"conversation_title"`
	Kind              string `json:"kind"`
	Category          string `json:"category"`
	Name              string `json:"name"`
	Title             string `json:"title,omitempty"`
	MimeType          string `json:"mime_type"`
	SizeBytes         int64  `json:"size_bytes"`
	AssetURL          string `json:"asset_url,omitempty"`
	PreviewURL        string `json:"preview_url,omitempty"`
	DataURL           string `json:"data_url,omitempty"`
	TextContent       string `json:"text_content,omitempty"`
	PageCount         int    `json:"page_count,omitempty"`
	DurationSeconds   int    `json:"duration_seconds,omitempty"`
	CreatedAt         int64  `json:"created_at"`
	Deletable         bool   `json:"deletable"`
}

func estimateInlineAttachmentSize(att clientV1CloudAttachment) int64 {
	if att.SizeBytes > 0 {
		return att.SizeBytes
	}
	if att.TextContent != "" {
		return int64(len(att.TextContent))
	}
	if strings.HasPrefix(att.DataURL, "data:") {
		if comma := strings.Index(att.DataURL, ","); comma >= 0 {
			payload := att.DataURL[comma+1:]
			if strings.Contains(att.DataURL[:comma], ";base64") {
				return int64(len(payload) * 3 / 4)
			}
			return int64(len(payload))
		}
	}
	return 0
}

// ClientV1CloudAssetList handles GET /api/v1/cloud-assets.
func ClientV1CloudAssetList(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	convFilter := strings.TrimSpace(c.Query("conversation_id"))
	categoryFilter := strings.ToLower(strings.TrimSpace(c.Query("category")))
	if categoryFilter == "" {
		categoryFilter = "all"
	}
	query := strings.ToLower(strings.TrimSpace(c.Query("q")))
	limit, _ := strconv.Atoi(c.Query("limit"))
	if limit <= 0 {
		limit = 100
	}
	if limit > 200 {
		limit = 200
	}
	offset, _ := strconv.Atoi(c.Query("offset"))
	if offset < 0 {
		offset = 0
	}

	assetRows, err := model.ListClientCloudAssetsForUser(userID, convFilter, 200, 0)
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to list cloud assets")
		return
	}
	referenced, err := model.ReferencedClientCloudAssets(userID, assetRows)
	if err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	msgRows, err := model.ListClientCloudMessagesWithAttachments(userID, convFilter, 200)
	if err != nil {
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to list cloud message attachments")
		return
	}

	convIDs := make([]string, 0, len(assetRows)+len(msgRows))
	for _, a := range assetRows {
		convIDs = append(convIDs, a.ConversationId)
	}
	for _, m := range msgRows {
		convIDs = append(convIDs, m.ConversationId)
	}
	convTitles, _ := model.GetClientCloudConversationTitles(userID, convIDs)

	origin := resolveClientV1Origin(c)
	items := make([]clientV1CloudResourceView, 0, len(assetRows)+len(msgRows))
	indexByAssetID := make(map[string]int, len(assetRows))

	for _, a := range assetRows {
		var meta map[string]any
		if strings.TrimSpace(a.MetadataJson) != "" {
			_ = json.Unmarshal([]byte(a.MetadataJson), &meta)
		}
		title := ""
		previewURL := ""
		pageCount := 0
		durationSeconds := 0
		if meta != nil {
			if s, ok := meta["title"].(string); ok {
				title = strings.TrimSpace(s)
			}
			if s, ok := meta["preview_asset_id"].(string); ok && sanitizeAssetID(strings.TrimSpace(s)) {
				previewURL = BuildClientV1CloudAssetURL(origin, userID, strings.TrimSpace(s))
			}
			if v, ok := meta["page_count"].(float64); ok && v > 0 {
				pageCount = int(v)
			}
			if v, ok := meta["duration_seconds"].(float64); ok && v > 0 {
				durationSeconds = int(v)
			}
		}
		view := clientV1CloudResourceView{
			Id:                a.Id,
			ConversationId:    a.ConversationId,
			ConversationTitle: convTitles[a.ConversationId],
			Kind:              a.Kind,
			Category:          classifyCloudResourceCategory(a.Kind, a.Name, a.MimeType),
			Name:              a.Name,
			Title:             title,
			MimeType:          a.MimeType,
			SizeBytes:         a.SizeBytes,
			AssetURL:          BuildClientV1CloudAssetURL(origin, userID, a.Id),
			PreviewURL:        previewURL,
			PageCount:         pageCount,
			DurationSeconds:   durationSeconds,
			CreatedAt:         a.CreatedAt,
			Deletable:         !referenced[a.Id],
		}
		indexByAssetID[a.Id] = len(items)
		items = append(items, view)
	}

	for _, m := range msgRows {
		if strings.TrimSpace(m.AttachmentsJson) == "" {
			continue
		}
		var parsed []clientV1CloudAttachment
		if err := json.Unmarshal([]byte(m.AttachmentsJson), &parsed); err != nil {
			continue
		}
		for idx, att := range parsed {
			aid := strings.TrimSpace(att.AssetID)
			if aid != "" {
				if existingIdx, ok := indexByAssetID[aid]; ok {
					existing := &items[existingIdx]
					if existing.Title == "" && strings.TrimSpace(att.Title) != "" {
						existing.Title = strings.TrimSpace(att.Title)
					}
					if existing.PageCount == 0 && att.PageCount > 0 {
						existing.PageCount = att.PageCount
					}
					if existing.DurationSeconds == 0 && att.DurationSeconds > 0 {
						existing.DurationSeconds = att.DurationSeconds
					}
					if existing.PreviewURL == "" && sanitizeAssetID(strings.TrimSpace(att.PreviewAssetID)) {
						existing.PreviewURL = BuildClientV1CloudAssetURL(origin, userID, strings.TrimSpace(att.PreviewAssetID))
					}
					continue
				}
			}
			// Skip message references pointing to deleted assets.
			if aid != "" {
				continue
			}
			name := strings.TrimSpace(att.Name)
			if name == "" {
				name = sanitizeAssetKind(att.Kind)
			}
			assetURL := ""
			dataURL := ""
			rawDataURL := strings.TrimSpace(att.DataURL)
			rawAssetURL := strings.TrimSpace(att.AssetURL)
			if rawAssetURL != "" {
				assetURL = rawAssetURL
			} else if strings.HasPrefix(rawDataURL, "http://") || strings.HasPrefix(rawDataURL, "https://") || strings.HasPrefix(rawDataURL, "/") {
				assetURL = rawDataURL
			} else if strings.HasPrefix(rawDataURL, "data:") && len(rawDataURL) <= maxResourceInlineDataURLBytes {
				dataURL = rawDataURL
			}
			textContent := att.TextContent
			if len(textContent) > maxResourceTextContentChars {
				textContent = textContent[:maxResourceTextContentChars]
			}
			if assetURL == "" && dataURL == "" && textContent == "" {
				continue
			}
			view := clientV1CloudResourceView{
				Id:                "msgatt:" + m.Id + ":" + strconv.Itoa(idx),
				ConversationId:    m.ConversationId,
				ConversationTitle: convTitles[m.ConversationId],
				Kind:              sanitizeAssetKind(att.Kind),
				Category:          classifyCloudResourceCategory(att.Kind, name, att.MimeType),
				Name:              name,
				Title:             strings.TrimSpace(att.Title),
				MimeType:          strings.TrimSpace(att.MimeType),
				SizeBytes:         estimateInlineAttachmentSize(att),
				AssetURL:          assetURL,
				DataURL:           dataURL,
				TextContent:       textContent,
				PageCount:         att.PageCount,
				DurationSeconds:   att.DurationSeconds,
				CreatedAt:         m.CreatedAt,
				Deletable:         false,
			}
			items = append(items, view)
		}
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt != items[j].CreatedAt {
			return items[i].CreatedAt > items[j].CreatedAt
		}
		return items[i].Id > items[j].Id
	})

	counts := map[string]int{
		"all":      0,
		"image":    0,
		"video":    0,
		"document": 0,
		"code":     0,
		"other":    0,
	}
	filtered := make([]clientV1CloudResourceView, 0, len(items))
	for _, item := range items {
		if query != "" {
			match := strings.Contains(strings.ToLower(item.Name), query) ||
				strings.Contains(strings.ToLower(item.Title), query) ||
				strings.Contains(strings.ToLower(item.ConversationTitle), query)
			if !match {
				continue
			}
		}
		counts["all"]++
		if _, ok := counts[item.Category]; ok {
			counts[item.Category]++
		} else {
			counts["other"]++
		}
		if categoryFilter != "all" && item.Category != categoryFilter {
			continue
		}
		filtered = append(filtered, item)
	}

	total := len(filtered)
	if offset >= total {
		filtered = []clientV1CloudResourceView{}
	} else {
		end := offset + limit
		if end > total {
			end = total
		}
		filtered = filtered[offset:end]
	}

	clientV1OK(c, gin.H{
		"assets": filtered,
		"total":  total,
		"counts": counts,
	})
}

// ClientV1CloudAssetDelete handles DELETE /api/v1/cloud-assets/:id.
func ClientV1CloudAssetDelete(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	assetID := strings.TrimSpace(c.Param("id"))
	if !sanitizeAssetID(assetID) {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid asset id")
		return
	}
	deleted, err := model.DeleteClientCloudAssetForUser(userID, assetID)
	if errors.Is(err, model.ErrCloudAssetReferenced) {
		clientV1Fail(c, http.StatusConflict, 40903, i18n.T(c, i18n.MsgCloudAssetReferenced))
		return
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "asset not found")
			return
		}
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to delete asset")
		return
	}
	if strings.HasPrefix(deleted.StoragePath, "s3:") {
		common.SysLog("cloud asset deleted from DB (S3 object cleanup pending): " + deleted.Id)
	} else if fullPath, pathErr := resolveSafeAssetFilePath(clientV1AssetRootDir(), userID, deleted.Id); pathErr == nil {
		if rmErr := os.Remove(fullPath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			common.SysLog("failed to remove deleted cloud asset file: " + rmErr.Error())
		}
	}
	clientV1OK(c, gin.H{
		"deleted": true,
		"id":      deleted.Id,
	})
}
