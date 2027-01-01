package controller

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAudioVoicesCatalogAndEnrichment(t *testing.T) {
	catalog := loadAudioVoicesCatalog()
	require.NotEmpty(t, catalog, "embedded audio_voices_catalog.json must not be empty")
	assert.Contains(t, catalog, "423614631592154")
	assert.Equal(t, "普通话", catalog["423614631592154"].Language)

	raw := []struct {
		Name    string `json:"name"`
		Status  string `json:"status"`
		VoiceID string `json:"voice_id"`
	}{
		{Name: "Aussie Bloke", Status: "completed", VoiceID: "226893671006273"},
		{Name: "Soothing Host", Status: "completed", VoiceID: "423614631592154"},
		{Name: "Custom Cloned", Status: "completed", VoiceID: "voice_custom_1"},
	}
	enriched := enrichAudioVoices(raw)
	require.Len(t, enriched, 3)
	// Mandarin must come before English and Other.
	assert.Equal(t, "423614631592154", enriched[0].VoiceID)
	assert.Equal(t, "普通话", enriched[0].Language)
	assert.Equal(t, "/v1/audio/voices/preview/423614631592154", enriched[0].PreviewURL)
	assert.Equal(t, "226893671006273", enriched[1].VoiceID)
	assert.Equal(t, "英语", enriched[1].Language)
	assert.Equal(t, "/v1/audio/voices/preview/226893671006273", enriched[1].PreviewURL)
	assert.Equal(t, "voice_custom_1", enriched[2].VoiceID)
	assert.Equal(t, "", enriched[2].PreviewURL)
}

func TestNormalizeMiniMaxAudioVoiceModel(t *testing.T) {
	for _, m := range []string{
		"minimax-speech-2.8-hd",
		"minimax-speech-2.8-turbo",
		"minimax-audio-speech-2.8-hd",
		"minimax-voice-clone",
		"minimax-audio-voice-clone",
	} {
		up, clone, ok := normalizeMiniMaxAudioVoiceModel(m)
		assert.True(t, ok, m)
		assert.Equal(t, "minimax-voice-clone", up)
		assert.Equal(t, "minimax-voice-clone", clone)
	}
	_, _, ok := normalizeMiniMaxAudioVoiceModel("qwen3-tts")
	assert.False(t, ok)
}

func TestValidateAudioVoiceCreateRequest(t *testing.T) {
	req := AudioVoiceCreateRequest{
		Model:   "minimax-voice-clone",
		Name:    "我的旁白",
		URL:     "https://cdn.example.com/sample.mp3",
		Consent: true,
	}
	up, err := validateAudioVoiceCreateRequest(&req)
	require.NoError(t, err)
	assert.Equal(t, "minimax-voice-clone", up)

	badModel := req
	badModel.Model = "minimax-speech-2.8-hd"
	_, err = validateAudioVoiceCreateRequest(&badModel)
	assert.Error(t, err)

	noConsent := req
	noConsent.Consent = false
	_, err = validateAudioVoiceCreateRequest(&noConsent)
	assert.Error(t, err)

	badURL := req
	badURL.URL = "file:///etc/passwd"
	_, err = validateAudioVoiceCreateRequest(&badURL)
	assert.Error(t, err)
}

func TestAudioVoicePreviewRejectsInvalidID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/v1/audio/voices/preview/:voice_id", AudioVoicePreview)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/audio/voices/preview/not-a-number", nil)
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusBadRequest, w.Code)
}
