package main

import (
	"fmt"
	"os"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

// PeerInfo holds information about a connected peer
type PeerInfo struct {
	MachineName string
	Role        string
	JoinedAt    time.Time
}

// GUIState holds all application state for the GUI
type GUIState struct {
	mu sync.RWMutex

	// Connection state
	Connected   bool
	Connecting  bool
	Controlling bool
	Status      string

	// Configuration
	ServerURL     string
	RoomCode      string
	MachineName   string
	Role          string
	EdgeSide      string
	EdgeThreshold int
	HotkeyOnly    bool

	// Peers
	Peers []PeerInfo

	// UI references for updates
	statusLabel  *widget.Label
	peerList     *widget.List
	connectBtn   *widget.Button
	controlLabel *widget.Label
}

// NewGUIState creates a new GUI state
func NewGUIState() *GUIState {
	return &GUIState{
		ServerURL:     "ws://localhost:8080/ws",
		RoomCode:      "",
		MachineName:   getHostname(),
		Role:          "controlled",
		EdgeSide:      "right",
		EdgeThreshold: 5,
		HotkeyOnly:    false,
		Peers:         []PeerInfo{},
	}
}

func getHostname() string {
	hostname, _ := os.Hostname()
	return hostname
}

// SetStatus updates the status text
func (s *GUIState) SetStatus(status string) {
	s.mu.Lock()
	s.Status = status
	s.mu.Unlock()
	if s.statusLabel != nil {
		s.statusLabel.SetText(status)
	}
}

// SetConnected updates connection state
func (s *GUIState) SetConnected(connected bool) {
	s.mu.Lock()
	s.Connected = connected
	s.mu.Unlock()
	if s.connectBtn != nil {
		if connected {
			s.connectBtn.SetText("Disconnect")
			s.connectBtn.Importance = widget.HighImportance
		} else {
			s.connectBtn.SetText("Connect")
			s.connectBtn.Importance = widget.MediumImportance
		}
	}
}

// SetConnecting updates connecting state
func (s *GUIState) SetConnecting(connecting bool) {
	s.mu.Lock()
	s.Connecting = connecting
	s.mu.Unlock()
	if s.connectBtn != nil {
		if connecting {
			s.connectBtn.SetText("Connecting...")
			s.connectBtn.Importance = widget.MediumImportance
		}
	}
}

// SetControlling updates control state
func (s *GUIState) SetControlling(controlling bool) {
	s.mu.Lock()
	s.Controlling = controlling
	s.mu.Unlock()
	s.RefreshPeerList()
	if s.controlLabel != nil {
		if controlling {
			s.controlLabel.SetText("Status: CONTROLLING")
		} else {
			s.controlLabel.SetText("Status: Connected")
		}
	}
}

// AddPeer adds a peer to the list
func (s *GUIState) AddPeer(machineName, role string) {
	s.mu.Lock()
	// Check if peer already exists
	for _, p := range s.Peers {
		if p.MachineName == machineName {
			s.mu.Unlock()
			return
		}
	}
	s.Peers = append(s.Peers, PeerInfo{
		MachineName: machineName,
		Role:        role,
		JoinedAt:    time.Now(),
	})
	s.mu.Unlock()
	s.RefreshPeerList()
}

// RemovePeer removes a peer from the list
func (s *GUIState) RemovePeer(machineName string) {
	s.mu.Lock()
	for i, p := range s.Peers {
		if p.MachineName == machineName {
			s.Peers = append(s.Peers[:i], s.Peers[i+1:]...)
			break
		}
	}
	s.mu.Unlock()
	s.RefreshPeerList()
}

// RefreshPeerList refreshes the peer list widget
func (s *GUIState) RefreshPeerList() {
	if s.peerList != nil {
		s.peerList.Refresh()
	}
}

// GetPeerCount returns the number of peers
func (s *GUIState) GetPeerCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.Peers)
}

// RunGUI starts the Fyne GUI
func RunGUI(guiState *GUIState, startClient func(*GUIState), stopClient func()) {
	// Create the application
	a := app.New()

	// Create main window
	win := a.NewWindow("Remoose Client")
	win.SetContent(createMainUI(win, a, guiState, startClient, stopClient))
	win.Resize(fyne.NewSize(500, 450))

	// Show window and run
	win.ShowAndRun()
}

func createMainUI(win fyne.Window, app fyne.App, guiState *GUIState, startClient func(*GUIState), stopClient func()) fyne.CanvasObject {
	// Title
	title := widget.NewLabelWithStyle("Remoose", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})

	// Create input fields
	serverURLEntry := widget.NewEntry()
	serverURLEntry.SetText(guiState.ServerURL)

	roomCodeEntry := widget.NewEntry()
	roomCodeEntry.SetText(guiState.RoomCode)

	machineNameEntry := widget.NewEntry()
	machineNameEntry.SetText(guiState.MachineName)

	// Role selection
	roleGroup := widget.NewRadioGroup([]string{"controller", "controlled"}, func(s string) {
		guiState.Role = s
	})
	roleGroup.Selected = guiState.Role

	// Edge side selection
	edgeSideGroup := widget.NewRadioGroup([]string{"left", "right"}, func(s string) {
		guiState.EdgeSide = s
	})
	edgeSideGroup.Selected = guiState.EdgeSide

	// Edge threshold slider (v2.2.0: min, max only)
	thresholdLabel := widget.NewLabel(fmt.Sprintf("Edge Threshold: %d", guiState.EdgeThreshold))
	thresholdSlider := widget.NewSlider(1, 20)
	thresholdSlider.SetValue(float64(guiState.EdgeThreshold))
	thresholdSlider.OnChanged = func(f float64) {
		guiState.EdgeThreshold = int(f)
		thresholdLabel.SetText(fmt.Sprintf("Edge Threshold: %d", int(f)))
	}

	// Hotkey only checkbox
	hotkeyCheck := widget.NewCheck("Hotkey Only (Ctrl+Shift+S)", func(b bool) {
		guiState.HotkeyOnly = b
	})
	hotkeyCheck.Checked = guiState.HotkeyOnly

	// Controller-specific settings container
	controllerSettings := container.NewVBox(
		widget.NewLabel("Controller Settings"),
		widget.NewForm(
			widget.NewFormItem("Trigger Edge", edgeSideGroup),
		),
		thresholdLabel,
		thresholdSlider,
		hotkeyCheck,
	)

	// Status labels
	statusLabel := widget.NewLabel("Not Connected")
	guiState.statusLabel = statusLabel

	controlLabel := widget.NewLabel("Status: Idle")
	guiState.controlLabel = controlLabel

	// Peer list
	guiState.peerList = widget.NewList(
		func() int { return guiState.GetPeerCount() },
		func() fyne.CanvasObject {
			return widget.NewLabel("Peer")
		},
		func(id widget.ListItemID, item fyne.CanvasObject) {
			guiState.mu.RLock()
			peer := guiState.Peers[id]
			guiState.mu.RUnlock()
			item.(*widget.Label).SetText(fmt.Sprintf("%s (%s)", peer.MachineName, peer.Role))
		},
	)

	peerScroll := container.NewVScroll(guiState.peerList)

	// Connect button
	guiState.connectBtn = widget.NewButton("Connect", func() {
		if !guiState.Connected && !guiState.Connecting {
			// Save configuration
			guiState.ServerURL = serverURLEntry.Text
			guiState.RoomCode = roomCodeEntry.Text
			guiState.MachineName = machineNameEntry.Text
			guiState.Role = roleGroup.Selected
			guiState.EdgeSide = edgeSideGroup.Selected
			guiState.EdgeThreshold = int(thresholdSlider.Value)
			guiState.HotkeyOnly = hotkeyCheck.Checked

			// Validate
			if guiState.RoomCode == "" {
				dialog.ShowError(fmt.Errorf("room code is required"), win)
				return
			}

			// Start connecting
			guiState.SetConnecting(true)
			startClient(guiState)
		} else if guiState.Connected {
			stopClient()
		}
	})

	// Status row
	statusRow := container.NewHBox(
		statusLabel,
		widget.NewLabel("  |  "),
		controlLabel,
		widget.NewLabel("     "),
		guiState.connectBtn,
	)

	// Form for connection settings
	connForm := widget.NewForm(
		widget.NewFormItem("Server URL", serverURLEntry),
		widget.NewFormItem("Room Code *", roomCodeEntry),
		widget.NewFormItem("Machine Name", machineNameEntry),
		widget.NewFormItem("Role", roleGroup),
	)

	// Main layout - using container instead of Card for v2.2.0 compatibility
	peerContainer := container.NewVBox(
		widget.NewLabel("Connected Peers"),
		peerScroll,
	)

	mainContent := container.NewVBox(
		title,
		widget.NewSeparator(),
		widget.NewLabel("Connection Settings"),
		connForm,
		controllerSettings,
		widget.NewSeparator(),
		statusRow,
		widget.NewSeparator(),
		peerContainer,
	)

	return container.NewScroll(mainContent)
}
