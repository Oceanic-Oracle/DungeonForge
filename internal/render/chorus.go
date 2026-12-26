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

// Original procedural Foley. Overlap chirps, filtered scratching noise and
// pairs of low footfalls. Wrap tails across the loop boundary.
func ratLoop(seed uint64) []float32 {
	rng := rand.New(rand.NewPCG(917, seed))
	out := make([]float32, 128*blockSize)
	for i := 0; i < 120; i++ {
		start := rng.IntN(len(out))
		pitch := rng.Float64()
		duration := .035 + .13*rng.Float64()
		var noise float64
		for j := 0; j < int(duration*sampleRate); j++ {
			t := float64(j) / sampleRate
			f := t / duration
			noise = .68*noise + .32*(2*rng.Float64()-1)
			v := noise * .13 * (1 + .6*math.Sin(t*420))
			switch i % 10 {
			case 0, 1:
				v = .032 * math.Sin(2*math.Pi*t*(1750+pitch*1600+430*f-520*f*f))
			case 2, 3, 4, 5:
				v = .077 * math.Sin(2*math.Pi*t*(90+pitch*120)) * math.Pow(math.Cos(2*math.Pi*f), 4)
			}
			out[(start+j)%len(out)] += float32(v * math.Sin(math.Pi*f))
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
		if i < 7 {
			samples = ratLoop(uint64(i + 1))
		} else {
			samples = thunderSamples(i - 7)
		}
		r.rats[i] = ratVoice{stream: stream, samples: samples, pan: .5, volume: 1}
	}
	r.melee.load()
	r.ambience.load()
	r.sound.load(r.ambience.bank)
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
	if !a.playing {
		rl.SetAudioStreamVolume(a.stream, 0)
		rl.PlayAudioStream(a.stream)
		a.playing = true
		a.pan = pan
	}
	k := min(1, rl.GetFrameTime()*14)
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
