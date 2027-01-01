//go:build cgo

package render

/* Match raylib.h. The cgo backend of raylib-go v0.55.1 links these two
symbols but does not expose Go wrappers. Use raylib's allocator, not
Go slices or libc malloc: the model routines may take ownership. */

// extern void *MemAlloc(unsigned int size);
// extern void MemFree(void *ptr);
import "C"

import "unsafe"

func rayMemAlloc(size uint32) unsafe.Pointer { return C.MemAlloc(C.uint(size)) }
func rayMemFree(ptr unsafe.Pointer)          { C.MemFree(ptr) }
