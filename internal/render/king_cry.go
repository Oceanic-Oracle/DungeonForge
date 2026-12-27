package render

import (
	"math"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
)

// A breath excites the moving resonances of the throat. The two state
// variables retain the pressure and velocity as each vowel opens up.
type cryFormant struct{ low, band float32 }

func (f *cryFormant) filter(x, hz, damping float32) float32 {
	k := (2 * math.Pi / sampleRate) * hz
	f.low += k * f.band
	f.band += k * (x - f.low - damping*f.band)
	return f.band
}

type cryVoice struct {
	phase, jitter       float32
	throat, mouth, mask cryFormant
}

func (v *cryVoice) sample(seed *faultSeed, pitch, size, open, rasp float32) float32 {
	v.phase += pitch * (1 + rasp*v.jitter) / sampleRate
	if v.phase >= 1 {
		v.phase -= 1
		v.jitter = seed.next() - .5
	}
	// A slow opening followed by a much faster closure, with turbulent
	// air leaking through even between the pulses.
	x := v.phase
	pulse := float32(0)
	if x < .45 {
		pulse = .32 * kingSin(math.Pi*x/.45)
	} else if x < .594 {
		pulse = -kingSin(math.Pi * (x - .45) / .144)
	}
	air := (2*seed.next() - 1) * rasp
	src := pulse*(1+air) + air*.33
	return .45*v.throat.filter(src, size*(390+340*open), .24) +
		.24*v.mouth.filter(src, size*(880+245*open), .18) +
		.065*v.mask.filter(src, size*(1820+450*open), .22)
}

// Render once at audio load. A single strained cry breaks at the second
// pressure wave, catches again, then falls away into the vault echo.
func kingRoarPCM(bank roomSamples) []float32 {
	const hold = float32(config.KingStun) / p.TickRate
	out := make([]float32, config.KingRoarRecover*sampleRate/p.TickRate)
	seed := faultSeed(0xe8939a)
	var chest, cry cryVoice
	var helm, visor, breath cryFormant
	hit := roomVoice{pcm: bank[thirdSound][1], rate: .64, level: .4}
	walls := newRoomReflections([4]int{941, 1433, 1871, 2539})
	const secondWave = float32(roarPulseGap) / p.TickRate
	for i := range out {
		t := float32(i) / sampleRate
		open := swingEase(t/.085) * swingEase((hold-t)/.55)
		wave := kingSin(2 * math.Pi * t / secondWave)
		crack := swingEase((t-secondWave)/.062) * swingEase((secondWave+.33-t)/.20)
		fall := swingEase((t - 1.31) / 1.08)
		strain := .016*kingSin(36*t+4*t*t) + .013*kingSin(83*t) + .021*wave
		pitch := 271 + 243*open - 125*crack - 105*fall - 60*swingEase(t/.49)
		pitch += 94*swingEase((t-.5)/.43) - 117*swingEase((t-.89)/.67)
		pitch *= 1 + strain

		// Track the lower register just off the octave. As the voice
		// gives out, more of the breath makes it through the helmet.
		low := chest.sample(&seed, pitch*.507, .84, open, .37)
		vocal := cry.sample(&seed, pitch, 1.24, open-.19*crack, .135+.23*crack+.13*fall)
		hiss := breath.filter(2*seed.next()-1, 1470+830*open, .38)
		voice := .20*(low+vocal) + (.016+.021*crack+.018*fall)*hiss
		shell := .064*helm.filter(voice, 363, .074) + .028*visor.filter(voice, 1380, .084)
		env := swingEase(t/.037) * swingEase((hold-t)/.71) * (.93 + .07*wave) * (1 - .57*crack)
		dry := hit.read() + env*(voice+shell)
		a, b, c, d := walls.reflect(dry, .425)
		s := dry + .47*(a+b-c+d)
		out[i] = float32(math.Tanh(float64(s))) * swingEase(float32(len(out)-1-i)/4800)
	}
	return out
}
