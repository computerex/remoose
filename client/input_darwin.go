//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework CoreGraphics -framework CoreFoundation -framework AppKit

#include <CoreGraphics/CoreGraphics.h>
#include <AppKit/AppKit.h>

// Screen size
void getScreenSize(int *width, int *height) {
    CGDirectDisplayID mainDisplay = CGMainDisplayID();
    *width = (int)CGDisplayPixelsWide(mainDisplay);
    *height = (int)CGDisplayPixelsHigh(mainDisplay);
}

// Mouse position
void getMousePosition(int *x, int *y) {
    CGEventRef event = CGEventCreate(NULL);
    CGPoint loc = CGEventGetLocation(event);
    *x = (int)loc.x;
    *y = (int)loc.y;
    CFRelease(event);
}

// Set mouse position
void setMousePosition(int x, int y) {
    CGWarpMouseCursorPosition(CGPointMake(x, y));
}

// Mouse move
void injectMouseMove(int dx, int dy) {
    CGEventRef event = CGEventCreateMouseEvent(NULL, kCGEventMouseMoved, 
        CGPointMake(0, 0), kCGMouseButtonLeft);
    CGEventSetIntegerValueField(event, kCGMouseEventDeltaX, dx);
    CGEventSetIntegerValueField(event, kCGMouseEventDeltaY, dy);
    CGEventPost(kCGHIDEventTap, event);
    CFRelease(event);
}

// Mouse button
void injectMouseButton(int button, int down) {
    CGEventType eventType;
    CGMouseButton cgButton;
    
    switch (button) {
        case 1: // Left
            cgButton = kCGMouseButtonLeft;
            eventType = down ? kCGEventLeftMouseDown : kCGEventLeftMouseUp;
            break;
        case 2: // Right
            cgButton = kCGMouseButtonRight;
            eventType = down ? kCGEventRightMouseDown : kCGEventRightMouseUp;
            break;
        case 3: // Middle
            cgButton = kCGMouseButtonCenter;
            eventType = down ? kCGEventOtherMouseDown : kCGEventOtherMouseUp;
            break;
        default:
            return;
    }
    
    CGEventRef event = CGEventCreate(NULL);
    CGPoint loc = CGEventGetLocation(event);
    CFRelease(event);
    
    CGEventRef mouseEvent = CGEventCreateMouseEvent(NULL, eventType, loc, cgButton);
    CGEventPost(kCGHIDEventTap, mouseEvent);
    CFRelease(mouseEvent);
}

// Mouse scroll
void injectMouseScroll(int dx, int dy) {
    CGEventRef event = CGEventCreateScrollWheelEvent(NULL, kCGScrollEventUnitLine, 2, dy, dx);
    CGEventPost(kCGHIDEventTap, event);
    CFRelease(event);
}

// Keyboard
void injectKey(int keyCode, int down) {
    CGEventRef event = CGEventCreateKeyboardEvent(NULL, (CGKeyCode)keyCode, down);
    CGEventPost(kCGHIDEventTap, event);
    CFRelease(event);
}

// Global event tap
static CFMachPortRef eventTap = NULL;
static CFRunLoopSourceRef runLoopSource = NULL;
static int isCapturing = 0;

// Callback function pointer types
typedef void (*MouseMoveCallback)(int dx, int dy);
typedef void (*MouseButtonCallback)(int button, int down);
typedef void (*MouseScrollCallback)(int dx, int dy);
typedef void (*KeyboardCallback)(int keyCode, int down);
typedef int (*EdgeCheckCallback)(int x, int y);

static MouseMoveCallback mouseMoveCallback = NULL;
static MouseButtonCallback mouseButtonCallback = NULL;
static MouseScrollCallback mouseScrollCallback = NULL;
static KeyboardCallback keyboardCallback = NULL;
static EdgeCheckCallback edgeCheckCallback = NULL;

static int lastX = 0, lastY = 0;
static int controlling = 0;

CGEventRef eventTapCallback(CGEventTapProxy proxy, CGEventType type, CGEventRef event, void *refcon) {
    if (!isCapturing) {
        return event;
    }
    
    CGPoint loc = CGEventGetLocation(event);
    int x = (int)loc.x;
    int y = (int)loc.y;
    
    switch (type) {
        case kCGEventMouseMoved:
        case kCGEventLeftMouseDragged:
        case kCGEventRightMouseDragged:
        case kCGEventOtherMouseDragged:
            if (!controlling) {
                // Check edge
                if (edgeCheckCallback && edgeCheckCallback(x, y)) {
                    controlling = 1;
                    lastX = x;
                    lastY = y;
                    return NULL; // Block event
                }
            } else {
                int dx = x - lastX;
                int dy = y - lastY;
                if (mouseMoveCallback && (dx != 0 || dy != 0)) {
                    mouseMoveCallback(dx, dy);
                }
                // Keep cursor at edge - handled in Go
                lastX = x;
                lastY = y;
                return NULL;
            }
            break;
            
        case kCGEventLeftMouseDown:
            if (controlling && mouseButtonCallback) {
                mouseButtonCallback(1, 1);
                return NULL;
            }
            break;
        case kCGEventLeftMouseUp:
            if (controlling && mouseButtonCallback) {
                mouseButtonCallback(1, 0);
                return NULL;
            }
            break;
        case kCGEventRightMouseDown:
            if (controlling && mouseButtonCallback) {
                mouseButtonCallback(2, 1);
                return NULL;
            }
            break;
        case kCGEventRightMouseUp:
            if (controlling && mouseButtonCallback) {
                mouseButtonCallback(2, 0);
                return NULL;
            }
            break;
        case kCGEventOtherMouseDown:
            if (controlling && mouseButtonCallback) {
                mouseButtonCallback(3, 1);
                return NULL;
            }
            break;
        case kCGEventOtherMouseUp:
            if (controlling && mouseButtonCallback) {
                mouseButtonCallback(3, 0);
                return NULL;
            }
            break;
            
        case kCGEventScrollWheel:
            if (controlling && mouseScrollCallback) {
                int dy = (int)CGEventGetIntegerValueField(event, kCGScrollWheelEventDeltaAxis1);
                int dx = (int)CGEventGetIntegerValueField(event, kCGScrollWheelEventDeltaAxis2);
                mouseScrollCallback(dx, dy);
                return NULL;
            }
            break;
            
        case kCGEventKeyDown:
            if (controlling) {
                int keyCode = (int)CGEventGetIntegerValueField(event, kCGKeyboardEventKeycode);
                // Escape key exits control
                if (keyCode == 53) {
                    controlling = 0;
                    return NULL;
                }
                if (keyboardCallback) {
                    keyboardCallback(keyCode, 1);
                }
                return NULL;
            }
            break;
        case kCGEventKeyUp:
            if (controlling && keyboardCallback) {
                int keyCode = (int)CGEventGetIntegerValueField(event, kCGKeyboardEventKeycode);
                keyboardCallback(keyCode, 0);
                return NULL;
            }
            break;
            
        case kCGEventTapDisabledByTimeout:
        case kCGEventTapDisabledByUserInput:
            CGEventTapEnable(eventTap, true);
            break;
    }
    
    return event;
}

int startEventTap() {
    CGEventMask eventMask = (
        CGEventMaskBit(kCGEventMouseMoved) |
        CGEventMaskBit(kCGEventLeftMouseDragged) |
        CGEventMaskBit(kCGEventRightMouseDragged) |
        CGEventMaskBit(kCGEventOtherMouseDragged) |
        CGEventMaskBit(kCGEventLeftMouseDown) |
        CGEventMaskBit(kCGEventLeftMouseUp) |
        CGEventMaskBit(kCGEventRightMouseDown) |
        CGEventMaskBit(kCGEventRightMouseUp) |
        CGEventMaskBit(kCGEventOtherMouseDown) |
        CGEventMaskBit(kCGEventOtherMouseUp) |
        CGEventMaskBit(kCGEventScrollWheel) |
        CGEventMaskBit(kCGEventKeyDown) |
        CGEventMaskBit(kCGEventKeyUp)
    );
    
    eventTap = CGEventTapCreate(
        kCGHIDEventTap,
        kCGHeadInsertEventTap,
        kCGEventTapOptionDefault,
        eventMask,
        eventTapCallback,
        NULL
    );
    
    if (!eventTap) {
        return -1;
    }
    
    runLoopSource = CFMachPortCreateRunLoopSource(kCFAllocatorDefault, eventTap, 0);
    CFRunLoopAddSource(CFRunLoopGetCurrent(), runLoopSource, kCFRunLoopCommonModes);
    CGEventTapEnable(eventTap, true);
    isCapturing = 1;
    
    return 0;
}

void stopEventTap() {
    isCapturing = 0;
    controlling = 0;
    
    if (eventTap) {
        CGEventTapEnable(eventTap, false);
        CFRelease(eventTap);
        eventTap = NULL;
    }
    
    if (runLoopSource) {
        CFRelease(runLoopSource);
        runLoopSource = NULL;
    }
}

void setControlling(int ctrl) {
    controlling = ctrl;
}

int getControlling() {
    return controlling;
}

void setCallbacks(MouseMoveCallback mm, MouseButtonCallback mb, MouseScrollCallback ms, KeyboardCallback kb, EdgeCheckCallback ec) {
    mouseMoveCallback = mm;
    mouseButtonCallback = mb;
    mouseScrollCallback = ms;
    keyboardCallback = kb;
    edgeCheckCallback = ec;
}
*/
import "C"

import (
	"fmt"
	"log"
	"sync"
)

type DarwinInputHandler struct {
	client       *Client
	mu           sync.Mutex
	capturing    bool
}

var darwinHandler *DarwinInputHandler

//export goMouseMoveCallback
func goMouseMoveCallback(dx, dy C.int) {
	if darwinHandler != nil && darwinHandler.client != nil {
		darwinHandler.client.SendEvent("mouse_move", map[string]int{"dx": int(dx), "dy": int(dy)})
	}
}

//export goMouseButtonCallback
func goMouseButtonCallback(button, down C.int) {
	if darwinHandler != nil && darwinHandler.client != nil {
		darwinHandler.client.SendEvent("mouse_btn", map[string]interface{}{"button": int(button), "down": down != 0})
	}
}

//export goMouseScrollCallback
func goMouseScrollCallback(dx, dy C.int) {
	if darwinHandler != nil && darwinHandler.client != nil {
		darwinHandler.client.SendEvent("mouse_scroll", map[string]int{"dx": int(dx), "dy": int(dy)})
	}
}

//export goKeyboardCallback
func goKeyboardCallback(keyCode, down C.int) {
	if darwinHandler != nil && darwinHandler.client != nil {
		darwinHandler.client.SendEvent("keyboard", map[string]interface{}{
			"key_code":  int(keyCode),
			"scan_code": int(keyCode),
			"down":      down != 0,
		})
	}
}

//export goEdgeCheckCallback
func goEdgeCheckCallback(x, y C.int) C.int {
	if darwinHandler == nil || darwinHandler.client == nil {
		return 0
	}
	
	client := darwinHandler.client
	width, _ := darwinHandler.GetScreenSize()
	threshold := client.config.EdgeThreshold
	edgeSide := client.config.EdgeSide
	
	hitEdge := false
	if edgeSide == "right" && int(x) >= width-threshold {
		hitEdge = true
	} else if edgeSide == "left" && int(x) <= threshold {
		hitEdge = true
	}
	
	if hitEdge {
		client.SetControlling(true)
		return 1
	}
	return 0
}

func NewPlatformInputHandler() (InputHandler, error) {
	return &DarwinInputHandler{}, nil
}

func (h *DarwinInputHandler) GetScreenSize() (width, height int) {
	var w, ht C.int
	C.getScreenSize(&w, &ht)
	return int(w), int(ht)
}

func (h *DarwinInputHandler) GetMousePosition() (x, y int) {
	var px, py C.int
	C.getMousePosition(&px, &py)
	return int(px), int(py)
}

func (h *DarwinInputHandler) SetMousePosition(x, y int) error {
	C.setMousePosition(C.int(x), C.int(y))
	return nil
}

func (h *DarwinInputHandler) StartCapture(client *Client) error {
	h.client = client
	h.capturing = true
	darwinHandler = h
	
	// Note: On macOS, you need to grant Accessibility permissions
	// System Preferences -> Security & Privacy -> Privacy -> Accessibility
	
	log.Println("Note: Ensure Accessibility permissions are granted in System Preferences")
	
	// Start event tap in a goroutine
	go func() {
		// Set up callbacks (in real implementation, use cgo function pointers)
		// For now, the C code handles callbacks directly
		
		ret := C.startEventTap()
		if ret != 0 {
			log.Println("Failed to start event tap - ensure Accessibility permissions are granted")
			return
		}
		
		log.Println("Event tap started")
		
		// Run the event loop
		// Note: This blocks, so we need proper run loop handling
		select {}
	}()
	
	return nil
}

func (h *DarwinInputHandler) StopCapture() error {
	h.capturing = false
	C.stopEventTap()
	return nil
}

func (h *DarwinInputHandler) InjectMouseMove(dx, dy int) error {
	C.injectMouseMove(C.int(dx), C.int(dy))
	return nil
}

func (h *DarwinInputHandler) InjectMouseButton(button int, down bool) error {
	d := 0
	if down {
		d = 1
	}
	C.injectMouseButton(C.int(button), C.int(d))
	return nil
}

func (h *DarwinInputHandler) InjectMouseScroll(dx, dy int) error {
	C.injectMouseScroll(C.int(dx), C.int(dy))
	return nil
}

func (h *DarwinInputHandler) InjectKey(keyCode, scanCode int, down bool) error {
	d := 0
	if down {
		d = 1
	}
	C.injectKey(C.int(keyCode), C.int(d))
	return nil
}
