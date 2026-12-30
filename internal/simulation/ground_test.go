package simulation

import (
	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"math"
	"testing"
)

func TestGroundEffects(t *testing.T) {
	g, err := d.GenerateMaze(872589530)
	if err != nil {
		t.Fatal(err)
	}
	const dt = float32(1.0 / p.TickRate)
	check := func(effect string, got, want float32) {
		t.Helper()
		if math.Abs(float64(got-want)) > .002 {
			t.Fatalf("%s: got %.5f, want %.5f", effect, got, want)
		}
	}
	for _, region := range []d.Region{d.Fortress, d.Catacombs, d.Cistern, d.Chapel} {
		w, err := NewWorldWithLayout(g.Seed, g.Layout)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.AddPlayer(1, "Scout", p.Ranger); err != nil {
			t.Fatal(err)
		}
		h := w.Players[1]
		r := w.Dungeon.Room("m01")
		r.Region, r.State = region, d.RoomActive
		at := r.Bounds.Center()
		speed, damage, enemy := float32(1), float32(1), float32(1)
		switch region {
		case d.Fortress:
			speed = 1.18
		case d.Catacombs:
			at.X -= 3.7
			enemy = .60
		case d.Cistern:
			q := d.Pools(r.PoolLayout())[0]
			at = at.Add(p.Vec2{X: q.X, Y: q.Y * r.InlayScale()})
			speed, enemy = .82, .70
		case d.Chapel:
			damage = .82
		}
		h.RoomID, h.Position, h.Input.Move = r.ID, at, p.Vec2{X: 1}
		w.updatePlayers(dt)
		check("hero speed", h.Position.Distance(at)/dt, config.PlayerSpeed*speed)
		hp := h.Resources.HP
		w.damagePlayer(h, 10)
		check("hero damage", hp-h.Resources.HP, 10*damage)
		h.Position = at.Add(p.Vec2{X: 6})
		e := w.spawnEnemy(r, d.Spawn{Kind: p.SkeletonWarrior, Position: at})
		original := *e
		r.Region = 0
		w.updateEnemies(dt)
		dry := e.Position.Distance(at)
		if dry < .01 {
			t.Fatal("warrior did not advance", region)
		}
		*e, r.Region = original, region
		w.updateEnemies(dt)
		check("warrior stride", e.Position.Distance(at), dry*enemy)
	}
}
