package main

import "golang.org/x/sys/windows"

var asyncKeyState = windows.NewLazySystemDLL("user32.dll").NewProc("GetAsyncKeyState")

// Only the supported keyboard and mouse controls (plus fixed UI shortcuts).
// Query the aggregate while the game's own window is focused and rearming;
// do not inspect text, retain key identities, or poll in the background. All
// supported key groups are included so remaps and alternate layouts work.
func physicalControlsHeld() (bool, bool) {
	if err := asyncKeyState.Find(); err != nil {
		return false, false
	}
	// The high bit is the current state; the low bit (a previous press) is
	// explicitly ignored. Poll no VK values outside the supported groups.
	for _, key := range [...]uintptr{
		0x01, 0x02, 0x04, 0x05, 0x06, // mouse and side buttons
		0x08, 0x09, 0x0d, 0x10, 0x11, 0x12, 0x1b, 0x20, // fixed UI, modifiers
		0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x2d, 0x2e, // navigation
		0x6a, 0x6b, 0x6d, 0x6e, 0x6f, // keypad operators
		0xa0, 0xa1, 0xa2, 0xa3, 0xa4, 0xa5, // left/right modifiers
		0xba, 0xbb, 0xbc, 0xbd, 0xbe, 0xbf, 0xc0, 0xdb, 0xdc, 0xdd, 0xde, 0xe2, // punctuation/layout
	} {
		state, _, _ := asyncKeyState.Call(key)
		if state&0x8000 != 0 {
			return true, true
		}
	}
	for _, group := range [...][2]uintptr{{0x30, 0x39}, {0x41, 0x5a}, {0x60, 0x69}, {0x70, 0x7b}} {
		for key := group[0]; key <= group[1]; key++ {
			state, _, _ := asyncKeyState.Call(key)
			if state&0x8000 != 0 {
				return true, true
			}
		}
	}
	return false, true
}
