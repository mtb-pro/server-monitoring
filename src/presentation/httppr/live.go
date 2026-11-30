package httppr

import (
	"net/http"
	"time"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
	"github.com/mtb-pro/server-monitoring/pkg/live"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// LiveWS ارتقا به WebSocket است. query device_id فقط همان دستگاه را می‌فرستد؛ خالی یعنی همه.
func (h *Handler) LiveWS(c echo.Context) error {
	conn, err := upgrader.Upgrade(c.Response(), c.Request(), nil)
	if err != nil {
		return err
	}
	client := &live.Client{
		Hub: h.liveHub, Conn: conn,
		Send: make(chan []byte, 64),
		DeviceID: c.QueryParam("device_id"),
	}
	h.liveHub.Add(client)
	go writePump(client)
	go readPump(client)
	return nil
}

func writePump(c *live.Client) {
	ticker := time.NewTicker(25 * time.Second)
	defer func() {
		ticker.Stop()
		c.Conn.Close()
	}()
	for {
		select {
		case msg, ok := <-c.Send:
			if !ok {
				return
			}
			if err := c.Conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func readPump(c *live.Client) {
	defer func() {
		c.Hub.Remove(c)
		close(c.Send)
		c.Conn.Close()
	}()
	for {
		if _, _, err := c.Conn.ReadMessage(); err != nil {
			return
		}
	}
}