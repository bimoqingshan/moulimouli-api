package service

import (
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// ClientV1SseHub manages per-user SSE streams for MouliMouli Desktop clients.
type ClientV1SseHub struct {
	mu      sync.RWMutex
	clients map[int]map[chan string]struct{}
}

// DefaultClientV1SseHub is the process-wide SSE hub used by /api/v1/events/stream.
var DefaultClientV1SseHub = &ClientV1SseHub{
	clients: make(map[int]map[chan string]struct{}),
}

func (h *ClientV1SseHub) Subscribe(userID int) (<-chan string, func()) {
	ch := make(chan string, 32)
	h.mu.Lock()
	group := h.clients[userID]
	if group == nil {
		group = make(map[chan string]struct{})
		h.clients[userID] = group
	}
	group[ch] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			h.mu.Lock()
			if group := h.clients[userID]; group != nil {
				delete(group, ch)
				if len(group) == 0 {
					delete(h.clients, userID)
				}
			}
			close(ch)
			h.mu.Unlock()
		})
	}
	return ch, cancel
}

func (h *ClientV1SseHub) EmitToUser(userID int, event string, payload any) {
	frame, ok := formatClientV1SseFrame(event, payload)
	if !ok {
		return
	}
	h.mu.RLock()
	group := h.clients[userID]
	for ch := range group {
		select {
		case ch <- frame:
		default:
		}
	}
	h.mu.RUnlock()
}

func (h *ClientV1SseHub) Broadcast(event string, payload any) {
	frame, ok := formatClientV1SseFrame(event, payload)
	if !ok {
		return
	}
	h.mu.RLock()
	for _, group := range h.clients {
		for ch := range group {
			select {
			case ch <- frame:
			default:
			}
		}
	}
	h.mu.RUnlock()
}

func formatClientV1SseFrame(event string, payload any) (string, bool) {
	data, err := common.Marshal(map[string]any{
		"type":      event,
		"payload":   payload,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		return "", false
	}
	return "event: " + event + "\ndata: " + string(data) + "\n\n", true
}
