package service

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sort"
	"sync"
	"time"
)

const (
	OnlineDesktopTTL  = 90 * time.Second
	PairRequestTTL    = 120 * time.Second
	deviceSweepPeriod = 2 * time.Minute
)

var (
	ErrDesktopOffline      = errors.New("target desktop is offline")
	ErrPairRequestNotFound = errors.New("pair request not found or expired")
	ErrPairRequestResolved = errors.New("pair request already resolved")
)

type ClientV1OnlineDesktop struct {
	DeviceID           string   `json:"device_id"`
	DeviceName         string   `json:"device_name"`
	OSLabel            string   `json:"os_label"`
	DesktopIdentityKey string   `json:"desktop_identity_key"`
	LanEndpoints       []string `json:"lan_endpoints"`
	RelayBaseURL       string   `json:"relay_base_url"`
	RunningSessions    int      `json:"running_sessions"`
	LastSeenAt         int64    `json:"last_seen_at"`
}

type ClientV1PairRequest struct {
	RequestID         string `json:"request_id"`
	UserID            int    `json:"-"`
	TargetDeviceID    string `json:"target_device_id"`
	MobileDeviceID    string `json:"mobile_device_id"`
	MobileDeviceName  string `json:"mobile_device_name"`
	MobileIdentityKey string `json:"mobile_identity_key"`
	Status            string `json:"status"` // "pending" | "approved" | "rejected"
	InviteURI         string `json:"invite_uri,omitempty"`
	CreatedAt         int64  `json:"created_at"`
	ExpiresAt         int64  `json:"expires_at"`
}

type ClientV1RemoteDeviceHub struct {
	mu           sync.RWMutex
	devices      map[int]map[string]ClientV1OnlineDesktop
	pairRequests map[string]*ClientV1PairRequest
	now          func() time.Time
	startSweep   sync.Once
}

func NewClientV1RemoteDeviceHub() *ClientV1RemoteDeviceHub {
	return &ClientV1RemoteDeviceHub{
		devices:      make(map[int]map[string]ClientV1OnlineDesktop),
		pairRequests: make(map[string]*ClientV1PairRequest),
		now:          time.Now,
	}
}

var DefaultClientV1RemoteDeviceHub = NewClientV1RemoteDeviceHub()

func (h *ClientV1RemoteDeviceHub) ensureSweeper() {
	h.startSweep.Do(func() {
		go func() {
			ticker := time.NewTicker(deviceSweepPeriod)
			defer ticker.Stop()
			for range ticker.C {
				h.SweepExpired()
			}
		}()
	})
}

func (h *ClientV1RemoteDeviceHub) SweepExpired() {
	nowMs := h.now().UnixMilli()
	deviceCutoff := nowMs - OnlineDesktopTTL.Milliseconds()
	h.mu.Lock()
	defer h.mu.Unlock()
	for userID, group := range h.devices {
		for deviceID, dev := range group {
			if dev.LastSeenAt < deviceCutoff {
				delete(group, deviceID)
			}
		}
		if len(group) == 0 {
			delete(h.devices, userID)
		}
	}
	for reqID, req := range h.pairRequests {
		if req.ExpiresAt <= nowMs {
			delete(h.pairRequests, reqID)
		}
	}
}

func (h *ClientV1RemoteDeviceHub) Heartbeat(userID int, dev ClientV1OnlineDesktop) ClientV1OnlineDesktop {
	h.ensureSweeper()
	dev.LastSeenAt = h.now().UnixMilli()
	if dev.LanEndpoints == nil {
		dev.LanEndpoints = []string{}
	}
	h.mu.Lock()
	group := h.devices[userID]
	if group == nil {
		group = make(map[string]ClientV1OnlineDesktop)
		h.devices[userID] = group
	}
	group[dev.DeviceID] = dev
	h.mu.Unlock()
	return dev
}

func (h *ClientV1RemoteDeviceHub) RemoveDevice(userID int, deviceID string) {
	h.mu.Lock()
	if group := h.devices[userID]; group != nil {
		delete(group, deviceID)
		if len(group) == 0 {
			delete(h.devices, userID)
		}
	}
	h.mu.Unlock()
}

func (h *ClientV1RemoteDeviceHub) ListOnlineDevices(userID int) []ClientV1OnlineDesktop {
	cutoff := h.now().UnixMilli() - OnlineDesktopTTL.Milliseconds()
	h.mu.RLock()
	group := h.devices[userID]
	out := make([]ClientV1OnlineDesktop, 0, len(group))
	for _, dev := range group {
		if dev.LastSeenAt >= cutoff {
			out = append(out, dev)
		}
	}
	h.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].LastSeenAt != out[j].LastSeenAt {
			return out[i].LastSeenAt > out[j].LastSeenAt
		}
		return out[i].DeviceID < out[j].DeviceID
	})
	return out
}

func newPairRequestID() string {
	buf := make([]byte, 12)
	_, _ = rand.Read(buf)
	return "prq_" + hex.EncodeToString(buf)
}

func (h *ClientV1RemoteDeviceHub) CreatePairRequest(userID int, targetDeviceID, mobileDeviceID, mobileDeviceName, mobileIdentityKey string) (*ClientV1PairRequest, error) {
	h.ensureSweeper()
	now := h.now()
	nowMs := now.UnixMilli()
	cutoff := nowMs - OnlineDesktopTTL.Milliseconds()

	h.mu.Lock()
	group := h.devices[userID]
	dev, ok := group[targetDeviceID]
	if !ok || dev.LastSeenAt < cutoff {
		h.mu.Unlock()
		return nil, ErrDesktopOffline
	}
	req := &ClientV1PairRequest{
		RequestID:         newPairRequestID(),
		UserID:            userID,
		TargetDeviceID:    targetDeviceID,
		MobileDeviceID:    mobileDeviceID,
		MobileDeviceName:  mobileDeviceName,
		MobileIdentityKey: mobileIdentityKey,
		Status:            "pending",
		CreatedAt:         nowMs,
		ExpiresAt:         nowMs + PairRequestTTL.Milliseconds(),
	}
	h.pairRequests[req.RequestID] = req
	copied := *req
	h.mu.Unlock()

	DefaultClientV1SseHub.EmitToUser(userID, "remote:pair_request", copied)
	return &copied, nil
}

func (h *ClientV1RemoteDeviceHub) GetPairRequest(userID int, requestID string) (*ClientV1PairRequest, error) {
	nowMs := h.now().UnixMilli()
	h.mu.RLock()
	req, ok := h.pairRequests[requestID]
	if !ok || req.UserID != userID || req.ExpiresAt <= nowMs {
		h.mu.RUnlock()
		return nil, ErrPairRequestNotFound
	}
	copied := *req
	h.mu.RUnlock()
	return &copied, nil
}

func (h *ClientV1RemoteDeviceHub) ResolvePairRequest(userID int, requestID string, approved bool, inviteURI string) (*ClientV1PairRequest, error) {
	nowMs := h.now().UnixMilli()
	h.mu.Lock()
	req, ok := h.pairRequests[requestID]
	if !ok || req.UserID != userID || req.ExpiresAt <= nowMs {
		h.mu.Unlock()
		return nil, ErrPairRequestNotFound
	}
	if req.Status != "pending" {
		h.mu.Unlock()
		return nil, ErrPairRequestResolved
	}
	if approved {
		req.Status = "approved"
		req.InviteURI = inviteURI
	} else {
		req.Status = "rejected"
		req.InviteURI = ""
	}
	copied := *req
	h.mu.Unlock()

	DefaultClientV1SseHub.EmitToUser(userID, "remote:pair_resolved", copied)
	return &copied, nil
}
