package main

import (
	"crypto/tls"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true // Allow all origins for now
	},
}

// Client represents a connected client
type Client struct {
	conn        *websocket.Conn
	room        *Room
	machineName string
	role        string
	send        chan []byte
	mu          sync.Mutex
}

// Room represents a shared session
type Room struct {
	code       string
	clients    map[*Client]bool
	controller *Client
	controlled []*Client
	mu         sync.RWMutex
}

// Server manages all rooms and clients
type Server struct {
	rooms map[string]*Room
	mu    sync.RWMutex
}

func NewServer() *Server {
	return &Server{
		rooms: make(map[string]*Room),
	}
}

func (s *Server) getOrCreateRoom(code string) *Room {
	s.mu.Lock()
	defer s.mu.Unlock()

	if room, exists := s.rooms[code]; exists {
		return room
	}

	room := &Room{
		code:    code,
		clients: make(map[*Client]bool),
	}
	s.rooms[code] = room
	log.Printf("Created room: %s", code)
	return room
}

func (s *Server) removeRoom(code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.rooms, code)
	log.Printf("Removed room: %s", code)
}

func (r *Room) addClient(c *Client) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.clients[c] = true
	if c.role == "controller" {
		r.controller = c
	} else {
		r.controlled = append(r.controlled, c)
	}

	// Notify others
	peerMsg, _ := json.Marshal(map[string]interface{}{
		"type": "peer_joined",
		"data": map[string]string{
			"machine_name": c.machineName,
			"role":         c.role,
		},
	})

	for client := range r.clients {
		if client != c {
			select {
			case client.send <- peerMsg:
			default:
			}
		}
	}

	log.Printf("Room %s: %s joined as %s (total: %d)", r.code, c.machineName, c.role, len(r.clients))
}

// removeClient removes a client from the room and returns true if the room is now empty
func (r *Room) removeClient(c *Client) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.clients, c)
	if c.role == "controller" && r.controller == c {
		r.controller = nil
	} else {
		for i, ctrl := range r.controlled {
			if ctrl == c {
				r.controlled = append(r.controlled[:i], r.controlled[i+1:]...)
				break
			}
		}
	}

	empty := len(r.clients) == 0

	// Notify others (only if room not empty)
	if !empty {
		peerMsg, _ := json.Marshal(map[string]interface{}{
			"type": "peer_left",
			"data": map[string]string{
				"machine_name": c.machineName,
				"role":         c.role,
			},
		})

		for client := range r.clients {
			select {
			case client.send <- peerMsg:
			default:
			}
		}
	}

	log.Printf("Room %s: %s left (total: %d)", r.code, c.machineName, len(r.clients))
	return empty
}

func (r *Room) getPeerNames(exclude *Client) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var names []string
	for client := range r.clients {
		if client != exclude {
			names = append(names, client.machineName)
		}
	}
	return names
}

func (r *Room) broadcastToControlled(msg []byte) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, c := range r.controlled {
		select {
		case c.send <- msg:
		default:
		}
	}
}

func (c *Client) readPump(server *Server) {
	defer func() {
		if c.room != nil {
			empty := c.room.removeClient(c)
			if empty {
				server.removeRoom(c.room.code)
			}
		}
		c.conn.Close()
		close(c.send)
	}()

	c.conn.SetReadLimit(65536)
	c.conn.SetReadDeadline(time.Now().Add(120 * time.Second))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(120 * time.Second))
		return nil
	})
	// Also handle ping frames from client - respond with pong
	c.conn.SetPingHandler(func(appData string) error {
		c.conn.SetReadDeadline(time.Now().Add(120 * time.Second))
		c.mu.Lock()
		err := c.conn.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(5*time.Second))
		c.mu.Unlock()
		return err
	})

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				name := c.machineName
				if name == "" {
					name = "unauthenticated"
				}
				log.Printf("Read error from %s: %v", name, err)
			}
			break
		}
		// Reset deadline on any message received
		c.conn.SetReadDeadline(time.Now().Add(120 * time.Second))

		var msg map[string]interface{}
		if err := json.Unmarshal(message, &msg); err != nil {
			log.Printf("JSON parse error: %v", err)
			continue
		}

		msgType, _ := msg["type"].(string)

		switch msgType {
		case "auth":
			c.handleAuth(server, msg)

		case "ping":
			pongMsg, _ := json.Marshal(map[string]string{"type": "pong"})
			select {
			case c.send <- pongMsg:
			default:
			}

		case "mouse_move", "mouse_btn", "mouse_scroll", "keyboard", "control_start", "control_end":
			// Forward to controlled machines
			if c.room != nil && c.role == "controller" {
				c.room.broadcastToControlled(message)
			}
		}
	}
}

func (c *Client) handleAuth(server *Server, msg map[string]interface{}) {
	data, _ := msg["data"].(map[string]interface{})
	roomCode, _ := data["room_code"].(string)
	machineName, _ := data["machine_name"].(string)
	role, _ := data["role"].(string)

	if roomCode == "" || machineName == "" || role == "" {
		errMsg, _ := json.Marshal(map[string]interface{}{
			"type": "auth_fail",
			"data": map[string]string{"reason": "missing required fields"},
		})
		c.send <- errMsg
		return
	}

	c.machineName = machineName
	c.role = role
	c.room = server.getOrCreateRoom(roomCode)
	c.room.addClient(c)

	// Send auth OK with peer list
	okMsg, _ := json.Marshal(map[string]interface{}{
		"type": "auth_ok",
		"data": map[string]interface{}{
			"machine_name": machineName,
			"peers":        c.room.getPeerNames(c),
		},
	})
	c.send <- okMsg
}

func (c *Client) writePump() {
	ticker := time.NewTicker(45 * time.Second) // Ping every 45s, well under 120s timeout
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			c.mu.Lock()
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				c.mu.Unlock()
				return
			}

			w, err := c.conn.NextWriter(websocket.TextMessage)
			if err != nil {
				c.mu.Unlock()
				return
			}
			w.Write(message)

			if err := w.Close(); err != nil {
				c.mu.Unlock()
				return
			}
			c.mu.Unlock()

		case <-ticker.C:
			c.mu.Lock()
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			err := c.conn.WriteMessage(websocket.PingMessage, nil)
			c.mu.Unlock()
			if err != nil {
				return
			}
		}
	}
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("Upgrade error: %v", err)
		return
	}

	client := &Client{
		conn: conn,
		send: make(chan []byte, 256),
	}

	go client.writePump()
	go client.readPump(s)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	roomCount := len(s.rooms)
	clientCount := 0
	for _, room := range s.rooms {
		room.mu.RLock()
		clientCount += len(room.clients)
		room.mu.RUnlock()
	}
	s.mu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status":  "ok",
		"rooms":   roomCount,
		"clients": clientCount,
	})
}

func main() {
	port := flag.Int("port", 8080, "Server port")
	certFile := flag.String("cert", "", "TLS certificate file")
	keyFile := flag.String("key", "", "TLS key file")
	flag.Parse()

	server := NewServer()

	// Wrap handlers with logging
	http.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		log.Printf("WebSocket connection from %s", r.RemoteAddr)
		server.handleWebSocket(w, r)
	})
	http.HandleFunc("/health", server.handleHealth)

	addr := fmt.Sprintf(":%d", *port)

	// Create server with timeouts
	srv := &http.Server{
		Addr:         addr,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	if *certFile != "" && *keyFile != "" {
		log.Printf("Starting Remoose server on %s (TLS)", addr)
		srv.TLSConfig = &tls.Config{
			MinVersion: tls.VersionTLS12,
		}
		if err := srv.ListenAndServeTLS(*certFile, *keyFile); err != nil {
			log.Fatal(err)
		}
	} else {
		log.Printf("Starting Remoose server on %s (no TLS - use reverse proxy for production)", addr)
		if err := srv.ListenAndServe(); err != nil {
			log.Fatal(err)
		}
	}
}
