package render

import (
	"math"

	p "dungeonforge/internal/protocol"
)

// The game uses short mono effects. A distinct ID lets simultaneous casts
// share the same source recordings without cutting off one another's tails.
type cueID string

const (
	hoverCue          cueID = "menu-hover"
	clickCue          cueID = "menu-click"
	anvilCue          cueID = "forge"
	bowCue            cueID = "bow"
	boltCue           cueID = "bolt"
	dashCue           cueID = "dodge"
	hurtCue           cueID = "hurt"
	armorCue          cueID = "block"
	crushCue          cueID = "crush"
	scrapeCue         cueID = "morgrave-scrape"
	kingRoarCue       cueID = "morgrave-roar"
	kingRushCue       cueID = "morgrave-rush"
	kingRushAltCue    cueID = "morgrave-rush-alt"
	hostileCue        cueID = "hostile"
	bowAltCue         cueID = "bow-alt"
	boltAltCue        cueID = "bolt-alt"
	dashAltCue        cueID = "dodge-alt"
	hurtAltCue        cueID = "hurt-alt"
	hostileAltCue     cueID = "hostile-alt"
	rainImpactCue     cueID = "rain-impact"
	rainScatterCue    cueID = "rain-scatter"
	rainRushCue       cueID = "rain-rush"
	rainFinalCue      cueID = "rain-final"
	stoneImpactCue    cueID = "stone-impact"
	stoneCrackCue     cueID = "stone-crack"
	sanctuaryPulseCue cueID = "sanctuary-pulse"
	fireImpactCue     cueID = "fire-impact"
	threadPulseCue    cueID = "thread-pulse"
	bellImpactCue     cueID = "bell-impact"
	wingBeatCue       cueID = "wing-beat"
	seraphImpactCue   cueID = "seraph-impact"
)

// These are the same embedded recordings used by the Guardian. Pitch,
// attack, resonances and reflections are baked once when audio is enabled.
func effectPCM(id cueID, bank roomSamples) []float32 {
	switch id {
	case lichWindCue:
		id = cueID(p.Wave)
	case lichChargeCue:
		id = cueID(p.SeraphDescent)
	case lichBurstCue:
		id = seraphImpactCue
	}
	if id == kingRoarCue {
		return kingRoarPCM(bank)
	}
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
	case kingRushCue, kingRushAltCue:
		variant, rate := 0, float32(.86)
		if id == kingRushAltCue {
			variant, rate = 1, .72
		}
		// The cloak leads. Keep the plate shift behind it so a pass
		// without contact doesn't sound like a successful hit.
		layer(guardianHeavyAirSound, variant, 0, rate, .95)
		layer(guardianAirSound, 1-variant, 35, 1.33*rate, .48)
		layer(metalSound, variant, 37, .98*rate, .115)
		layer(thirdSound, variant, 0, 1.10, .14)
		ring(6, 69, 82, .058, .097)
	case scrapeCue:
		// Rough stone excites the blade continuously. A few harder
		// catches leave short, inharmonic steel resonances over the grit.
		seed := faultSeed(0xc012db97)
		var grain, low, pressure float32
		for i := range out {
			noise := 2*seed.next() - 1
			grain += .58 * (noise - grain)
			low += .07 * (grain - low)
			if i%120 == 0 {
				pressure = .28 + .72*seed.next()
			}
			t := float32(i) / sampleRate
			load := (.79 + .18*kingSin(22*t) + .13*kingSin(46*t)) * min(1, t*80)
			out[i] = load * pressure * (.42*(grain-low) + .86*low)
		}
		end = len(out)
		for ms := 12; ms < 1950; ms += 38 + int(145*seed.next()) {
			hz := 730 + 95*float64(seed.next())
			ring(ms, hz, -49, .056, .092)
			ring(ms, hz*2.71, 79, .034, .075)
			ring(ms, hz*4.29, -142, .015, .048)
		}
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
	case bowAltCue:
		layer(boneSound, 1, 0, 1.57, .3)
		ring(6, 179, 84, .047, .21)
		ring(12, 395, 96, .029, .08)
		layer(swingSound, 0, 18, 1.26, 2.5)
	case boltCue:
		gust(0, 1.45)
		spark(12, 665)
	case boltAltCue:
		layer(swingSound, 0, 0, 1.24, 2.2)
		spark(4, 718)
		ring(37, 344, 195, .066, .091)
	case dashCue, dashAltCue:
		// One rush of air follows the dodge. Drop the pitch quickly as the
		// hero passes, then let the last of the air trail off behind them.
		v := roomVoice{pcm: bank[swingSound][0], level: 11.4}
		tailRate, bend := float32(.37), float32(.75)
		if id == dashAltCue {
			v = roomVoice{pcm: bank[swingSound][1], level: 8.3}
			tailRate, bend = .28, .90
		}
		end = 270 * sampleRate / 1000
		var air, body, rumble float32
		for i := range end {
			t := float32(i) / float32(end-1)
			v.rate = tailRate + bend*(1-t)*(1-t)*(1-t)
			// Two low-pass stages soften the blade hiss. Remove the low
			// rumble that would otherwise build up as playback slows.
			air += .20 * (v.read() - air)
			body += .20 * (air - body)
			rumble += .035 * (body - rumble)
			attack := min(1, float32(i)/(40*sampleRate/1000))
			fade := 1 - t*t
			out[i] = (body - rumble) * attack * fade * fade
		}
	case hurtCue:
		layer(fleshSound, 0, 0, .86, .72)
		layer(boneSound, 1, 9, .83, .17)
		ring(0, 103, 75, .074, .21)
	case hurtAltCue:
		layer(fleshSound, 1, 0, 1.06, .78)
		layer(boneSound, 0, 17, 1.12, .15)
		ring(7, 91, 87, .081, .19)
	case armorCue:
		steel(0, 1.24)
		ring(12, 340, -210, .14, .12)
	case crushCue:
		thud(0, .81)
		layer(fleshSound, 1, 10, .88, .36)
	case hostileCue:
		gust(0, 1.19)
		ring(18, 226, 563, .08, .105)
	case hostileAltCue:
		layer(swingSound, 0, 0, .96, 2.6)
		ring(9, 183, 726, .074, .11)
	case rainImpactCue, rainScatterCue, rainRushCue, rainFinalCue:
		// Different clusters of shafts striking the ground. Keep the
		// bowstring at the caster, and the short falling hiss at the target.
		offsets := []int{0, 14, 33, 72, 94}
		switch id {
		case rainScatterCue:
			offsets = []int{0, 23, 51, 61, 108, 132}
		case rainRushCue:
			offsets = []int{0, 8, 24, 39, 68, 87, 105}
		case rainFinalCue:
			offsets = []int{0, 11, 19, 34, 49, 78, 91, 117, 153}
			layer(thirdSound, 0, 12, 1.14, .53)
			ring(26, 74, 88, .082, .19)
		}
		layer(swingSound, len(offsets)%2, 0, 1.64, 2.3)
		for i, ms := range offsets {
			rate := 1.12 + .095*float32((ms+3*i+len(offsets))%8)
			layer(boneSound, i%2, ms, rate, .29)
			layer(fleshSound, (i+1)%2, ms, rate*1.16, .21)
			ring(ms+9, 117*float64(rate), 71, .032, .105)
		}
	case stoneImpactCue, stoneCrackCue:
		v := 0
		if id == stoneCrackCue {
			v = 1
		}
		layer(thirdSound, v, 0, 1.42, .61)
		layer(boneSound, 1-v, 13, .94, .36)
		ring(4, 65, 81, .049, .18)
	case sanctuaryPulseCue:
		layer(swingSound, 0, 0, .88, 1.5)
		ring(10, 405, -14, .16, .113)
		ring(45, 815, -38, .11, .047)
	case fireImpactCue:
		layer(thirdSound, 0, 0, 1.28, .54)
		gust(14, .73)
		ring(7, 114, 364, .069, .14)
	case threadPulseCue:
		ring(0, 531, 76, .097, .14)
		ring(24, 1075, -63, .064, .052)
		layer(swingSound, 0, 0, 1.22, 1.2)
	case bellImpactCue:
		layer(metalSound, 1, 0, .95, .38)
		bell(8, 263)
		ring(14, 269, 0, .26, .08)
	case wingBeatCue:
		gust(0, 1.14)
		layer(swingSound, 0, 35, .9, 2)
		ring(27, 482, -214, .09, .084)
	case seraphImpactCue:
		thud(0, .92)
		spark(30, 920)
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
			gust(0, .76)
			ring(34, 526, -24, .16, .083)
		case p.VotiveThread:
			spark(0, 531)
		case p.SeraphDescent:
			gust(0, .4)
			bell(43, 472)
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
