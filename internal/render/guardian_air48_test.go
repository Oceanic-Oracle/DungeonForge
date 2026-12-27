package render

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/render/view"
	"dungeonforge/internal/simulation"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Check the embedded PCM for clicks, clipping, spectral movement and
// peak energy close to the delay the render clock uses for each cut.
func TestGuardianAir48Samples(t *testing.T) {
	for _, kind := range []meleeSound{guardianAirSound, guardianHeavyAirSound} {
		for variant := 0; variant < 2; variant++ {
			b, err := meleeFiles.ReadFile(fmt.Sprintf("audio/%s%d.wav", meleeNames[kind], variant))
			if err != nil {
				t.Fatal(err)
			}
			count := (len(b) - 44) / 2
			sample := func(i int) float64 { return float64(int16(binary.LittleEndian.Uint16(b[44+2*i:]))) / 32768 }
			rms := func(lo, hi int) float64 {
				var sum float64
				for i := lo; i < hi; i++ {
					v := sample(i)
					sum += v * v
				}
				return math.Sqrt(sum / float64(hi-lo))
			}
			win := sampleRate / 100
			best, idx := 0., 0
			peak := 0.
			for i := 0; i < count; i++ {
				peak = max(peak, math.Abs(sample(i)))
			}
			for i := 0; i+win <= count; i += win {
				if r := rms(i, i+win); r > best {
					idx, best = i/win, r
				}
			}
			total := rms(0, count)
			minPeak, maxPeak := 5, 8
			if kind == guardianHeavyAirSound {
				minPeak, maxPeak = 7, 11
			}
			if idx < minPeak || idx > maxPeak || rms(0, win) > .008 || rms(count-win, count) > .008 || total < .09 || total > .15 || peak/total > 4.5 || peak > .7 {
				t.Fatalf("%s%d: window=%d RMS=%f peak=%f", meleeNames[kind], variant, idx, total, peak)
			}
			// First differences emphasize hiss. Normalize by signal energy
			// so a simple fade on bright noise cannot mimic a receding blade.
			brightness := func(lo, hi int) float64 {
				var diff, power float64
				for i := lo + 1; i < hi; i++ {
					v := sample(i)
					d := v - sample(i-1)
					diff += d * d
					power += v * v
				}
				return math.Sqrt(diff / power)
			}
			apex := idx * win
			before, after := brightness(0, apex), brightness(apex+win, count)
			if !(before < .6 && after < .9*before) {
				t.Fatalf("%s%d: expected a smooth falling swish, brightness %.3f -> %.3f", meleeNames[kind], variant, before, after)
			}
			t.Logf("%s%d %.0fms, loudest 10ms window starts at %dms, RMS %.3f, crest %.2f", meleeNames[kind], variant, float64(count)*1000/sampleRate, idx*10, total, peak/total)
		}
	}
}

// Run three actual accepted Guardian attacks, 30 Hz server + 15 Hz network
// samples + real render interpolation. The loss scenarios deliberately
// drops packets around before contact. Repeated Draw calls must not replay.
func TestGuardianAir48AuthoritativeRenderClock(t *testing.T) {
	for _, fps := range []int{30, 60, 144} {
		for _, drop := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dfps_drop=%v", fps, drop), func(t *testing.T) {
				w, err := simulation.NewWorldWithLayout(15, dungeon.TrainingLayout(15))
				if err != nil {
					t.Fatal(err)
				}
				// For player 7 the two start ticks alone select the same take.
				id := p.EntityID(7)
				if err = w.AddPlayer(id, "Guardian", p.Guardian); err != nil {
					t.Fatal(err)
				}
				h := w.Players[id]
				h.Position = p.Vec2{}
				h.RoomID = "hub"
				h.Aim = p.Vec2{X: 1}
				var timeline meleeTimeline
				interp := view.NewInterpolator()
				base := time.Unix(100, 0)
				initial := w.Snapshot()
				timeline.join(initial)
				interp.Add(initial, base)
				type observed struct {
					step           uint8
					kind           meleeSound
					variant        int
					clock, contact float64
				}
				var heard []observed
				var actionSeq uint32
				renderFrame := 1
				draw := func() {
					rt := base.Add(time.Duration(renderFrame) * time.Second / time.Duration(fps))
					s := interp.Sample(id, rt)
					f := func(c meleeCue) {
						event, _, contact, ok := guardianAirClock(s.Players[0], s.Tick)
						if !ok {
							t.Fatalf("air without attack at tick %v", s.Tick)
						}
						heard = append(heard, observed{event.step, c.kind, c.variant, meleeRenderClock(s), contact})
					}
					timeline.observe(s, h.Position, p.Vec2{X: 1}, f)
					timeline.observe(s, h.Position, p.Vec2{X: 1}, f)
					renderFrame++
				}
				for tick := 1; tick <= 90; tick++ {
					// Frames earlier than this server tick see only earlier
					// packets. At the boundary the new packet can be used.
					for float64(renderFrame)/float64(fps) < float64(tick)/30-1e-8 {
						draw()
					}
					if actionSeq < 3 && !h.AttackPending && h.AttackCooldown <= 0 {
						actionSeq++
						if err = w.ApplyAction(id, p.Action{Kind: p.ActionAttack, Sequence: actionSeq}); err != nil {
							t.Fatal(err)
						}
					}
					w.Step(config.FixedDelta)
					current := w.Snapshot()
					hr := current.Players[0]
					skip := false
					if drop && hr.AttackPending {
						_, cue, _, ok := guardianAirClock(hr, current.Tick)
						if ok && float64(current.Tick) >= cue && float64(current.Tick) < cue+2 {
							skip = true
						}
					}
					now := base.Add(time.Duration(tick) * time.Second / 30)
					if tick%2 == 0 && !skip {
						interp.Add(current, now)
					}
					for float64(renderFrame)/float64(fps) <= float64(tick)/30+1e-8 {
						draw()
					}
				}
				if actionSeq != 3 || len(heard) != 3 {
					t.Fatalf("accepted attacks=%d heard=%+v", actionSeq, heard)
				}
				if heard[0].variant == heard[1].variant {
					t.Fatalf("return stroke repeated first swing: %+v", heard)
				}
				for i, v := range heard {
					want := guardianAirSound
					lead := 2.0
					if i == 2 {
						want = guardianHeavyAirSound
						lead = 2.7
					}
					if v.step != uint8(i+1) || v.kind != want {
						t.Fatalf("wrong sound %v", heard)
					}
					offset := v.clock + lead - v.contact
					if offset < -.15 || offset > 2.0 {
						t.Fatalf("sound apex too far from blade: step %d delta=%.2f ticks", v.step, offset)
					}
					t.Logf("step %d: start %.2f, contact %.2f, estimated peak delta %.2f ticks", v.step, v.clock, v.contact, offset)
				}
			})
		}
	}
}

func TestGuardianAir48NoJoinReplayOrStale(t *testing.T) {
	h := p.PlayerState{ID: 1, Class: p.Guardian, AttackPending: true, SwordStep: 1, AttackDuration: .5, AttackStateLeft: .2}
	s := p.Snapshot{Tick: 109, Players: []p.PlayerState{h}}
	var timeline meleeTimeline
	timeline.join(s)
	for i := 0; i < 5; i++ {
		s.FrameOffset = float32(i) / 60
		timeline.observe(s, p.Vec2{}, p.Vec2{}, func(c meleeCue) { t.Fatal("replayed joining attack", c) })
	}
	// One dropped packet lands on contact: allow that current cut exactly once.
	s.FrameOffset = 0
	timeline.join(p.Snapshot{Tick: 100})
	var n int
	timeline.observe(s, p.Vec2{}, p.Vec2{}, func(c meleeCue) {
		if c.kind != guardianAirSound {
			t.Fatal(c)
		}
		n++
	})
	timeline.observe(s, p.Vec2{}, p.Vec2{}, func(c meleeCue) { n++ })
	if n != 1 {
		t.Fatal(n)
	}
	timeline.join(p.Snapshot{Tick: 100})
	s.Tick = 114
	s.Players[0].AttackStateLeft = .033
	s.FrameOffset = 0
	timeline.observe(s, p.Vec2{}, p.Vec2{}, func(c meleeCue) { t.Fatal("stale attack played", c) })
}

func TestGuardianAir48Device(t *testing.T) {
	if os.Getenv("DUNGEONFORGE_AUDIO_TEST") != "1" {
		t.Skip("requires audio device")
	}
	var r Renderer
	r.EnableAudio(40)
	defer r.rats.close()
	defer r.ambience.close()
	defer r.sound.close()
	defer r.melee.close()
	if !rl.IsAudioDeviceReady() || !r.melee.loaded {
		t.Fatal("audio device failed")
	}
	rl.SetMasterVolume(0)
	for _, kind := range []meleeSound{guardianAirSound, guardianHeavyAirSound} {
		for variant := 0; variant < 2; variant++ {
			r.melee.play(meleeCue{kind, variant, .5, .5})
			if !rl.IsSoundPlaying(r.melee.sounds[kind][variant]) {
				t.Fatalf("new air sound %d/%d did not play", kind, variant)
			}
			rl.StopSound(r.melee.sounds[kind][variant])
		}
	}
}
