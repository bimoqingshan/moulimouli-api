package router

import (
	"fmt"
	"sort"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestHostProtocolRegistryDrivesProtocolRoutesOnce(t *testing.T) {
	engine := gin.New()
	SetTaskPluginProtocolRouter(engine)

	expected := []string{
		"POST /v1/responses",
		"GET /v1/responses/:response_id",
		"POST /v1/videos",
		"GET /v1/videos/:task_id",
		"GET /v1/videos/:task_id/content",
		"HEAD /v1/videos/:task_id/content",
		"POST /v1/images/generations",
		"POST /v1/images/edits",
		"GET /v1/images/:task_id",
		"GET /v1/images/:task_id/content",
		"HEAD /v1/images/:task_id/content",
		"POST /v1/audio/generations",
		"POST /v1/audio/speech",
		"GET /v1/audio/:task_id",
		"GET /v1/audio/:task_id/content",
		"HEAD /v1/audio/:task_id/content",
		"POST /v1/music",
		"GET /v1/music/:task_id",
		"GET /v1/music/:task_id/content",
		"HEAD /v1/music/:task_id/content",
		"POST /v1/3d",
		"GET /v1/3d/:task_id",
		"GET /v1/3d/:task_id/content",
		"HEAD /v1/3d/:task_id/content",
	}
	actual := make([]string, 0, len(engine.Routes()))
	for _, route := range engine.Routes() {
		actual = append(actual, fmt.Sprintf("%s %s", route.Method, route.Path))
	}
	sort.Strings(expected)
	sort.Strings(actual)
	assert.Equal(t, expected, actual)
}
