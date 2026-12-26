package render

import (
	"math"

	p "dungeonforge/internal/protocol"
)

// The game uses short mono effects. A distinct ID lets simultaneous casts
// share the same source recordings without cutting off one another's tails.
type cueID string

const (
	hoverCue   cueID = "menu-hover"
	clickCue   cueID = "menu-click"
	anvilCue   cueID = "forge"
	bowCue     cueID = "bow"
	boltCue    cueID = "bolt"
	dashCue    cueID = "dodge"
	hurtCue    cueID = "hurt"
	armorCue   cueID = "block"
	crushCue   cueID = "crush"
	hostileCue cueID = "hostile"
)

// These are the same embedded recordings used by the Guardian. Pitch,
// attack, resonances and reflections are baked once when audio is enabled.
func effectPCM(id cueID, bank roomSamples) []float32 {
	out := make([]float32, 2*sampleRate)
	end := 0
	layer := func(kind meleeSound, variant int, ms int, rate, level float32) {
		v := roomVoice{pcm: bank[kind][variant], rate: rate, level: level}
		i := ms * sampleRate / 1000
		for ; i < len(out) && int(v.pos)+1 < len(v.pcm); i++ {
			out[i] += v.read()
		}
		end = max(end, i)
	}
	// Damped, inharmonic modes of the struck material. A short bend gives
	// bolts and shield effects a different attack from solid metal.
	ring := func(ms int, hz, bend, life, level float64) {
		start := ms * sampleRate / 1000
		stop := min(len(out), start+int(life*6*sampleRate))
		phase := 0.0
		for i := start; i < stop; i++ {
			t := float64(i-start) / sampleRate
			phase += 2 * math.Pi * (hz + bend*math.Exp(-t*23)) / sampleRate
			out[i] += float32(level * math.Sin(phase) * math.Exp(-t/life) * min(1, t*800))
		}
		end = max(end, stop)
	}
	steel := func(ms int, rate float32) {
		layer(metalSound, 0, ms, rate, .58)
		ring(ms+25, 731*float64(rate), -9, .115, .085)
		ring(ms+25, 2053*float64(rate), 0, .069, .046)
	}
	thud := func(ms int, rate float32) {
		layer(thirdSound, 1, ms, rate, .77)
		ring(ms+30, 73*float64(rate), 80, .10, .27)
	}
	gust := func(ms int, rate float32) { layer(swingSound, 1, ms, rate, 2.4) }
	spark := func(ms int, hz float64) {
		ring(ms, hz, -hz*.13, .14, .094)
		ring(ms+12, hz*1.013, -hz*.22, .21, .061)
		ring(ms+31, hz*2.18, hz*.09, .097, .035)
		layer(swingSound, 0, ms, .78, 1.9)
	}
	arrow := func(ms int, rate float32) {
		layer(boneSound, 0, ms, rate*1.35, .27)
		ring(ms+12, 161*float64(rate), 105, .055, .20)
		ring(ms+17, 332*float64(rate), 146, .037, .087)
		gust(ms+10, rate*1.36)
	}
	bell := func(ms int, hz float64) {
		ring(ms, hz, 0, .32, .16)
		ring(ms, hz*2.71, 0, .24, .065)
		ring(ms, hz*4.38, 0, .085, .043)
	}
	switch id {
	case hoverCue:
		layer(boneSound, 0, 0, 2.45, .087)
		ring(8, 820, 0, .012, .04)
	case clickCue:
		layer(boneSound, 1, 0, 1.65, .21)
		layer(metalSound, 0, 17, 1.46, .085)
		ring(14, 255, 35, .033, .094)
	case anvilCue:
		// Forging strike: air before contact, a short hammer head, ringing
		// anvil and a quieter rebound. All partials decay independently.
		gust(0, .82)
		layer(metalSound, 0, 107, 1.22, .72)
		layer(thirdSound, 0, 102, .85, .87)
		layer(boneSound, 0, 115, 1.4, .24)
		for _, mode := range [][3]float64{{174, .09, .23}, {412, .18, .18}, {584, .31, .13}, {1134, .43, .14}, {1141, .32, .08}, {2393, .29, .10}, {3520, .16, .085}, {5360, .07, .06}} {
			ring(133, mode[0], 0, mode[1], mode[2])
		}
		layer(metalSound, 1, 235, 1.41, .19)
	case bowCue:
		arrow(0, 1)
	case boltCue:
		gust(0, 1.45)
		spark(12, 665)
	case dashCue:
		gust(0, .65)
		gust(50, 1.45)
	case hurtCue:
		layer(fleshSound, 0, 0, .86, .72)
		layer(boneSound, 1, 9, .83, .17)
		ring(0, 103, 75, .074, .21)
	case armorCue:
		steel(0, 1.24)
		ring(12, 340, -210, .14, .12)
	case crushCue:
		thud(0, .81)
		layer(fleshSound, 1, 10, .88, .36)
	case hostileCue:
		gust(0, 1.19)
		ring(18, 226, 563, .08, .105)
	default:
		switch p.SkillID(id) {
		case p.Cleave:
			gust(0, .73)
			steel(94, .8)
		case p.Aegis:
			steel(0, 1.12)
			spark(54, 492)
		case p.Shout:
			thud(5, .72)
			gust(55, .41)
			ring(78, 100, -53, .22, .21)
		case p.Avatar:
			thud(0, .61)
			steel(118, .63)
			ring(43, 195, -124, .25, .16)
		case p.ShieldBash:
			thud(0, 1.08)
			steel(8, .74)
		case p.IronStep:
			steel(0, .91)
			gust(86, .65)
			thud(175, .96)
		case p.Riposte:
			steel(0, 1.54)
			gust(65, 1.41)
		case p.ChainGrasp:
			for j := range 5 {
				layer(metalSound, j%2, 46*j, 1.65-.15*float32(j), .25)
			}
			thud(229, 1.12)
		case p.Earthsplitter:
			thud(0, .82)
			layer(boneSound, 1, 95, .5, .5)
			thud(167, .62)
		case p.LastBastion:
			steel(0, .67)
			thud(55, .77)
			bell(140, 310)
		case p.PowerShot:
			arrow(0, .6)
			thud(47, 1.4)
		case p.Snare:
			layer(boneSound, 1, 0, 1.1, .4)
			steel(54, 1.61)
		case p.Rain:
			arrow(0, 1.26)
			arrow(85, 1.51)
			arrow(174, 1.11)
		case p.Hunters:
			gust(0, .55)
			spark(20, 432)
			arrow(160, .98)
		case p.HareTurn:
			arrow(0, 1.34)
			gust(75, .78)
		case p.Flintskip:
			arrow(0, 1.31)
			layer(boneSound, 0, 91, 1.6, .41)
			steel(167, 1.43)
		case p.Wallpin:
			arrow(0, .79)
			layer(boneSound, 1, 122, .8, .54)
		case p.QuarryBell:
			steel(0, 1.39)
			bell(26, 684)
		case p.FletchingWind:
			gust(0, .49)
			gust(84, .82)
			gust(135, 1.09)
		case p.RoyalFalcon:
			gust(0, .59)
			ring(70, 1024, 1764, .22, .13)
			arrow(200, .78)
		case p.Heal:
			gust(0, .88)
			spark(64, 790)
			bell(115, 566)
		case p.HolyFire:
			thud(12, 1.3)
			gust(0, .42)
			spark(22, 960)
		case p.Wave:
			gust(0, .44)
			ring(66, 371, -285, .29, .2)
		case p.Sanctuary:
			bell(12, 405)
			gust(67, .33)
			spark(182, 896)
		case p.SunNeedle:
			spark(0, 1170)
			arrow(30, 1.81)
		case p.CenserSweep:
			gust(0, .61)
			layer(metalSound, 1, 68, 1.45, .31)
			bell(104, 790)
		case p.PilgrimOil:
			gust(0, .56)
			layer(fleshSound, 1, 60, 1.22, .33)
			spark(125, 712)
		case p.JudgmentBell:
			thud(0, .83)
			bell(28, 263)
			bell(46, 269)
		case p.VotiveThread:
			spark(0, 531)
			spark(108, 549)
			spark(204, 512)
		case p.SeraphDescent:
			gust(0, .4)
			bell(43, 472)
			thud(143, .92)
			spark(171, 920)
		default:
			return nil
		}
	}
	if id != hoverCue && id != clickCue {
		// Early reflections in stone. The entry strike has a longer tail.
		decay := float32(.14)
		if id == anvilCue {
			decay = .28
		}
		for _, delay := range []int{1357, 2203} {
			for i := delay; i < min(len(out), end+delay); i++ {
				out[i] += decay * out[i-delay]
			}
			end = min(len(out), end+delay)
		}
	}
	// Smooth the tail even when the longest resonance hits the buffer limit.
	for i := range end {
		out[i] = float32(math.Tanh(float64(out[i]))) * min(1, float32(end-1-i)/240)
	}
	return out[:end]
}
