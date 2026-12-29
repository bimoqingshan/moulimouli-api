package controller

import (
	"errors"
	"net/http"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

type clientV1HeartbeatRequest struct {
	DeviceID           string   `json:"device_id"`
	DeviceName         string   `json:"device_name"`
	OSLabel            string   `json:"os_label"`
	DesktopIdentityKey string   `json:"desktop_identity_key"`
	LanEndpoints       []string `json:"lan_endpoints"`
	RelayBaseURL       string   `json:"relay_base_url"`
	RunningSessions    int      `json:"running_sessions"`
}

type clientV1PairRequestBody struct {
	MobileDeviceID    string `json:"mobile_device_id"`
	MobileDeviceName  string `json:"mobile_device_name"`
	MobileIdentityKey string `json:"mobile_identity_key"`
}

type clientV1PairResolveBody struct {
	Approved  bool   `json:"approved"`
	InviteURI string `json:"invite_uri"`
}

// ClientV1RemoteDevicesList handles GET /api/v1/remote-devices.
func ClientV1RemoteDevicesList(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	devices := service.DefaultClientV1RemoteDeviceHub.ListOnlineDevices(userID)
	clientV1OK(c, gin.H{"devices": devices})
}

// ClientV1RemoteDevicesHeartbeat handles PUT /api/v1/remote-devices/heartbeat.
func ClientV1RemoteDevicesHeartbeat(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	var req clientV1HeartbeatRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	deviceID := strings.TrimSpace(req.DeviceID)
	deviceName := strings.TrimSpace(req.DeviceName)
	if deviceID == "" || len(deviceID) > 128 || deviceName == "" || len(deviceName) > 128 {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "device_id and device_name are required")
		return
	}
	lan := make([]string, 0, len(req.LanEndpoints))
	for _, ep := range req.LanEndpoints {
		if trimmed := strings.TrimSpace(ep); trimmed != "" && len(lan) < 16 {
			lan = append(lan, trimmed)
		}
	}
	running := req.RunningSessions
	if running < 0 {
		running = 0
	}
	dev := service.DefaultClientV1RemoteDeviceHub.Heartbeat(userID, service.ClientV1OnlineDesktop{
		DeviceID:           deviceID,
		DeviceName:         deviceName,
		OSLabel:            strings.TrimSpace(req.OSLabel),
		DesktopIdentityKey: strings.TrimSpace(req.DesktopIdentityKey),
		LanEndpoints:       lan,
		RelayBaseURL:       strings.TrimSpace(req.RelayBaseURL),
		RunningSessions:    running,
	})
	clientV1OK(c, dev)
}

// ClientV1RemoteDevicesOffline handles DELETE /api/v1/remote-devices/:deviceId.
func ClientV1RemoteDevicesOffline(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	deviceID := strings.TrimSpace(c.Param("deviceId"))
	if deviceID == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid device id")
		return
	}
	service.DefaultClientV1RemoteDeviceHub.RemoveDevice(userID, deviceID)
	clientV1OK(c, gin.H{"removed": true})
}

// ClientV1RemoteDevicesPairRequest handles POST /api/v1/remote-devices/:deviceId/pair-request.
func ClientV1RemoteDevicesPairRequest(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	targetDeviceID := strings.TrimSpace(c.Param("deviceId"))
	if targetDeviceID == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid device id")
		return
	}
	var req clientV1PairRequestBody
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	mobileID := strings.TrimSpace(req.MobileDeviceID)
	mobileName := strings.TrimSpace(req.MobileDeviceName)
	if mobileID == "" || mobileName == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "mobile_device_id and mobile_device_name are required")
		return
	}
	created, err := service.DefaultClientV1RemoteDeviceHub.CreatePairRequest(
		userID,
		targetDeviceID,
		mobileID,
		mobileName,
		strings.TrimSpace(req.MobileIdentityKey),
	)
	if err != nil {
		if errors.Is(err, service.ErrDesktopOffline) {
			clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "target desktop is offline")
			return
		}
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to create pair request")
		return
	}
	clientV1OK(c, created)
}

// ClientV1RemoteDevicesPairRequestGet handles GET /api/v1/remote-devices/pair-requests/:requestId.
func ClientV1RemoteDevicesPairRequestGet(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	requestID := strings.TrimSpace(c.Param("requestId"))
	if requestID == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request id")
		return
	}
	req, err := service.DefaultClientV1RemoteDeviceHub.GetPairRequest(userID, requestID)
	if err != nil {
		clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "pair request not found")
		return
	}
	clientV1OK(c, req)
}

// ClientV1RemoteDevicesPairRequestResolve handles POST /api/v1/remote-devices/pair-requests/:requestId/resolve.
func ClientV1RemoteDevicesPairRequestResolve(c *gin.Context) {
	userID := c.GetInt(clientV1CtxUserID)
	requestID := strings.TrimSpace(c.Param("requestId"))
	if requestID == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request id")
		return
	}
	var body clientV1PairResolveBody
	if err := common.DecodeJson(c.Request.Body, &body); err != nil {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invalid request body")
		return
	}
	if body.Approved && strings.TrimSpace(body.InviteURI) == "" {
		clientV1Fail(c, http.StatusBadRequest, clientV1ErrBadRequest, "invite_uri is required when approving")
		return
	}
	resolved, err := service.DefaultClientV1RemoteDeviceHub.ResolvePairRequest(
		userID,
		requestID,
		body.Approved,
		strings.TrimSpace(body.InviteURI),
	)
	if err != nil {
		if errors.Is(err, service.ErrPairRequestNotFound) {
			clientV1Fail(c, http.StatusNotFound, clientV1ErrNotFound, "pair request not found")
			return
		}
		if errors.Is(err, service.ErrPairRequestResolved) {
			clientV1Fail(c, http.StatusConflict, clientV1ErrConflict, "pair request already resolved")
			return
		}
		clientV1Fail(c, http.StatusInternalServerError, 50000, "failed to resolve pair request")
		return
	}
	clientV1OK(c, resolved)
}
