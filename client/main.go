package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
	"github.com/remoose/remoose/protocol"
)

type Config struct {
	ServerURL     string
	RoomCode      string
	MachineName   string
	Role          string
	EdgeThreshold int
	ScreenWidth   int
	ScreenHeight  int
	EdgeSide      string // "left" or "right" - which edge triggers control
	HotkeyOnly    bool   // If true, only use Ctrl+Shift+S to toggle, no edge detection
}

type Client struct {
	config       Config
	conn         *websocket.Conn
	send         chan []byte
	done         chan struct{}
	mu           sync.Mutex
	controlling  bool
	inputHandler InputHandler
	closeOnce    sync.Once // Prevent double-close of done channel
	// Remote screen size for scaling (only used by controlled clients)
	remoteScreenWidth  int
	remoteScreenHeight int
	// GUI state for UI updates
	guiState *GUIState
}

// InputHandler interface for platform-specific input handling
type InputHandler interface {
	StartCapture(client *Client) error
	StopCapture() error
	InjectMouseMove(dx, dy int) error
	InjectMouseButton(button int, down bool) error
	InjectMouseScroll(dx, dy int) error
	InjectKey(keyCode, scanCode int, down bool) error
	GetScreenSize() (width, height int)
	GetMousePosition() (x, y int)
	SetMousePosition(x, y int) error
}

func NewClient(config Config) *Client {
	return &Client{
		config: config,
		send:   make(chan []byte, 256),
		done:   make(chan struct{}),
	}
}

// NewClientWithGUI creates a client with GUI state
func NewClientWithGUI(config Config, guiState *GUIState) *Client {
	return &Client{
		config:   config,
		send:     make(chan []byte, 256),
		done:     make(chan struct{}),
		guiState: guiState,
	}
}

func (c *Client) Connect() error {
	log.Printf("Connecting to %s...", c.config.ServerURL)

	// Custom dialer with TCP_NODELAY for lower latency
	dialer := websocket.Dialer{
		NetDial: func(network, addr string) (net.Conn, error) {
			conn, err := net.Dial(network, addr)
			if err != nil {
				return nil, err
			}
			// Disable Nagle's algorithm for lower latency
			if tcpConn, ok := conn.(*net.TCPConn); ok {
				tcpConn.SetNoDelay(true)
			}
			return conn, nil
		},
		HandshakeTimeout: 10 * time.Second,
	}

	conn, _, err := dialer.Dial(c.config.ServerURL, nil)
	if err != nil {
		return fmt.Errorf("dial failed: %w", err)
	}
	c.conn = conn
	c.done = make(chan struct{}) // Reset done channel for reconnects

	// Send authentication
	authMsg := map[string]interface{}{
		"type": protocol.MsgTypeAuth,
		"data": protocol.AuthData{
			RoomCode:    c.config.RoomCode,
			MachineName: c.config.MachineName,
			Role:        c.config.Role,
		},
	}

	data, _ := json.Marshal(authMsg)
	if err := c.conn.WriteMessage(websocket.TextMessage, data); err != nil {
		return fmt.Errorf("auth send failed: %w", err)
	}

	return nil
}

func (c *Client) Run() error {
	// Initialize platform-specific input handler (needed for BOTH roles - controller captures, controlled injects)
	handler, err := NewPlatformInputHandler()
	if err != nil {
		return fmt.Errorf("failed to initialize input handler: %w", err)
	}
	c.inputHandler = handler

	// Get screen size
	width, height := c.inputHandler.GetScreenSize()
	c.config.ScreenWidth = width
	c.config.ScreenHeight = height
	log.Printf("Screen size: %dx%d", width, height)

	// If controller, start input capture
	if c.config.Role == protocol.RoleController {
		log.Printf("Starting as controller - edge detection on %s edge", c.config.EdgeSide)
		if err := c.inputHandler.StartCapture(c); err != nil {
			return fmt.Errorf("failed to start capture: %w", err)
		}
	} else {
		log.Printf("Starting as controlled - waiting for input events")
	}

	// Main loop with auto-reconnect
	for {
		// Reset closeOnce for new connection
		c.closeOnce = sync.Once{}

		// Start read/write pumps
		go c.writePump()
		go c.readPump()

		// Wait for disconnect
		<-c.done

		log.Println("Disconnected. Reconnecting immediately...")

		// Try to reconnect immediately, then back off
		backoff := 100 * time.Millisecond
		maxBackoff := 30 * time.Second
		for {
			if err := c.Connect(); err != nil {
				log.Printf("Reconnect failed: %v. Retrying in %v...", err, backoff)
				time.Sleep(backoff)
				// Exponential backoff
				backoff *= 2
				if backoff > maxBackoff {
					backoff = maxBackoff
				}
				continue
			}
			log.Println("Reconnected!")
			break
		}
	}
}

func (c *Client) readPump() {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("Recovered from panic in readPump: %v", r)
		}
		c.conn.Close()
		c.closeOnce.Do(func() { close(c.done) })
	}()

	c.conn.SetReadLimit(65536)
	c.conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		return nil
	})
	// Also handle ping messages from server
	c.conn.SetPingHandler(func(appData string) error {
		c.conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		c.conn.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(10*time.Second))
		return nil
	})

	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
				log.Printf("Connection error: %v", err)
			} else {
				log.Printf("Connection closed: %v", err)
			}
			return
		}

		// Reset deadline on any message
		c.conn.SetReadDeadline(time.Now().Add(90 * time.Second))

		var msg map[string]interface{}
		if err := json.Unmarshal(message, &msg); err != nil {
			continue
		}

		c.handleMessage(msg)
	}
}

func (c *Client) handleMessage(msg map[string]interface{}) {
	msgType, _ := msg["type"].(string)

	switch msgType {
	case protocol.MsgTypeAuthOK:
		data, _ := msg["data"].(map[string]interface{})
		peers, _ := data["peers"].([]interface{})
		log.Printf("Connected! Peers in room: %v", peers)

		// Update GUI state
		if c.guiState != nil {
			c.guiState.SetConnected(true)
			c.guiState.SetStatus("Connected")
			// Add initial peers
			for _, p := range peers {
				if peerStr, ok := p.(string); ok {
					c.guiState.AddPeer(peerStr, "unknown")
				}
			}
		}

	case protocol.MsgTypeAuthFail:
		data, _ := msg["data"].(map[string]interface{})
		reason, _ := data["reason"].(string)
		log.Printf("Authentication failed: %s", reason)

		// Update GUI state
		if c.guiState != nil {
			c.guiState.SetConnected(false)
			c.guiState.SetConnecting(false)
			c.guiState.SetStatus("Authentication failed: " + reason)
		}

	case protocol.MsgTypePeerJoined:
		data, _ := msg["data"].(map[string]interface{})
		name, _ := data["machine_name"].(string)
		role, _ := data["role"].(string)
		log.Printf("Peer joined: %s (%s)", name, role)

		// Update GUI state
		if c.guiState != nil {
			c.guiState.AddPeer(name, role)
		}

	case protocol.MsgTypePeerLeft:
		data, _ := msg["data"].(map[string]interface{})
		name, _ := data["machine_name"].(string)
		log.Printf("Peer left: %s", name)

		// Update GUI state
		if c.guiState != nil {
			c.guiState.RemovePeer(name)
		}

	case protocol.MsgTypeControlStart:
		if c.config.Role == protocol.RoleControlled {
			log.Printf("Control started - receiving input")
			if c.guiState != nil {
				c.guiState.SetControlling(true)
			}
		}

	case protocol.MsgTypeControlEnd:
		if c.config.Role == protocol.RoleControlled {
			log.Printf("Control ended")
			if c.guiState != nil {
				c.guiState.SetControlling(false)
			}
		}

	case protocol.MsgTypeMouseMove:
		if c.config.Role == protocol.RoleControlled {
			data, _ := msg["data"].(map[string]interface{})
			dx := int(data["dx"].(float64))
			dy := int(data["dy"].(float64))

			if c.inputHandler != nil {
				c.inputHandler.InjectMouseMove(dx, dy)
			}
		}

	case protocol.MsgTypeMouseBtn:
		if c.config.Role == protocol.RoleControlled {
			data, _ := msg["data"].(map[string]interface{})
			button := int(data["button"].(float64))
			down := data["down"].(bool)
			c.inputHandler.InjectMouseButton(button, down)
		}

	case protocol.MsgTypeMouseScroll:
		if c.config.Role == protocol.RoleControlled {
			data, _ := msg["data"].(map[string]interface{})
			dx := int(data["dx"].(float64))
			dy := int(data["dy"].(float64))
			c.inputHandler.InjectMouseScroll(dx, dy)
		}

	case protocol.MsgTypeKeyboard:
		if c.config.Role == protocol.RoleControlled {
			data, _ := msg["data"].(map[string]interface{})
			keyCode := int(data["key_code"].(float64))
			scanCode := int(data["scan_code"].(float64))
			down := data["down"].(bool)
			c.inputHandler.InjectKey(keyCode, scanCode, down)
		}

	case protocol.MsgTypePong:
		// Heartbeat response, nothing to do
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(20 * time.Second) // Send ping every 20 seconds
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case message, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}

			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				log.Printf("Write error: %v", err)
				return
			}

		case <-ticker.C:
			// Send WebSocket ping frame (not JSON ping)
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				log.Printf("Ping error: %v", err)
				return
			}

		case <-c.done:
			log.Println("writePump: done signal received")
			return
		}
	}
}

// SendEvent sends an input event to the server
func (c *Client) SendEvent(msgType string, data interface{}) {
	msg := map[string]interface{}{
		"type": msgType,
		"data": data,
	}
	jsonData, err := json.Marshal(msg)
	if err != nil {
		return
	}

	select {
	case c.send <- jsonData:
	default:
		// Channel full, drop event
	}
}

// SetControlling updates the controlling state
func (c *Client) SetControlling(active bool) {
	c.mu.Lock()
	wasControlling := c.controlling
	c.controlling = active
	c.mu.Unlock()

	if active && !wasControlling {
		log.Printf("Started controlling remote machine")
		c.SendEvent(protocol.MsgTypeControlStart, protocol.ControlData{
			Active:       true,
			ScreenWidth:  c.config.ScreenWidth,
			ScreenHeight: c.config.ScreenHeight,
		})
	} else if !active && wasControlling {
		log.Printf("Stopped controlling remote machine")
		c.SendEvent(protocol.MsgTypeControlEnd, protocol.ControlData{Active: false})
	}
}

// IsControlling returns current control state
func (c *Client) IsControlling() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.controlling
}

func (c *Client) Close() {
	if c.inputHandler != nil {
		c.inputHandler.StopCapture()
	}
	if c.conn != nil {
		c.conn.Close()
	}
	// Update GUI state
	if c.guiState != nil {
		c.guiState.SetConnected(false)
		c.guiState.SetControlling(false)
		c.guiState.SetStatus("Disconnected")
	}
}

func main() {
	serverURL := flag.String("server", "ws://localhost:8080/ws", "WebSocket server URL")
	roomCode := flag.String("room", "", "Room code (shared secret)")
	machineName := flag.String("name", "", "Machine name")
	role := flag.String("role", "controlled", "Role: controller or controlled")
	edgeSide := flag.String("edge", "right", "Edge for triggering control: left or right")
	edgeThreshold := flag.Int("threshold", 5, "Edge detection threshold in pixels")
	hotkeyOnly := flag.Bool("hotkey", false, "Use only Ctrl+Shift+S to toggle control (no edge detection)")
	guiMode := flag.Bool("gui", false, "Run with GUI (default: CLI mode)")
	flag.Parse()

	// GUI mode
	if *guiMode {
		runGUIMode()
		return
	}

	// CLI mode
	if *roomCode == "" {
		fmt.Println("Room code is required. Use -room flag.")
		flag.PrintDefaults()
		os.Exit(1)
	}

	if *machineName == "" {
		hostname, _ := os.Hostname()
		*machineName = hostname
	}

	if *role != protocol.RoleController && *role != protocol.RoleControlled {
		fmt.Printf("Invalid role: %s. Must be 'controller' or 'controlled'\n", *role)
		os.Exit(1)
	}

	config := Config{
		ServerURL:     *serverURL,
		RoomCode:      *roomCode,
		MachineName:   *machineName,
		Role:          *role,
		EdgeThreshold: *edgeThreshold,
		EdgeSide:      *edgeSide,
		HotkeyOnly:    *hotkeyOnly,
	}

	log.Printf("Remoose Client - %s", runtime.GOOS)
	log.Printf("Machine: %s, Role: %s", config.MachineName, config.Role)
	if config.Role == protocol.RoleController {
		if config.HotkeyOnly {
			log.Println("Control mode: Ctrl+Shift+S to toggle, ESC to release, Ctrl+Shift+Q to quit")
		} else {
			log.Printf("Control mode: %s edge detection + Ctrl+Shift+S toggle, ESC to release, Ctrl+Shift+Q to quit", config.EdgeSide)
		}
	}

	client := NewClient(config)

	// Handle graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigChan
		log.Println("Shutting down...")
		client.Close()
		os.Exit(0)
	}()

	if err := client.Connect(); err != nil {
		log.Fatalf("Failed to connect: %v", err)
	}

	if err := client.Run(); err != nil {
		log.Fatalf("Error: %v", err)
	}
}

// runGUIMode runs the client with GUI
func runGUIMode() {
	guiState := NewGUIState()

	// Callbacks for GUI interaction
	startClient := func(gs *GUIState) {
		config := Config{
			ServerURL:     gs.ServerURL,
			RoomCode:      gs.RoomCode,
			MachineName:   gs.MachineName,
			Role:          gs.Role,
			EdgeThreshold: gs.EdgeThreshold,
			EdgeSide:      gs.EdgeSide,
			HotkeyOnly:    gs.HotkeyOnly,
		}

		log.Printf("Remoose Client (GUI) - %s", runtime.GOOS)
		log.Printf("Machine: %s, Role: %s", config.MachineName, config.Role)

		client := NewClientWithGUI(config, guiState)

		// Connect in a goroutine
		go func() {
			if err := client.Connect(); err != nil {
				log.Printf("Failed to connect: %v", err)
				guiState.SetStatus("Connection failed: " + err.Error())
				guiState.SetConnected(false)
				guiState.SetConnecting(false)
				return
			}
			if err := client.Run(); err != nil {
				log.Printf("Error: %v", err)
			}
		}()
	}

	stopClient := func() {
		// This is handled by the client itself when it disconnects
		log.Println("Disconnect requested from GUI")
	}

	// Run the GUI (this blocks)
	RunGUI(guiState, startClient, stopClient)
}
