package render

import (
	"encoding/binary"
	"log"
	"time"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

type gameAudio struct {
	sounds             map[cueID]rl.Sound
	events             actionSounds
	uiGain, combatGain float32
	lastUI             time.Time
	lastRun            uint64
}

func (a *gameAudio) load(bank roomSamples) {
	a.sounds = make(map[cueID]rl.Sound)
	a.uiGain, a.combatGain = .75, 1
	load := func(id cueID) {
		samples := effectPCM(id, bank)
		if len(samples) == 0 {
			log.Printf("missing effect for %s", id)
			return
		}
		data := make([]byte, len(samples)*2)
		for i, s := range samples {
			binary.LittleEndian.PutUint16(data[2*i:], uint16(int16(32767*s)))
		}
		// NewWave borrows the Go buffer. LoadSoundFromWave copies it to the device.
		sound := loadEffectSound(rl.NewWave(uint32(len(samples)), sampleRate, 16, 1, data))
		if rl.IsSoundValid(sound) {
			a.sounds[id] = sound
		} else {
			log.Printf("failed to load effect %s", id)
		}
	}
	for _, id := range []cueID{hoverCue, clickCue, anvilCue, bowCue, boltCue, dashCue, hurtCue, armorCue, crushCue, hostileCue} {
		load(id)
	}
	for _, class := range []p.ClassID{p.Guardian, p.Ranger, p.Cleric} {
		for _, skill := range config.UpgradeableSkills[class] {
			load(cueID(skill))
		}
	}
}

func (a *gameAudio) stop() {
	for _, s := range a.sounds {
		rl.StopSound(s)
	}
	a.events = actionSounds{}
}

func (a *gameAudio) close() {
	for _, s := range a.sounds {
		rl.UnloadSound(s)
	}
	*a = gameAudio{}
}

func (a *gameAudio) play(id cueID, level, pan, pitch float32) {
	sound, ok := a.sounds[id]
	if !ok || level <= 0 {
		return
	}
	rl.SetSoundVolume(sound, level)
	rl.SetSoundPan(sound, pan)
	rl.SetSoundPitch(sound, pitch)
	rl.PlaySound(sound)
}

func (a *gameAudio) ui(id cueID, now time.Time) {
	if id == hoverCue && now.Sub(a.lastUI) < 85*time.Millisecond {
		return
	}
	a.lastUI = now
	a.play(id, a.uiGain*.41, .5, 1)
}

func (a *gameAudio) preview(row, percent int) {
	if percent == 0 || row == 2 {
		return
	}
	if row == 1 {
		a.play(bowCue, float32(percent)*.006, .5, 1)
		return
	}
	a.play(clickCue, a.uiGain*.55, .5, 1)
}

// Keep the last run across ResetSession. Reinstalling the map or
// reconnecting to the same party must not strike the anvil again.
func (a *gameAudio) enter(s p.Snapshot) bool {
	if s.RunID == 0 || s.RunID == a.lastRun || s.WaitingHost != 0 || s.Training.Epoch != 0 || s.Defeat || s.Victory {
		return false
	}
	a.lastRun = s.RunID
	return true
}

func (r *Renderer) ConfigureAudio(m *Menu, muted bool) {
	m.muted = muted
	if muted {
		return
	}
	s := m.Settings
	r.EnableAudio(s.EffectsVolume)
	if r.rats[0].samples == nil {
		return
	}
	rl.SetMasterVolume(float32(s.EffectsVolume) / 100)
	m.audio = &r.sound
	r.sound.uiGain = float32(s.InterfaceVolume) / 100
	r.sound.combatGain = float32(s.CombatVolume) / 100
	r.melee.volume = r.sound.combatGain
	for i := range r.rats {
		r.rats[i].volume = r.sound.combatGain
	}
	r.ambience.volume = float32(s.AmbienceVolume) / 100
	for _, stream := range r.ambience.streams {
		if stream.Buffer != nil {
			rl.SetAudioStreamVolume(stream, r.ambience.volume)
		}
	}
	if s.CombatVolume == 0 {
		r.melee.silence()
		for id, sound := range r.sound.sounds {
			if id != anvilCue && id != clickCue && id != hoverCue {
				rl.StopSound(sound)
			}
		}
	}
	if s.InterfaceVolume == 0 {
		for _, id := range []cueID{anvilCue, clickCue, hoverCue} {
			if sound, ok := r.sound.sounds[id]; ok {
				rl.StopSound(sound)
			}
		}
	}
}

func (r *Renderer) FrontAudio() {
	r.ambience.pump(0, .52, true)
}
