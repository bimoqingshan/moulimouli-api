package controller

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	maxCloudChatBatchMessages = 20
	maxCloudMessageBytes      = 200_000
	maxCloudAttachmentsPerMsg = 4
	maxCloudAttachmentsBytes  = 2_000_000
	maxCloudToolCallsPerMsg   = 20
	maxCloudToolCallsBytes    = 200_000
)

type clientV1CloudAttachment struct {
	Kind            string `json:"kind"`
	Name            string `json:"name"`
	MimeType        string `json:"mime_type"`
	DataURL         string `json:"data_url,omitempty"`
	TextContent     string `json:"text_content,omitempty"`
	TextStatus      string `json:"text_status,omitempty"`
	AssetID         string `json:"asset_id,omitempty"`
	AssetURL        string `json:"asset_url,omitempty"`
	Title           string `json:"title,omitempty"`
	TaskID          string `json:"task_id,omitempty"`
	Protocol        string `json:"protocol,omitempty"`
	Status          string `json:"status,omitempty"`
	Width           int    `json:"width,omitempty"`
	Height          int    `json:"height,omitempty"`
	DurationSeconds int    `json:"duration_seconds,omitempty"`
	PageCount       int    `json:"page_count,omitempty"`
	PreviewAssetID  string `json:"preview_asset_id,omitempty"`
	PreviewURL      string `json:"preview_url,omitempty"`
	SizeBytes       int64  `json:"size_bytes,omitempty"`
}

type clientV1CloudToolCall struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Status   string  `json:"status"`
	Summary  string  `json:"summary,omitempty"`
	Progress float64 `json:"progress,omitempty"`
	TaskID   string  `json:"task_id,omitempty"`
	Error    string  `json:"error,omitempty"`
}

type clientV1CloudMessageView struct {
	Id             string                    `json:"id"`
	ConversationId string                    `json:"conversation_id"`
	UserId         int                       `json:"user_id"`
	Role           string                    `json:"role"`
	Content        string                    `json:"content"`
	Reasoning      string                    `json:"reasoning"`
	Model          string                    `json:"model"`
	Attachments    []clientV1CloudAttachment `json:"attachments,omitempty"`
	ToolCalls      []clientV1CloudToolCall   `json:"tool_calls,omitempty"`
	CreatedAt      int64                     `json:"created_at"`
}

func toCloudMessageView(origin string, m model.ClientCloudMessage) clientV1CloudMessageView {
	view := clientV1CloudMessageView{
		Id:             m.Id,
		ConversationId: m.ConversationId,
		UserId:         m.UserId,
		Role:           m.Role,
		Content:        m.Content,
		Reasoning:      m.Reasoning,
		Model:          m.Model,
		CreatedAt:      m.CreatedAt,
	}
	if strings.TrimSpace(m.AttachmentsJson) != "" {
		var parsed []clientV1CloudAttachment
		if err := json.Unmarshal([]byte(m.AttachmentsJson), &parsed); err == nil && len(parsed) > 0 {
			for i := range parsed {
				if parsed[i].AssetID != "" {
					parsed[i].AssetURL = BuildClientV1CloudAssetURL(origin, m.UserId, parsed[i].AssetID)
				}
				if parsed[i].PreviewAssetID != "" {
					parsed[i].PreviewURL = BuildClientV1CloudAssetURL(origin, m.UserId, parsed[i].PreviewAssetID)
				}
			}
			view.Attachments = parsed
		}
	}
	if strings.TrimSpace(m.ToolCallsJson) != "" {
		var calls []clientV1CloudToolCall
		if err := json.Unmarshal([]byte(m.ToolCallsJson), &calls); err == nil && len(calls) > 0 {
			view.ToolCalls = calls
		}
	}
	return view
}

func toCloudMessageViews(origin string, rows []model.ClientCloudMessage) []clientV1CloudMessageView {
	out := make([]clientV1CloudMessageView, len(rows))
	for i, m := range rows {
		out[i] = toCloudMessageView(origin, m)
	}
	return out
}

type clientV1CloudChatTruncateRequest struct {
	FromMessageID string `json:"from_message_id"`
}

type clientV1CloudChatCreateRequest struct {
	WorkspaceID  string `json:"workspace_id"`
	Title        string `json:"title"`
	Model        string `json:"model"`
	SystemPrompt string `json:"system_prompt"`
}

type clientV1CloudChatUpdateRequest struct {
	WorkspaceID         *string `json:"workspace_id"`
	PreviousWorkspaceID *string `json:"previous_workspace_id"`
	Title               *string `json:"title"`
	Model               *string `json:"model"`
	SystemPrompt        *string `json:"system_prompt"`
	Pinned              *bool   `json:"pinned"`
}

type clientV1CloudMessageInput struct {
	ID          string                    `json:"id"`
	Role        string                    `json:"role"`
	Content     string                    `json:"content"`
	Reasoning   string                    `json:"reasoning"`
	Model       string                    `json:"model"`
	Attachments []clientV1CloudAttachment `json:"attachments,omitempty"`
	ToolCalls   []clientV1CloudToolCall   `json:"tool_calls,omitempty"`
}

type clientV1CloudChatAppendRequest struct {
	Messages []clientV1CloudMessageInput `json:"messages"`
}

type clientV1CloudChatForkRequest struct {
	FromMessageID string `json:"from_message_id"`
}

func isAllowedCloudMessageRole(role string) bool {
	return role == "user" || role == "assistant" || role == "system"
}

// ClientV1CloudChatList handles GET /api/v1/cloud-chats.
func ClientV1CloudChatList(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	query := strings.TrimSpace(c.Query("q"))
	limit, _ := strconv.Atoi(c.Query("limit"))
	offset, _ := strconv.Atoi(c.Query("offset"))
	rows, err := model.SearchClientCloudConversations(userID, query, c.Query("workspace_id"), limit, offset)
	if err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	data := gin.H{"conversations": rows}
	if c.Query("include_workspaces") == "1" {
		spaces, err := model.ListClientCloudWorkspaces(userID)
		if err != nil {
			cloudWorkspaceFailure(c, err)
			return
		}
		data["workspaces"] = spaces
		data["workspace_files"] = true
		data["workspace_git"] = true
		data["workspace_schedule_push"] = true
		if err := cloudScheduleDirectory(userID, data); err != nil {
			cloudWorkspaceFailure(c, err)
			return
		}
		if service.ClientCloudRunnerEnabled() {
			data["workspace_run"] = true
		}
	}
	clientV1OK(c, data)
}

// ClientV1CloudChatCreate handles POST /api/v1/cloud-chats.
func ClientV1CloudChatCreate(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	var req clientV1CloudChatCreateRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	title := strings.TrimSpace(req.Title)
	if utf8.RuneCountInString(title) > 120 {
		title = string([]rune(title)[:120])
	}
	conv := &model.ClientCloudConversation{
		WorkspaceId:  req.WorkspaceID,
		UserId:       userID,
		Title:        title,
		Model:        strings.TrimSpace(req.Model),
		SystemPrompt: req.SystemPrompt,
	}
	if err := model.CreateClientCloudConversation(conv); err != nil {
		cloudWorkspaceFailure(c, err)
		return
	}
	clientV1OK(c, conv)
}

// ClientV1CloudChatGet handles GET /api/v1/cloud-chats/:id.
func ClientV1CloudChatGet(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	convID := strings.TrimSpace(c.Param("id"))
	if convID == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid conversation id")
		return
	}
	conv, msgs, err := model.GetClientCloudConversationWithMessages(userID, convID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "conversation not found")
			return
		}
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to load conversation")
		return
	}
	clientV1OK(c, gin.H{
		"conversation": conv,
		"messages":     toCloudMessageViews(resolveClientV1Origin(c), msgs),
	})
}

// ClientV1CloudChatUpdate handles PATCH /api/v1/cloud-chats/:id.
func ClientV1CloudChatUpdate(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	convID := strings.TrimSpace(c.Param("id"))
	if convID == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid conversation id")
		return
	}
	var req clientV1CloudChatUpdateRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	updates := make(map[string]any)
	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if utf8.RuneCountInString(title) > 120 {
			title = string([]rune(title)[:120])
		}
		updates["title"] = title
	}
	if req.Model != nil {
		updates["model"] = strings.TrimSpace(*req.Model)
	}
	if req.SystemPrompt != nil {
		updates["system_prompt"] = *req.SystemPrompt
	}
	if req.Pinned != nil {
		updates["pinned"] = *req.Pinned
	}
	if req.WorkspaceID != nil || req.PreviousWorkspaceID != nil {
		if req.WorkspaceID == nil || req.PreviousWorkspaceID == nil || len(updates) > 0 {
			invalidWorkspace(c)
			return
		}
		moved, err := model.MoveClientCloudConversation(userID, convID, *req.PreviousWorkspaceID, *req.WorkspaceID)
		if err != nil {
			cloudWorkspaceFailure(c, err)
			return
		}
		clientV1OK(c, moved)
		return
	}
	if len(updates) == 0 {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "no fields to update")
		return
	}
	conv, err := model.UpdateClientCloudConversation(userID, convID, updates)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "conversation not found")
			return
		}
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to update conversation")
		return
	}
	clientV1OK(c, conv)
}

// ClientV1CloudChatDelete handles DELETE /api/v1/cloud-chats/:id.
func ClientV1CloudChatDelete(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	convID := strings.TrimSpace(c.Param("id"))
	if convID == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid conversation id")
		return
	}
	if err := model.DeleteClientCloudConversation(userID, convID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "conversation not found")
			return
		}
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to delete conversation")
		return
	}
	clientV1OK(c, gin.H{"deleted": true})
}

// ClientV1CloudChatAppendMessages handles POST /api/v1/cloud-chats/:id/messages.
func ClientV1CloudChatAppendMessages(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	convID := strings.TrimSpace(c.Param("id"))
	if convID == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid conversation id")
		return
	}
	var req clientV1CloudChatAppendRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	if len(req.Messages) == 0 || len(req.Messages) > maxCloudChatBatchMessages {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "messages must contain between 1 and 20 items")
		return
	}
	msgs := make([]model.ClientCloudMessage, 0, len(req.Messages))
	for _, in := range req.Messages {
		role := strings.TrimSpace(in.Role)
		if !isAllowedCloudMessageRole(role) {
			clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid message role")
			return
		}
		if len(in.Content) > maxCloudMessageBytes || len(in.Reasoning) > maxCloudMessageBytes {
			clientV1Fail(c, http.StatusRequestEntityTooLarge, clientV1ErrBadRequest, "message content too large")
			return
		}
		attachmentsJSON := ""
		if len(in.Attachments) > 0 {
			if len(in.Attachments) > maxCloudAttachmentsPerMsg {
				clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "too many attachments")
				return
			}
			encoded, err := json.Marshal(in.Attachments)
			if err != nil {
				clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid attachments")
				return
			}
			if len(encoded) > maxCloudAttachmentsBytes {
				clientV1Fail(c, http.StatusRequestEntityTooLarge, clientV1ErrBadRequest, "attachments payload too large")
				return
			}
			attachmentsJSON = string(encoded)
		}
		toolCallsJSON := ""
		if len(in.ToolCalls) > 0 {
			if len(in.ToolCalls) > maxCloudToolCallsPerMsg {
				clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "too many tool calls")
				return
			}
			encoded, err := json.Marshal(in.ToolCalls)
			if err != nil {
				clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid tool calls")
				return
			}
			if len(encoded) > maxCloudToolCallsBytes {
				clientV1Fail(c, http.StatusRequestEntityTooLarge, clientV1ErrBadRequest, "tool calls payload too large")
				return
			}
			toolCallsJSON = string(encoded)
		}
		msgs = append(msgs, model.ClientCloudMessage{
			Id:              strings.TrimSpace(in.ID),
			Role:            role,
			Content:         in.Content,
			Reasoning:       in.Reasoning,
			Model:           strings.TrimSpace(in.Model),
			AttachmentsJson: attachmentsJSON,
			ToolCallsJson:   toolCallsJSON,
		})
	}
	conv, saved, err := model.AppendClientCloudMessages(userID, convID, msgs)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "conversation not found")
			return
		}
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to append messages")
		return
	}
	clientV1OK(c, gin.H{
		"conversation": conv,
		"messages":     toCloudMessageViews(resolveClientV1Origin(c), saved),
	})
}

// ClientV1CloudChatTruncate handles POST /api/v1/cloud-chats/:id/truncate.
func ClientV1CloudChatTruncate(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	convID := strings.TrimSpace(c.Param("id"))
	if convID == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid conversation id")
		return
	}
	var req clientV1CloudChatTruncateRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	fromID := strings.TrimSpace(req.FromMessageID)
	if fromID == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "from_message_id is required")
		return
	}
	conv, err := model.TruncateClientCloudMessages(userID, convID, fromID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "conversation or message not found")
			return
		}
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to truncate conversation")
		return
	}
	clientV1OK(c, gin.H{"conversation": conv})
}

// ClientV1CloudChatFork creates a branch containing the messages before the
// selected user message. The source conversation is left untouched.
func ClientV1CloudChatFork(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	convID := strings.TrimSpace(c.Param("id"))
	if convID == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid conversation id")
		return
	}
	var req clientV1CloudChatForkRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	fromID := strings.TrimSpace(req.FromMessageID)
	if fromID == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "from_message_id is required")
		return
	}
	conv, msgs, err := model.ForkClientCloudConversation(userID, convID, fromID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "conversation or message not found")
			return
		}
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to fork conversation")
		return
	}
	clientV1OK(c, gin.H{
		"conversation": conv,
		"messages":     toCloudMessageViews(resolveClientV1Origin(c), msgs),
	})
}
