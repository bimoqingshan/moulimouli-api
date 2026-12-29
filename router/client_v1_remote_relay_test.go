package router

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
)

func newRemoteRelayTestServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	service.DefaultClientV1RemoteRelayHub = service.NewClientV1RemoteRelayHub()
	engine := gin.New()
	SetClientV1Router(engine)
	srv := httptest.NewServer(engine)
	t.Cleanup(srv.Close)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	return srv, wsURL
}

func dialRelayWS(t *testing.T, url string, subprotocols ...string) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	dialer := websocket.Dialer{
		Subprotocols:     subprotocols,
		HandshakeTimeout: 5 * time.Second,
	}
	return dialer.Dial(url, nil)
}

func readTextFrame(t *testing.T, conn *websocket.Conn) string {
	t.Helper()
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(3*time.Second)))
	mt, data, err := conn.ReadMessage()
	require.NoError(t, err)
	require.Equal(t, websocket.TextMessage, mt)
	return string(data)
}

func expectCloseCode(t *testing.T, conn *websocket.Conn, wantCode int) {
	t.Helper()
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(3*time.Second)))
	_, _, err := conn.ReadMessage()
	require.Error(t, err)
	require.True(t, websocket.IsCloseError(err, wantCode), "expected close code %d, got %v", wantCode, err)
}

func makeHello(role, deviceID, connectionID, idKey, ephKey string) string {
	b, _ := json.Marshal(map[string]any{
		"type":            "hello",
		"protocolVersion": 2,
		"role":            role,
		"deviceId":        deviceID,
		"deviceName":      "Test " + role,
		"capabilities": map[string]any{
			"chat":        true,
			"sessionRead": true,
		},
		"connectionId": connectionID,
		"identityKey":  idKey,
		"ephemeralKey": ephKey,
	})
	return string(b) + "\n"
}

func TestClientV1RemoteRelayHealthAndProbe(t *testing.T) {
	srv, _ := newRemoteRelayTestServer(t)

	resp, err := http.Get(srv.URL + "/remote-relay/health")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	require.Equal(t, "ok", body["status"])
	require.Equal(t, float64(2), body["protocolVersion"])

	probeBox := strings.Repeat("A", 43)
	probeResp, err := http.Post(srv.URL+"/remote-relay/v2/invite/"+probeBox, "application/json", nil)
	require.NoError(t, err)
	defer probeResp.Body.Close()
	require.Equal(t, http.StatusMethodNotAllowed, probeResp.StatusCode)
}

func TestClientV1RemoteRelayInviteMailbox(t *testing.T) {
	srv, _ := newRemoteRelayTestServer(t)
	boxID := strings.Repeat("B", 43)
	boxURL := srv.URL + "/remote-relay/v2/invite/" + boxID
	writerToken := strings.Repeat("w", 40)
	otherToken := strings.Repeat("x", 40)
	nonce := strings.Repeat("N", 32)
	ciphertext := strings.Repeat("C", 64)
	payload := []byte(`{"envelope":{"v":1,"nonce":"` + nonce + `","ciphertext":"` + ciphertext + `"},"ttlMs":60000}`)

	// Missing token -> 401
	req, _ := http.NewRequest(http.MethodPut, boxURL, bytes.NewReader(payload))
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	// PUT with X-Astravia-Invite-Token -> 204
	req, _ = http.NewRequest(http.MethodPut, boxURL, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Astravia-Invite-Token", writerToken)
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	// PUT with different writer -> 409
	req, _ = http.NewRequest(http.MethodPut, boxURL, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Vetta-Invite-Token", otherToken)
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusConflict, resp.StatusCode)

	// GET succeeds up to 10 times, then 404
	for i := 0; i < service.MaxInviteReads; i++ {
		getResp, err := http.Get(boxURL)
		require.NoError(t, err)
		var out map[string]map[string]any
		require.NoError(t, json.NewDecoder(getResp.Body).Decode(&out))
		getResp.Body.Close()
		require.Equal(t, http.StatusOK, getResp.StatusCode)
		require.Equal(t, nonce, out["envelope"]["nonce"])
		require.Equal(t, ciphertext, out["envelope"]["ciphertext"])
	}
	getResp, err := http.Get(boxURL)
	require.NoError(t, err)
	getResp.Body.Close()
	require.Equal(t, http.StatusNotFound, getResp.StatusCode)

	// Re-PUT using legacy X-Vetta-Invite-Token and DELETE with X-Astravia-Invite-Token
	req, _ = http.NewRequest(http.MethodPut, boxURL, bytes.NewReader(payload))
	req.Header.Set("X-Vetta-Invite-Token", writerToken)
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	req, _ = http.NewRequest(http.MethodDelete, boxURL, nil)
	req.Header.Set("X-Astravia-Invite-Token", otherToken)
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	req, _ = http.NewRequest(http.MethodDelete, boxURL, nil)
	req.Header.Set("X-Astravia-Invite-Token", writerToken)
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	getResp, err = http.Get(boxURL)
	require.NoError(t, err)
	getResp.Body.Close()
	require.Equal(t, http.StatusNotFound, getResp.StatusCode)
}

func TestClientV1RemoteRelayControlRoomLifecycle(t *testing.T) {
	_, wsBase := newRemoteRelayTestServer(t)
	pairingID := strings.Repeat("p", 24)
	desktopSecret := strings.Repeat("d", 40)
	mobileSecret := strings.Repeat("m", 40)
	mobileHash := service.RelaySHA256Hex(mobileSecret)

	dIDKey := strings.Repeat("1", 43)
	dEphKey := strings.Repeat("2", 43)
	mIDKey := strings.Repeat("3", 43)
	mEphKey := strings.Repeat("4", 43)

	// Mobile cannot join before desktop registers the room.
	_, resp, err := dialRelayWS(t, wsBase+"/remote-relay/v2/relay/"+pairingID+"/mobile",
		service.RemoteWebSocketProtocol, service.PairingProtocolPrefix+mobileSecret)
	require.Error(t, err)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	// Desktop registers room.
	desktopConn, _, err := dialRelayWS(t, wsBase+"/remote-relay/v2/relay/"+pairingID+"/desktop",
		service.RemoteWebSocketProtocol, service.PairingProtocolPrefix+desktopSecret, service.PeerHashProtocolPrefix+mobileHash)
	require.NoError(t, err)
	defer desktopConn.Close()

	// Ping/pong keepalive
	require.NoError(t, desktopConn.WriteMessage(websocket.TextMessage, []byte(service.KeepalivePing)))
	require.Equal(t, service.KeepalivePong, readTextFrame(t, desktopConn))

	// Mobile joins
	mobileConn, _, err := dialRelayWS(t, wsBase+"/remote-relay/v2/relay/"+pairingID+"/mobile",
		service.RemoteWebSocketProtocol, service.PairingProtocolPrefix+mobileSecret)
	require.NoError(t, err)
	defer mobileConn.Close()

	// Both exchange hello and receive hello_ack with peer keys.
	require.NoError(t, desktopConn.WriteMessage(websocket.TextMessage, []byte(makeHello("desktop", "dev-desktop", "conn-d", dIDKey, dEphKey))))
	require.NoError(t, mobileConn.WriteMessage(websocket.TextMessage, []byte(makeHello("mobile", "dev-mobile", "conn-m", mIDKey, mEphKey))))

	dAckRaw := readTextFrame(t, desktopConn)
	mAckRaw := readTextFrame(t, mobileConn)
	var dAck, mAck map[string]any
	require.NoError(t, json.Unmarshal([]byte(dAckRaw), &dAck))
	require.NoError(t, json.Unmarshal([]byte(mAckRaw), &mAck))
	require.Equal(t, "hello_ack", dAck["type"])
	require.Equal(t, mIDKey, dAck["peerIdentityKey"])
	require.Equal(t, mEphKey, dAck["peerEphemeralKey"])
	require.Equal(t, "hello_ack", mAck["type"])
	require.Equal(t, dIDKey, mAck["peerIdentityKey"])
	require.Equal(t, dEphKey, mAck["peerEphemeralKey"])

	// Bidirectional sealed forwarding.
	sealed := `{"type":"sealed","nonce":"` + strings.Repeat("a", 32) + `","ciphertext":"` + strings.Repeat("b", 48) + `"}` + "\n"
	require.NoError(t, mobileConn.WriteMessage(websocket.TextMessage, []byte(sealed)))
	require.Equal(t, sealed, readTextFrame(t, desktopConn))
	require.NoError(t, desktopConn.WriteMessage(websocket.TextMessage, []byte(sealed)))
	require.Equal(t, sealed, readTextFrame(t, mobileConn))

	// Replacing mobile closes old socket with 4001.
	mobileConn2, _, err := dialRelayWS(t, wsBase+"/remote-relay/v2/relay/"+pairingID+"/mobile",
		service.RemoteWebSocketProtocol, service.PairingProtocolPrefix+mobileSecret)
	require.NoError(t, err)
	defer mobileConn2.Close()
	expectCloseCode(t, mobileConn, 4001)

	// Re-hello on replacement mobile re-keys parked desktop.
	require.NoError(t, mobileConn2.WriteMessage(websocket.TextMessage, []byte(makeHello("mobile", "dev-mobile", "conn-m2", mIDKey, mEphKey))))
	dAck2Raw := readTextFrame(t, desktopConn)
	require.Contains(t, dAck2Raw, `"type":"hello_ack"`)
	_ = readTextFrame(t, mobileConn2)

	// Closing mobile notifies desktop with peer_status offline.
	require.NoError(t, mobileConn2.Close())
	offlineRaw := readTextFrame(t, desktopConn)
	require.Contains(t, offlineRaw, `"type":"peer_status"`)
	require.Contains(t, offlineRaw, `"online":false`)

	// Sealed frame when peer offline gets peer_status offline, does not close sender.
	require.NoError(t, desktopConn.WriteMessage(websocket.TextMessage, []byte(sealed)))
	require.Contains(t, readTextFrame(t, desktopConn), `"online":false`)

	// Plaintext after handshake closes with 4002.
	require.NoError(t, desktopConn.WriteMessage(websocket.TextMessage, []byte(`{"type":"ack","sequence":1}`+"\n")))
	expectCloseCode(t, desktopConn, 4002)
}

func TestClientV1RemoteRelayDesktopRoomSignaling(t *testing.T) {
	_, wsBase := newRemoteRelayTestServer(t)
	pairingID := strings.Repeat("r", 24)
	desktopSecret := strings.Repeat("s", 40)
	mobileSecret := strings.Repeat("t", 40)
	mobileHash := service.RelaySHA256Hex(mobileSecret)

	// Unregistered pairing -> 401
	_, resp, err := dialRelayWS(t, wsBase+"/remote-relay/v2/desktop/"+pairingID+"/host",
		service.RemoteDesktopWebSocketProtocol, service.PairingProtocolPrefix+desktopSecret)
	require.Error(t, err)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)

	// Register control room first.
	controlDesktop, _, err := dialRelayWS(t, wsBase+"/remote-relay/v2/relay/"+pairingID+"/desktop",
		service.RemoteWebSocketProtocol, service.PairingProtocolPrefix+desktopSecret, service.PeerHashProtocolPrefix+mobileHash)
	require.NoError(t, err)
	defer controlDesktop.Close()

	// Connect host and viewer.
	host, _, err := dialRelayWS(t, wsBase+"/remote-relay/v2/desktop/"+pairingID+"/host",
		service.RemoteDesktopWebSocketProtocol, service.PairingProtocolPrefix+desktopSecret)
	require.NoError(t, err)
	defer host.Close()

	viewer, _, err := dialRelayWS(t, wsBase+"/remote-relay/v2/desktop/"+pairingID+"/viewer",
		service.RemoteDesktopWebSocketProtocol, service.PairingProtocolPrefix+mobileSecret)
	require.NoError(t, err)
	defer viewer.Close()

	// Host gets peer_ready.
	readyRaw := readTextFrame(t, host)
	require.Contains(t, readyRaw, `"type":"peer_ready"`)
	require.Contains(t, readyRaw, `"protocolVersion":1`)

	// Offer host -> viewer, answer viewer -> host, ice both ways.
	offer := `{"type":"offer","protocolVersion":1,"sessionId":"sess-1","sdp":"v=0"}`
	require.NoError(t, host.WriteMessage(websocket.TextMessage, []byte(offer)))
	require.Equal(t, offer, readTextFrame(t, viewer))

	answer := `{"type":"answer","protocolVersion":1,"sessionId":"sess-1","sdp":"v=0"}`
	require.NoError(t, viewer.WriteMessage(websocket.TextMessage, []byte(answer)))
	require.Equal(t, answer, readTextFrame(t, host))

	ice := `{"type":"ice","protocolVersion":1,"sessionId":"sess-1","candidate":"cand","sdpMid":"0","sdpMLineIndex":0}`
	require.NoError(t, viewer.WriteMessage(websocket.TextMessage, []byte(ice)))
	require.Equal(t, ice, readTextFrame(t, host))

	// Invalid direction (viewer sending offer) closes with 4002 and disconnects peer with 1012.
	require.NoError(t, viewer.WriteMessage(websocket.TextMessage, []byte(offer)))
	expectCloseCode(t, viewer, 4002)
	expectCloseCode(t, host, 1012)
}
