package service

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/purro-wallet/purro-core/src/models"
)

// WebSocketMessage represents a message sent over websocket
type WebSocketMessage struct {
	Type      string      `json:"type"`
	Data      interface{} `json:"data"`
	Timestamp int64       `json:"timestamp"`
}

// WebSocketClient represents a connected websocket client
type WebSocketClient struct {
	ID     string
	Conn   *websocket.Conn
	Send   chan []byte
	Hub    *WebSocketHub
	Active bool
}

// WebSocketHub manages all websocket connections
type WebSocketHub struct {
	clients    map[*WebSocketClient]bool
	broadcast  chan []byte
	register   chan *WebSocketClient
	unregister chan *WebSocketClient
	mutex      sync.RWMutex
}

// WebSocketService handles real-time updates
type WebSocketService struct {
	hub      *WebSocketHub
	upgrader websocket.Upgrader
}

// NewWebSocketService creates a new websocket service
func NewWebSocketService() *WebSocketService {
	hub := &WebSocketHub{
		clients:    make(map[*WebSocketClient]bool),
		broadcast:  make(chan []byte),
		register:   make(chan *WebSocketClient),
		unregister: make(chan *WebSocketClient),
	}

	service := &WebSocketService{
		hub: hub,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool {
				// Allow connections from any origin for development
				// In production, implement proper origin checking
				return true
			},
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
		},
	}

	// Start the hub
	go service.hub.run()

	return service
}

// run handles the websocket hub operations
func (h *WebSocketHub) run() {
	for {
		select {
		case client := <-h.register:
			h.mutex.Lock()
			h.clients[client] = true
			h.mutex.Unlock()

			log.Printf("🔌 WebSocket client connected: %s (total: %d)",
				client.ID, len(h.clients))

			// Send welcome message
			welcome := WebSocketMessage{
				Type:      "connection_established",
				Data:      map[string]interface{}{"client_id": client.ID},
				Timestamp: time.Now().Unix(),
			}

			if data, err := json.Marshal(welcome); err == nil {
				select {
				case client.Send <- data:
				default:
					close(client.Send)
					delete(h.clients, client)
				}
			}

		case client := <-h.unregister:
			h.mutex.Lock()
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				close(client.Send)
				client.Active = false
			}
			h.mutex.Unlock()

			log.Printf("🔌 WebSocket client disconnected: %s (total: %d)",
				client.ID, len(h.clients))

		case message := <-h.broadcast:
			h.mutex.RLock()
			for client := range h.clients {
				select {
				case client.Send <- message:
				default:
					close(client.Send)
					delete(h.clients, client)
				}
			}
			h.mutex.RUnlock()
		}
	}
}

// HandleWebSocket handles websocket connections
func (s *WebSocketService) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("❌ WebSocket upgrade error: %v", err)
		return
	}

	// Generate client ID
	clientID := generateClientID()

	client := &WebSocketClient{
		ID:     clientID,
		Hub:    s.hub,
		Conn:   conn,
		Send:   make(chan []byte, 256),
		Active: true,
	}

	client.Hub.register <- client

	// Start client goroutines
	go client.writePump()
	go client.readPump()
}

// writePump handles sending messages to the websocket client
func (c *WebSocketClient) writePump() {
	ticker := time.NewTicker(54 * time.Second)
	defer func() {
		ticker.Stop()
		c.Conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.Send:
			c.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				c.Conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			w, err := c.Conn.NextWriter(websocket.TextMessage)
			if err != nil {
				return
			}
			w.Write(message)

			// Add queued chat messages to the current websocket message
			n := len(c.Send)
			for i := 0; i < n; i++ {
				w.Write([]byte{'\n'})
				w.Write(<-c.Send)
			}

			if err := w.Close(); err != nil {
				return
			}

		case <-ticker.C:
			c.Conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.Conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// readPump handles receiving messages from the websocket client
func (c *WebSocketClient) readPump() {
	defer func() {
		c.Hub.unregister <- c
		c.Conn.Close()
	}()

	c.Conn.SetReadLimit(512)
	c.Conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.Conn.SetPongHandler(func(string) error {
		c.Conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})

	for {
		_, _, err := c.Conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("WebSocket error: %v", err)
			}
			break
		}
	}
}

// BroadcastFundTransfer broadcasts when funds are transferred between wallets
func (s *WebSocketService) BroadcastFundTransfer(transfer *models.FundTransfer) {
	message := WebSocketMessage{
		Type: "fund_transfer",
		Data: map[string]interface{}{
			"id":           transfer.ID,
			"from_address": transfer.FromAddress,
			"to_address":   transfer.ToAddress,
			"amount":       transfer.Amount,
			"status":       transfer.Status,
		},
		Timestamp: time.Now().Unix(),
	}

	if data, err := json.Marshal(message); err == nil {
		s.hub.broadcast <- data
	} else {
		log.Printf("❌ Failed to marshal transfer message: %v", err)
	}
}

// BroadcastLeaderboardUpdate broadcasts leaderboard updates
func (s *WebSocketService) BroadcastLeaderboardUpdate(leaderboard interface{}) {
	message := WebSocketMessage{
		Type:      "leaderboard_updated",
		Data:      leaderboard,
		Timestamp: time.Now().Unix(),
	}

	if data, err := json.Marshal(message); err == nil {
		s.hub.broadcast <- data
	} else {
		log.Printf("❌ Failed to marshal leaderboard message: %v", err)
	}
}

// BroadcastWalletBalanceChanged broadcasts when wallet balances change
func (s *WebSocketService) BroadcastWalletBalanceChanged(wallet *models.TradingWallet) {
	message := WebSocketMessage{
		Type: "wallet_balance_changed",
		Data: map[string]interface{}{
			"id":         wallet.ID,
			"address":    wallet.Address,
			"balance":    wallet.Balance,
			"is_active":  wallet.IsActive,
			"updated_at": wallet.UpdatedAt,
		},
		Timestamp: time.Now().Unix(),
	}

	if data, err := json.Marshal(message); err == nil {
		s.hub.broadcast <- data
	} else {
		log.Printf("❌ Failed to marshal wallet message: %v", err)
	}
}

// BroadcastTradingOverview broadcasts general trading statistics
func (s *WebSocketService) BroadcastTradingOverview(stats map[string]interface{}) {
	message := WebSocketMessage{
		Type:      "trading_overview",
		Data:      stats,
		Timestamp: time.Now().Unix(),
	}

	if data, err := json.Marshal(message); err == nil {
		s.hub.broadcast <- data
	} else {
		log.Printf("❌ Failed to marshal overview message: %v", err)
	}
}

// BroadcastSystemStatus broadcasts system status updates
func (s *WebSocketService) BroadcastSystemStatus(status map[string]interface{}) {
	message := WebSocketMessage{
		Type:      "system_status",
		Data:      status,
		Timestamp: time.Now().Unix(),
	}

	if data, err := json.Marshal(message); err == nil {
		s.hub.broadcast <- data
	} else {
		log.Printf("❌ Failed to marshal status message: %v", err)
	}
}

// Broadcast sends a message to all connected clients with a specific channel/type
func (s *WebSocketService) Broadcast(channel string, data interface{}) {
	message := WebSocketMessage{
		Type:      channel,
		Data:      data,
		Timestamp: time.Now().Unix(),
	}

	if messageData, err := json.Marshal(message); err == nil {
		s.hub.broadcast <- messageData
		log.Printf("📡 WebSocket broadcast [%s]: Message sent to %d clients", channel, len(s.hub.clients))
	} else {
		log.Printf("❌ Failed to marshal broadcast message for channel %s: %v", channel, err)
	}
}

// GetConnectedClients returns the number of connected clients
func (s *WebSocketService) GetConnectedClientCount() int {
	return len(s.hub.clients)
}

func generateClientID() string {
	return "client_" + time.Now().Format("20060102150405") + "_" +
		time.Now().Format(".000")[1:]
}

// Close shuts down the websocket service
func (s *WebSocketService) Close() error {
	// Close all client connections
	s.hub.mutex.Lock()
	for client := range s.hub.clients {
		close(client.Send)
		client.Conn.Close()
		delete(s.hub.clients, client)
	}
	s.hub.mutex.Unlock()

	log.Println("🔌 WebSocket service closed")
	return nil
}
