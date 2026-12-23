package render

import (
	"testing"

	p "dungeonforge/internal/protocol"
	rl "github.com/gen2brain/raylib-go/raylib"
)

func captureIncoming(t *testing.T, r *Renderer, s *p.Snapshot, frame func(string, func())) {
	t.Helper()
	saved, distance := *s, r.distance
	defer func() {
		*s, r.distance = saved, distance
		r.UpdateCamera(*s, 1, 1)
	}()
	r.distance = 12
	h := s.Players[0]
	axes := r.floorAxes()
	h.Aim = axes.forward
	ally := h
	ally.ID, ally.Name, ally.Class = 2, "Iris", p.Ranger
	ally.Position = h.Position.Add(axes.right.Mul(3))
	s.Players = []p.PlayerState{h, ally}
	s.Tick = 90
	shot := func(name string) {
		r.UpdateCamera(*s, 1, 1)
		camera := r.Camera()
		frame("incoming-"+name, nil)
		// Freeze ordinary follow while checking the next camera update.
		r.UpdateCamera(*s, 1, 0)
		if r.Camera() != camera || UIBlocksAttack() {
			t.Fatal("impact affected camera or input", name)
		}
		s.Tick += 21
		s.Hits = nil
	}
	hit := func(i int, ago uint64, damage, absorbed float32, dir p.Vec2) {
		target := &s.Players[i]
		target.Resources.HP -= damage
		s.Hits = append(s.Hits, p.HitEffect{ID: p.EntityID(s.Tick - ago), Tick: s.Tick - ago, TargetID: target.ID,
			Position: target.Position, Damage: damage, Heavy: damage >= 30, Absorbed: absorbed, Incoming: dir})
	}
	shot("before")
	for _, ago := range []uint64{8, 5, 2} {
		hit(0, ago, 4, 0, axes.right)
	}
	shot("bites")
	hit(0, 2, 42, 0, axes.right.Mul(-1))
	shot("heavy")
	hit(0, 2, 31, 0, axes.forward)
	shot("rear")
	s.Players[0].TemporaryHP = 16
	s.Players[0].AvatarStart, s.Players[0].AvatarUntil = s.Tick-30, frameTime(*s)+1
	hit(0, 2, 0, 24, axes.forward.Mul(-1))
	shot("shield")
	hit(0, 2, 12, 16, axes.forward.Mul(-1))
	s.Players[0].TemporaryHP = 0
	shot("partial")
	s.Players[0].AvatarUntil = 0
	hit(0, 2, 3, 0, p.Vec2{})
	shot("periodic")
	hit(1, 2, 34, 0, axes.right)
	shot("ally")
	hit(0, 3, s.Players[0].Resources.HP, 0, axes.forward)
	s.Players[0].Dead = true
	hit(1, 2, 31, 0, axes.right)
	shot("spectator")
}

func TestIncomingReaction(t *testing.T) {
	local := p.PlayerState{ID: 1}
	h := p.HitEffect{ID: 5, TargetID: 1, Tick: 60, Incoming: p.Vec2{X: 1}, Damage: 35, Heavy: true}
	f := skillFrame{snapshot: p.Snapshot{Tick: 61, FrameOffset: .055 - 1./30, Hits: []p.HitEffect{h}}}
	s := &f.snapshot
	peak := f.playerReaction(local)
	if peak.shoulders.X < .169 || peak.shoulders.Z != 0 || f.playerReaction(local) != peak {
		t.Fatal("wrong peak or duplicate pose", peak)
	}
	saved := motion.reduced
	motion.reduced = true
	reduced := f.playerReaction(local)
	motion.reduced = saved
	if reduced != (bodyReaction{}) {
		t.Fatal("motion reduction left a recoil")
	}
	for i := 0; i < 6; i++ {
		bite := h
		bite.ID, bite.Tick, bite.Heavy, bite.Damage = p.EntityID(20+i), 60-uint64(i), false, 4
		bite.Incoming.X = -1
		s.Hits = append(s.Hits, bite)
	}
	if f.playerReaction(local) != peak {
		t.Fatal("bite displaced simultaneous heavy blow")
	}
	if got, _ := incomingCue(*s, local); got.ID != h.ID {
		t.Fatal("heavy cue lost")
	}
	s.Hits = s.Hits[1:]
	bites := f.playerReaction(local)
	if bites.shoulders.X >= 0 || bites.shoulders.X < -.09 {
		t.Fatal("stacked bites", bites)
	}
	s.Hits[0].Damage, s.Hits[0].Absorbed = 0, 4
	s.Hits = s.Hits[:1]
	if shield := f.playerReaction(local); shield.shoulders.X <= bites.shoulders.X || shield.shoulders.X >= 0 {
		t.Fatal("shield impulse", shield)
	}
	s.Tick = 67
	if f.playerReaction(local) != (bodyReaction{}) {
		t.Fatal("late recoil")
	}
	s.Tick = 74
	if _, alpha := incomingCue(*s, local); alpha != 0 {
		t.Fatal("late cue")
	}
}

func TestIncomingIsolation(t *testing.T) {
	h := p.HitEffect{ID: 4, TargetID: 1, Tick: 10, Damage: 6, Incoming: p.Vec2{Y: 1}}
	for _, tc := range []struct {
		name      string
		id        p.EntityID
		dead      bool
		direction p.Vec2
		tick      uint64
	}{
		{"spectator", 1, true, h.Incoming, 12}, {"ally", 2, false, h.Incoming, 12}, {"periodic", 1, false, p.Vec2{}, 12}, {"future", 1, false, h.Incoming, 9},
	} {
		h.Incoming = tc.direction
		local := p.PlayerState{ID: tc.id, Dead: tc.dead}
		f := skillFrame{snapshot: p.Snapshot{Tick: tc.tick, Hits: []p.HitEffect{h}}}
		if _, opacity := incomingCue(f.snapshot, local); opacity != 0 || f.playerReaction(local) != (bodyReaction{}) {
			t.Fatal(tc.name)
		}
	}
}

func TestIncomingEdge(t *testing.T) {
	for _, mode := range []Mode{ModeStylized, ModeVoxel} {
		r := Renderer{mode: mode}
		axes := r.floorAxes()
		camera := rl.Camera3D{Position: mode.cameraOffset(19)}
		for _, test := range []struct {
			blow p.Vec2
			x, y float32
		}{
			{axes.forward, 400, 540}, {axes.forward.Mul(-1), 400, 0}, {axes.right, 0, 270}, {axes.right.Mul(-1), 800, 270},
		} {
			got, _ := hitEdge(camera, test.blow, 800, 540)
			if rl.Vector2Distance(got, rl.Vector2{X: test.x, Y: test.y}) > .001 {
				t.Fatal(mode, test, got)
			}
		}
	}
}
