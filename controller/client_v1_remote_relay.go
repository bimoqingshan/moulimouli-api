package controller

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var (
	remoteRelayControlUpgrader = websocket.Upgrader{
		Subprotocols: []string{service.RemoteWebSocketProtocol},
		CheckOrigin:  func(*http.Request) bool { return true },
	}
	remoteRelayDesktopUpgrader = websocket.Upgrader{
		Subprotocols: []string{service.RemoteDesktopWebSocketProtocol},
		CheckOrigin:  func(*http.Request) bool { return true },
	}
)

func setRelaySecurityHeaders(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
}

// ClientV1RemoteRelayHealth handles GET /remote-relay/health.
func ClientV1RemoteRelayHealth(c *gin.Context) {
	setRelaySecurityHeaders(c)
	c.JSON(http.StatusOK, gin.H{
		"status":          "ok",
		"protocolVersion": service.RemoteProtocolVersion,
	})
}

// ClientV1RemoteRelayInvite handles GET|PUT|DELETE /remote-relay/v2/invite/:boxId.
// Any other method returns 405 so desktop relay probing recognizes the mailbox route.
func ClientV1RemoteRelayInvite(c *gin.Context) {
	setRelaySecurityHeaders(c)
	boxID := c.Param("boxId")
	if !service.IsValidRelayBoxID(boxID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found"})
		return
	}
	hub := service.DefaultClientV1RemoteRelayHub
	switch c.Request.Method {
	case http.MethodGet:
		envelopeJSON, ok := hub.GetInvite(boxID)
		if !ok {
			c.JSON(http.StatusNotFound, gin.H{"error": "not_found"})
			return
		}
		c.Data(http.StatusOK, "application/json; charset=utf-8", []byte(`{"envelope":`+envelopeJSON+`}`))
	case http.MethodPut:
		token := service.ExtractInviteWriterToken(c.Request.Header)
		if token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		if c.Request.ContentLength > service.MaxInviteBodyBytes {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "too_large"})
			return
		}
		bodyBytes, err := io.ReadAll(io.LimitReader(c.Request.Body, service.MaxInviteBodyBytes+1))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_invite"})
			return
		}
		if len(bodyBytes) > service.MaxInviteBodyBytes {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "too_large"})
			return
		}
		var payload struct {
			Envelope json.RawMessage `json:"envelope"`
			TTLMs    float64         `json:"ttlMs"`
		}
		if err := json.Unmarshal(bodyBytes, &payload); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid_invite"})
			return
		}
		status := hub.PutInvite(boxID, service.RelaySHA256Hex(token), payload.Envelope, payload.TTLMs)
		if status == http.StatusNoContent {
			c.Status(http.StatusNoContent)
			return
		}
		c.JSON(status, gin.H{"error": inviteErrorName(status)})
	case http.MethodDelete:
		token := service.ExtractInviteWriterToken(c.Request.Header)
		if token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		status := hub.DeleteInvite(boxID, service.RelaySHA256Hex(token))
		if status == http.StatusNoContent {
			c.Status(http.StatusNoContent)
			return
		}
		c.JSON(status, gin.H{"error": inviteErrorName(status)})
	default:
		c.JSON(http.StatusMethodNotAllowed, gin.H{"error": "method_not_allowed"})
	}
}

func inviteErrorName(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "invalid_invite"
	case http.StatusUnauthorized:
		return "unauthorized"
	case http.StatusNotFound:
		return "not_found"
	case http.StatusConflict:
		return "taken"
	default:
		return "failed"
	}
}

func isWebSocketUpgrade(r *http.Request) bool {
	return r.Method == http.MethodGet && strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
}

// ClientV1RemoteRelayControl handles GET /remote-relay/v2/relay/:pairingId/:role (WebSocket).
func ClientV1RemoteRelayControl(c *gin.Context) {
	setRelaySecurityHeaders(c)
	pairingID := c.Param("pairingId")
	role := c.Param("role")
	if !service.IsValidRelayPairingID(pairingID) || (role != "mobile" && role != "desktop") {
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found"})
		return
	}
	if !isWebSocketUpgrade(c.Request) {
		c.JSON(http.StatusUpgradeRequired, gin.H{"error": "websocket_upgrade_required"})
		return
	}
	creds, ok := service.ParseRelaySubprotocols(c.Request.Header.Get("Sec-WebSocket-Protocol"), service.RemoteWebSocketProtocol)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	credHash := service.RelaySHA256Hex(creds.PairingSecret)
	hub := service.DefaultClientV1RemoteRelayHub
	var authorized bool
	if role == "desktop" {
		authorized = hub.AuthorizeDesktop(pairingID, credHash, creds.PeerCredentialHash)
	} else {
		authorized = hub.AuthorizeMobile(pairingID, credHash)
	}
	if !authorized {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	conn, err := remoteRelayControlUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	go hub.ServePairSocket(pairingID, role, conn)
}

// ClientV1RemoteRelayDesktop handles GET /remote-relay/v2/desktop/:pairingId/:role (WebSocket).
func ClientV1RemoteRelayDesktop(c *gin.Context) {
	setRelaySecurityHeaders(c)
	pairingID := c.Param("pairingId")
	role := c.Param("role")
	if !service.IsValidRelayPairingID(pairingID) || (role != "host" && role != "viewer") {
		c.JSON(http.StatusNotFound, gin.H{"error": "not_found"})
		return
	}
	if !isWebSocketUpgrade(c.Request) {
		c.JSON(http.StatusUpgradeRequired, gin.H{"error": "websocket_upgrade_required"})
		return
	}
	creds, ok := service.ParseRelaySubprotocols(c.Request.Header.Get("Sec-WebSocket-Protocol"), service.RemoteDesktopWebSocketProtocol)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	credHash := service.RelaySHA256Hex(creds.PairingSecret)
	hub := service.DefaultClientV1RemoteRelayHub
	var authorized bool
	if role == "host" {
		authorized = hub.AuthorizeDesktopReadOnly(pairingID, credHash)
	} else {
		authorized = hub.AuthorizeMobile(pairingID, credHash)
	}
	if !authorized {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		return
	}
	conn, err := remoteRelayDesktopUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	go hub.ServeDesktopSocket(pairingID, role, conn)
}
