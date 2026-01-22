package protocol

// Message types
const (
	MsgTypeAuth       = "auth"
	MsgTypeAuthOK     = "auth_ok"
	MsgTypeAuthFail   = "auth_fail"
	MsgTypePeerJoined = "peer_joined"
	MsgTypePeerLeft   = "peer_left"
	MsgTypeMouseMove  = "mouse_move"
	MsgTypeMouseBtn   = "mouse_btn"
	MsgTypeMouseScroll = "mouse_scroll"
	MsgTypeKeyboard   = "keyboard"
	MsgTypeControlStart = "control_start"
	MsgTypeControlEnd   = "control_end"
	MsgTypePing       = "ping"
	MsgTypePong       = "pong"
)

// Roles
const (
	RoleController = "controller"
	RoleControlled = "controlled"
)

// Message is the base message structure
type Message struct {
	Type string      `json:"type"`
	Data interface{} `json:"data,omitempty"`
}

// AuthData is sent when connecting
type AuthData struct {
	RoomCode    string `json:"room_code"`
	MachineName string `json:"machine_name"`
	Role        string `json:"role"`
}

// AuthOKData confirms successful authentication
type AuthOKData struct {
	MachineName string   `json:"machine_name"`
	Peers       []string `json:"peers"`
}

// PeerEventData for join/leave events
type PeerEventData struct {
	MachineName string `json:"machine_name"`
	Role        string `json:"role"`
}

// MouseMoveData for relative mouse movement
type MouseMoveData struct {
	DX int `json:"dx"`
	DY int `json:"dy"`
}

// MouseButtonData for mouse clicks
type MouseButtonData struct {
	Button int  `json:"button"` // 1=left, 2=right, 3=middle
	Down   bool `json:"down"`
}

// MouseScrollData for scroll wheel
type MouseScrollData struct {
	DX int `json:"dx"` // horizontal scroll
	DY int `json:"dy"` // vertical scroll
}

// KeyboardData for key events
type KeyboardData struct {
	KeyCode  int  `json:"key_code"`
	ScanCode int  `json:"scan_code"`
	Down     bool `json:"down"`
}

// ControlData signals control start/end
type ControlData struct {
	Active       bool   `json:"active"`
	Edge         string `json:"edge,omitempty"` // "left" or "right"
	ScreenWidth  int    `json:"screen_width,omitempty"`
	ScreenHeight int    `json:"screen_height,omitempty"`
}
