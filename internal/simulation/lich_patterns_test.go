package simulation

import (
	"testing"

	"dungeonforge/internal/combat"
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

func TestLichFanThenCrossfire(t *testing.T) {
	w := lichFixture(t, 3, p.Guardian)
	l, h := w.lich, w.Players[1]
	h.Position = l.boss.Position.Add(p.Vec2{X: 6})
	h.InvulnerableUntil = w.Time + 60
	requireLichCast(t, w, p.LichVolley)
	for wave := 0; wave < 3; wave++ {
		if wave > 0 {
			lichUntilEnd(w)
		}
		if combat.LichCrossfire(&l.LichState) != (wave > 0) {
			t.Fatal("wrong preview for salvo", wave)
		}
		start, axis, origin := l.Start, l.Direction.Perp(), l.Origin
		lichUntilEnd(w)
		sides, centers := 0, 0
		for _, shot := range w.Projectiles {
			if shot.Kind != p.LichBolt || shot.lichVolley != start {
				continue
			}
			side := shot.SpawnPosition.Sub(origin).Dot(axis)
			lateral := shot.Velocity.Dot(axis)
			speed := shot.Velocity.Length()
			if lateral > -.001 && lateral < .001 {
				centers++
				checkValue(t, speed, config.LichVolleySpeed)
				checkValue(t, side, 0)
				continue
			}
			sides++
			if wave == 0 {
				if side*lateral <= 0 || speed >= config.LichVolleySpeed {
					t.Fatal("outer bolt failed to trail and fan out", side, lateral, speed)
				}
			} else if crossing := -side / lateral; crossing < .16 || crossing > .22 {
				t.Fatal("crossfire missed the middle", wave, side, lateral, crossing)
			}
		}
		if centers != 1 || sides != 4 {
			t.Fatal("missing lanes", wave, centers, sides)
		}
	}
}

func TestLichCrossfireBlockedOrigin(t *testing.T) {
	w := lichFixture(t, 2, p.Guardian)
	l := w.lich
	w.lichLockVolley(w.Players[1], true)
	start, _, _ := combat.LichVolleyRay(&l.LichState, w.Dungeon, l.boss.RoomID, 0)
	if start.Distance(l.Origin) < 1.5 {
		t.Fatal("missing lateral offset")
	}
	w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Position: start, Radius: .12})
	blocked, _, _ := combat.LichVolleyRay(&l.LichState, w.Dungeon, l.boss.RoomID, 0)
	if blocked != l.Origin {
		t.Fatal("spawned through solid geometry", blocked)
	}
}

func TestLichCurseSealImpact(t *testing.T) {
	w := lichFixture(t, 3, p.Guardian)
	l, h := w.lich, w.Players[1]
	requireLichCast(t, w, p.LichCurse)
	if len(l.zones) != 3 || !l.zones[0].pulse {
		t.Fatal("expected a persistent centre and two flanks", l.zones)
	}
	for _, z := range l.zones[1:] {
		if z.active || z.pulse || z.Impact != l.End || z.Start != l.Start || z.End != l.End+config.LichCastEcho ||
			z.Radius != config.LichCurseSideRadius || z.Position.Distance(l.Target) <= config.LichCurseRadius+z.Radius {
			t.Fatal("bad seal geometry or timing", z)
		}
	}
	hp := h.Resources.HP
	h.Position = l.zones[1].Position
	kingSteps(w, int(l.End-w.Tick)-1)
	checkValue(t, h.Resources.HP, hp)
	kingSteps(w, 1)
	checkValue(t, hp-h.Resources.HP, config.LichCurseDamage)
	if !h.conditions.Active(p.Silence, w.Tick) {
		t.Fatal("seal failed to silence")
	}
	l.set(p.LichIdle, w.Tick, 50, l.boss.Position, nil)
	kingSteps(w, config.LichCursePulse)
	checkValue(t, hp-h.Resources.HP, config.LichCurseDamage)
	if len(l.zones) != 1 || !l.zones[0].pulse {
		t.Fatal("side seals lingered into the next pulse")
	}
}

func TestLichCurseSealsLeaveAnExit(t *testing.T) {
	for _, phase := range []int{1, 2} {
		w := lichFixture(t, phase, p.Guardian)
		requireLichCast(t, w, p.LichCurse)
		if len(w.lich.zones) != 1 {
			t.Fatal("extra seals before phase three", phase)
		}
	}
	w := lichFixture(t, 3, p.Guardian)
	h := w.Players[1]
	hp := h.Resources.HP
	requireLichCast(t, w, p.LichCurse)
	kingSteps(w, 9) // react after 300 ms, walk without spending a dash
	for end := w.lich.End; w.Tick < end; {
		h.Input.Move = w.lich.Direction
		h.InputAge = 0
		kingSteps(w, 1)
	}
	checkValue(t, h.Resources.HP, hp)
	if h.Position.Distance(w.lich.Target) <= config.LichCurseRadius {
		t.Fatal("no time to walk clear of the centre")
	}
	w = lichFixture(t, 3, p.Guardian)
	h = w.Players[1]
	blocked := h.Position.Add(p.Vec2{Y: config.LichCurseSideOffset})
	w.Dungeon.Props = append(w.Dungeon.Props, dungeon.Prop{Position: blocked, Radius: .5})
	requireLichCast(t, w, p.LichCurse)
	if len(w.lich.zones) != 2 || w.lich.zones[1].Position == blocked {
		t.Fatal("failed to omit the obstructed seal", w.lich.zones)
	}
	w = lichFixture(t, 3, p.Guardian)
	// The boss occupies the inward exit. A fracture blocks the other
	// route halfway out even though the endpoint itself is clear.
	at := w.Players[1].Position.Add(p.Vec2{X: 1.5})
	w.lich.zones = []lichZone{{active: true, LichZone: p.LichZone{Kind: p.LichCollapse, Position: at, Radius: .6}}}
	requireLichCast(t, w, p.LichCurse)
	if len(w.lich.zones) != 2 || w.lich.zones[1].Radius != config.LichCurseRadius {
		t.Fatal("no exit, extra seals must be skipped", w.lich.zones)
	}
}
