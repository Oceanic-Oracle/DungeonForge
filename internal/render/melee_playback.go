package render

import (
	"embed"
	"fmt"

	rl "github.com/gen2brain/raylib-go/raylib"
)

//go:embed audio/*.wav
var meleeFiles embed.FS

var meleeNames = [meleeSounds]string{"swing", "bone", "metal", "flesh", "third", "guardian_air", "guardian_heavy_air"}

const meleeVoiceLimit = 6

type meleeAudio struct {
	volume   float32
	timeline meleeTimeline
	loaded   bool
	sounds   [meleeSounds][2]rl.Sound
}

func (a *meleeAudio) load() {
	for kind, name := range meleeNames {
		for variant := range a.sounds[kind] {
			data, err := meleeFiles.ReadFile(fmt.Sprintf("audio/%s%d.wav", name, variant))
			if err != nil || len(data) == 0 {
				a.close()
				return
			}
			wave := loadEffectWave(data)
			if !rl.IsWaveValid(wave) {
				a.close()
				return
			}
			sound := loadEffectSound(wave)
			rl.UnloadWave(wave)
			if !rl.IsSoundValid(sound) {
				a.close()
				return
			}
			a.sounds[kind][variant] = sound
		}
	}
	a.loaded = true
	a.volume = 1
}

func (a *meleeAudio) play(c meleeCue) {
	if !a.loaded || a.volume == 0 {
		return
	}
	// Each sample is one raylib voice. Never restart a playing sample.
	active := 0
	for _, pair := range a.sounds {
		for _, sound := range pair {
			if rl.IsSoundPlaying(sound) {
				active++
			}
		}
	}
	if active >= meleeVoiceLimit {
		return
	}
	pair := a.sounds[c.kind]
	sound := pair[c.variant]
	if rl.IsSoundPlaying(sound) {
		sound = pair[1-c.variant]
		if rl.IsSoundPlaying(sound) {
			return
		}
	}
	rl.SetSoundVolume(sound, c.gain*a.volume)
	rl.SetSoundPan(sound, c.pan)
	rl.PlaySound(sound)
}

func (a *meleeAudio) stop() {
	a.timeline = meleeTimeline{}
	a.silence()
}

func (a *meleeAudio) silence() {
	if a.loaded {
		for _, pair := range a.sounds {
			for _, sound := range pair {
				rl.StopSound(sound)
			}
		}
	}
}

func (a *meleeAudio) close() {
	a.stop()
	for _, pair := range a.sounds {
		for _, sound := range pair {
			if sound.FrameCount > 0 {
				rl.UnloadSound(sound)
			}
		}
	}
	*a = meleeAudio{}
}
