package render

import (
	"bytes"
	"fmt"
	"testing"
	"time"
	"unsafe"

	"dungeonforge/internal/config"
	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

// Three simultaneous contacts in TestGraphicsRoundTrip, at 60 FPS over
// 15 Hz snapshots. The empty frames warm the poses and sample the blade.
func swordContactFrames(t *testing.T, r *Renderer, s *p.Snapshot, frame func(string) []byte) {
	t.Helper()
	saved, camera := *s, r.camera
	defer func() { *s, r.camera = saved, camera }()
	for range 2 {
		r.camera.Position, r.camera.Target, r.camera.Fovy = v3(0, 11, 2.4), v3(0, 1, .85), 25
		fixed := r.camera
		*s = p.Snapshot{}
		for i, kind := range []p.EnemyKind{p.SkeletonWarrior, p.SkeletonArcher, p.SkeletonWarrior} {
			pos := p.Vec2{X: float32(i-1) * 3.65}
			hero := p.PlayerState{ID: p.EntityID(401 + i), Class: p.Guardian, Position: pos, Aim: p.Vec2{Y: 1}, AttackPending: true,
				SwordStep: uint8(i + 1), AttackDuration: float32(config.SwordChain[i].Ticks) / p.TickRate}
			s.Players = append(s.Players, hero)
			e := p.EnemyState{ID: hero.ID + 10, Position: pos.Add(p.Vec2{Y: 1.88}), Aim: pos, Kind: kind}
			s.Enemies = append(s.Enemies, e)
		}
		for i := -12; i <= 9; i++ {
			s.Tick = uint64(54 + ((i+12)/4)*2)
			s.FrameOffset = float32((i+12)%4) / 60
			for j := range s.Players {
				h := &s.Players[j]
				h.AttackStateLeft = h.AttackDuration - float32(int(s.Tick)-60+9+j*2)/p.TickRate
				if i == 0 {
					e := s.Enemies[j]
					s.Hits = append(s.Hits, p.HitEffect{ID: e.ID + 10, Tick: s.Tick, TargetID: e.ID, Position: e.Position,
						Sword: &p.SwordContact{Owner: h.ID, Step: h.SwordStep, Direction: h.Aim}})
				}
			}
			if r.stylized != nil {
				r.stylized.time += 1.0 / 60
			}
			name := ""
			switch i {
			case -2:
				name = "before"
			case 2:
				name = "contact"
			case 5:
				name = "after"
			}
			if name != "" {
				name = fmt.Sprintf("impact-%s-%s", r.Mode(), name)
			}
			frame(name)
			if i == 2 {
				// Compare the contact pass independently of ambient animation.
				particles := func() []byte {
					rl.BeginDrawing()
					rl.ClearBackground(rl.Black)
					rl.BeginMode3D(r.camera)
					r.drawHitEffects3D(r.effects.snapshot)
					rl.EndMode3D()
					im := captureFramebuffer()
					data := bytes.Clone(unsafe.Slice((*byte)(im.Data), im.Width*im.Height*4))
					rl.UnloadImage(im)
					rl.EndDrawing()
					return data
				}
				pixels := particles()
				var before [3]swordSwing
				for j, h := range s.Players {
					before[j] = *r.effects.swords[h.ID]
				}
				frame("")
				for j, h := range s.Players {
					if *r.effects.swords[h.ID] != before[j] {
						t.Fatal("duplicate changed pose or blade history", r.Mode(), h.SwordStep)
					}
				}
				if !bytes.Equal(pixels, particles()) {
					t.Fatal("duplicate changed contact particles", r.Mode())
				}
			}
			if r.camera != fixed {
				t.Fatal("contact moved camera")
			}
			if i == 0 {
				for _, h := range s.Players {
					if r.effects.swords[h.ID].trail.count < 2 {
						t.Fatalf("%s: step %d missing blade history", r.Mode(), h.SwordStep)
					}
				}
			}
		}
		skeletonReactionFrames(t, r, s, frame)
		r.ToggleMode("")
	}
}

// The warrior starts his .65 s attack nine ticks before receiving the
// hit. The damage frame is at +100 ms, while the reaction is still active.
func skeletonReactionFrames(t *testing.T, r *Renderer, s *p.Snapshot, frame func(string) []byte) {
	t.Helper()
	r.camera.Position, r.camera.Target, r.camera.Fovy = v3(0, 5.9, 6.4), v3(0, 1, 0), 29
	*s = p.Snapshot{}
	aim := p.Vec2{X: .96, Y: -.28}
	for i, distance := range []float32{2, 1.55, 1} {
		id := p.EntityID(501 + i)
		pos := p.Vec2{X: float32(i-1)*3.55 + distance*aim.X/2, Y: -.18}
		h := p.PlayerState{ID: id, Class: p.Guardian, Position: pos.Sub(aim.Mul(distance)), Aim: aim}
		e := p.EnemyState{ID: id + 10, Position: pos, Aim: h.Position, Kind: p.SkeletonWarrior}
		if i != 0 {
			e.State, e.TargetID = "attack", h.ID
		}
		s.Players = append(s.Players, h)
		s.Enemies = append(s.Enemies, e)
	}
	names := map[int]string{-2: "before", 2: "shoulders", 6: "counter", 16: "return", 24: "death"}
	var started float32
	for i := -18; i <= 24; i++ {
		s.Tick = uint64(80 + (i+20)/4*2)
		s.FrameOffset = float32((i+20)%4) / 60
		if r.stylized != nil {
			r.stylized.time += 1.0 / 60
		}
		for j := range s.Players {
			h, e := &s.Players[j], &s.Enemies[j]
			h.AttackPending, h.SwordStep, h.AttackDuration = i < 12, 1, .5
			h.AttackStateLeft = max(0, h.AttackDuration-float32(int(s.Tick)-81)/p.TickRate)
			if i == 0 {
				s.Hits = append(s.Hits, p.HitEffect{ID: e.ID + 10, Tick: s.Tick, TargetID: e.ID, Position: e.Position,
					Sword: &p.SwordContact{Owner: h.ID, Step: 1, Direction: aim}})
			}
			if i == 8 && j == 2 {
				e.Dead = true
				s.Hits = append(s.Hits, p.HitEffect{ID: e.ID + 20, Tick: s.Tick, TargetID: e.ID, Position: e.Position,
					Sword: &p.SwordContact{Owner: 99, Step: 3, Direction: aim, Kill: true}})
			}
			if i >= 22 {
				e.State = ""
			}
			if r.stylized == nil && e.State == "attack" {
				r.attackStarted[e.ID] = time.Now().Add(-time.Duration(i+18) * time.Second / 60)
			}
		}
		name := ""
		if phase := names[i]; phase != "" {
			name = fmt.Sprintf("reaction-%s-%s", r.Mode(), phase)
		}
		frame(name)
		if i == 6 {
			// The shield can hide the counter from the side.
			side := r.camera
			r.camera.Position = v3(0, 9.2, .8)
			frame(fmt.Sprintf("reaction-%s-overhead", r.Mode()))
			r.camera = side
		}
		if r.stylized != nil {
			pose := r.stylized.actorPoses[s.Enemies[1].ID]
			if i == -18 {
				started = pose.started
			} else if i < 22 && (pose.started != started || pose.attackDuration != .65) {
				t.Fatal("skeleton attack restarted", i, pose.started, started)
			}
		}
	}
}
