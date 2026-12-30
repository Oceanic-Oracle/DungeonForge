package render

import (
	"log"
	"math"
	"math/rand/v2"

	rl "github.com/gen2brain/raylib-go/raylib"
)

const sampleRate = 24000
const blockSize = 2048

type ratChorus [11]ratVoice
type ratVoice struct {
	volume    float32
	stream    rl.AudioStream
	samples   []float32
	cursor    int
	playing   bool
	gain, pan float32
}

// Three sources behind the door. Unequal loop lengths let the groups of
// footsteps pass each other without repeating the same combined pattern.
func hordeLoop(bank roomSamples, lane int) []float32 {
	rng := rand.New(rand.NewPCG(917, uint64(lane)))
	out := make([]float32, [...]int{139, 191, 163}[lane]*blockSize)
	layer := func(at int, kind meleeSound, rate, level float32) {
		v := roomVoice{pcm: bank[kind][rng.IntN(2)], rate: rate, level: level}
		for i := at * sampleRate / 1000; int(v.pos)+1 < len(v.pcm); i++ {
			out[i%len(out)] += v.read()
		}
	}
	duration := len(out) * 1000 / sampleRate
	if lane == 1 {
		// A heavy body hits the door. The fittings rattle just afterwards.
		for at := 480; at < duration; at += 1650 + rng.IntN(1850) {
			layer(at, thirdSound, .62+.23*rng.Float32(), .54)
			layer(at+28, metalSound, .29+.09*rng.Float32(), .16)
			layer(at+115, boneSound, .42, .11)
			if rng.IntN(3) != 0 {
				layer(at+320+rng.IntN(240), thirdSound, .73, .36)
			}
		}
	} else {
		// A short rush of feet, with a different pace and weight each time.
		for at := 50 + lane*145; at < duration; at += 180 + rng.IntN(460) {
			stride := 125 + rng.IntN(140)
			layer(at, guardianHeavyAirSound, .24+.12*rng.Float32(), .13)
			for range 4 + rng.IntN(6) {
				level := .11 + .13*rng.Float32()
				layer(at, fleshSound, .52+.41*rng.Float32(), level)
				layer(at+27+rng.IntN(35), boneSound, .35+.45*rng.Float32(), level*.52)
				at += stride + rng.IntN(65)
			}
			layer(at-100, guardianAirSound, .28+.1*rng.Float32(), .085)
		}
	}
	// Muffle the direct sound and let it reflect off the stone. Prime the
	// filters with the tail so the room does not fall silent at the seam.
	taps := newRoomReflections([4]int{811, 1069, 1559, 2017})
	var low, dc float32
	for i := -2 * sampleRate; i < len(out); i++ {
		low += .15 * (out[(i+len(out))%len(out)] - low)
		dc += .01 * (low - dc)
		dry := low - dc
		a, b, c, d := taps.reflect(dry, .411)
		if i >= 0 {
			out[i] = .58*dry + .31*(a+b+c+d)
		}
	}
	return out
}

func (r *Renderer) EnableAudio(volume int) {
	if volume <= 0 || r.rats[0].samples != nil {
		return
	}
	rl.InitAudioDevice()
	if !rl.IsAudioDeviceReady() {
		return
	}
	rl.SetMasterVolume(float32(min(volume, 100)) / 100)
	rl.SetAudioStreamBufferSizeDefault(blockSize)
	bank := readRoomSamples()
	for i := range r.rats {
		stream := loadMonoStream()
		if !rl.IsAudioStreamValid(stream) {
			log.Printf("audio stream %d failed to initialize", i)
			r.rats.close()
			if rl.IsAudioDeviceReady() {
				rl.CloseAudioDevice()
			}
			return
		}
		var samples []float32
		switch {
		case i < 3:
			samples = hordeLoop(bank, i)
		case i < 7:
			samples = make([]float32, 128*blockSize)
		default:
			samples = thunderSamples(i - 7)
		}
		r.rats[i] = ratVoice{stream: stream, samples: samples, pan: .5, volume: 1}
	}
	r.melee.load()
	r.ambience.load(bank)
	r.sound.load(bank)
	for i := range r.rats[6].samples {
		t := float64(i) / sampleRate
		r.rats[6].samples[i] = float32(.54 * math.Exp(-19*t) * (math.Sin(460*t) + .43*math.Sin(1220*t)))
	}
	for i := range r.rats[5].samples {
		t := float64(i) / sampleRate
		r.rats[5].samples[i] = float32(.51*math.Exp(-12*t)*math.Sin(525*t) + .23*math.Exp(-6*t)*(math.Sin(6710*t)+math.Sin(8429*t)))
	}
	for i := range r.rats[4].samples {
		t := float64(i) / sampleRate
		r.rats[4].samples[i] = float32(.68 * math.Exp(-36*t) * (math.Sin(10500*t) + .6*math.Sin(14531*t)))
	}
	// A low, rough beating tone for the skull fuse.
	for i := range r.rats[3].samples {
		t := float64(i) / sampleRate
		r.rats[3].samples[i] = float32(.12*math.Sin(490*t+2*math.Sin(83*t)) + .07*math.Sin(579*t+math.Sin(32*t)))
	}
}
func (a *ratVoice) update(target, pan float32) {
	if a.samples == nil {
		return
	}
	if target == 0 {
		a.stop()
		return
	}
	a.start(pan)
	a.mix(target, pan, min(1, rl.GetFrameTime()*14))
}

func (a *ratVoice) start(pan float32) {
	if !a.playing {
		rl.SetAudioStreamVolume(a.stream, 0)
		rl.PlayAudioStream(a.stream)
		a.playing = true
		a.pan = pan
	}
}

func (a *ratVoice) mix(target, pan, k float32) {
	a.gain += (target - a.gain) * k
	a.pan += (pan - a.pan) * k
	rl.SetAudioStreamVolume(a.stream, a.gain*a.volume)
	rl.SetAudioStreamPan(a.stream, a.pan)
	for i := 0; i < 2 && rl.IsAudioStreamProcessed(a.stream); i++ {
		rl.UpdateAudioStream(a.stream, a.samples[a.cursor:a.cursor+blockSize])
		a.cursor = (a.cursor + blockSize) % len(a.samples)
	}
}
func (a *ratChorus) stop() {
	for i := range a {
		a[i].stop()
	}
}
func (a *ratVoice) stop() {
	if a.playing {
		rl.StopAudioStream(a.stream)
		a.playing = false
		a.gain = 0
	}
}
func (a *ratChorus) close() {
	if a[0].samples == nil {
		return
	}
	a.stop()
	for _, v := range a {
		if v.samples != nil {
			rl.UnloadAudioStream(v.stream)
		}
	}
	rl.CloseAudioDevice()
	*a = ratChorus{}
}
