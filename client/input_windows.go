//go:build windows

package main

import (
	"log"
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                      = windows.NewLazySystemDLL("user32.dll")
	kernel32                    = windows.NewLazySystemDLL("kernel32.dll")
	procGetSystemMetrics        = user32.NewProc("GetSystemMetrics")
	procGetCursorPos            = user32.NewProc("GetCursorPos")
	procSetCursorPos            = user32.NewProc("SetCursorPos")
	procSendInput               = user32.NewProc("SendInput")
	procSetWindowsHookExW       = user32.NewProc("SetWindowsHookExW")
	procCallNextHookEx          = user32.NewProc("CallNextHookEx")
	procUnhookWindowsHookEx     = user32.NewProc("UnhookWindowsHookEx")
	procGetMessageW             = user32.NewProc("GetMessageW")
	procTranslateMessage        = user32.NewProc("TranslateMessage")
	procDispatchMessageW        = user32.NewProc("DispatchMessageW")
	procDefWindowProcW          = user32.NewProc("DefWindowProcW")
	procRegisterClassExW        = user32.NewProc("RegisterClassExW")
	procCreateWindowExW         = user32.NewProc("CreateWindowExW")
	procDestroyWindow           = user32.NewProc("DestroyWindow")
	procPostQuitMessage         = user32.NewProc("PostQuitMessage")
	procRegisterRawInputDevices = user32.NewProc("RegisterRawInputDevices")
	procGetRawInputData         = user32.NewProc("GetRawInputData")
	procShowCursor              = user32.NewProc("ShowCursor")
	procClipCursor              = user32.NewProc("ClipCursor")
	procGetAsyncKeyState        = user32.NewProc("GetAsyncKeyState")
	procGetModuleHandleW        = kernel32.NewProc("GetModuleHandleW")
)

const (
	SM_CXSCREEN        = 0
	SM_CYSCREEN        = 1
	SM_CXVIRTUALSCREEN = 78
	SM_CYVIRTUALSCREEN = 79

	INPUT_MOUSE    = 0
	INPUT_KEYBOARD = 1

	VK_CONTROL = 0x11
	VK_SHIFT   = 0x10
	VK_S       = 0x53
	VK_Q       = 0x51

	MOUSEEVENTF_MOVE       = 0x0001
	MOUSEEVENTF_LEFTDOWN   = 0x0002
	MOUSEEVENTF_LEFTUP     = 0x0004
	MOUSEEVENTF_RIGHTDOWN  = 0x0008
	MOUSEEVENTF_RIGHTUP    = 0x0010
	MOUSEEVENTF_MIDDLEDOWN = 0x0020
	MOUSEEVENTF_MIDDLEUP   = 0x0040
	MOUSEEVENTF_WHEEL      = 0x0800
	MOUSEEVENTF_HWHEEL     = 0x1000
	MOUSEEVENTF_ABSOLUTE   = 0x8000

	KEYEVENTF_KEYDOWN     = 0x0000
	KEYEVENTF_EXTENDEDKEY = 0x0001
	KEYEVENTF_KEYUP       = 0x0002
	KEYEVENTF_SCANCODE    = 0x0008

	WH_MOUSE_LL    = 14
	WH_KEYBOARD_LL = 13

	WM_INPUT       = 0x00FF
	WM_KEYDOWN     = 0x0100
	WM_KEYUP       = 0x0101
	WM_SYSKEYDOWN  = 0x0104
	WM_SYSKEYUP    = 0x0105
	WM_DESTROY     = 0x0002
	WM_LBUTTONDOWN = 0x0201
	WM_LBUTTONUP   = 0x0202
	WM_RBUTTONDOWN = 0x0204
	WM_RBUTTONUP   = 0x0205
	WM_MBUTTONDOWN = 0x0207
	WM_MBUTTONUP   = 0x0208
	WM_MOUSEWHEEL  = 0x020A
	WM_MOUSEHWHEEL = 0x020E
	WM_MOUSEMOVE   = 0x0200

	WHEEL_DELTA = 120

	// Raw Input constants
	RID_INPUT                  = 0x10000003
	RIM_TYPEMOUSE              = 0
	RIDEV_INPUTSINK            = 0x00000100
	HID_USAGE_PAGE_GENERIC     = 0x01
	HID_USAGE_GENERIC_MOUSE    = 0x02

	// Mouse button flags in Raw Input
	RI_MOUSE_LEFT_BUTTON_DOWN   = 0x0001
	RI_MOUSE_LEFT_BUTTON_UP     = 0x0002
	RI_MOUSE_RIGHT_BUTTON_DOWN  = 0x0004
	RI_MOUSE_RIGHT_BUTTON_UP    = 0x0008
	RI_MOUSE_MIDDLE_BUTTON_DOWN = 0x0010
	RI_MOUSE_MIDDLE_BUTTON_UP   = 0x0020
	RI_MOUSE_WHEEL              = 0x0400
	RI_MOUSE_HWHEEL             = 0x0800

	HWND_MESSAGE = ^uintptr(2) // (HWND)-3 = message-only window
)

type POINT struct {
	X, Y int32
}

type RECT struct {
	Left, Top, Right, Bottom int32
}

type MSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
}

type RAWINPUTDEVICE struct {
	UsagePage uint16
	Usage     uint16
	Flags     uint32
	Target    uintptr
}

type RAWINPUTHEADER struct {
	Type   uint32
	Size   uint32
	Device uintptr
	WParam uintptr
}

type RAWMOUSE struct {
	Flags            uint16
	ButtonFlags      uint16
	ButtonData       int16
	_                uint16
	RawButtons       uint32
	LastX            int32
	LastY            int32
	ExtraInformation uint32
}

type RAWINPUT struct {
	Header RAWINPUTHEADER
	Mouse  RAWMOUSE
}

type MOUSEINPUT struct {
	Dx          int32
	Dy          int32
	MouseData   uint32
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

type KEYBDINPUT struct {
	WVk         uint16
	WScan       uint16
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

type INPUT struct {
	Type uint32
	_    [4]byte
	Mi   MOUSEINPUT
}

type INPUT_KB struct {
	Type uint32
	_    [4]byte
	Ki   KEYBDINPUT
	_    [8]byte
}

type WNDCLASSEXW struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type MSLLHOOKSTRUCT struct {
	Pt          POINT
	MouseData   uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type KBDLLHOOKSTRUCT struct {
	VkCode      uint32
	ScanCode    uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type WindowsInputHandler struct {
	client       *Client
	mouseHook    uintptr // Low-level hook to BLOCK mouse events
	keyboardHook uintptr
	rawInputHwnd uintptr // Window to receive raw input
	capturing    bool
	screenWidth  int
	screenHeight int
	mu           sync.Mutex
	stopChan     chan struct{}
	// For controlled side - virtual cursor position
	virtualX, virtualY    int
	virtualPosInitialized bool
	// Cursor visibility
	cursorHidden bool
	// Debounce
	lastToggleTime time.Time
	// Track modifier state explicitly (not relying on OS state which gets corrupted)
	ctrlHeld  bool
	shiftHeld bool
}

var globalHandler *WindowsInputHandler

func NewPlatformInputHandler() (InputHandler, error) {
	return &WindowsInputHandler{
		stopChan: make(chan struct{}),
	}, nil
}

func (h *WindowsInputHandler) GetScreenSize() (width, height int) {
	w, _, _ := procGetSystemMetrics.Call(SM_CXVIRTUALSCREEN)
	ht, _, _ := procGetSystemMetrics.Call(SM_CYVIRTUALSCREEN)
	if w == 0 || ht == 0 {
		w, _, _ = procGetSystemMetrics.Call(SM_CXSCREEN)
		ht, _, _ = procGetSystemMetrics.Call(SM_CYSCREEN)
	}
	return int(w), int(ht)
}

func (h *WindowsInputHandler) GetMousePosition() (x, y int) {
	var pt POINT
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	return int(pt.X), int(pt.Y)
}

func (h *WindowsInputHandler) SetMousePosition(x, y int) error {
	procSetCursorPos.Call(uintptr(x), uintptr(y))
	return nil
}

func (h *WindowsInputHandler) HideCursor() {
	if !h.cursorHidden {
		for {
			ret, _, _ := procShowCursor.Call(0)
			if int32(ret) < 0 {
				break
			}
		}
		h.cursorHidden = true
	}
}

func (h *WindowsInputHandler) ShowCursor() {
	if h.cursorHidden {
		for {
			ret, _, _ := procShowCursor.Call(1)
			if int32(ret) >= 0 {
				break
			}
		}
		h.cursorHidden = false
	}
}

func (h *WindowsInputHandler) StartCapture(client *Client) error {
	h.client = client
	h.capturing = true
	globalHandler = h

	h.screenWidth, h.screenHeight = h.GetScreenSize()

	go h.runCaptureLoop()

	return nil
}

// Window procedure for raw input window
func rawInputWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	if msg == WM_INPUT && globalHandler != nil {
		globalHandler.handleRawInput(lParam)
		return 0
	}
	if msg == WM_DESTROY {
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

func (h *WindowsInputHandler) handleRawInput(lParam uintptr) {
	client := h.client
	if client == nil || !client.IsControlling() {
		return
	}

	var size uint32
	procGetRawInputData.Call(lParam, RID_INPUT, 0, uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(RAWINPUTHEADER{}))

	if size == 0 {
		return
	}

	buffer := make([]byte, size)
	ret, _, _ := procGetRawInputData.Call(
		lParam, RID_INPUT,
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(unsafe.Pointer(&size)),
		unsafe.Sizeof(RAWINPUTHEADER{}),
	)

	if ret == 0 || ret == ^uintptr(0) {
		return
	}

	raw := (*RAWINPUT)(unsafe.Pointer(&buffer[0]))
	if raw.Header.Type != RIM_TYPEMOUSE {
		return
	}

	// Handle mouse movement
	dx := int(raw.Mouse.LastX)
	dy := int(raw.Mouse.LastY)
	if dx != 0 || dy != 0 {
		client.SendEvent("mouse_move", map[string]int{"dx": dx, "dy": dy})
	}

	// Handle mouse buttons
	buttonFlags := raw.Mouse.ButtonFlags
	if buttonFlags&RI_MOUSE_LEFT_BUTTON_DOWN != 0 {
		client.SendEvent("mouse_btn", map[string]interface{}{"button": 1, "down": true})
	}
	if buttonFlags&RI_MOUSE_LEFT_BUTTON_UP != 0 {
		client.SendEvent("mouse_btn", map[string]interface{}{"button": 1, "down": false})
	}
	if buttonFlags&RI_MOUSE_RIGHT_BUTTON_DOWN != 0 {
		client.SendEvent("mouse_btn", map[string]interface{}{"button": 2, "down": true})
	}
	if buttonFlags&RI_MOUSE_RIGHT_BUTTON_UP != 0 {
		client.SendEvent("mouse_btn", map[string]interface{}{"button": 2, "down": false})
	}
	if buttonFlags&RI_MOUSE_MIDDLE_BUTTON_DOWN != 0 {
		client.SendEvent("mouse_btn", map[string]interface{}{"button": 3, "down": true})
	}
	if buttonFlags&RI_MOUSE_MIDDLE_BUTTON_UP != 0 {
		client.SendEvent("mouse_btn", map[string]interface{}{"button": 3, "down": false})
	}

	// Handle scroll wheel
	if buttonFlags&RI_MOUSE_WHEEL != 0 {
		delta := int(raw.Mouse.ButtonData) / WHEEL_DELTA
		client.SendEvent("mouse_wheel", map[string]int{"delta": delta})
	}
	if buttonFlags&RI_MOUSE_HWHEEL != 0 {
		delta := int(raw.Mouse.ButtonData) / WHEEL_DELTA
		client.SendEvent("mouse_hwheel", map[string]int{"delta": delta})
	}
}

func (h *WindowsInputHandler) runCaptureLoop() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hInstance, _, _ := procGetModuleHandleW.Call(0)

	// Register window class
	className, _ := syscall.UTF16PtrFromString("RemooseRawInput")
	var wc WNDCLASSEXW
	wc.Size = uint32(unsafe.Sizeof(wc))
	wc.WndProc = syscall.NewCallback(rawInputWndProc)
	wc.Instance = hInstance
	wc.ClassName = className

	atom, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		log.Println("Failed to register window class")
		return
	}

	// Create message-only window
	windowName, _ := syscall.UTF16PtrFromString("RemooseInput")
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(windowName)),
		0, 0, 0, 0, 0,
		HWND_MESSAGE,
		0, hInstance, 0,
	)
	if hwnd == 0 {
		log.Println("Failed to create raw input window")
		return
	}
	h.rawInputHwnd = hwnd

	// Register for raw mouse input
	var rid RAWINPUTDEVICE
	rid.UsagePage = HID_USAGE_PAGE_GENERIC
	rid.Usage = HID_USAGE_GENERIC_MOUSE
	rid.Flags = RIDEV_INPUTSINK
	rid.Target = hwnd

	ret, _, _ := procRegisterRawInputDevices.Call(
		uintptr(unsafe.Pointer(&rid)),
		1,
		unsafe.Sizeof(rid),
	)
	if ret == 0 {
		log.Println("Failed to register raw input devices")
		return
	}

	// Install low-level mouse hook to BLOCK mouse events when controlling
	mouseHook, _, _ := procSetWindowsHookExW.Call(
		WH_MOUSE_LL,
		syscall.NewCallback(mouseHookProc),
		0, 0,
	)
	if mouseHook == 0 {
		log.Println("Failed to set mouse hook")
		return
	}
	h.mouseHook = mouseHook

	// Install keyboard hook
	keyboardHook, _, _ := procSetWindowsHookExW.Call(
		WH_KEYBOARD_LL,
		syscall.NewCallback(keyboardHookProc),
		0, 0,
	)
	if keyboardHook == 0 {
		log.Println("Failed to set keyboard hook")
		return
	}
	h.keyboardHook = keyboardHook

	log.Println("Input capture started (Raw Input + hooks)")

	// Message loop
	var msg MSG
	for {
		select {
		case <-h.stopChan:
			procDestroyWindow.Call(hwnd)
			return
		default:
			ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if ret == 0 {
				return
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}
}

// Mouse hook - blocks mouse events and captures clicks when controlling
func mouseHookProc(nCode int, wParam uintptr, lParam uintptr) uintptr {
	if nCode >= 0 && globalHandler != nil && globalHandler.capturing {
		client := globalHandler.client
		if client != nil && client.IsControlling() {
			// Capture button clicks and wheel events via hook (more reliable than Raw Input for buttons)
			switch wParam {
			case WM_LBUTTONDOWN:
				client.SendEvent("mouse_btn", map[string]interface{}{"button": 1, "down": true})
			case WM_LBUTTONUP:
				client.SendEvent("mouse_btn", map[string]interface{}{"button": 1, "down": false})
			case WM_RBUTTONDOWN:
				client.SendEvent("mouse_btn", map[string]interface{}{"button": 2, "down": true})
			case WM_RBUTTONUP:
				client.SendEvent("mouse_btn", map[string]interface{}{"button": 2, "down": false})
			case WM_MBUTTONDOWN:
				client.SendEvent("mouse_btn", map[string]interface{}{"button": 3, "down": true})
			case WM_MBUTTONUP:
				client.SendEvent("mouse_btn", map[string]interface{}{"button": 3, "down": false})
			case WM_MOUSEWHEEL:
				hookStruct := (*MSLLHOOKSTRUCT)(unsafe.Pointer(lParam))
				// Raw delta is in multiples of WHEEL_DELTA (120), normalize to units
				delta := int(int16(hookStruct.MouseData >> 16)) / WHEEL_DELTA
				if delta != 0 {
					// Vertical scroll: dy is the delta (positive = up, negative = down)
					client.SendEvent("mouse_scroll", map[string]int{"dx": 0, "dy": delta})
				}
			case WM_MOUSEHWHEEL:
				hookStruct := (*MSLLHOOKSTRUCT)(unsafe.Pointer(lParam))
				delta := int(int16(hookStruct.MouseData >> 16)) / WHEEL_DELTA
				if delta != 0 {
					// Horizontal scroll: dx is the delta
					client.SendEvent("mouse_scroll", map[string]int{"dx": delta, "dy": 0})
				}
			}
			// Block all mouse events when controlling
			return 1
		}
	}
	ret, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return ret
}

// Keyboard hook - captures keyboard and handles hotkey
func keyboardHookProc(nCode int, wParam uintptr, lParam uintptr) uintptr {
	if nCode >= 0 && globalHandler != nil && globalHandler.capturing {
		hookStruct := (*KBDLLHOOKSTRUCT)(unsafe.Pointer(lParam))
		vkCode := int(hookStruct.VkCode)
		isKeyDown := (wParam == WM_KEYDOWN || wParam == WM_SYSKEYDOWN)

		client := globalHandler.client

		// Identify modifier keys
		isCtrl := (vkCode == VK_CONTROL || vkCode == 0xA2 || vkCode == 0xA3) // VK_CONTROL, VK_LCONTROL, VK_RCONTROL
		isShift := (vkCode == VK_SHIFT || vkCode == 0xA0 || vkCode == 0xA1)  // VK_SHIFT, VK_LSHIFT, VK_RSHIFT

		// Update our explicit modifier tracking BEFORE any logic
		if isCtrl {
			globalHandler.ctrlHeld = isKeyDown
		}
		if isShift {
			globalHandler.shiftHeld = isKeyDown
		}

		// Use our tracked state (not GetAsyncKeyState which gets corrupted)
		ctrlDown := globalHandler.ctrlHeld
		shiftDown := globalHandler.shiftHeld

		// FAILSAFE: Ctrl+Shift+Q immediately exits (ALWAYS works)
		if vkCode == VK_Q && isKeyDown && ctrlDown && shiftDown {
			log.Println("FAILSAFE: Ctrl+Shift+Q - emergency exit!")
			globalHandler.ShowCursor()
			os.Exit(0)
		}

		// Check for Ctrl+Shift+S hotkey to toggle control
		if vkCode == VK_S && isKeyDown && ctrlDown && shiftDown {
			now := time.Now()
			if now.Sub(globalHandler.lastToggleTime) > 500*time.Millisecond {
				globalHandler.lastToggleTime = now

				if client.IsControlling() {
					log.Println("HOTKEY: Ctrl+Shift+S - stopping control")
					globalHandler.ShowCursor()
					// Send key-up for any modifiers held on remote before stopping
					client.SendEvent("keyboard", map[string]interface{}{"key_code": VK_CONTROL, "scan_code": 0x1D, "down": false})
					client.SendEvent("keyboard", map[string]interface{}{"key_code": VK_SHIFT, "scan_code": 0x2A, "down": false})
					client.SetControlling(false)
				} else {
					log.Println("HOTKEY: Ctrl+Shift+S - starting control")
					client.SetControlling(true)
					globalHandler.HideCursor()
				}
			}
			return 1 // Consume the 'S' so it doesn't go to remote
		}

		// Forward keyboard events when controlling
		if client.IsControlling() {
			scanCode := int(hookStruct.ScanCode)
			client.SendEvent("keyboard", map[string]interface{}{
				"key_code":  vkCode,
				"scan_code": scanCode,
				"down":      isKeyDown,
			})
			return 1
		}
	}

	ret, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return ret
}

func (h *WindowsInputHandler) StopCapture() error {
	h.capturing = false

	if h.mouseHook != 0 {
		procUnhookWindowsHookEx.Call(h.mouseHook)
		h.mouseHook = 0
	}
	if h.keyboardHook != 0 {
		procUnhookWindowsHookEx.Call(h.keyboardHook)
		h.keyboardHook = 0
	}

	close(h.stopChan)
	return nil
}

// Injection methods for controlled side

func (h *WindowsInputHandler) InjectMouseMove(dx, dy int) error {
	if dx == 0 && dy == 0 {
		return nil
	}

	width, height := h.GetScreenSize()

	// Initialize virtual position
	if !h.virtualPosInitialized {
		var pt POINT
		procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		h.virtualX = int(pt.X)
		h.virtualY = int(pt.Y)
		h.virtualPosInitialized = true
	}

	// Update virtual position
	h.virtualX += dx
	h.virtualY += dy

	// Clamp to screen
	if h.virtualX < 0 {
		h.virtualX = 0
	}
	if h.virtualX >= width {
		h.virtualX = width - 1
	}
	if h.virtualY < 0 {
		h.virtualY = 0
	}
	if h.virtualY >= height {
		h.virtualY = height - 1
	}

	// Move cursor using SendInput with absolute positioning
	var input INPUT
	input.Type = INPUT_MOUSE
	input.Mi.Dx = int32((h.virtualX * 65535) / (width - 1))
	input.Mi.Dy = int32((h.virtualY * 65535) / (height - 1))
	input.Mi.DwFlags = MOUSEEVENTF_MOVE | MOUSEEVENTF_ABSOLUTE
	procSendInput.Call(1, uintptr(unsafe.Pointer(&input)), 40)

	return nil
}

func (h *WindowsInputHandler) InjectMouseButton(button int, down bool) error {
	var input INPUT
	input.Type = INPUT_MOUSE

	switch button {
	case 1:
		if down {
			input.Mi.DwFlags = MOUSEEVENTF_LEFTDOWN
		} else {
			input.Mi.DwFlags = MOUSEEVENTF_LEFTUP
		}
	case 2:
		if down {
			input.Mi.DwFlags = MOUSEEVENTF_RIGHTDOWN
		} else {
			input.Mi.DwFlags = MOUSEEVENTF_RIGHTUP
		}
	case 3:
		if down {
			input.Mi.DwFlags = MOUSEEVENTF_MIDDLEDOWN
		} else {
			input.Mi.DwFlags = MOUSEEVENTF_MIDDLEUP
		}
	}

	procSendInput.Call(1, uintptr(unsafe.Pointer(&input)), 40)
	return nil
}

func (h *WindowsInputHandler) InjectMouseWheel(delta int) error {
	var input INPUT
	input.Type = INPUT_MOUSE
	input.Mi.DwFlags = MOUSEEVENTF_WHEEL
	input.Mi.MouseData = uint32(delta * WHEEL_DELTA)
	procSendInput.Call(1, uintptr(unsafe.Pointer(&input)), 40)
	return nil
}

func (h *WindowsInputHandler) InjectMouseScroll(dx, dy int) error {
	// Vertical scroll
	if dy != 0 {
		var input INPUT
		input.Type = INPUT_MOUSE
		input.Mi.DwFlags = MOUSEEVENTF_WHEEL
		input.Mi.MouseData = uint32(dy * WHEEL_DELTA)
		procSendInput.Call(1, uintptr(unsafe.Pointer(&input)), 40)
	}
	// Horizontal scroll
	if dx != 0 {
		var input INPUT
		input.Type = INPUT_MOUSE
		input.Mi.DwFlags = MOUSEEVENTF_HWHEEL
		input.Mi.MouseData = uint32(dx * WHEEL_DELTA)
		procSendInput.Call(1, uintptr(unsafe.Pointer(&input)), 40)
	}
	return nil
}

func (h *WindowsInputHandler) InjectKey(keyCode int, scanCode int, down bool) error {
	var input INPUT_KB
	input.Type = INPUT_KEYBOARD
	input.Ki.WVk = uint16(keyCode)
	input.Ki.WScan = uint16(scanCode)

	if down {
		input.Ki.DwFlags = KEYEVENTF_SCANCODE
	} else {
		input.Ki.DwFlags = KEYEVENTF_SCANCODE | KEYEVENTF_KEYUP
	}

	// Extended keys
	extendedKeys := map[int]bool{
		0x21: true, 0x22: true, 0x23: true, 0x24: true, // PgUp, PgDn, End, Home
		0x25: true, 0x26: true, 0x27: true, 0x28: true, // Arrows
		0x2D: true, 0x2E: true, // Insert, Delete
		0x5B: true, 0x5C: true, // Win keys
		0x6F: true,             // Numpad divide
		0xA2: true, 0xA3: true, // Ctrl keys
	}
	if extendedKeys[keyCode] {
		input.Ki.DwFlags |= KEYEVENTF_EXTENDEDKEY
	}

	procSendInput.Call(1, uintptr(unsafe.Pointer(&input)), 40)
	return nil
}

func (h *WindowsInputHandler) Cleanup() {
	h.ShowCursor()
	if envDebug := os.Getenv("REMOOSE_DEBUG"); envDebug != "" {
		log.Println("Input handler cleanup complete")
	}
}
