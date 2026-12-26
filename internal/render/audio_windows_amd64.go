//go:build !cgo

package render

import (
	"syscall"
	"unsafe"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// On Win64 large structs are returned through a hidden first argument.
// raylib-go v0.55.1's purego wrappers pass a stack address as uintptr.
// If the stack moves during the call, the returned stream can be all zeroes
// even though raylib initialized it. LazyProc.Call keeps the output alive
// at a stable address. Use the same DLL already loaded by raylib-go.
var (
	audioDLL       = syscall.NewLazyDLL("raylib.dll")
	loadStreamProc = audioDLL.NewProc("LoadAudioStream")
	loadWaveProc   = audioDLL.NewProc("LoadWaveFromMemory")
	loadSoundProc  = audioDLL.NewProc("LoadSoundFromWave")
)

func loadMonoStream() (stream rl.AudioStream) {
	loadStreamProc.Call(uintptr(unsafe.Pointer(&stream)), sampleRate, 32, 1)
	return
}

func loadEffectWave(data []byte) (wave rl.Wave) {
	ext := [...]byte{'.', 'w', 'a', 'v', 0}
	loadWaveProc.Call(uintptr(unsafe.Pointer(&wave)), uintptr(unsafe.Pointer(&ext[0])), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)))
	return
}

func loadEffectSound(wave rl.Wave) (sound rl.Sound) {
	loadSoundProc.Call(uintptr(unsafe.Pointer(&sound)), uintptr(unsafe.Pointer(&wave)))
	return
}
