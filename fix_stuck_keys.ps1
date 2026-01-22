# Fix stuck keys/buttons by sending "key up" for all common keys
# Run this on the machine that has stuck input

Add-Type @"
using System;
using System.Runtime.InteropServices;

public class InputFixer {
    [DllImport("user32.dll")]
    public static extern void keybd_event(byte bVk, byte bScan, uint dwFlags, UIntPtr dwExtraInfo);
    
    [DllImport("user32.dll")]
    public static extern void mouse_event(uint dwFlags, int dx, int dy, uint dwData, UIntPtr dwExtraInfo);
    
    public const uint KEYEVENTF_KEYUP = 0x0002;
    public const uint MOUSEEVENTF_LEFTUP = 0x0004;
    public const uint MOUSEEVENTF_RIGHTUP = 0x0010;
    public const uint MOUSEEVENTF_MIDDLEUP = 0x0040;
    
    public static void ReleaseAllKeys() {
        // Release mouse buttons
        mouse_event(MOUSEEVENTF_LEFTUP, 0, 0, 0, UIntPtr.Zero);
        mouse_event(MOUSEEVENTF_RIGHTUP, 0, 0, 0, UIntPtr.Zero);
        mouse_event(MOUSEEVENTF_MIDDLEUP, 0, 0, 0, UIntPtr.Zero);
        
        // Release all possible virtual keys (0-255)
        for (byte i = 0; i < 255; i++) {
            keybd_event(i, 0, KEYEVENTF_KEYUP, UIntPtr.Zero);
        }
    }
}
"@

Write-Host "Releasing all stuck keys and mouse buttons..." -ForegroundColor Yellow
[InputFixer]::ReleaseAllKeys()
Write-Host "Done! All keys and mouse buttons should be released." -ForegroundColor Green
