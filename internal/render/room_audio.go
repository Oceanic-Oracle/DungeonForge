package render

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"

	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Reuse the game's own 24 kHz mono recordings. These readers are independent
// of the combat voices, so an echo can never steal or restart a hit sound.
type roomSamples [meleeSounds][2][]float32

func readRoomSamples() roomSamples {
	var bank roomSamples
	for kind := meleeSound(0); kind < meleeSounds; kind++ {
		for i := range bank[kind] {
			b, _ := meleeFiles.ReadFile(fmt.Sprintf("audio/%s%d.wav", meleeNames[kind], i))
			// TestMeleeSamples verifies the fixed PCM format of the embedded files.
			if len(b) <= 46 {
				continue
			}
			data := make([]float32, (len(b)-44)/2)
			for n := range data {
				x := float64(int16(binary.LittleEndian.Uint16(b[44+2*n:]))) / 32768
				if kind == swingSound {
					// Level the sharp blade transient and taper the ends. At
					// low playback rates a dry attack sounds like a footstep.
					fade := min(1, float64(min(n, len(data)-1-n))/800)
					x = .045 * math.Tanh(60*x) * fade
				}
				data[n] = float32(x)
			}
			bank[kind][i] = data
		}
	}
	return bank
}

type roomVoice struct {
	pcm              []float32
	pos, rate, level float32
}

func (v *roomVoice) read() float32 {
	i := int(v.pos)
	if i+1 >= len(v.pcm) {
		return 0
	}
	a, b := v.pcm[i], v.pcm[i+1]
	u := v.pos - float32(i)
	v.pos += v.rate
	return (a + (b-a)*u) * v.level
}

type roomEcho struct {
	line []float32
	head int
	low  float32
}

func (e *roomEcho) returnSample() float32 {
	e.low += .42 * (e.line[e.head] - e.low)
	return e.low
}

func (e *roomEcho) feed(v float32) {
	e.line[e.head] = v
	e.head++
	if e.head == len(e.line) {
		e.head = 0
	}
}

type roomReflections [4]roomEcho

func newRoomReflections(delays [4]int) (r roomReflections) {
	for i, n := range delays {
		r[i].line = make([]float32, n)
	}
	return r
}

// Four unequal stone-wall reflections. The orthogonal feedback matrix
// spreads a sound across the vault. High frequencies decay first.
func (r *roomReflections) reflect(send, decay float32) (a, b, c, d float32) {
	a, b = r[0].returnSample(), r[1].returnSample()
	c, d = r[2].returnSample(), r[3].returnSample()
	r[0].feed(.55*send + decay*(a+b+c+d))
	r[1].feed(.35*send + decay*(a-b+c-d))
	r[2].feed(-.45*send + decay*(a+b-c-d))
	r[3].feed(.4*send + decay*(a-b-c+d))
	return
}

type roomMix struct {
	front   bool
	bank    roomSamples
	rng     *rand.Rand
	air     [5]roomVoice
	distant roomVoice
	next    int
	taps    roomReflections
	low, dc float32
	gain    float32
}

func newRoomMix(bank roomSamples, run uint64) *roomMix {
	m := &roomMix{bank: bank, rng: rand.New(rand.NewPCG(run, 0x726f6f6d)), next: sampleRate * 4}
	m.taps = newRoomReflections([4]int{997, 1361, 1801, 2281})
	for i := range m.air {
		m.breath(i)
		m.air[i].pos = float32(len(m.air[i].pcm)) * float32(i) / float32(len(m.air))
	}
	return m
}

// Stagger the two recorded air swishes at different speeds, keeping
// the bass and the quieter upper drafts on independent clocks.
func (m *roomMix) breath(i int) {
	speed, level := .028+.047*m.rng.Float32(), float32(.42)
	if i >= 3 {
		speed, level = .10+.15*m.rng.Float32(), .14
	}
	m.air[i] = roomVoice{pcm: m.bank[swingSound][m.rng.IntN(2)], rate: speed, level: level}
}

func (m *roomMix) block(left, right []float32, target float32) {
	// Pull back quickly for combat, ease in slowly on entry or after a fight.
	k := float32(1.0 / (sampleRate * 1.1))
	if target < m.gain {
		k = 1.0 / (sampleRate * .23)
	}
	for i := range left {
		air := float32(0)
		for j := range m.air {
			v := &m.air[j]
			if int(v.pos)+1 >= len(v.pcm) {
				m.breath(j)
			}
			air += v.read()
		}
		if m.next == 0 {
			kind := [...]meleeSound{metalSound, boneSound, thirdSound}[m.rng.IntN(3)]
			m.distant = roomVoice{pcm: m.bank[kind][m.rng.IntN(2)], rate: .09 + .24*m.rng.Float32(), level: .12}
			m.next = sampleRate*(7+m.rng.IntN(11)) + m.rng.IntN(sampleRate)
			if m.front {
				// A smith working far behind the menu. Keep the loud, close
				// hammer strike for the actual start of the campaign.
				m.distant = roomVoice{pcm: m.bank[metalSound][m.rng.IntN(2)], rate: .58 + .2*m.rng.Float32(), level: .12}
				m.next = sampleRate * (4 + m.rng.IntN(7))
			}
		}
		m.next--
		m.low += .17 * (air - m.low)
		m.dc += .009 * (m.low - m.dc)
		dry := m.low - m.dc
		send := dry + m.distant.read()
		a, b, c, d := m.taps.reflect(send, .467)
		m.gain += k * (target - m.gain)
		const trim = 1.65
		left[i] = trim * m.gain * (.45*dry + .54*a + .3*b)
		right[i] = trim * m.gain * (.45*dry + .54*c + .3*d)
	}
}

// The raylib-go audio stream binding takes the number of float32 values
// as its frame count. Use two mono streams, one for each side.
type roomAudio struct {
	volume  float32
	front   bool
	streams [2]rl.AudioStream
	// Keep submitted PCM separate from the Go pointers in roomAudio. raylib
	// copies each mono block synchronously; the same backing store serves both
	// channels for the lifetime of the opened device.
	buffers *[2][blockSize]float32
	bank    roomSamples
	mix     *roomMix
}

func (a *roomAudio) load(bank roomSamples) {
	a.volume = 1
	a.bank = bank
	for i := range a.streams {
		stream := loadMonoStream()
		if !rl.IsAudioStreamValid(stream) {
			a.close()
			return
		}
		a.streams[i] = stream
		rl.SetAudioStreamPan(stream, float32(1-i))
	}
	a.buffers = new([2][blockSize]float32)
}

func roomVolume(s p.Snapshot) float32 {
	if s.Defeat || s.Victory {
		return 0
	}
	for _, room := range s.Rooms {
		if room.State == "active" {
			return .38
		}
	}
	return 1
}

func (a *roomAudio) update(s p.Snapshot) {
	if s.WaitingHost != 0 {
		a.pump(0, .52, true)
		return
	}
	a.pump(s.RunID, roomVolume(s), false)
}

func (a *roomAudio) pump(run uint64, target float32, front bool) {
	if a.streams[0].Buffer == nil {
		return
	}
	if a.front != front {
		a.stop()
		a.front = front
	}
	if a.mix == nil {
		if target == 0 {
			return
		}
		a.mix = newRoomMix(a.bank, run)
		a.mix.front = front
		for _, stream := range a.streams {
			rl.SetAudioStreamVolume(stream, a.volume)
			rl.PlayAudioStream(stream)
		}
	}
	for i := 0; i < 2 && rl.IsAudioStreamProcessed(a.streams[0]) && rl.IsAudioStreamProcessed(a.streams[1]); i++ {
		a.mix.block(a.buffers[0][:], a.buffers[1][:], target)
		for j, stream := range a.streams {
			rl.UpdateAudioStream(stream, a.buffers[j][:])
		}
	}
}

func (a *roomAudio) stop() {
	if a.mix != nil {
		for _, s := range a.streams {
			rl.StopAudioStream(s)
		}
		a.mix = nil
	}
}

func (a *roomAudio) close() {
	a.stop()
	for _, s := range a.streams {
		if s.Buffer != nil {
			rl.UnloadAudioStream(s)
		}
	}
	*a = roomAudio{}
}
