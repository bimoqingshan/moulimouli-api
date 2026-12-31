package router

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

func TestClientV1CloudAssetListFilterAndDelete(t *testing.T) {
	engine := setupClientV1TestEngine(t)
	require.NoError(t, model.DB.AutoMigrate(
		&model.ClientCloudConversation{},
		&model.ClientCloudMessage{},
		&model.ClientCloudWorkspaceFile{}, &model.ClientCloudAsset{},
	))
	assetDir := filepath.Join(t.TempDir(), "cloud-assets")
	t.Setenv("CLIENT_V1_ASSET_DIR", assetDir)
	t.Setenv("CLIENT_V1_ASSET_TICKET_SECRET", "test-asset-secret-0123456789")

	// Register two users to verify isolation.
	regA := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/register", "", map[string]any{
		"username":    "res_user_a",
		"password":    "Password123!",
		"device_id":   "dev-a",
		"device_name": "Phone A",
	})
	require.Equal(t, http.StatusOK, regA.Code)
	var regAPayload struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(regA.Body.Bytes(), &regAPayload))
	tokenA := regAPayload.Data.AccessToken
	require.NotEmpty(t, tokenA)

	regB := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/auth/register", "", map[string]any{
		"username":    "res_user_b",
		"password":    "Password123!",
		"device_id":   "dev-b",
		"device_name": "Phone B",
	})
	require.Equal(t, http.StatusOK, regB.Code)
	var regBPayload struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(regB.Body.Bytes(), &regBPayload))
	tokenB := regBPayload.Data.AccessToken
	require.NotEmpty(t, tokenB)

	// Create conversation for user A.
	convResp := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/cloud-chats", tokenA, map[string]any{
		"title": "Design Review Deck",
		"model": "gpt-4o",
	})
	require.Equal(t, http.StatusOK, convResp.Code)
	var convPayload struct {
		Data struct {
			Id string `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(convResp.Body.Bytes(), &convPayload))
	convID := convPayload.Data.Id
	require.NotEmpty(t, convID)

	// Upload image and HTML assets for user A.
	imgResp := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/cloud-assets", tokenA, map[string]any{
		"conversation_id": convID,
		"kind":            "image",
		"name":            "hero-banner.png",
		"mime_type":       "image/png",
		"data_base64":     "iVBORw0KGgo=",
	})
	require.Equal(t, http.StatusOK, imgResp.Code)
	var imgPayload struct {
		Data struct {
			Id string `json:"id"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(imgResp.Body.Bytes(), &imgPayload))
	imgAssetID := imgPayload.Data.Id
	require.NotEmpty(t, imgAssetID)

	docResp := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/cloud-assets", tokenA, map[string]any{
		"conversation_id": convID,
		"kind":            "slides",
		"name":            "launch-deck.html",
		"mime_type":       "text/html",
		"text_content":    "<html><body>Deck</body></html>",
	})
	require.Equal(t, http.StatusOK, docResp.Code)

	// Append inline code text attachment inside a message (not stored in client_cloud_assets).
	msgResp := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/cloud-chats/"+convID+"/messages", tokenA, map[string]any{
		"messages": []map[string]any{
			{
				"role":    "user",
				"content": "Review this helper",
				"attachments": []map[string]any{
					{
						"kind":         "file",
						"name":         "helper.ts",
						"mime_type":    "text/plain",
						"text_content": "export const answer = 42;",
					},
					{
						"kind":      "image",
						"name":      "hero-banner.png",
						"mime_type": "image/png",
						"asset_id":  imgAssetID,
						"title":     "Main Hero",
					},
				},
			},
		},
	})
	require.Equal(t, http.StatusOK, msgResp.Code)

	// Upload another asset for user B.
	bResp := doClientV1JSON(t, engine, http.MethodPost, "/api/v1/cloud-assets", tokenB, map[string]any{
		"kind":        "image",
		"name":        "private-b.png",
		"mime_type":   "image/png",
		"data_base64": "iVBORw0KGgo=",
	})
	require.Equal(t, http.StatusOK, bResp.Code)

	// List all resources for user A: deduplicated image + slides doc + inline code file = 3.
	listResp := doClientV1JSON(t, engine, http.MethodGet, "/api/v1/cloud-assets", tokenA, nil)
	require.Equal(t, http.StatusOK, listResp.Code)
	var listPayload struct {
		Data struct {
			Total  int            `json:"total"`
			Counts map[string]int `json:"counts"`
			Assets []struct {
				Id                string `json:"id"`
				ConversationId    string `json:"conversation_id"`
				ConversationTitle string `json:"conversation_title"`
				Category          string `json:"category"`
				Name              string `json:"name"`
				Title             string `json:"title"`
				AssetURL          string `json:"asset_url"`
				TextContent       string `json:"text_content"`
				Deletable         bool   `json:"deletable"`
			} `json:"assets"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(listResp.Body.Bytes(), &listPayload))
	require.Equal(t, 3, listPayload.Data.Total)
	require.Equal(t, 3, listPayload.Data.Counts["all"])
	require.Equal(t, 1, listPayload.Data.Counts["image"])
	require.Equal(t, 1, listPayload.Data.Counts["document"])
	require.Equal(t, 1, listPayload.Data.Counts["code"])

	foundHero := false
	foundCode := false
	for _, a := range listPayload.Data.Assets {
		require.NotEqual(t, "private-b.png", a.Name)
		require.Equal(t, "Design Review Deck", a.ConversationTitle)
		if a.Id == imgAssetID {
			foundHero = true
			require.Equal(t, "image", a.Category)
			require.Equal(t, "Main Hero", a.Title)
			require.NotEmpty(t, a.AssetURL)
			require.True(t, a.Deletable)
		}
		if a.Name == "helper.ts" {
			foundCode = true
			require.Equal(t, "code", a.Category)
			require.False(t, a.Deletable)
			require.Contains(t, a.TextContent, "answer = 42")
		}
	}
	require.True(t, foundHero)
	require.True(t, foundCode)

	// Filter by category=document and query=deck.
	filteredResp := doClientV1JSON(t, engine, http.MethodGet, "/api/v1/cloud-assets?category=document&q=deck", tokenA, nil)
	require.Equal(t, http.StatusOK, filteredResp.Code)
	var filteredPayload struct {
		Data struct {
			Total  int `json:"total"`
			Assets []struct {
				Name string `json:"name"`
			} `json:"assets"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(filteredResp.Body.Bytes(), &filteredPayload))
	require.Equal(t, 1, filteredPayload.Data.Total)
	require.Equal(t, "launch-deck.html", filteredPayload.Data.Assets[0].Name)

	// Cross-user delete must return 404.
	crossDel := doClientV1JSON(t, engine, http.MethodDelete, "/api/v1/cloud-assets/"+imgAssetID, tokenB, nil)
	require.Equal(t, http.StatusNotFound, crossDel.Code)

	// Owner delete succeeds, removes local file, and hides item from list.
	storedAsset, err := model.GetClientCloudAssetByID(imgAssetID)
	require.NoError(t, err)
	localPath := filepath.Join(assetDir, storedAsset.StoragePath)
	_, statErr := os.Stat(localPath)
	require.NoError(t, statErr)

	delResp := doClientV1JSON(t, engine, http.MethodDelete, "/api/v1/cloud-assets/"+imgAssetID, tokenA, nil)
	require.Equal(t, http.StatusOK, delResp.Code)
	_, statAfter := os.Stat(localPath)
	require.ErrorIs(t, statAfter, os.ErrNotExist)

	afterListResp := doClientV1JSON(t, engine, http.MethodGet, "/api/v1/cloud-assets", tokenA, nil)
	require.Equal(t, http.StatusOK, afterListResp.Code)
	var afterList struct {
		Data struct {
			Total int `json:"total"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(afterListResp.Body.Bytes(), &afterList))
	require.Equal(t, 2, afterList.Data.Total)
}
