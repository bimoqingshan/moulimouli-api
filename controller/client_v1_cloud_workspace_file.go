package controller

import (
	"bytes"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/requestplugin"
	"github.com/gin-gonic/gin"
)

const workspaceTextLimit = 120000

type cloudFileInput struct {
	Path     *string `json:"path"`
	Content  *string `json:"content"`
	AssetID  *string `json:"asset_id"`
	Revision *int64  `json:"revision"`
}

func invalidWorkspaceFile(c *gin.Context) {
	clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, i18n.T(c, i18n.MsgCloudFileInvalid))
}

func validCloudFilePath(path string) bool {
	if len(path) > 240 || strings.Contains(path, "\\") || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return false
	}
	for _, part := range strings.Split(path, "/") {
		if part == "" || part == "." || part == ".." || len(part) > 120 || strings.TrimSpace(part) != part {
			return false
		}
	}
	return true
}

func (req cloudFileInput) valid(create bool) bool {
	if req.Path != nil && !validCloudFilePath(*req.Path) {
		return false
	}
	if req.Content != nil && (len(*req.Content) > workspaceTextLimit || strings.ContainsRune(*req.Content, 0)) {
		return false
	}
	if create {
		if req.Path == nil || req.Revision != nil {
			return false
		}
		if req.Content != nil {
			return req.AssetID == nil
		}
		return req.AssetID != nil && sanitizeAssetID(*req.AssetID)
	}
	return req.Revision != nil && *req.Revision > 0 && req.AssetID == nil && (req.Path != nil || req.Content != nil)
}

func ClientV1CloudWorkspaceFileList(c *gin.Context) {
	files, err := model.ListClientCloudWorkspaceFiles(c.GetInt(clientV1CtxUserID), c.Param("id"))
	if err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	clientV1OK(c, gin.H{"files": files})
}

func ClientV1SaveCloudWorkspaceFile(c *gin.Context) {
	userID, spaceID, fileID := c.GetInt(clientV1CtxUserID), c.Param("id"), c.Param("fid")
	var req cloudFileInput
	// Allow JSON escaping of every byte, while bounding the request before decoding.
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20))
	if err != nil || !utf8.Valid(body) || common.Unmarshal(body, &req) != nil || !req.valid(fileID == "") {
		invalidWorkspaceFile(c)
		return
	}
	var file *model.ClientCloudWorkspaceFile
	if fileID != "" {
		file, err = model.UpdateClientCloudWorkspaceFile(userID, spaceID, fileID, *req.Revision, req.Path, req.Content)
	} else if req.Content != nil {
		file, err = model.CreateClientCloudWorkspaceFile(userID, spaceID, *req.Path, *req.Content, "")
	} else {
		file, err = model.CreateClientCloudWorkspaceFile(userID, spaceID, *req.Path, "", *req.AssetID)
	}
	if err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	clientV1OK(c, file)
}

func ClientV1CloudWorkspaceFileDetail(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	file, err := model.GetClientCloudWorkspaceFile(userID, c.Param("id"), c.Param("fid"))
	if err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	if file.Kind == "text" {
		clientV1OK(c, gin.H{"file": file, "content": file.Content})
		return
	}
	asset, err := model.GetClientCloudAssetForUser(userID, file.AssetId)
	if err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	att := clientV1CloudAttachment{
		Kind: asset.Kind, Name: file.Path, MimeType: asset.MimeType,
		AssetID: asset.Id, SizeBytes: asset.SizeBytes,
		AssetURL: BuildClientV1CloudAssetURL(resolveClientV1Origin(c), userID, asset.Id),
	}
	switch asset.Kind {
	case "file", "pdf", "docx", "xlsx", "pptx", "html", "slides", "chart", "svg":
		data, _, err := readClientCloudAsset(c.Request.Context(), asset)
		if err != nil {
			clientV1Fail(c, http.StatusInternalServerError, 50000, i18n.T(c, i18n.MsgCloudFileUnavailable))
			return
		}
		mime, _, _ := strings.Cut(strings.ToLower(asset.MimeType), ";")
		if strings.HasPrefix(mime, "text/") || mime == "application/json" || mime == "image/svg+xml" {
			switch {
			case len(data) > workspaceTextLimit:
				att.TextStatus = "too_large"
			case !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0:
				att.TextStatus = "unreadable"
			default:
				att.TextContent = string(data)
				att.TextStatus = "read"
			}
		} else {
			att.TextContent, att.TextStatus = requestplugin.ClientV1DocumentText(c.Request.Context(), asset.Name, asset.MimeType, data)
		}
	}
	clientV1OK(c, gin.H{"file": file, "attachment": att})
}

func ClientV1DeleteCloudWorkspaceFile(c *gin.Context) {
	revision, err := strconv.ParseInt(c.Query("revision"), 10, 64)
	if err != nil || revision < 1 {
		invalidWorkspaceFile(c)
		return
	}
	if err := model.DeleteClientCloudWorkspaceFile(c.GetInt(clientV1CtxUserID), c.Param("id"), c.Param("fid"), revision); err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	clientV1OK(c, gin.H{"deleted": true})
}
