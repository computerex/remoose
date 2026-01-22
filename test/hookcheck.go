package main

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	procGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")
	procGetCursorPos     = user32.NewProc("GetCursorPos")
	procSetCursorPos     = user32.NewProc("SetCursorPos")
	procSendInput        = user32.NewProc("SendInput")
	procGetSystemMetrics = user32.NewProc("GetSystemMetrics")
)

const (
	VK_CONTROL = 0x11
	VK_SHIFT   = 0x10
	VK_S       = 0x53

	SM_CXSCREEN = 0
	SM_CYSCREEN = 1

	INPUT_MOUSE     = 0
	MOUSEEVENTF_MOVE = 0x0001
)

type POINT struct {
	X, Y int32
}

type MOUSEINPUT struct {
	Dx          int32
	Dy          int32
	MouseData   uint32
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

type INPUT struct {
	Type uint32
	_    [4]byte
	Mi   MOUSEINPUT
}

func main() {
	fmt.Println("=== Remoose Component Test ===")
	fmt.Println()

	// Test 1: Screen size
	fmt.Println("TEST 1: Screen Size")
	w, _, _ := procGetSystemMetrics.Call(SM_CXSCREEN)
	h, _, _ := procGetSystemMetrics.Call(SM_CYSCREEN)
	centerX := int(w) / 2
	centerY := int(h) / 2
	fmt.Printf("  Screen: %dx%d, Center: (%d, %d)\n", w, h, centerX, centerY)
	fmt.Println()

	// Test 2: Cursor position
	fmt.Println("TEST 2: Cursor Position")
	var pt POINT
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	fmt.Printf("  Current cursor: (%d, %d)\n", pt.X, pt.Y)
	fmt.Println()

	// Test 3: SetCursorPos
	fmt.Println("TEST 3: SetCursorPos (moving to center)")
	ret, _, err := procSetCursorPos.Call(uintptr(centerX), uintptr(centerY))
	fmt.Printf("  SetCursorPos returned: %d (err: %v)\n", ret, err)
	time.Sleep(100 * time.Millisecond)
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	fmt.Printf("  Cursor after warp: (%d, %d)\n", pt.X, pt.Y)
	if int(pt.X) == centerX && int(pt.Y) == centerY {
		fmt.Println("  ✓ SetCursorPos WORKS")
	} else {
		fmt.Printf("  ✗ SetCursorPos FAILED - expected (%d,%d) got (%d,%d)\n", centerX, centerY, pt.X, pt.Y)
	}
	fmt.Println()

	// Test 4: SendInput for mouse move
	fmt.Println("TEST 4: SendInput Mouse Move (moving +50, +50)")
	var input INPUT
	input.Type = INPUT_MOUSE
	input.Mi.Dx = 50
	input.Mi.Dy = 50
	input.Mi.DwFlags = MOUSEEVENTF_MOVE

	ret, _, err = procSendInput.Call(1, uintptr(unsafe.Pointer(&input)), 40)
	fmt.Printf("  SendInput returned: %d (err: %v)\n", ret, err)
	time.Sleep(100 * time.Millisecond)
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	fmt.Printf("  Cursor after SendInput: (%d, %d)\n", pt.X, pt.Y)
	expectedX := centerX + 50
	expectedY := centerY + 50
	if int(pt.X) == expectedX && int(pt.Y) == expectedY {
		fmt.Println("  ✓ SendInput Mouse Move WORKS")
	} else {
		fmt.Printf("  ✗ SendInput FAILED - expected (%d,%d) got (%d,%d)\n", expectedX, expectedY, pt.X, pt.Y)
		fmt.Println("  NOTE: This might fail if another program moved the cursor")
	}
	fmt.Println()

	// Test 5: GetAsyncKeyState
	fmt.Println("TEST 5: GetAsyncKeyState - Press Ctrl+Shift+S within 5 seconds...")
	detected := false
	for i := 0; i < 50; i++ {
		ctrlState, _, _ := procGetAsyncKeyState.Call(uintptr(VK_CONTROL))
		shiftState, _, _ := procGetAsyncKeyState.Call(uintptr(VK_SHIFT))
		sState, _, _ := procGetAsyncKeyState.Call(uintptr(VK_S))
		
		ctrlHeld := (ctrlState & 0x8000) != 0
		shiftHeld := (shiftState & 0x8000) != 0
		sHeld := (sState & 0x8000) != 0

		if sHeld {
			fmt.Printf("  S detected! Ctrl=%v Shift=%v\n", ctrlHeld, shiftHeld)
			if ctrlHeld && shiftHeld {
				fmt.Println("  ✓ Ctrl+Shift+S detected correctly!")
				detected = true
				break
			} else {
				fmt.Println("  ✗ S pressed but modifiers not detected")
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !detected {
		fmt.Println("  No Ctrl+Shift+S detected in 5 seconds")
	}
	fmt.Println()

	// Test 6: Simulated delta calculation
	fmt.Println("TEST 6: Delta Calculation Simulation")
	// Warp to center
	procSetCursorPos.Call(uintptr(centerX), uintptr(centerY))
	time.Sleep(50 * time.Millisecond)
	
	fmt.Println("  Move your mouse now... (watching for 3 seconds)")
	for i := 0; i < 30; i++ {
		procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		x := int(pt.X)
		y := int(pt.Y)
		
		if x != centerX || y != centerY {
			dx := x - centerX
			dy := y - centerY
			fmt.Printf("  Delta: dx=%d, dy=%d (pos=%d,%d)\n", dx, dy, x, y)
			
			// Warp back to center
			procSetCursorPos.Call(uintptr(centerX), uintptr(centerY))
		}
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Println()

	fmt.Println("=== Test Complete ===")
	fmt.Println()
	fmt.Println("If SendInput failed, try running as Administrator.")
	fmt.Println("Press Enter to exit...")
	fmt.Scanln()
}
