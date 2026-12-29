package middleware_test

import (
	"bufio"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConflictingRequestFramingCannotKeepConnectionAlive(t *testing.T) {
	// Exercise the same header normalization as the HTTP server. No second request is sent.
	input := "POST / HTTP/1.1\r\nHost: localhost\r\nContent-Length: 5\r\nTransfer-Encoding: chunked\r\n\r\n0\r\n\r\n"
	req, err := http.ReadRequest(bufio.NewReader(strings.NewReader(input)))
	require.NoError(t, err)
	defer req.Body.Close()
	rec := httptest.NewRecorder()
	handler := middleware.CloseAfterChunkedRequest(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	handler.ServeHTTP(rec, req)
	assert.Equal(t, "close", rec.Header().Get("Connection"))
}

func TestHTTP1RequestFraming(t *testing.T) {
	engine := gin.New()
	engine.POST("/:mode", func(c *gin.Context) {
		data, err := io.ReadAll(c.Request.Body)
		if err != nil {
			c.AbortWithStatus(http.StatusBadRequest)
			return
		}
		c.Header("X-Peer", c.Request.RemoteAddr)
		if c.Param("mode") == "stream" {
			helper.SetEventStreamHeaders(c)
			_, _ = c.Writer.WriteString("data: " + string(data) + "\n\n")
			c.Writer.Flush()
			return
		}
		upstream := &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Connection": {"keep-alive"}},
		}
		service.IOCopyBytesGracefully(c, upstream, data)
	})
	server := httptest.NewServer(middleware.CloseAfterChunkedRequest(engine))
	defer server.Close()

	client := server.Client()
	for _, tc := range []struct {
		path string
		want string
	}{
		{"relay", "hello"},
		{"stream", "data: hello\n\n"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			upload := func(chunked bool) string {
				t.Helper()
				req, err := http.NewRequest(http.MethodPost, server.URL+"/"+tc.path, strings.NewReader("hello"))
				require.NoError(t, err)
				if chunked {
					req.ContentLength = -1
				}
				resp, err := client.Do(req)
				require.NoError(t, err)
				defer resp.Body.Close()
				data, err := io.ReadAll(resp.Body)
				require.NoError(t, err)
				require.Equal(t, http.StatusOK, resp.StatusCode)
				assert.Equal(t, tc.want, string(data))
				assert.Equal(t, chunked, resp.Close)
				peer := resp.Header.Get("X-Peer")
				require.NotEmpty(t, peer)
				return peer
			}
			peer := upload(false)
			assert.Equal(t, peer, upload(true), "reuse the connection after a fixed-length request")
			assert.NotEqual(t, peer, upload(false), "open a new connection after a chunked request")
		})
	}
}

func TestHTTP1UpgradeFraming(t *testing.T) {
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(middleware.CloseAfterChunkedRequest(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if assert.NoError(t, err) {
			conn.Close()
		}
	})))
	defer server.Close()

	conn, _, err := websocket.DefaultDialer.DialContext(t.Context(), "ws"+strings.TrimPrefix(server.URL, "http"), nil)
	require.NoError(t, err)
	conn.Close()

	req, err := http.NewRequest(http.MethodGet, server.URL, strings.NewReader("upload"))
	require.NoError(t, err)
	req.ContentLength = -1
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	resp, err := server.Client().Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.True(t, resp.Close)
}
