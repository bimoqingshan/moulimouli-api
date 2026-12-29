package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const (
	RemoteProtocolVersion        = 2
	RemoteDesktopProtocolVersion = 1

	RemoteWebSocketProtocol        = "astravia.remote.v2"
	RemoteDesktopWebSocketProtocol = "astravia.desktop.v1"
	PairingProtocolPrefix          = "astravia.pairing."
	PeerHashProtocolPrefix         = "astravia.peer."

	KeepalivePing = "ping"
	KeepalivePong = "pong"

	MaxInviteBodyBytes      = 16_384
	MaxInviteEnvelopeChars  = 8_192
	MaxInviteTTL            = 10 * time.Minute
	MaxInviteReads          = 10
	RoomIdleTTL             = 24 * time.Hour
	MaxPairMessageChars     = 1_500_000
	MaxSealedCiphertextLen  = 1_400_000
	MaxDesktopSignalChars   = 262_656
	MaxDesktopSDPLen        = 262_144
	MaxDesktopCandidateLen  = 8_192
	remoteRelaySweepEvery   = 5 * time.Minute
	remoteCloseReplaced     = 4001
	remoteCloseInvalidFrame = 4002
	remoteClosePeerOffline  = 4004
	remoteClosePeerGone     = 1012
	remoteCloseInternalErr  = 1011
)

// InviteTokenHeaders matches INVITE_TOKEN_HEADERS in @astravia/remote-control.
var InviteTokenHeaders = []string{"X-Astravia-Invite-Token", "X-Vetta-Invite-Token"}

var (
	relayPairingIDPattern     = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
	relayPairingSecretPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{32,256}$`)
	relaySHA256HexPattern     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	relayBoxIDPattern         = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	relayPublicKeyPattern     = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	relayNoncePattern         = regexp.MustCompile(`^[A-Za-z0-9_-]{32}$`)
	relayBase64URLPattern     = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

func IsValidRelayPairingID(id string) bool {
	return relayPairingIDPattern.MatchString(id)
}

func IsValidRelayBoxID(boxID string) bool {
	return relayBoxIDPattern.MatchString(boxID)
}

func IsValidRelaySecret(secret string) bool {
	return relayPairingSecretPattern.MatchString(secret)
}

func RelaySHA256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

type RelayPairingCredentials struct {
	PairingSecret      string
	PeerCredentialHash string
}

// ParseRelaySubprotocols extracts pairing credentials from Sec-WebSocket-Protocol.
// Secrets never travel in URLs.
func ParseRelaySubprotocols(header, requiredProtocol string) (RelayPairingCredentials, bool) {
	if requiredProtocol == "" {
		requiredProtocol = RemoteWebSocketProtocol
	}
	var hasRequired bool
	var secret string
	var peerHash string
	for _, raw := range strings.Split(header, ",") {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		switch {
		case entry == requiredProtocol:
			hasRequired = true
		case strings.HasPrefix(entry, PairingProtocolPrefix):
			if val := strings.TrimPrefix(entry, PairingProtocolPrefix); val != "" {
				secret = val
			}
		case strings.HasPrefix(entry, PeerHashProtocolPrefix):
			if val := strings.TrimPrefix(entry, PeerHashProtocolPrefix); val != "" {
				peerHash = val
			}
		}
	}
	if !hasRequired || !relayPairingSecretPattern.MatchString(secret) {
		return RelayPairingCredentials{}, false
	}
	creds := RelayPairingCredentials{PairingSecret: secret}
	if relaySHA256HexPattern.MatchString(peerHash) {
		creds.PeerCredentialHash = peerHash
	}
	return creds, true
}

func ExtractInviteWriterToken(headers http.Header) string {
	for _, name := range InviteTokenHeaders {
		token := headers.Get(name)
		if token != "" && relayPairingSecretPattern.MatchString(token) {
			return token
		}
	}
	return ""
}

type remoteInviteEnvelope struct {
	V          int    `json:"v"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

func validateInviteEnvelope(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return "", false
	}
	var vFloat float64
	if vRaw, ok := obj["v"]; !ok || json.Unmarshal(vRaw, &vFloat) != nil || vFloat != 1 {
		return "", false
	}
	var nonce, ciphertext string
	if nRaw, ok := obj["nonce"]; !ok || json.Unmarshal(nRaw, &nonce) != nil || !relayNoncePattern.MatchString(nonce) {
		return "", false
	}
	if cRaw, ok := obj["ciphertext"]; !ok || json.Unmarshal(cRaw, &ciphertext) != nil {
		return "", false
	}
	if len(ciphertext) < 22 || len(ciphertext) > MaxInviteEnvelopeChars || !relayBase64URLPattern.MatchString(ciphertext) {
		return "", false
	}
	normalized, err := json.Marshal(remoteInviteEnvelope{
		V:          1,
		Nonce:      nonce,
		Ciphertext: ciphertext,
	})
	if err != nil {
		return "", false
	}
	return string(normalized), true
}

type remoteInviteEntry struct {
	envelopeJSON string
	writerHash   string
	expiresAt    time.Time
	reads        int
}

type relaySocket struct {
	conn          *websocket.Conn
	role          string
	authenticated bool
	superseded    bool
	deviceID      string
	connectionID  string
	identityKey   string
	ephemeralKey  string
	writeMu       sync.Mutex
}

func newRelaySocket(conn *websocket.Conn, role string) *relaySocket {
	return &relaySocket{
		conn: conn,
		role: role,
	}
}

func (s *relaySocket) writeText(payload []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.conn.WriteMessage(websocket.TextMessage, payload)
}

func (s *relaySocket) writeClose(code int, reason string) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	msg := websocket.FormatCloseMessage(code, reason)
	_ = s.conn.WriteControl(websocket.CloseMessage, msg, time.Now().Add(2*time.Second))
	_ = s.conn.Close()
}

type remotePairRoom struct {
	mu              sync.Mutex
	desktopCredHash string
	mobileCredHash  string
	hasCredentials  bool
	expiresAt       time.Time
	sockets         map[string]*relaySocket // role ("mobile"|"desktop") -> active socket
}

type remoteDesktopRoom struct {
	mu        sync.Mutex
	expiresAt time.Time
	sockets   map[string]*relaySocket // role ("host"|"viewer") -> active socket
}

type ClientV1RemoteRelayHub struct {
	mu           sync.Mutex
	invites      map[string]*remoteInviteEntry
	pairRooms    map[string]*remotePairRoom
	desktopRooms map[string]*remoteDesktopRoom
	now          func() time.Time
	startSweep   sync.Once
}

func NewClientV1RemoteRelayHub() *ClientV1RemoteRelayHub {
	return &ClientV1RemoteRelayHub{
		invites:      make(map[string]*remoteInviteEntry),
		pairRooms:    make(map[string]*remotePairRoom),
		desktopRooms: make(map[string]*remoteDesktopRoom),
		now:          time.Now,
	}
}

var DefaultClientV1RemoteRelayHub = NewClientV1RemoteRelayHub()

func (h *ClientV1RemoteRelayHub) ensureSweeper() {
	h.startSweep.Do(func() {
		go func() {
			ticker := time.NewTicker(remoteRelaySweepEvery)
			defer ticker.Stop()
			for range ticker.C {
				h.SweepExpired()
			}
		}()
	})
}

func (h *ClientV1RemoteRelayHub) SweepExpired() {
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	for boxID, entry := range h.invites {
		if !now.Before(entry.expiresAt) {
			delete(h.invites, boxID)
		}
	}
	for id, room := range h.pairRooms {
		room.mu.Lock()
		empty := len(room.sockets) == 0 && !now.Before(room.expiresAt)
		room.mu.Unlock()
		if empty {
			delete(h.pairRooms, id)
		}
	}
	for id, room := range h.desktopRooms {
		room.mu.Lock()
		empty := len(room.sockets) == 0 && !now.Before(room.expiresAt)
		room.mu.Unlock()
		if empty {
			delete(h.desktopRooms, id)
		}
	}
}

// --- Invite Mailbox ---

// PutInvite stores a sealed invite envelope under boxID. Returns HTTP status code:
// 204 on success, 400 on invalid envelope, 401 on missing writerHash, 409 if owned by another writer.
func (h *ClientV1RemoteRelayHub) PutInvite(boxID, writerHash string, rawEnvelope json.RawMessage, ttlMs float64) int {
	h.ensureSweeper()
	if writerHash == "" {
		return http.StatusUnauthorized
	}
	normalized, ok := validateInviteEnvelope(rawEnvelope)
	if !ok {
		return http.StatusBadRequest
	}
	ttl := MaxInviteTTL
	if ttlMs > 0 && !math.IsNaN(ttlMs) && !math.IsInf(ttlMs, 0) {
		candidate := time.Duration(ttlMs * float64(time.Millisecond))
		if candidate > 0 && candidate < ttl {
			ttl = candidate
		}
	}
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	if existing, exists := h.invites[boxID]; exists {
		if !now.Before(existing.expiresAt) {
			delete(h.invites, boxID)
		} else if existing.writerHash != writerHash {
			return http.StatusConflict
		}
	}
	h.invites[boxID] = &remoteInviteEntry{
		envelopeJSON: normalized,
		writerHash:   writerHash,
		expiresAt:    now.Add(ttl),
		reads:        0,
	}
	return http.StatusNoContent
}

// GetInvite reads a sealed invite envelope, incrementing its read count and deleting it
// once MaxInviteReads is reached.
func (h *ClientV1RemoteRelayHub) GetInvite(boxID string) (string, bool) {
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	entry, exists := h.invites[boxID]
	if !exists {
		return "", false
	}
	if !now.Before(entry.expiresAt) {
		delete(h.invites, boxID)
		return "", false
	}
	envelopeJSON := entry.envelopeJSON
	entry.reads++
	if entry.reads >= MaxInviteReads {
		delete(h.invites, boxID)
	}
	return envelopeJSON, true
}

// DeleteInvite withdraws an invite if it exists and matches writerHash.
// Returns 204 when absent or deleted, 401 when owned by a different writer.
func (h *ClientV1RemoteRelayHub) DeleteInvite(boxID, writerHash string) int {
	now := h.now()
	h.mu.Lock()
	defer h.mu.Unlock()
	entry, exists := h.invites[boxID]
	if !exists {
		return http.StatusNoContent
	}
	if !now.Before(entry.expiresAt) {
		delete(h.invites, boxID)
		return http.StatusNoContent
	}
	if writerHash == "" || entry.writerHash != writerHash {
		return http.StatusUnauthorized
	}
	delete(h.invites, boxID)
	return http.StatusNoContent
}

// --- Pair Room ---

func (h *ClientV1RemoteRelayHub) getOrCreatePairRoom(pairingID string) *remotePairRoom {
	h.ensureSweeper()
	h.mu.Lock()
	defer h.mu.Unlock()
	room, exists := h.pairRooms[pairingID]
	if !exists {
		room = &remotePairRoom{
			expiresAt: h.now().Add(RoomIdleTTL),
			sockets:   make(map[string]*relaySocket),
		}
		h.pairRooms[pairingID] = room
	}
	return room
}

func (h *ClientV1RemoteRelayHub) getPairRoom(pairingID string) *remotePairRoom {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.pairRooms[pairingID]
}

func (h *ClientV1RemoteRelayHub) AuthorizeDesktop(pairingID, desktopHash, peerHash string) bool {
	room := h.getOrCreatePairRoom(pairingID)
	now := h.now()
	room.mu.Lock()
	defer room.mu.Unlock()
	if len(room.sockets) == 0 && !now.Before(room.expiresAt) {
		room.hasCredentials = false
		room.desktopCredHash = ""
		room.mobileCredHash = ""
	}
	if !room.hasCredentials {
		if peerHash == "" {
			return false
		}
		room.desktopCredHash = desktopHash
		room.mobileCredHash = peerHash
		room.hasCredentials = true
		room.expiresAt = now.Add(RoomIdleTTL)
		return true
	}
	if room.desktopCredHash != desktopHash {
		return false
	}
	if peerHash != "" {
		room.mobileCredHash = peerHash
	}
	room.expiresAt = now.Add(RoomIdleTTL)
	return true
}

func (h *ClientV1RemoteRelayHub) AuthorizeDesktopReadOnly(pairingID, desktopHash string) bool {
	room := h.getPairRoom(pairingID)
	if room == nil {
		return false
	}
	now := h.now()
	room.mu.Lock()
	defer room.mu.Unlock()
	if !room.hasCredentials || (len(room.sockets) == 0 && !now.Before(room.expiresAt)) {
		return false
	}
	return room.desktopCredHash == desktopHash
}

func (h *ClientV1RemoteRelayHub) AuthorizeMobile(pairingID, mobileHash string) bool {
	room := h.getPairRoom(pairingID)
	if room == nil {
		return false
	}
	now := h.now()
	room.mu.Lock()
	defer room.mu.Unlock()
	if !room.hasCredentials || (len(room.sockets) == 0 && !now.Before(room.expiresAt)) {
		return false
	}
	return room.mobileCredHash != "" && room.mobileCredHash == mobileHash
}

func oppositeRelayRole(role string) string {
	if role == "mobile" {
		return "desktop"
	}
	return "mobile"
}

func oppositeDesktopRole(role string) string {
	if role == "host" {
		return "viewer"
	}
	return "host"
}

func (h *ClientV1RemoteRelayHub) ServePairSocket(pairingID, role string, conn *websocket.Conn) {
	room := h.getOrCreatePairRoom(pairingID)
	sock := newRelaySocket(conn, role)

	room.mu.Lock()
	prev := room.sockets[role]
	if prev != nil {
		prev.superseded = true
	}
	room.sockets[role] = sock
	room.expiresAt = h.now().Add(RoomIdleTTL)
	room.mu.Unlock()

	if prev != nil {
		prev.writeClose(remoteCloseReplaced, "Connection replaced")
	}

	defer func() {
		var peerToNotify *relaySocket
		room.mu.Lock()
		if room.sockets[role] == sock {
			delete(room.sockets, role)
		}
		if !sock.superseded && sock.authenticated {
			if peer := room.sockets[oppositeRelayRole(role)]; peer != nil && peer.authenticated {
				peerToNotify = peer
			}
		}
		room.expiresAt = h.now().Add(RoomIdleTTL)
		room.mu.Unlock()
		if peerToNotify != nil {
			_ = peerToNotify.writeText(encodePeerOfflineFrame())
		}
		_ = conn.Close()
	}()

	conn.SetReadLimit(MaxPairMessageChars + 4096)
	for {
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if msgType != websocket.TextMessage || len(data) > MaxPairMessageChars {
			sock.writeClose(remoteCloseInvalidFrame, "Invalid remote protocol frame")
			return
		}
		raw := string(data)
		parts := strings.Split(raw, "\n")
		var lines []string
		for _, part := range parts {
			if part != "" {
				lines = append(lines, part)
			}
		}
		if len(lines) == 0 {
			sock.writeClose(remoteCloseInvalidFrame, "Invalid remote protocol frame")
			return
		}
		for _, line := range lines {
			if line == KeepalivePing {
				if err := sock.writeText([]byte(KeepalivePong)); err != nil {
					return
				}
				continue
			}
			if line == KeepalivePong {
				continue
			}
			frame, ok := parseRelayFrame(line)
			if !ok {
				sock.writeClose(remoteCloseInvalidFrame, "Invalid remote protocol frame")
				return
			}
			room.mu.Lock()
			authed := sock.authenticated
			room.mu.Unlock()
			if !authed {
				if frame.typ != "hello" || frame.role != role {
					sock.writeClose(remoteCloseInvalidFrame, "Invalid remote protocol frame")
					return
				}
				var mobileSock, desktopSock *relaySocket
				var mobileAck, desktopAck []byte
				room.mu.Lock()
				sock.authenticated = true
				sock.deviceID = frame.deviceID
				sock.connectionID = frame.connectionID
				sock.identityKey = frame.identityKey
				sock.ephemeralKey = frame.ephemeralKey
				mobile := room.sockets["mobile"]
				desktop := room.sockets["desktop"]
				if isCompleteRelaySocket(mobile) && isCompleteRelaySocket(desktop) {
					mobileSock = mobile
					desktopSock = desktop
					mobileAck = encodeHelloAck(mobile.connectionID, desktop.deviceID, desktop.identityKey, desktop.ephemeralKey)
					desktopAck = encodeHelloAck(desktop.connectionID, mobile.deviceID, mobile.identityKey, mobile.ephemeralKey)
				}
				room.mu.Unlock()
				if mobileSock != nil && desktopSock != nil {
					_ = mobileSock.writeText(mobileAck)
					_ = desktopSock.writeText(desktopAck)
				}
				continue
			}
			if frame.typ != "sealed" {
				sock.writeClose(remoteCloseInvalidFrame, "Invalid remote protocol frame")
				return
			}
			room.mu.Lock()
			peer := room.sockets[oppositeRelayRole(role)]
			if peer != nil && !peer.authenticated {
				peer = nil
			}
			room.mu.Unlock()
			if peer == nil {
				if err := sock.writeText(encodePeerOfflineFrame()); err != nil {
					return
				}
				continue
			}
			forwardPayload := encodeSealedFrame(frame.nonce, frame.ciphertext)
			if err := peer.writeText(forwardPayload); err != nil {
				if err := sock.writeText(encodePeerOfflineFrame()); err != nil {
					return
				}
			}
		}
	}
}

func isCompleteRelaySocket(s *relaySocket) bool {
	return s != nil && s.authenticated && s.deviceID != "" && s.connectionID != "" && s.identityKey != "" && s.ephemeralKey != ""
}

type parsedRelayFrame struct {
	typ          string
	role         string
	deviceID     string
	connectionID string
	identityKey  string
	ephemeralKey string
	nonce        string
	ciphertext   string
}

func jsonRequiredString(m map[string]json.RawMessage, key string, maxLen int) (string, bool) {
	raw, ok := m[key]
	if !ok {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil || len(s) == 0 || len(s) > maxLen {
		return "", false
	}
	return s, true
}

func jsonRequiredBool(m map[string]json.RawMessage, key string) (bool, bool) {
	raw, ok := m[key]
	if !ok {
		return false, false
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err != nil {
		return false, false
	}
	return b, true
}

func jsonOptionalBool(m map[string]json.RawMessage, key string) bool {
	raw, ok := m[key]
	if !ok || string(raw) == "null" {
		return true
	}
	var b bool
	return json.Unmarshal(raw, &b) == nil
}

func jsonRequiredPublicKey(m map[string]json.RawMessage, key string) (string, bool) {
	s, ok := jsonRequiredString(m, key, 64)
	if !ok || !relayPublicKeyPattern.MatchString(s) {
		return "", false
	}
	return s, true
}

func parseRelayFrame(line string) (parsedRelayFrame, bool) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(line), &m); err != nil || m == nil {
		return parsedRelayFrame{}, false
	}
	typ, ok := jsonRequiredString(m, "type", 64)
	if !ok {
		return parsedRelayFrame{}, false
	}
	switch typ {
	case "hello":
		var version float64
		if vRaw, ok := m["protocolVersion"]; !ok || json.Unmarshal(vRaw, &version) != nil || version != RemoteProtocolVersion {
			return parsedRelayFrame{}, false
		}
		role, ok := jsonRequiredString(m, "role", 32)
		if !ok || (role != "mobile" && role != "desktop") {
			return parsedRelayFrame{}, false
		}
		deviceID, ok := jsonRequiredString(m, "deviceId", 256)
		if !ok {
			return parsedRelayFrame{}, false
		}
		if _, ok := jsonRequiredString(m, "deviceName", 128); !ok {
			return parsedRelayFrame{}, false
		}
		capsRaw, ok := m["capabilities"]
		if !ok {
			return parsedRelayFrame{}, false
		}
		var caps map[string]json.RawMessage
		if err := json.Unmarshal(capsRaw, &caps); err != nil || caps == nil {
			return parsedRelayFrame{}, false
		}
		if _, ok := jsonRequiredBool(caps, "chat"); !ok {
			return parsedRelayFrame{}, false
		}
		if _, ok := jsonRequiredBool(caps, "sessionRead"); !ok {
			return parsedRelayFrame{}, false
		}
		for _, opt := range []string{"fileRead", "fileWrite", "terminal", "screen", "input", "toolResult", "actions", "pluginViews"} {
			if !jsonOptionalBool(caps, opt) {
				return parsedRelayFrame{}, false
			}
		}
		connectionID, ok := jsonRequiredString(m, "connectionId", 256)
		if !ok {
			return parsedRelayFrame{}, false
		}
		identityKey, ok := jsonRequiredPublicKey(m, "identityKey")
		if !ok {
			return parsedRelayFrame{}, false
		}
		ephemeralKey, ok := jsonRequiredPublicKey(m, "ephemeralKey")
		if !ok {
			return parsedRelayFrame{}, false
		}
		return parsedRelayFrame{
			typ:          "hello",
			role:         role,
			deviceID:     deviceID,
			connectionID: connectionID,
			identityKey:  identityKey,
			ephemeralKey: ephemeralKey,
		}, true
	case "sealed":
		nonce, ok := jsonRequiredString(m, "nonce", 64)
		if !ok || !relayNoncePattern.MatchString(nonce) {
			return parsedRelayFrame{}, false
		}
		ciphertext, ok := jsonRequiredString(m, "ciphertext", MaxSealedCiphertextLen)
		if !ok || !relayBase64URLPattern.MatchString(ciphertext) {
			return parsedRelayFrame{}, false
		}
		return parsedRelayFrame{
			typ:        "sealed",
			nonce:      nonce,
			ciphertext: ciphertext,
		}, true
	default:
		// Plaintext control/session frames are rejected after or during handshake.
		return parsedRelayFrame{}, false
	}
}

func encodeHelloAck(connectionID, peerDeviceID, peerIdentityKey, peerEphemeralKey string) []byte {
	payload, _ := json.Marshal(struct {
		Type             string `json:"type"`
		ProtocolVersion  int    `json:"protocolVersion"`
		ConnectionID     string `json:"connectionId"`
		PeerDeviceID     string `json:"peerDeviceId"`
		PeerIdentityKey  string `json:"peerIdentityKey"`
		PeerEphemeralKey string `json:"peerEphemeralKey"`
	}{
		Type:             "hello_ack",
		ProtocolVersion:  RemoteProtocolVersion,
		ConnectionID:     connectionID,
		PeerDeviceID:     peerDeviceID,
		PeerIdentityKey:  peerIdentityKey,
		PeerEphemeralKey: peerEphemeralKey,
	})
	return append(payload, '\n')
}

func encodeSealedFrame(nonce, ciphertext string) []byte {
	payload, _ := json.Marshal(struct {
		Type       string `json:"type"`
		Nonce      string `json:"nonce"`
		Ciphertext string `json:"ciphertext"`
	}{
		Type:       "sealed",
		Nonce:      nonce,
		Ciphertext: ciphertext,
	})
	return append(payload, '\n')
}

func encodePeerOfflineFrame() []byte {
	return []byte("{\"type\":\"peer_status\",\"online\":false}\n")
}

// --- Desktop WebRTC Signaling Room ---

func (h *ClientV1RemoteRelayHub) getOrCreateDesktopRoom(pairingID string) *remoteDesktopRoom {
	h.ensureSweeper()
	h.mu.Lock()
	defer h.mu.Unlock()
	room, exists := h.desktopRooms[pairingID]
	if !exists {
		room = &remoteDesktopRoom{
			expiresAt: h.now().Add(RoomIdleTTL),
			sockets:   make(map[string]*relaySocket),
		}
		h.desktopRooms[pairingID] = room
	}
	return room
}

func (h *ClientV1RemoteRelayHub) ServeDesktopSocket(pairingID, role string, conn *websocket.Conn) {
	room := h.getOrCreateDesktopRoom(pairingID)
	sock := newRelaySocket(conn, role)

	var hostToNotify *relaySocket
	room.mu.Lock()
	prev := room.sockets[role]
	if prev != nil {
		prev.superseded = true
	}
	room.sockets[role] = sock
	room.expiresAt = h.now().Add(RoomIdleTTL)
	if room.sockets["host"] != nil && room.sockets["viewer"] != nil {
		hostToNotify = room.sockets["host"]
	}
	room.mu.Unlock()

	if prev != nil {
		prev.writeClose(remoteCloseReplaced, "Connection replaced")
	}
	if hostToNotify != nil {
		peerReady, _ := json.Marshal(struct {
			Type            string `json:"type"`
			ProtocolVersion int    `json:"protocolVersion"`
		}{
			Type:            "peer_ready",
			ProtocolVersion: RemoteDesktopProtocolVersion,
		})
		_ = hostToNotify.writeText(peerReady)
	}

	defer func() {
		var peerToClose *relaySocket
		room.mu.Lock()
		if room.sockets[role] == sock {
			delete(room.sockets, role)
		}
		if !sock.superseded {
			peerToClose = room.sockets[oppositeDesktopRole(role)]
		}
		room.expiresAt = h.now().Add(RoomIdleTTL)
		room.mu.Unlock()
		if peerToClose != nil {
			peerToClose.writeClose(remoteClosePeerGone, "Peer disconnected")
		}
		_ = conn.Close()
	}()

	conn.SetReadLimit(MaxDesktopSignalChars + 4096)
	for {
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if msgType != websocket.TextMessage || len(data) > MaxDesktopSignalChars {
			sock.writeClose(remoteCloseInvalidFrame, "Invalid remote desktop signal")
			return
		}
		msg := string(data)
		if msg == KeepalivePing {
			if err := sock.writeText([]byte(KeepalivePong)); err != nil {
				return
			}
			continue
		}
		if msg == KeepalivePong {
			continue
		}
		signalType, ok := parseDesktopSignalType(msg)
		if !ok {
			sock.writeClose(remoteCloseInvalidFrame, "Invalid remote desktop signal")
			return
		}
		if signalType == "peer_ready" ||
			(signalType == "offer" && role != "host") ||
			(signalType == "answer" && role != "viewer") {
			sock.writeClose(remoteCloseInvalidFrame, "Invalid remote desktop signal")
			return
		}
		room.mu.Lock()
		peer := room.sockets[oppositeDesktopRole(role)]
		room.mu.Unlock()
		if peer == nil {
			if signalType == "end" {
				continue
			}
			sock.writeClose(remoteClosePeerOffline, "Invalid remote desktop signal")
			return
		}
		if err := peer.writeText(data); err != nil {
			sock.writeClose(remoteCloseInternalErr, "Desktop relay socket error")
			return
		}
	}
}

func hasOnlyKeys(m map[string]json.RawMessage, allowed map[string]bool) bool {
	for k := range m {
		if !allowed[k] {
			return false
		}
	}
	return true
}

func jsonNullableString(m map[string]json.RawMessage, key string, maxLen int) bool {
	raw, ok := m[key]
	if !ok {
		return false
	}
	if string(raw) == "null" {
		return true
	}
	var s string
	return json.Unmarshal(raw, &s) == nil && len(s) <= maxLen
}

func jsonNullableInt(m map[string]json.RawMessage, key string, min, max int) bool {
	raw, ok := m[key]
	if !ok {
		return false
	}
	if string(raw) == "null" {
		return true
	}
	var n float64
	if err := json.Unmarshal(raw, &n); err != nil || math.Trunc(n) != n {
		return false
	}
	return int(n) >= min && int(n) <= max
}

var (
	desktopOfferAnswerKeys = map[string]bool{"type": true, "protocolVersion": true, "sessionId": true, "sdp": true}
	desktopIceKeys         = map[string]bool{"type": true, "protocolVersion": true, "sessionId": true, "candidate": true, "sdpMid": true, "sdpMLineIndex": true}
	desktopEndKeys         = map[string]bool{"type": true, "protocolVersion": true, "sessionId": true, "reason": true}
	desktopPeerReadyKeys   = map[string]bool{"type": true, "protocolVersion": true}
	desktopEndReasons      = map[string]bool{"completed": true, "revoked": true, "failed": true, "peer_closed": true}
)

func parseDesktopSignalType(raw string) (string, bool) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &m); err != nil || m == nil {
		return "", false
	}
	typ, ok := jsonRequiredString(m, "type", 32)
	if !ok {
		return "", false
	}
	var version float64
	if vRaw, ok := m["protocolVersion"]; !ok || json.Unmarshal(vRaw, &version) != nil || version != RemoteDesktopProtocolVersion {
		return "", false
	}
	switch typ {
	case "peer_ready":
		if !hasOnlyKeys(m, desktopPeerReadyKeys) {
			return "", false
		}
		return typ, true
	case "offer", "answer":
		if !hasOnlyKeys(m, desktopOfferAnswerKeys) {
			return "", false
		}
		if _, ok := jsonRequiredString(m, "sessionId", 128); !ok {
			return "", false
		}
		if _, ok := jsonRequiredString(m, "sdp", MaxDesktopSDPLen); !ok {
			return "", false
		}
		return typ, true
	case "ice":
		if !hasOnlyKeys(m, desktopIceKeys) {
			return "", false
		}
		if _, ok := jsonRequiredString(m, "sessionId", 128); !ok {
			return "", false
		}
		if _, ok := jsonRequiredString(m, "candidate", MaxDesktopCandidateLen); !ok {
			return "", false
		}
		if !jsonNullableString(m, "sdpMid", 128) || !jsonNullableInt(m, "sdpMLineIndex", 0, 65_535) {
			return "", false
		}
		return typ, true
	case "end":
		if !hasOnlyKeys(m, desktopEndKeys) {
			return "", false
		}
		if _, ok := jsonRequiredString(m, "sessionId", 128); !ok {
			return "", false
		}
		reason, ok := jsonRequiredString(m, "reason", 32)
		if !ok || !desktopEndReasons[reason] {
			return "", false
		}
		return typ, true
	default:
		return "", false
	}
}
