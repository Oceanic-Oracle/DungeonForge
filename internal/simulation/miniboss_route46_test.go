package simulation

import (
	"fmt"
	"slices"
	"testing"

	"dungeonforge/internal/config"
	d "dungeonforge/internal/dungeon"
	p "dungeonforge/internal/protocol"
)

// Exercise the real world entry/clear/passive paths. Only battle duration is
// abbreviated by injecting lethal damage through the authoritative damage
// handler; we never force a Room.State, unlock a door, edit the enemy map,
// assign an awakening or move a hero directly across a threshold.
type altarRoute46 struct {
	t               *testing.T
	w               *World
	hero, partner   *Player
	arena, guarded  *d.Room
	deathCase, died bool
	kingID          p.EntityID
	keyDropObserved bool
	starts, clears  int
}

func (r *altarRoute46) path(match func(*d.Room) bool, allowKing bool) []*d.Room {
	r.t.Helper()
	start := r.hero.RoomID
	prev := map[p.RoomID]p.RoomID{start: ""}
	q := []p.RoomID{start}
	for i := 0; i < len(q); i++ {
		room := r.w.Dungeon.Room(q[i])
		if match(room) {
			var out []*d.Room
			for id := room.ID; id != start; id = prev[id] {
				out = append(out, r.w.Dungeon.Room(id))
			}
			slices.Reverse(out)
			return out
		}
		for _, e := range r.w.Dungeon.Neighbors(room.ID) {
			next := r.w.Dungeon.Room(e.To)
			if _, seen := prev[e.To]; seen || (next.Role == d.RoleFinal || next.Role == d.RoleAltar) && !match(next) || next.Role == d.RoleMiniboss && !allowKing {
				continue
			}
			prev[e.To] = room.ID
			q = append(q, e.To)
		}
	}
	r.t.Fatal("no reachable requested room", start, "allowKing", allowKing)
	return nil
}

func (r *altarRoute46) travelTo(room *d.Room, allowKing bool) {
	for _, next := range r.path(func(c *d.Room) bool { return c == room }, allowKing) {
		r.cross(next)
	}
}

func (r *altarRoute46) cross(to *d.Room) {
	r.t.Helper()
	from := r.w.Dungeon.Room(r.hero.RoomID)
	b := to.Bounds.Center()
	exit, entry := mazeGates(r.t, r.w.Dungeon, from, to)
	dir := entry.Inward
	r.depart(from, dir)
	if to.Role == d.RoleRest {
		b = b.Sub(dir.Mul(2))
	}
	r.walk(r.hero, exit.Position)
	r.walk(r.hero, entry.Position)
	r.walk(r.hero, b)
	if r.hero.RoomID != to.ID || !to.Visited || to.State != d.RoomCleared {
		r.t.Fatalf("failed crossing %s -> %s (%s, %s)", from.ID, to.ID, r.hero.RoomID, to.State)
	}
}

func (r *altarRoute46) depart(from *d.Room, dir p.Vec2) {
	a := from.Bounds.Center()
	if from.Role == d.RoleRest {
		v := r.hero.Position.Sub(a).Normalize()
		// The actual path follows the four cardinal basin approaches; no walking
		// through the basin between consecutive corridors.
		for i := 0; i < 4 && v.Dot(dir) < .99; i++ {
			next := v.Perp()
			r.walk(r.hero, a.Add(v.Add(next).Mul(2)))
			r.walk(r.hero, a.Add(next.Mul(2)))
			v = next
		}
	}
}

func (r *altarRoute46) walk(hero *Player, target p.Vec2) {
	r.t.Helper()
	for n := 0; n < 500; n++ {
		if r.w.Defeat || r.w.Victory || hero.Dead {
			r.t.Fatal("unexpected terminal state on optional path", r.w.Defeat, r.w.Victory, hero.Dead)
		}
		delta := target.Sub(hero.Position)
		if delta.Length() < .01 {
			hero.Input.Move = p.Vec2{}
			return
		}
		move := delta.Mul(1 / max(delta.Length(), config.PlayerSpeed*config.FixedDelta))
		if err := r.w.ApplyInput(hero.ID, p.Input{Sequence: hero.Input.Sequence + 1, Move: move}); err != nil {
			r.t.Fatal(err)
		}
		r.w.Step(config.FixedDelta)
		if r.w.inCombat() {
			r.finishEncounter()
		}
	}
	r.t.Fatal("blocked walk", hero.Position, target, hero.RoomID)
}

func (r *altarRoute46) finishEncounter() {
	r.t.Helper()
	w := r.w
	mini := r.arena
	morgrave := mini.State == d.RoomActive
	r.hero.Input.Move = p.Vec2{}
	r.partner.Input.Move = p.Vec2{}
	beforeChests, beforeClears, beforeHero, beforePartner := len(w.chests), w.combatClears, len(r.hero.pending), len(r.partner.pending)
	if morgrave {
		if r.kingID != 0 || w.king == nil || w.king.boss.RoomID != mini.ID || w.king.boss.Kind != p.Morgrave || w.Snapshot().King == nil {
			r.t.Fatal("Morgrave did not spawn exactly once in side arena")
		}
		r.kingID = w.king.boss.ID
		r.starts++
		for _, gate := range w.Dungeon.RoomDoors(mini) {
			if !gate.Blocked() || w.Dungeon.CanOccupy(gate.Position, config.PlayerRadius) {
				r.t.Fatal("open active arena gate", gate)
			}
		}
		if r.deathCase && !r.died {
			w.damagePlayer(r.partner, 100000)
			r.died = true
			if !r.partner.Dead || w.Defeat {
				r.t.Fatal("death incorrectly ended duo run")
			}
			// Rejoin with a different transport handle while the arena is active.
			name, class, deadRoom := r.partner.Name, r.partner.Class, r.partner.RoomID
			w.RemovePlayer(r.partner.ID)
			if err := w.AddPlayer(203, name, class); err != nil {
				r.t.Fatal(err)
			}
			r.partner = w.Players[203]
			if !r.partner.Dead || r.partner.RoomID != deadRoom || w.king == nil || w.king.boss.ID != r.kingID {
				r.t.Fatal("reconnect revived dead hero or restarted encounter")
			}
			w.Step(config.FixedDelta)
			if mini.State != d.RoomActive || !w.inCombat() {
				r.t.Fatal("death/reconnect unlocked encounter")
			}
		}
	}
	// Shorten ordinary combats, including multiwave rooms, using the same
	// damage and tick path as an actual attack; handle delayed wave releases.
	for n := 0; n < config.HordeMaxWaves*(config.HordeMaxPause+config.HordeRise+2) && w.inCombat(); n++ {
		for _, enemy := range w.Enemies {
			if !enemy.Dead {
				w.damageEnemy(enemy, 100000, r.hero.ID)
			}
		}
		w.Step(config.FixedDelta)
		if w.Victory || w.Defeat {
			r.t.Fatal("side-branch battle ended the run")
		}
	}
	if w.inCombat() {
		r.t.Fatal("combat did not resolve", r.hero.RoomID)
	}
	if morgrave {
		r.clears++
		if key := w.Snapshot().CryptKey; key == nil || key.Collected || key.RoomID != mini.ID || !w.Dungeon.CanOccupy(key.Position, config.PlayerRadius) {
			r.t.Fatal("genuine routed Morgrave kill did not drop accessible uncollected key", key)
		}
		r.keyDropObserved = true
		if w.king != nil || w.Snapshot().King != nil || mini.State != d.RoomCleared || len(w.chests) != beforeChests || w.combatClears != beforeClears || len(r.hero.pending) != beforeHero || len(r.partner.pending) != beforePartner {
			r.t.Fatal("miniboss left active state or awarded additional reward")
		}
		for _, gate := range w.Dungeon.RoomDoors(mini) {
			if gate.Blocked() {
				r.t.Fatal("miniboss exit stayed locked", gate.ID)
			}
		}
	}
}

func (r *altarRoute46) choose(hero *Player, room *d.Room, wantCurrent bool) {
	r.t.Helper()
	w := r.w
	r.walk(hero, room.Bounds.Center())
	before := hero.awakening.Current
	var state *p.Awakening
	for _, h := range w.Snapshot().Players {
		if h.ID == hero.ID {
			state = h.Awakening
		}
	}
	if state == nil || state.Offer.Room != room.ID || state.Offer.Hero != hero.ID || state.Offer.Class != hero.Class || state.Offer.Revision < 0 || state.Offer.Revision > 2 {
		r.t.Fatal("missing personal altar offer", hero.ID, room.ID, state)
	}
	var option p.Passive
	for _, o := range state.Options {
		if before.ID == "" || ((o.ID == before.ID) == wantCurrent) {
			option = o
			break
		}
	}
	wantLevel := min(3, before.Level+1)
	if option.ID == "" || option.Level != wantLevel {
		r.t.Fatal("incorrect rank option", before, option, wantLevel)
	}
	choice := state.Offer
	choice.ID = option.ID
	apply := func(h *Player, c p.AwakeningChoice) error {
		return w.ApplyAction(h.ID, p.Action{Kind: p.ActionAwaken, Awakening: c, Sequence: h.LastActionSequence + 1})
	}
	// The other hero's authenticated action cannot consume this personal offer.
	other := r.partner
	if other == hero {
		other = r.hero
	}
	if !other.Dead && apply(other, choice) == nil {
		r.t.Fatal("cross-player awakening token accepted")
	}
	if err := apply(hero, choice); err != nil {
		r.t.Fatal(err)
	}
	if hero.awakening.Current != option || hero.awakening.Used[choice.Revision] != room.ID || apply(hero, choice) == nil {
		r.t.Fatal("passive choice or single-use guard failed")
	}
}

func TestMinibossRoute46(t *testing.T) {
	g, err := d.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	maze, err := g.Layout.NewDungeon()
	if err != nil {
		t.Fatal(err)
	}
	var guarded p.RoomID
	for _, e := range maze.Neighbors("morgrave") {
		if maze.Room(e.To).Role == d.RoleAltar {
			guarded = e.To
		}
	}
	if guarded == "" {
		t.Fatal("missing guarded altar")
	}
	ids := []p.RoomID{"altar1", "altar2", "altar3"}
	for _, first := range ids {
		for _, second := range ids {
			if first == second {
				continue
			}
			order := []p.RoomID{first, second}
			for _, last := range ids {
				if last != first && last != second {
					order = append(order, last)
				}
			}
			t.Run(fmt.Sprint(order), func(t *testing.T) {
				w := layoutWorld(t, 15, g.Layout)
				if err := w.AddPlayer(1, "Scout", p.Ranger); err != nil {
					t.Fatal(err)
				}
				if err := w.AddPlayer(2, "Guard", p.Guardian); err != nil {
					t.Fatal(err)
				}
				r := &altarRoute46{t: t, w: w, hero: w.Players[1], partner: w.Players[2], arena: w.Dungeon.Room("morgrave"), guarded: w.Dungeon.Room(guarded), deathCase: first == guarded && second == "altar1"}
				// For a guarded-first ordering where altar1 itself happens to be guarded,
				// inject the death in the other guarded-first ordering instead.
				if guarded == "altar1" {
					r.deathCase = first == guarded && second == "altar2"
				}
				for i, id := range order {
					room := w.Dungeon.Room(id)
					r.travelTo(room, id == guarded || r.kingID != 0)
					if id != guarded && r.kingID == 0 && (r.arena.Visited || r.arena.State != d.RoomIdle) {
						t.Fatal("ordinary altar required Morgrave")
					}
					r.choose(r.hero, room, i == 1)
					if r.partner.Dead {
						if id != guarded || w.awakeningFor(r.partner) != nil {
							t.Fatal("dead hero got altar offer")
						}
						// Altar itself is not a fountain. Leave it, reach a previously
						// undiscovered real spring, revive, then return to the same used altar.
						route := r.path(func(q *d.Room) bool { return q.Role == d.RoleRest && !q.Visited }, true)
						if len(route) == 0 {
							t.Fatal("no fresh fountain for resurrection")
						}
						for _, step := range route {
							r.cross(step)
						}
						if r.partner.Dead || r.partner.Resources.HP <= 0 {
							t.Fatal("partner not revived at spring")
						}
						r.travelTo(room, true)
						// This altar is already visited; the revive does not
						// teleport the partner to the old location. Walk them
						// back separately along the now-cleared graph.
						r.hero, r.partner = r.partner, r.hero
						r.travelTo(room, true)
						r.hero, r.partner = r.partner, r.hero
					}
					r.choose(r.partner, room, i == 2)
					if w.Victory || w.Defeat {
						t.Fatal("altar ended the run")
					}
				}
				if r.kingID == 0 || r.starts != 1 || r.clears != 1 || r.arena.State != d.RoomCleared || r.deathCase != r.died {
					t.Fatal("missing/repeated Morgrave battle or death case")
				}
				for _, h := range []*Player{r.hero, r.partner} {
					if h.awakening.Current.Level != 3 || h.awakening.Used != ([3]p.RoomID{order[0], order[1], order[2]}) {
						t.Fatal("rank/swap order", h.Class, h.awakening)
					}
				}
				// Return physically through the former battle chamber. Its corpse can be
				// cleaned up by later fights, but no second live boss or combat event.
				r.travelTo(r.arena, true)
				r.travelTo(r.guarded, true)
				started, ended := 0, 0
				for _, event := range w.DrainEvents() {
					if event.RoomID == r.arena.ID && event.Kind == p.EventCombatStart {
						started++
					}
					if event.RoomID == r.arena.ID && event.Kind == p.EventCombatEnd {
						ended++
					}
					if event.Kind == p.EventVictory {
						t.Fatal("miniboss falsely won run")
					}
				}
				if started != 1 || ended != 1 || w.king != nil || r.arena.State != d.RoomCleared {
					t.Fatal("replayed encounter", started, ended)
				}
			})
		}
	}
}

// The geometric primary route may still reach the final antechamber
// without Morgrave, but the physical door is now sealed by the shared
// crypt key. Walk back, genuinely defeat the knight, pick up the world
// drop, return and win Lich without a single awakening choice.
func TestLichRequiresMorgraveCryptKey47d(t *testing.T) {
	g, err := d.GenerateMaze(15)
	if err != nil {
		t.Fatal(err)
	}
	w := layoutWorld(t, 15, g.Layout)
	if err := w.AddPlayer(1, "Scout", p.Ranger); err != nil {
		t.Fatal(err)
	}
	if err := w.AddPlayer(2, "Guard", p.Guardian); err != nil {
		t.Fatal(err)
	}
	r := &altarRoute46{t: t, w: w, hero: w.Players[1], partner: w.Players[2], arena: w.Dungeon.Room("morgrave")}
	route := r.path(func(room *d.Room) bool { return room.Role == d.RoleFinal }, false)
	if len(route) == 0 {
		t.Fatal("no final route")
	}
	final := route[len(route)-1]
	for _, room := range route[:len(route)-1] {
		r.cross(room)
	}
	from := w.Dungeon.Room(r.hero.RoomID)
	exit, opening := mazeGates(t, w.Dungeon, from, final)
	r.depart(from, opening.Inward)
	r.walk(r.hero, exit.Position)
	mid := exit.Position.Add(opening.Position).Mul(.5)
	r.walk(r.hero, mid)
	target := opening.Position.Add(opening.Inward.Mul(2))
	// Actually try to walk through the locked final threshold; never
	// assign a room/door flag or rely on a UI-only prohibition.
	for i := 0; i < 200; i++ {
		delta := target.Sub(r.hero.Position)
		move := delta.Mul(1 / max(delta.Length(), config.PlayerSpeed*config.FixedDelta))
		if err := w.ApplyInput(r.hero.ID, p.Input{Sequence: r.hero.Input.Sequence + 1, Move: move}); err != nil {
			t.Fatal(err)
		}
		w.Step(config.FixedDelta)
	}
	r.hero.Input.Move = p.Vec2{}
	if final.State != d.RoomIdle || final.Visited || w.lich != nil || w.king != nil || r.arena.Visited || w.Snapshot().CryptKey != nil || !opening.KeySealed() || !opening.Blocked() {
		t.Fatal("real route bypassed missing crypt key")
	}
	// Retreat into the discovered predecessor (avoid the center basin
	// if it is a spring), then follow the existing graph on foot.
	retreat := from.Bounds.Center()
	if from.Role == d.RoleRest {
		retreat = retreat.Add(opening.Inward.Mul(2))
	}
	r.walk(r.hero, mid)
	r.walk(r.hero, exit.Position)
	r.walk(r.hero, retreat)
	if r.hero.RoomID != from.ID {
		t.Fatal("could not retreat from sealed crypt")
	}
	r.travelTo(r.arena, true)
	key := w.Snapshot().CryptKey
	if !r.keyDropObserved || key == nil || r.kingID == 0 || r.arena.State != d.RoomCleared {
		t.Fatal("required real knight encounter did not drop key", key)
	}
	if !key.Collected {
		if !opening.KeySealed() {
			t.Fatal("uncollected key opened final")
		}
		r.walk(r.hero, key.Position)
	}
	if !w.Snapshot().CryptKey.Collected || !opening.KeySealed() {
		t.Fatal("gate must stay locked after key pickup")
	}
	// No visit to the guarded altar or either other altar is required.
	for _, room := range w.Dungeon.Rooms {
		if room.Role == d.RoleAltar && room.Visited {
			t.Fatal("key route required an altar visit", room.ID)
		}
	}
	r.travelTo(from, true)
	r.depart(from, opening.Inward)
	r.walk(r.hero, exit.Position)
	r.walk(r.hero, mid)
	for i := 0; i < 500 && final.State != d.RoomActive; i++ {
		if w.canOpenCrypt(r.hero) {
			if err := w.ApplyAction(r.hero.ID, p.Action{Kind: p.ActionOpenCrypt, Sequence: r.hero.LastActionSequence + 1}); err != nil {
				t.Fatal(err)
			}
		}
		delta := target.Sub(r.hero.Position)
		move := delta.Mul(1 / max(delta.Length(), config.PlayerSpeed*config.FixedDelta))
		if err := w.ApplyInput(r.hero.ID, p.Input{Sequence: r.hero.Input.Sequence + 1, Move: move}); err != nil {
			t.Fatal(err)
		}
		w.Step(config.FixedDelta)
	}
	r.hero.Input.Move = p.Vec2{}
	if final.State != d.RoomActive || w.Victory || w.Defeat || w.Snapshot().Lich == nil || w.king != nil || r.arena.State != d.RoomCleared {
		t.Fatal("collected key failed actual final entry")
	}

	var lich *Enemy
	for _, e := range w.Enemies {
		if !e.Dead && e.Kind == p.Lich {
			if lich != nil {
				t.Fatal("duplicate final boss")
			}
			lich = e
		}
		if !e.Dead && e.Kind == p.Morgrave {
			t.Fatal("defeated Morgrave respawned at final")
		}
	}
	if lich == nil || lich.RoomID != final.ID {
		t.Fatal("wrong final spawn")
	}
	kingSteps(w, int(w.lich.IntroEnd-w.Tick))
	w.damageEnemy(lich, 100000, r.hero.ID)
	w.Step(config.FixedDelta)
	if !w.Victory || w.Defeat || final.State != d.RoomCleared || r.arena.State != d.RoomCleared {
		t.Fatal("final did not end the run after collected key")
	}
	for range 4 {
		w.Step(config.FixedDelta)
	}
	victories, knightStarts := 0, 0
	for _, event := range w.DrainEvents() {
		if event.RoomID == r.arena.ID && event.Kind == p.EventCombatStart {
			knightStarts++
		}
		if event.Kind == p.EventVictory {
			if event.RoomID != final.ID {
				t.Fatal("victory outside final")
			}
			victories++
		}
	}
	if victories != 1 || knightStarts != 1 {
		t.Fatal("victory/knight encounter counts", victories, knightStarts)
	}
	for _, hero := range []*Player{r.hero, r.partner} {
		if hero.awakening.Current.ID != "" {
			t.Fatal("awakening required for final")
		}
	}
}
