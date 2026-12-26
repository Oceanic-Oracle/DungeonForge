//go:build !windows || !amd64 || cgo

package render

import rl "github.com/gen2brain/raylib-go/raylib"

func loadMonoStream() rl.AudioStream { return rl.LoadAudioStream(sampleRate, 32, 1) }
func loadEffectWave(data []byte) rl.Wave {
	return rl.LoadWaveFromMemory(".wav", data, int32(len(data)))
}
func loadEffectSound(wave rl.Wave) rl.Sound { return rl.LoadSoundFromWave(wave) }
