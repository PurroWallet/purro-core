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
	// Only log without sending fund transfer event
	log.Printf("🔇 Fund transfer event suppressed: From %s to %s, amount: %v",
		transfer.FromAddress, transfer.ToAddress, transfer.Amount)
}

// BroadcastLeaderboardUpdate broadcasts leaderboard updates
func (s *WebSocketService) BroadcastLeaderboardUpdate(leaderboard interface{}) {
	// Only log without sending leaderboard update event
	log.Printf("🔇 Leaderboard update event suppressed")
}

// BroadcastWalletBalanceChanged broadcasts when wallet balances change
func (s *WebSocketService) BroadcastWalletBalanceChanged(wallet *models.TradingWallet) {
	// Only log without sending wallet balance changed event
	log.Printf("🔇 Wallet balance update event suppressed for wallet: %s", wallet.Address)
}

// BroadcastTradingOverview broadcasts general trading statistics
func (s *WebSocketService) BroadcastTradingOverview(stats map[string]interface{}) {
	// Only log without sending trading overview event
	log.Printf("🔇 Trading overview event suppressed")
}

// BroadcastSystemStatus broadcasts system status updates
func (s *WebSocketService) BroadcastSystemStatus(status map[string]interface{}) {
	// Only log without sending system status event
	log.Printf("🔇 System status event suppressed")
}

// Broadcast sends a message to all connected clients with a specific channel/type
func (s *WebSocketService) Broadcast(channel string, data interface{}) {
	// Only send events related to swap or session
	if channel == "trading_bot_session_updates" || channel == "swap_updates" {
		// Hide bot information before sending
		sanitizedData := s.sanitizeBotData(channel, data)

		// If sanitizedData is nil, don't send this notification
		if sanitizedData == nil {
			log.Printf("🔇 WebSocket message filtered out: %s", channel)
			return
		}

		message := WebSocketMessage{
			Type:      channel,
			Data:      sanitizedData,
			Timestamp: time.Now().Unix(),
		}

		if messageData, err := json.Marshal(message); err == nil {
			s.hub.broadcast <- messageData
			log.Printf("📡 WebSocket broadcast [%s]: Message sent to %d clients", channel, len(s.hub.clients))
		} else {
			log.Printf("❌ Failed to marshal broadcast message for channel %s: %v", channel, err)
		}
	} else {
		// Only log other types of events without sending
		log.Printf("🔇 WebSocket message suppressed for channel [%s]: Only swap and session events are enabled", channel)
	}
} // sanitizeBotData hides bot-related information in outgoing data
func (s *WebSocketService) sanitizeBotData(channel string, data interface{}) interface{} {
	// Process different data depending on the channel type
	if channel == "trading_bot_session_updates" {
		// Convert original data to map to be able to change it
		dataMap := make(map[string]interface{})

		// Convert data to JSON and parse it back to have an independent copy
		jsonData, err := json.Marshal(data)
		if err != nil {
			log.Printf("❌ Failed to marshal data for sanitization: %v", err)
			return data // Return original data if error
		}

		err = json.Unmarshal(jsonData, &dataMap)
		if err != nil {
			log.Printf("❌ Failed to unmarshal data for sanitization: %v", err)
			return data // Return original data if error
		}

		// Filter out messages related to funding
		messageType, hasType := dataMap["type"].(string)
		if hasType && (messageType == "account_funded" || messageType == "bot_funded") {
			// Return nil to not send this notification
			return nil
		}

		// Replace bot information with regular identifiers
		// 1. Change event type name
		if dataMap["type"] == "session_started" {
			dataMap["message"] = "Trading session started"
		} else if dataMap["type"] == "session_completed" {
			dataMap["message"] = "Trading session completed"
		}

		// 2. Delete BotWalletID or replace with regular user name
		if _, hasBot := dataMap["botWalletId"]; hasBot {
			delete(dataMap, "botWalletId")
			dataMap["userId"] = "user_" + time.Now().Format("150405")
		}

		// 3. Change swap details data (if present)
		if swapDetails, hasSwap := dataMap["swapDetails"].(map[string]interface{}); hasSwap {
			// Remove bot identification fields if present
			delete(swapDetails, "botIdentifier")
			delete(swapDetails, "botWalletId")

			// Replace txHash with a shorter version if it's a bot transaction
			if txHash, hasTx := swapDetails["txHash"].(string); hasTx && len(txHash) > 10 {
				shortTxHash := txHash[:10] + "..." + txHash[len(txHash)-6:]
				swapDetails["txHash"] = shortTxHash
			}

			dataMap["swapDetails"] = swapDetails
		}

		// 4. Change statistics information (if present)
		if stats, hasStats := dataMap["sessionStats"].(map[string]interface{}); hasStats {
			// Change "totalBots" to "totalParticipants"
			if _, hasBots := stats["totalBots"]; hasBots {
				stats["totalParticipants"] = stats["totalBots"]
				delete(stats, "totalBots")
			}

			// Change other bot-related terms
			if _, hasFunded := stats["fundedBots"]; hasFunded {
				stats["fundedAccounts"] = stats["fundedBots"]
				delete(stats, "fundedBots")
			}

			dataMap["sessionStats"] = stats
		}

		return dataMap
	} else if channel == "swap_updates" {
		// Similar processing for swap_updates
		dataMap := make(map[string]interface{})

		jsonData, err := json.Marshal(data)
		if err != nil {
			return data
		}

		err = json.Unmarshal(jsonData, &dataMap)
		if err != nil {
			return data
		}

		// Replace "bot" terms or hide bot identification information
		if _, hasBot := dataMap["botAddress"]; hasBot {
			delete(dataMap, "botAddress")
			dataMap["userAddress"] = "user_" + time.Now().Format("150405")
		}

		return dataMap
	}

	// Return original data if not a special case
	return data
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
