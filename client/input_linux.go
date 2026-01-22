//go:build linux

package main

import (
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Linux input event codes
const (
	EV_SYN       = 0x00
	EV_KEY       = 0x01
	EV_REL       = 0x02
	EV_ABS       = 0x03

	REL_X        = 0x00
	REL_Y        = 0x01
	REL_WHEEL    = 0x08
	REL_HWHEEL   = 0x06

	BTN_LEFT     = 0x110
	BTN_RIGHT    = 0x111
	BTN_MIDDLE   = 0x112

	SYN_REPORT   = 0x00

	// uinput ioctls
	UI_SET_EVBIT  = 0x40045564
	UI_SET_KEYBIT = 0x40045565
	UI_SET_RELBIT = 0x40045566
	UI_DEV_CREATE = 0x5501
	UI_DEV_DESTROY = 0x5502

	// X11 related
	_XOpenDisplay  = "XOpenDisplay"
	_XCloseDisplay = "XCloseDisplay"
)

type inputEvent struct {
	Time  syscall.Timeval
	Type  uint16
	Code  uint16
	Value int32
}

type uinputUserDev struct {
	Name       [80]byte
	ID         inputID
	EffectsMax uint32
	Absmax     [64]int32
	Absmin     [64]int32
	Absfuzz    [64]int32
	Absflat    [64]int32
}

type inputID struct {
	Bustype uint16
	Vendor  uint16
	Product uint16
	Version uint16
}

type LinuxInputHandler struct {
	client      *Client
	uinputFd    int
	capturing   bool
	mu          sync.Mutex
	stopChan    chan struct{}
	screenW     int
	screenH     int
	lastX       int
	lastY       int
}

func NewPlatformInputHandler() (InputHandler, error) {
	h := &LinuxInputHandler{
		stopChan: make(chan struct{}),
		screenW:  1920, // Default, will try to detect
		screenH:  1080,
	}

	// Try to get screen size from X11 or environment
	h.detectScreenSize()

	return h, nil
}

func (h *LinuxInputHandler) detectScreenSize() {
	// Try reading from xrandr or X11
	// For simplicity, use environment variables or defaults
	// In production, you'd use X11 or Wayland APIs
	
	// Try to read from /sys or use xdpyinfo
	// For now, use reasonable defaults that can be overridden
	log.Println("Using default screen size 1920x1080 - override with REMOOSE_SCREEN_W and REMOOSE_SCREEN_H")
	
	if w := os.Getenv("REMOOSE_SCREEN_W"); w != "" {
		fmt.Sscanf(w, "%d", &h.screenW)
	}
	if ht := os.Getenv("REMOOSE_SCREEN_H"); ht != "" {
		fmt.Sscanf(ht, "%d", &h.screenH)
	}
}

func (h *LinuxInputHandler) GetScreenSize() (width, height int) {
	return h.screenW, h.screenH
}

func (h *LinuxInputHandler) GetMousePosition() (x, y int) {
	// Would need X11 or reading from /dev/input
	// For controller mode, we track this ourselves
	return h.lastX, h.lastY
}

func (h *LinuxInputHandler) SetMousePosition(x, y int) error {
	// Would need X11's XWarpPointer
	h.lastX = x
	h.lastY = y
	return nil
}

func (h *LinuxInputHandler) setupUinput() error {
	fd, err := syscall.Open("/dev/uinput", syscall.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return fmt.Errorf("failed to open /dev/uinput: %w (try running with sudo or add user to input group)", err)
	}
	h.uinputFd = fd

	// Enable event types
	syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), UI_SET_EVBIT, EV_KEY)
	syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), UI_SET_EVBIT, EV_REL)
	syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), UI_SET_EVBIT, EV_SYN)

	// Enable mouse buttons
	syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), UI_SET_KEYBIT, BTN_LEFT)
	syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), UI_SET_KEYBIT, BTN_RIGHT)
	syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), UI_SET_KEYBIT, BTN_MIDDLE)

	// Enable all keyboard keys (1-255)
	for i := 1; i < 256; i++ {
		syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), UI_SET_KEYBIT, uintptr(i))
	}

	// Enable relative axes
	syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), UI_SET_RELBIT, REL_X)
	syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), UI_SET_RELBIT, REL_Y)
	syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), UI_SET_RELBIT, REL_WHEEL)
	syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), UI_SET_RELBIT, REL_HWHEEL)

	// Create device
	var dev uinputUserDev
	copy(dev.Name[:], "Remoose Virtual Input")
	dev.ID.Bustype = 0x03 // BUS_USB
	dev.ID.Vendor = 0x1234
	dev.ID.Product = 0x5678
	dev.ID.Version = 1

	devBytes := (*[unsafe.Sizeof(dev)]byte)(unsafe.Pointer(&dev))[:]
	syscall.Write(fd, devBytes)

	syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), UI_DEV_CREATE, 0)

	// Give udev time to create device node
	time.Sleep(100 * time.Millisecond)

	log.Println("uinput device created")
	return nil
}

func (h *LinuxInputHandler) writeEvent(eventType uint16, code uint16, value int32) error {
	var tv syscall.Timeval
	syscall.Gettimeofday(&tv)

	event := inputEvent{
		Time:  tv,
		Type:  eventType,
		Code:  code,
		Value: value,
	}

	buf := make([]byte, 24) // sizeof(input_event) on 64-bit
	binary.LittleEndian.PutUint64(buf[0:], uint64(event.Time.Sec))
	binary.LittleEndian.PutUint64(buf[8:], uint64(event.Time.Usec))
	binary.LittleEndian.PutUint16(buf[16:], event.Type)
	binary.LittleEndian.PutUint16(buf[18:], event.Code)
	binary.LittleEndian.PutUint32(buf[20:], uint32(event.Value))

	_, err := syscall.Write(h.uinputFd, buf)
	return err
}

func (h *LinuxInputHandler) sync() error {
	return h.writeEvent(EV_SYN, SYN_REPORT, 0)
}

func (h *LinuxInputHandler) StartCapture(client *Client) error {
	h.client = client
	h.capturing = true

	// For controller mode on Linux, we'd need to:
	// 1. Grab the input devices (evdev)
	// 2. Read raw events
	// 3. Process edge detection
	// 4. Forward or pass through

	// This is complex and requires root or input group membership
	// For a simpler approach, use libinput or X11 input capture

	log.Println("Linux controller mode requires X11 - using polling fallback")
	log.Println("For best results, run with X11 and install xdotool")

	go h.pollMousePosition()

	return nil
}

func (h *LinuxInputHandler) pollMousePosition() {
	// Simple polling-based edge detection using xdotool
	// In production, use proper X11 event handling
	ticker := time.NewTicker(16 * time.Millisecond) // ~60fps
	defer ticker.Stop()

	for {
		select {
		case <-h.stopChan:
			return
		case <-ticker.C:
			if !h.capturing {
				continue
			}

			// Would use X11 to get mouse position
			// For now, this is a stub that needs X11 integration
		}
	}
}

func (h *LinuxInputHandler) StopCapture() error {
	h.capturing = false
	close(h.stopChan)
	return nil
}

func (h *LinuxInputHandler) InjectMouseMove(dx, dy int) error {
	if h.uinputFd == 0 {
		if err := h.setupUinput(); err != nil {
			return err
		}
	}

	if dx != 0 {
		h.writeEvent(EV_REL, REL_X, int32(dx))
	}
	if dy != 0 {
		h.writeEvent(EV_REL, REL_Y, int32(dy))
	}
	return h.sync()
}

func (h *LinuxInputHandler) InjectMouseButton(button int, down bool) error {
	if h.uinputFd == 0 {
		if err := h.setupUinput(); err != nil {
			return err
		}
	}

	var code uint16
	switch button {
	case 1:
		code = BTN_LEFT
	case 2:
		code = BTN_RIGHT
	case 3:
		code = BTN_MIDDLE
	default:
		return nil
	}

	value := int32(0)
	if down {
		value = 1
	}

	h.writeEvent(EV_KEY, code, value)
	return h.sync()
}

func (h *LinuxInputHandler) InjectMouseScroll(dx, dy int) error {
	if h.uinputFd == 0 {
		if err := h.setupUinput(); err != nil {
			return err
		}
	}

	if dy != 0 {
		h.writeEvent(EV_REL, REL_WHEEL, int32(dy))
	}
	if dx != 0 {
		h.writeEvent(EV_REL, REL_HWHEEL, int32(dx))
	}
	return h.sync()
}

func (h *LinuxInputHandler) InjectKey(keyCode, scanCode int, down bool) error {
	if h.uinputFd == 0 {
		if err := h.setupUinput(); err != nil {
			return err
		}
	}

	// Linux uses different keycodes than Windows
	// This is a simplified mapping - you may need a full keycode translation table
	linuxCode := windowsToLinuxKeycode(keyCode)

	value := int32(0)
	if down {
		value = 1
	}

	h.writeEvent(EV_KEY, uint16(linuxCode), value)
	return h.sync()
}

// Simplified Windows to Linux keycode mapping
func windowsToLinuxKeycode(vk int) int {
	// This is a basic mapping - extend as needed
	mapping := map[int]int{
		// Letters A-Z (Windows: 0x41-0x5A, Linux: 30-38, 44-50, etc.)
		0x41: 30, 0x42: 48, 0x43: 46, 0x44: 32, 0x45: 18,
		0x46: 33, 0x47: 34, 0x48: 35, 0x49: 23, 0x4A: 36,
		0x4B: 37, 0x4C: 38, 0x4D: 50, 0x4E: 49, 0x4F: 24,
		0x50: 25, 0x51: 16, 0x52: 19, 0x53: 31, 0x54: 20,
		0x55: 22, 0x56: 47, 0x57: 17, 0x58: 45, 0x59: 21,
		0x5A: 44,
		
		// Numbers 0-9 (Windows: 0x30-0x39, Linux: 11, 2-10)
		0x30: 11, 0x31: 2, 0x32: 3, 0x33: 4, 0x34: 5,
		0x35: 6, 0x36: 7, 0x37: 8, 0x38: 9, 0x39: 10,
		
		// Function keys
		0x70: 59,  // F1
		0x71: 60,  // F2
		0x72: 61,  // F3
		0x73: 62,  // F4
		0x74: 63,  // F5
		0x75: 64,  // F6
		0x76: 65,  // F7
		0x77: 66,  // F8
		0x78: 67,  // F9
		0x79: 68,  // F10
		0x7A: 87,  // F11
		0x7B: 88,  // F12
		
		// Special keys
		0x1B: 1,   // Escape
		0x09: 15,  // Tab
		0x14: 58,  // Caps Lock
		0x10: 42,  // Left Shift
		0x11: 29,  // Left Ctrl
		0x12: 56,  // Left Alt
		0x20: 57,  // Space
		0x0D: 28,  // Enter
		0x08: 14,  // Backspace
		
		// Arrow keys
		0x25: 105, // Left
		0x26: 103, // Up
		0x27: 106, // Right
		0x28: 108, // Down
		
		// Other
		0x2D: 110, // Insert
		0x2E: 111, // Delete
		0x24: 102, // Home
		0x23: 107, // End
		0x21: 104, // Page Up
		0x22: 109, // Page Down
	}

	if code, ok := mapping[vk]; ok {
		return code
	}
	return vk // Return as-is if no mapping
}
