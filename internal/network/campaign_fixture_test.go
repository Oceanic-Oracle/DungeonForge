package network

import (
	"dungeonforge/internal/config"
	"dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
	"dungeonforge/internal/simulation"
	"testing"
)

// Isolated boss-network fixtures formerly entered a boss directly. Satisfy
// the real new campaign entrance prerequisite before that test-only entry;
// never change gameplay access checks or the genuine route/gate tests.
func prepareBossTestArena(t *testing.T, w *simulation.World, arena *dungeon.Room) {
	t.Helper()
	if !w.Dungeon.IsMaze() {
		return
	}
	if arena.Role == dungeon.RoleFinal {
		collectKeyForIsolatedLich(t, w)
	}
	markBossApproachFixture(t, w, arena)
	if !w.Dungeon.CampaignBossReady(arena) {
		t.Fatal("boss approach fixture did not satisfy campaign seal", arena.ID)
	}
}

// A narrow test-only shortcut for unrelated Lich mechanics: the entrance's
// ordinary approach is already cleared, but the campaign key is never
// granted through a setter. Morgrave actually spawns, receives a real
// friendly projectile death, his room is cleared, and a living hero
// picks up the resulting world drop. The independent main route and key
// integration tests perform the actual player attacks over QUIC.
func collectKeyForIsolatedLich(t *testing.T, w *simulation.World) {
	t.Helper()
	if k := w.Snapshot().CryptKey; k != nil && k.Collected {
		return
	}
	var mini *dungeon.Room
	for _, r := range w.Dungeon.Rooms {
		if r.Role == dungeon.RoleMiniboss {
			mini = r
			break
		}
	}
	if mini == nil {
		t.Fatal("missing campaign key guard")
	}
	// Keep the isolated Lich tests' original spawn geometry and movement,
	// and don't create any artificial combat participation actions.
	type pose struct {
		position, velocity, aim p.Vec2
		room                    p.RoomID
		input                   p.Input
		age                     float32
	}
	original := map[*simulation.Player]pose{}
	var hero *simulation.Player
	for _, h := range w.Players {
		original[h] = pose{h.Position, h.Velocity, h.Aim, h.RoomID, h.Input, h.InputAge}
		if !h.Dead && (hero == nil || h.ID < hero.ID) {
			hero = h
		}
	}
	if hero == nil {
		t.Fatal("key fixture needs living hero")
	}
	markBossApproachFixture(t, w, mini)
	hero.Position, hero.Input.Move = mini.Bounds.Center(), p.Vec2{}
	w.Step(config.FixedDelta)
	if w.Snapshot().King == nil {
		t.Fatal("key fixture failed to engage Morgrave")
	}
	boss := w.Enemies[w.Snapshot().King.ID]
	// Genuine projectile collision at the already spawned boss, with the
	// HP grind shortened. No manual Dead flag, no direct key mutation.
	w.Projectiles[999989] = &simulation.Projectile{ID: 999989, Kind: p.Arrow, OwnerID: hero.ID, Position: boss.Position, Damage: 99999, Radius: .1, Life: 1}
	for range 3 {
		if boss.Dead {
			break
		}
		w.Step(config.FixedDelta)
	}
	k := w.Snapshot().CryptKey
	if !boss.Dead || w.Victory || w.Defeat || mini.State != dungeon.RoomCleared || k == nil {
		t.Fatal("isolated Lich fixture never earned actual key", k, boss.Dead, mini.State)
	}
	if !k.Collected {
		hero.Position, hero.RoomID, hero.Input.Move = k.Position, mini.ID, p.Vec2{}
		w.Step(config.FixedDelta)
	}
	if k = w.Snapshot().CryptKey; k == nil || !k.Collected {
		t.Fatal("isolated Lich fixture never picked up actual key", k)
	}
	for h, v := range original {
		h.Position, h.Velocity, h.Aim, h.RoomID, h.Input, h.InputAge = v.position, v.velocity, v.aim, v.room, v.input, v.age
	}
	w.DrainEvents() // initial fixture is not the encounter being wire-tested
}

func markBossApproachFixture(t *testing.T, w *simulation.World, arena *dungeon.Room) {
	t.Helper()
	for _, edge := range w.Dungeon.Neighbors(arena.ID) {
		r := w.Dungeon.Room(edge.To)
		if r != nil && r.Role != dungeon.RoleAltar {
			r.Visited = true
			r.State = dungeon.RoomCleared
		}
	}
	w.Dungeon.SetCampaignBossLocks()
}

// Do not bypass the real intro's targetability or timed reveal. Advance
// the same 30Hz server clock before any isolated HP/attack fixture.
func revealLichFixture(t *testing.T, w *simulation.World) {
	t.Helper()
	l := w.Snapshot().Lich
	if l == nil {
		t.Fatal("no Lich to reveal")
	}
	for w.Tick < l.IntroEnd {
		w.Step(config.FixedDelta)
	}
	if l = w.Snapshot().Lich; l == nil || l.Action == p.LichIntro {
		t.Fatal("Lich did not reveal", l)
	}
}
