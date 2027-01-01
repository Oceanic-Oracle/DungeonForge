//go:build windows && !cgo

package render

import (
	"unsafe"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// The packaged Windows client uses the DLL's own allocator.
func rayMemAlloc(size uint32) unsafe.Pointer { return rl.MemAlloc(size) }
func rayMemFree(ptr unsafe.Pointer)          { rl.MemFree(ptr) }
