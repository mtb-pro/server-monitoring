// پخش نمونهٔ تازه‌ذخیره‌شده به کلاینت‌های WebSocket. بافر پر یعنی پیام drop می‌شود نه بلاک ingest.
package live

import (
	"encoding/json"
	"sync"

	"github.com/gorilla/websocket"
	"github.com/mtb-pro/server-monitoring/domain"
	"github.com/sirupsen/logrus"
)

type Hub struct {
	mu          sync.RWMutex
	subscribers map[*Client]struct{}
}

type Client struct {
	Hub      *Hub
	Conn     *websocket.Conn
	Send     chan []byte
	DeviceID string
}

func NewHub() *Hub {
	return &Hub{subscribers: make(map[*Client]struct{})}
}

// Broadcast بعد از flush موفق صدا زده می‌شود؛ کلاینت کند را معطل نمی‌کند.
func (h *Hub) Broadcast(report domain.MetricReport) {
	payload, err := json.Marshal(map[string]any{"type": "metric", "payload": report})
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.subscribers {
		if c.DeviceID != "" && c.DeviceID != report.DeviceID {
			continue
		}
		select {
		case c.Send <- payload:
		default:
			logrus.Debug("dropping ws message for slow client")
		}
	}
}

func (h *Hub) Add(c *Client) {
	h.mu.Lock()
	h.subscribers[c] = struct{}{}
	h.mu.Unlock()
}

func (h *Hub) Remove(c *Client) {
	h.mu.Lock()
	delete(h.subscribers, c)
	h.mu.Unlock()
}